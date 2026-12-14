"""Validate and publish native BuildKit OCI archives without a second build.

The native jobs test the runnable image selected from the archive and compare
its config digest with Docker's loaded image ID. This job copies the entire
archive (including BuildKit provenance) without changing manifest digests.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tarfile

ARCHITECTURES = ("amd64", "arm64")
DIGEST = re.compile(r"sha256:[0-9a-f]{64}\Z")


def require(condition, message):
    if not condition:
        raise ValueError(message)


def digest_bytes(data):
    return "sha256:" + hashlib.sha256(data).hexdigest()


def inspect_archive(path, arch):
    require(arch in ARCHITECTURES, f"Unsupported architecture: {arch}")
    with tarfile.open(path, "r:*") as archive:
        def read(name):
            try:
                member = archive.getmember(name)
            except KeyError:
                member = archive.getmember("./" + name)
            require(member.isfile(), f"Invalid OCI archive member: {name}")
            with archive.extractfile(member) as stream:
                return stream.read()

        def blob(descriptor):
            digest = descriptor["digest"]
            require(DIGEST.fullmatch(digest), f"Invalid OCI digest: {digest}")
            data = read("blobs/sha256/" + digest.split(":", 1)[1])
            require(len(data) == descriptor["size"], f"Wrong blob size: {digest}")
            require(digest_bytes(data) == digest, f"Wrong blob digest: {digest}")
            return json.loads(data)

        layout = json.loads(read("index.json"))
        roots = layout["manifests"]
        require(len(roots) == 1, "Expected exactly one root descriptor in OCI archive")
        root = roots[0]
        leaves = []
        images = []
        attestations = []

        def visit(descriptor):
            manifest = blob(descriptor)
            if "manifests" in manifest:
                for child in manifest["manifests"]:
                    visit(child)
                return
            config = blob(manifest["config"])
            digest = descriptor["digest"]
            require(digest not in leaves, f"Duplicate manifest: {digest}")
            leaves.append(digest)
            if config.get("architecture") == arch and config.get("os") == "linux":
                platform = descriptor.get("platform", {})
                require(platform.get("architecture", arch) == arch and
                        platform.get("os", "linux") == "linux",
                        f"Manifest platform conflicts with image config: {digest}")
                images.append({
                    "image_digest": digest,
                    "config_digest": manifest["config"]["digest"],
                })
            else:
                annotations = descriptor.get("annotations", {})
                require(annotations.get("vnd.docker.reference.type") == "attestation-manifest",
                        f"Unexpected non-native manifest: {digest}")
                attestations.append((digest, annotations.get("vnd.docker.reference.digest")))

        visit(root)
        require(len(images) == 1, f"Expected one runnable linux/{arch} image: {images}")
        image = images[0]
        require(attestations and all(subject == image["image_digest"] for _, subject in attestations),
                f"Missing or mismatched BuildKit provenance for linux/{arch}")
        return {
            "arch": arch,
            "root_digest": root["digest"],
            "manifest_digests": sorted(leaves),
            "attestation_subjects": dict(attestations),
            **image,
        }


def verify_index(index, records):
    require(index.get("schemaVersion") == 2 and "manifests" in index,
            "Expected a multiarchitecture index")
    manifests = index["manifests"]
    expected = {d for record in records for d in record["manifest_digests"]}
    actual = [m["digest"] for m in manifests]
    require(len(actual) == len(set(actual)) and set(actual) == expected,
            f"Manifest digests do not match the tested OCI archives: {actual}")
    expected_platforms = {("linux", record["arch"]): record["image_digest"] for record in records}
    expected_attestations = {
        digest: subject for record in records
        for digest, subject in record["attestation_subjects"].items()
    }
    platforms = {}
    for m in manifests:
        platform = m.get("platform", {})
        key = (platform.get("os"), platform.get("architecture"))
        if key == ("unknown", "unknown"):
            annotations = m.get("annotations", {})
            require(annotations.get("vnd.docker.reference.type") == "attestation-manifest" and
                    m["digest"] in expected_attestations and
                    annotations.get("vnd.docker.reference.digest") == expected_attestations[m["digest"]],
                    "Unexpected or misassociated attestation descriptor")
            continue
        require(m["digest"] not in expected_attestations, "Attestation presented as runnable image")
        require(key not in platforms, f"Duplicate platform: {key}")
        platforms[key] = m["digest"]
    require(platforms == expected_platforms, f"Unexpected image platforms: {platforms}")


def output(*args):
    return subprocess.check_output(args)


def assemble(directory, tags, local):
    require(tags and len(tags) == len(set(tags)), "Missing or duplicate tags")
    repository = tags[0].rsplit(":", 1)[0]
    require(all(t.rsplit(":", 1)[0] == repository for t in tags),
            "All tags must belong to the same repository")
    if local:
        require(repository == "localhost:5000/hammond", "Only the CI localhost registry may use HTTP")
    else:
        expected = "ghcr.io/" + os.environ["GITHUB_REPOSITORY"].lower()
        require(repository == expected, f"Unexpected publication repository: {repository}")
    commit = os.environ["GITHUB_SHA"]
    require(re.fullmatch(r"[0-9a-f]{40}", commit), "Invalid source commit")
    records = []
    references = []
    for arch in ARCHITECTURES:
        archive = directory / f"native-image-{arch}" / "hammond.oci.tar"
        record = inspect_archive(archive, arch)
        staging = f"{repository}:sha-{commit}-{arch}"
        reference = f"{repository}@{record['root_digest']}"
        flags = ["--dest-tls-verify=false"] if local else []
        subprocess.run(["skopeo", "copy", "--all", "--preserve-digests", *flags,
                        f"oci-archive:{archive}", f"docker://{staging}"], check=True)
        raw = output("skopeo", "inspect", "--raw",
                     *(["--tls-verify=false"] if local else []), f"docker://{reference}")
        require(digest_bytes(raw) == record["root_digest"],
                f"Registry changed the OCI root digest: {reference}")
        records.append(record)
        references.append(reference)
        print(f"Validated source: linux/{arch} {reference}", flush=True)

    command = ["docker", "buildx", "imagetools", "create"]
    tag_args = [arg for tag in tags for arg in ("--tag", tag)]
    proposed = json.loads(output(*command, "--dry-run", *tag_args, *references))
    verify_index(proposed, records)
    subprocess.run([*command, *tag_args, *references], check=True)

    for tag in tags:
        published = json.loads(output("docker", "buildx", "imagetools", "inspect", "--raw", tag))
        verify_index(published, records)
        print(f"Verified both tested platforms and provenance: {tag}", flush=True)

    summary = os.environ.get("GITHUB_STEP_SUMMARY")
    if summary:
        with open(summary, "a", encoding="utf-8") as stream:
            stream.write("### Native image manifest\n\n")
            for record in records:
                stream.write(f"- linux/{record['arch']}: {record['image_digest']}\n")
            for tag in tags:
                stream.write(f"- Verified {tag}\n")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="operation", required=True)
    inspect = sub.add_parser("inspect")
    inspect.add_argument("archive", type=Path)
    inspect.add_argument("architecture", choices=ARCHITECTURES)
    publish = sub.add_parser("assemble")
    publish.add_argument("directory", type=Path)
    args = parser.parse_args()
    if args.operation == "inspect":
        print(json.dumps(inspect_archive(args.archive, args.architecture)))
    else:
        tags = os.environ["NATIVE_IMAGE_TAGS"].split()
        assemble(args.directory, tags, os.environ.get("NATIVE_LOCAL_REGISTRY") == "true")


if __name__ == "__main__":
    main()
