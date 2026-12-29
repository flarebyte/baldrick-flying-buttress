"""Run the standard checks and publish a configured Go CLI release."""

import argparse
import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

from build_release import cue_block, cue_string, release_version


def release_metadata(root):
    config = (root / ".gh-flarebyte.cue").read_text(encoding="utf-8")
    project = cue_block(config, "project")
    release = cue_block(config, "release")
    owner = cue_string(project, "org")
    name = cue_string(project, "repo")
    version = release_version(root, release)
    tag_prefix = cue_string(release, "tagPrefix", required=False) or "v"
    if re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", os.environ.get("GITHUB_REPOSITORY", "")):
        repository = os.environ["GITHUB_REPOSITORY"]
    else:
        repository = f"{owner}/{name}"
    tag = tag_prefix + version
    subprocess.run(["git", "check-ref-format", f"refs/tags/{tag}"], cwd=root, check=True)
    return repository, tag


def run(command, root):
    print("$ " + " ".join(command), flush=True)
    subprocess.run(command, cwd=root, check=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--dry-run", action="store_true")
    modes.add_argument("--check-only", action="store_true")
    args = parser.parse_args()
    root = Path.cwd()
    repository, tag = release_metadata(root)
    if args.dry_run:
        print(f"Would verify, build, and publish {tag} for {repository}.")
        return 0

    checks = [["gh", "flarebyte", "test"]]
    for command in checks:
        run(command, root)

    with tempfile.TemporaryDirectory(prefix="go-cli-release-") as directory:
        output = Path(directory) / "assets"
        run([sys.executable, "build_release.py", "--output-dir", str(output)], root)
        assets = sorted(path for path in output.iterdir() if path.is_file())
        if not assets:
            raise RuntimeError("Release build produced no assets")
        if args.check_only:
            print("Release checks and artifact build passed; publication skipped.")
            return 0
        run(
            ["gh", "release", "create", tag, *(str(path) for path in assets),
             "--generate-notes", "--repo", repository],
            root,
        )
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (OSError, ValueError, subprocess.CalledProcessError, RuntimeError) as error:
        print(f"Release failed: {error}", file=sys.stderr)
        raise SystemExit(1)
