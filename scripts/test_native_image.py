import io
import json
from pathlib import Path
import tarfile
import tempfile
import unittest

from native_image import digest_bytes, inspect_archive, verify_index


def make_archive(path, arch):
    blobs = {}

    def descriptor(value, media_type, **extra):
        data = json.dumps(value).encode()
        digest = digest_bytes(data)
        blobs["blobs/sha256/" + digest.split(":")[1]] = data
        return {"digest": digest, "size": len(data), "mediaType": media_type, **extra}

    config_type = "application/vnd.oci.image.config.v1+json"
    manifest_type = "application/vnd.oci.image.manifest.v1+json"
    index_type = "application/vnd.oci.image.index.v1+json"
    config = descriptor({"os": "linux", "architecture": arch}, config_type)
    image = descriptor({"schemaVersion": 2, "config": config, "layers": []}, manifest_type,
                       platform={"os": "linux", "architecture": arch})
    attest_config = descriptor({"os": "unknown", "architecture": "unknown"}, config_type)
    # The attestation manifest must contain architecture-specific content.
    # OCI descriptor annotations are outside the hashed manifest body; merely
    # changing vnd.docker.reference.digest would produce identical digests.
    predicate = descriptor({
        "_type": "https://in-toto.io/Statement/v1",
        "subject": [{"name": "hammond", "digest": {"sha256": image["digest"].split(":")[1]}}],
        "predicateType": "https://slsa.dev/provenance/v1",
        "predicate": {},
    }, "application/vnd.in-toto+json")
    attestation = descriptor({"schemaVersion": 2, "config": attest_config, "layers": [predicate]},
                             manifest_type, platform={"os": "unknown", "architecture": "unknown"},
                             annotations={"vnd.docker.reference.type": "attestation-manifest",
                                          "vnd.docker.reference.digest": image["digest"]})
    root = descriptor({"schemaVersion": 2, "manifests": [image, attestation]}, index_type)
    blobs["index.json"] = json.dumps({"schemaVersion": 2, "manifests": [root]}).encode()
    with tarfile.open(path, "w") as archive:
        for name, data in blobs.items():
            member = tarfile.TarInfo(name)
            member.size = len(data)
            archive.addfile(member, io.BytesIO(data))
    return [image, attestation]


class NativeImageTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.records = []
        self.manifests = []
        for arch in ("amd64", "arm64"):
            path = Path(self.tmp.name) / f"{arch}.tar"
            self.manifests.extend(make_archive(path, arch))
            self.records.append(inspect_archive(path, arch))

    def test_verified_index(self):
        verify_index({"schemaVersion": 2, "manifests": self.manifests}, self.records)

    def test_missing_or_replaced_manifest(self):
        substituted = json.loads(json.dumps(self.manifests))
        substituted[0]["digest"] = "sha256:" + "f" * 64
        for manifests in (self.manifests[:-1], [*self.manifests, self.manifests[0]], substituted):
            with self.assertRaises(ValueError):
                verify_index({"schemaVersion": 2, "manifests": manifests}, self.records)

    def test_wrong_attestation_subject(self):
        manifests = json.loads(json.dumps(self.manifests))
        manifests[1]["annotations"]["vnd.docker.reference.digest"] = manifests[2]["digest"]
        with self.assertRaises(ValueError):
            verify_index({"schemaVersion": 2, "manifests": manifests}, self.records)

    def test_wrong_platform(self):
        with self.assertRaises(ValueError):
            inspect_archive(Path(self.tmp.name) / "amd64.tar", "arm64")

    def test_swapped_architecture_descriptor(self):
        manifests = json.loads(json.dumps(self.manifests))
        manifests[0]["platform"]["architecture"] = "arm64"
        with self.assertRaises(ValueError):
            verify_index({"schemaVersion": 2, "manifests": manifests}, self.records)


if __name__ == "__main__":
    unittest.main()
