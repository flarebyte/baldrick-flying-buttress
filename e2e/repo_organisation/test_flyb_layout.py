"""Repository conventions specific to Flyb's standalone Go CLI."""

import re
import subprocess
import unittest

from . import ROOT


class FlybLayoutTest(unittest.TestCase):
    def test_readme_documents_installation_and_usage(self):
        readme = (ROOT / "README.md").read_text(encoding="utf-8")
        self.assertIn("brew install flarebyte/tap/baldrick-flying-buttress", readme)
        self.assertRegex(readme, r"(?m)^flyb validate --config\s+\S")
        self.assertIn("](CONTRIBUTING.md)", readme)

    def test_contributing_guide_links_to_design(self):
        guide = (ROOT / "CONTRIBUTING.md").read_text(encoding="utf-8")
        design = "doc/design/FLOW_DESIGN.md"
        self.assertIn(f"]({design})", guide)
        self.assertTrue((ROOT / design).is_file())

    def test_flarebyte_config_matches_the_standalone_cli(self):
        config = (ROOT / ".gh-flarebyte.cue").read_text(encoding="utf-8")
        fields = {
            "build": {
                "language": "go",
                "mode": "binary",
                "mainPackage": "./cmd/flyb",
            },
            "e2e": {"runtime": "python3", "root": "e2e"},
        }
        for section, expected in fields.items():
            with self.subTest(section=section):
                block = re.search(rf"(?ms)^{section}:\s*\{{(.*?)^\}}", config)
                self.assertIsNotNone(block, f"Missing {section} in .gh-flarebyte.cue")
                for key, value in expected.items():
                    self.assertRegex(block[1], rf'\b{key}:\s*"{re.escape(value)}"')

        self.assertTrue((ROOT / "cmd/flyb/main.go").is_file())
        release = re.search(r"(?m)^release\s*:\s*\{([^}]*)\}", config)
        self.assertIsNotNone(release, "Missing release in .gh-flarebyte.cue")
        fields = re.findall(
            r'(?:^|,)[ \t]*(version|versionSource)[ \t]*:[ \t]*"([^"\r\n]*)"',
            release[1],
            re.MULTILINE,
        )
        self.assertEqual(
            len(fields),
            1,
            "Set exactly one of release.version and release.versionSource",
        )
        field, value = fields[0]
        if field == "versionSource":
            source = ROOT / value
            self.assertTrue(
                source.is_file(), f"Missing release.versionSource file: {value}"
            )
            project = source.read_text(encoding="utf-8")
            match = re.search(r"""(?m)^\s*version\s*:\s*["']?([^\s"'#]+)""", project)
            self.assertIsNotNone(match, f"Set a version in {value}")
            value = match[1]
        self.assertRegex(
            value, r"^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$"
        )

    def test_metadata_matches_source_and_test_paths(self):
        result = subprocess.run(
            [
                "git",
                "ls-files",
                "-z",
                "--cached",
                "--others",
                "--exclude-standard",
                "--",
                "*.go",
                ":(glob)e2e/**/test_*.py",
            ],
            cwd=ROOT,
            check=True,
            capture_output=True,
            text=True,
        )
        sources = {
            path
            for path in result.stdout.split("\0")
            if path and (ROOT / path).is_file()
        }
        expected = {
            "go": {
                f"{path}.thoth.yaml"
                for path in sources
                if path.endswith(".go") and not path.endswith("_test.go")
            },
            "go-test": {
                f"{path}.thoth.yaml" for path in sources if path.endswith("_test.go")
            },
            "python-test": {
                f"{path}.thoth.yaml" for path in sources if path.endswith(".py")
            },
        }
        for category, paths in expected.items():
            with self.subTest(category=category):
                directory = ROOT / "thoth-meta" / category
                actual = {
                    path.relative_to(directory).as_posix()
                    for path in directory.rglob("*.thoth.yaml")
                }
                self.assertSetEqual(
                    actual, paths, "Refresh Thoth metadata and remove obsolete records."
                )
