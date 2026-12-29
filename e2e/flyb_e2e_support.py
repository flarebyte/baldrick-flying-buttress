"""Shared subprocess harness for Flyb end-to-end tests."""

import json
import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

E2E_DIR = Path(__file__).resolve().parent
ROOT = E2E_DIR.parent
FIXTURES = ROOT / "testdata"
DESIGN_DIR = ROOT / "doc" / "design-meta"
FILE_BACKED_INPUTS = (
    "fixtures/data.csv",
    "fixtures/diagram.png",
    "fixtures/flow.mmd",
)
_BUILD_DIR = tempfile.TemporaryDirectory(prefix="flyb-e2e-build-")
_BINARY = None


def golden(name):
    return (E2E_DIR / "testdata" / name).read_bytes()


class FlybE2EBase(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        global _BINARY
        if _BINARY is None:
            _BINARY = Path(_BUILD_DIR.name) / (
                "flyb.exe" if os.name == "nt" else "flyb"
            )
            build = subprocess.run(
                ["go", "build", "-o", str(_BINARY), "./cmd/flyb"],
                cwd=ROOT,
                env={**os.environ, "CGO_ENABLED": "0"},
                capture_output=True,
                check=False,
                timeout=120,
            )
            if build.returncode != 0:
                raise RuntimeError(build.stderr.decode(errors="replace"))
        cls.binary = _BINARY

    def run_flyb(self, *args):
        return subprocess.run(
            [str(self.binary), *map(str, args)],
            cwd=ROOT,
            capture_output=True,
            check=False,
            timeout=30,
        )

    def run_flyb_from(self, cwd, *args):
        return subprocess.run(
            [str(self.binary), *map(str, args)],
            cwd=cwd,
            capture_output=True,
            check=False,
            timeout=30,
        )

    def make_schema_project(self, bindings, schemas, documents, notes, reports=()):
        temp_dir = tempfile.TemporaryDirectory(prefix="flyb-schema-e2e-")
        self.addCleanup(temp_dir.cleanup)
        directory = Path(temp_dir.name)
        for relative_path, content in {**schemas, **documents}.items():
            destination = directory / relative_path
            destination.parent.mkdir(parents=True, exist_ok=True)
            destination.write_text(content, encoding="utf-8")
        config = directory / "app.flyb.cue"
        config.write_text(
            json.dumps(
                {
                    "source": "schema-e2e",
                    "schemasByExtension": bindings,
                    "reports": list(reports),
                    "notes": notes,
                    "relationships": [],
                }
            ),
            encoding="utf-8",
        )
        return config, directory

    def copy_fixture(self, config_name, extra_files=()):
        temp_dir = tempfile.TemporaryDirectory(prefix="flyb-e2e-")
        self.addCleanup(temp_dir.cleanup)
        directory = Path(temp_dir.name)
        config = directory / "config.raw.json"
        shutil.copyfile(FIXTURES / config_name, config)
        for relative_path in extra_files:
            destination = directory / relative_path
            destination.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(FIXTURES / relative_path, destination)
        return config

    def assert_result(self, result, exit_code, stdout=b""):
        self.assertEqual(result.returncode, exit_code, result.stderr)
        self.assertEqual(result.stdout, stdout)
        self.assertEqual(result.stderr, b"")

    def assert_same_result(self, first, second):
        self.assertEqual(second.returncode, first.returncode)
        self.assertEqual(second.stdout, first.stdout)
        self.assertEqual(second.stderr, first.stderr)

    def assert_validation_golden(self, fixture_name, golden_name):
        path = FIXTURES / fixture_name
        escaped_path = json.dumps(str(path), ensure_ascii=False)[1:-1]
        expected = golden(golden_name).replace(b"<fixture-path>", escaped_path.encode())
        self.assert_result(self.run_flyb("validate", "--config", path), 1, expected)

    def assert_markdown_golden(
        self, config_name, report_name, golden_name, extra_files=()
    ):
        config = self.copy_fixture(config_name, extra_files)
        self.assert_result(self.run_flyb("generate", "markdown", "--config", config), 0)
        self.assertEqual(
            (config.parent / "out" / report_name).read_bytes(), golden(golden_name)
        )
