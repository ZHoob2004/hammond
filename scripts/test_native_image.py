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
    attestation = descriptor({"schemaVersion": 2, "config": attest_config, "layers": []},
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
        for manifests in (self.manifests[:-1], [*self.manifests, self.manifests[0]]):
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
