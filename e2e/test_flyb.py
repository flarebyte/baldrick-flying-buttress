"""Exercise Flyb as a subprocess using a fresh build of the Go CLI."""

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


def golden(name):
    return (E2E_DIR / "testdata" / name).read_bytes()


class FlybE2E(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        build_dir = tempfile.TemporaryDirectory(prefix="flyb-e2e-build-")
        cls.addClassCleanup(build_dir.cleanup)
        cls.binary = Path(build_dir.name) / ("flyb.exe" if os.name == "nt" else "flyb")
        build = subprocess.run(
            ["go", "build", "-o", str(cls.binary), "./cmd/flyb"],
            cwd=ROOT,
            env={**os.environ, "CGO_ENABLED": "0"},
            capture_output=True,
            check=False,
            timeout=120,
        )
        if build.returncode != 0:
            raise RuntimeError(build.stderr.decode(errors="replace"))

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

    def test_validate_json_stdout_matches_golden(self):
        self.assert_validation_golden("app.raw.json", "validate.stdout.golden")

    def test_validate_cue_stdout_matches_golden(self):
        self.assert_validation_golden("app.cue", "validate-cue.stdout.golden")

    def test_directory_config_matches_equivalent_flyb_manifest(self):
        manifest = DESIGN_DIR / "app.flyb.cue"
        for command in (("validate",), ("list", "reports"), ("export", "cue")):
            with self.subTest(command=command):
                first = self.run_flyb(*command, "--config", DESIGN_DIR)
                second = self.run_flyb(*command, "--config", manifest)
                self.assertEqual(first.returncode, 0, first.stderr)
                self.assert_same_result(first, second)

    def test_list_reports_stdout_matches_golden(self):
        result = self.run_flyb("list", "reports", "--config", FIXTURES / "app.raw.json")
        self.assert_result(result, 1, golden("list-reports.stdout.golden"))

    def test_generate_json_stdout_matches_golden(self):
        result = self.run_flyb(
            "generate", "json", "--config", FIXTURES / "app.raw.json"
        )
        self.assert_result(result, 1, golden("generate-json.stdout.golden"))

    def test_list_names_stdout_matches_golden(self):
        result = self.run_flyb(
            "list", "names", "--config", FIXTURES / "names.raw.json", "--prefix", "cli."
        )
        self.assert_result(result, 0, golden("list-names.stdout.golden"))

    def test_lint_names_stdout_matches_golden(self):
        result = self.run_flyb("lint", "names", "--config", FIXTURES / "lint.raw.json")
        self.assert_result(result, 0, golden("lint-names.stdout.golden"))

    def test_lint_orphans_stdout_matches_golden(self):
        result = self.run_flyb(
            "lint",
            "orphans",
            "--config",
            FIXTURES / "orphans.raw.json",
            "--subject-label",
            "ingredient",
        )
        self.assert_result(result, 0, golden("lint-orphans.stdout.golden"))

    def test_lint_documents_projects_json_yaml_and_csv_from_manifest_root(self):
        todo_schema = json.dumps(
            {
                "type": "object",
                "required": ["title"],
                "properties": {"title": {"type": "string"}},
            }
        )
        csv_schema = json.dumps(
            {
                "type": "object",
                "required": ["columns", "rows"],
                "properties": {
                    "columns": {"type": "array", "items": {"type": "string"}},
                    "rows": {
                        "type": "array",
                        "items": {
                            "type": "object",
                            "required": ["id"],
                            "properties": {"id": {"type": "string"}},
                        },
                    },
                },
            }
        )
        config, _ = self.make_schema_project(
            {
                ".json": "schemas/generic.schema.json",
                ".todo.json": "schemas/todo.schema.json",
                ".todo.yaml": "schemas/todo.schema.json",
                ".todo.csv": "schemas/csv.schema.json",
            },
            {
                "schemas/generic.schema.json": '{"type":"string"}',
                "schemas/todo.schema.json": todo_schema,
                "schemas/csv.schema.json": csv_schema,
            },
            {
                "inputs/weekly.todo.json": '{"title":"Weekly"}',
                "inputs/inbox.todo.yaml": "title: Inbox\n",
                "inputs/backlog.todo.csv": "id,title\n001,Write tests\n",
            },
            [
                {
                    "name": "weekly",
                    "title": "Weekly",
                    "filepath": "inputs/weekly.todo.json",
                },
                {
                    "name": "inbox",
                    "title": "Inbox",
                    "filepath": "inputs/inbox.todo.yaml",
                },
                {
                    "name": "backlog",
                    "title": "Backlog",
                    "filepath": "inputs/backlog.todo.csv",
                },
            ],
            reports=[
                {
                    "title": "Ignored output",
                    "filepath": "out/ignored.todo.json",
                    "sections": [],
                }
            ],
        )
        with tempfile.TemporaryDirectory(prefix="flyb-other-cwd-") as other_cwd:
            result = self.run_flyb_from(
                other_cwd, "lint", "documents", "--config", config
            )
        self.assert_result(result, 0, b'{"diagnostics":[]}\n')

    def test_lint_documents_includes_notes_not_referenced_by_reports(self):
        config, _ = self.make_schema_project(
            {".todo.json": "schemas/todo.json"},
            {
                "schemas/todo.json": json.dumps(
                    {
                        "type": "object",
                        "required": ["title"],
                        "properties": {"title": {"type": "string"}},
                    }
                )
            },
            {
                "inputs/valid.todo.json": '{"title":"Valid"}',
                "inputs/invalid.todo.json": '{"title":42}',
            },
            [
                {
                    "name": "valid",
                    "title": "Valid",
                    "filepath": "inputs/valid.todo.json",
                },
                {
                    "name": "unused",
                    "title": "Unused",
                    "filepath": "inputs/invalid.todo.json",
                },
            ],
            reports=[
                {
                    "title": "Only one note is listed",
                    "filepath": "out/report.md",
                    "sections": [
                        {
                            "title": "Inputs",
                            "sections": [{"title": "Valid", "notes": ["valid"]}],
                        }
                    ],
                }
            ],
        )
        result = self.run_flyb("lint", "documents", "--config", config)
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertEqual(result.stderr, b"")
        payload = json.loads(result.stdout)
        self.assertEqual(len(payload["diagnostics"]), 1)
        diagnostic = payload["diagnostics"][0]
        self.assertEqual(diagnostic["code"], "document-schema-violation")
        self.assertEqual(diagnostic["documentPath"], "inputs/invalid.todo.json")
        self.assertEqual(diagnostic["schemaPath"], "schemas/todo.json")
        self.assertEqual(diagnostic["instancePath"], "/title")

    def test_schema_annotations_render_and_hidden_values_do_not_leak(self):
        config, _ = self.make_schema_project(
            {".todo.json": "schemas/todo.json"},
            {
                "schemas/todo.json": json.dumps(
                    {
                        "$schema": "https://json-schema.org/draft/2020-12/schema",
                        "type": "object",
                        "properties": {
                            "title": {
                                "type": "string",
                                "markdown": {"type": "heading", "level": 3},
                            },
                            "details": {
                                "type": "string",
                                "markdown": {"type": "paragraph"},
                            },
                            "secret": {
                                "type": "string",
                                "markdown": {"type": "hidden"},
                            },
                            "tags": {
                                "type": "array",
                                "items": {"type": "string"},
                                "markdown": {"type": "bullet-list"},
                            },
                        },
                        "required": ["title", "details", "secret", "tags"],
                    }
                )
            },
            {
                "inputs/weekly.todo.json": json.dumps(
                    {
                        "title": "Write tests",
                        "details": "Exercise validation.",
                        "secret": "NEVER PRINT",
                        "tags": ["design", "e2e"],
                    }
                )
            },
            [
                {
                    "name": "todo",
                    "title": "Todo",
                    "filepath": "inputs/weekly.todo.json",
                    "arguments": ["render-document=schema"],
                }
            ],
            reports=[
                {
                    "title": "Todo report",
                    "filepath": "out/todo.md",
                    "sections": [
                        {
                            "title": "Tasks",
                            "sections": [{"title": "Weekly", "notes": ["todo"]}],
                        }
                    ],
                }
            ],
        )
        lint = self.run_flyb("lint", "documents", "--config", config)
        self.assert_result(lint, 0, b'{"diagnostics":[]}\n')
        self.assert_result(self.run_flyb("generate", "markdown", "--config", config), 0)
        rendered = (config.parent / "out" / "todo.md").read_text(encoding="utf-8")
        self.assertIn("### Write tests", rendered)
        self.assertIn(r"Exercise validation\.", rendered)
        self.assertIn("- design\n- e2e", rendered)
        self.assertNotIn("NEVER PRINT", rendered)

    def test_unsupported_hidden_annotation_leaves_all_outputs_unchanged(self):
        config, directory = self.make_schema_project(
            {".todo.json": "schemas/todo.json"},
            {
                "schemas/todo.json": json.dumps(
                    {
                        "type": "object",
                        "properties": {
                            "title": {
                                "type": "string",
                                "markdown": {"type": "heading", "level": 2},
                            },
                            "secret": {"type": "string"},
                        },
                        "allOf": [
                            {"properties": {"secret": {"markdown": {"type": "hidden"}}}}
                        ],
                    }
                )
            },
            {"inputs/weekly.todo.json": '{"title":"Todo","secret":"private"}'},
            [
                {
                    "name": "todo",
                    "title": "Todo",
                    "filepath": "inputs/weekly.todo.json",
                    "arguments": ["render-document=schema"],
                }
            ],
            reports=[
                {
                    "title": "Existing",
                    "filepath": "out/existing.md",
                    "sections": [
                        {
                            "title": "Tasks",
                            "sections": [{"title": "Weekly", "notes": ["todo"]}],
                        }
                    ],
                },
                {
                    "title": "Missing",
                    "filepath": "out/missing.md",
                    "sections": [
                        {
                            "title": "Tasks",
                            "sections": [{"title": "Weekly", "notes": ["todo"]}],
                        }
                    ],
                },
            ],
        )
        output = directory / "out"
        output.mkdir()
        existing = output / "existing.md"
        existing.write_text("old report\n", encoding="utf-8")
        result = self.run_flyb("generate", "markdown", "--config", config)
        self.assertEqual(result.returncode, 2)
        self.assertEqual(result.stdout, b"")
        self.assertIn(b"inputs/weekly.todo.json", result.stderr)
        self.assertIn(b"schemas/todo.json", result.stderr)
        self.assertEqual(existing.read_text(encoding="utf-8"), "old report\n")
        self.assertFalse((output / "missing.md").exists())

    def test_generate_markdown_writes_report_files(self):
        config = self.copy_fixture("markdown.raw.json")
        self.assert_result(self.run_flyb("generate", "markdown", "--config", config), 0)
        for name in ("alpha", "beta"):
            with self.subTest(report=name):
                self.assertEqual(
                    (config.parent / "out" / f"{name}.md").read_bytes(),
                    golden(f"generate-markdown-{name}.golden"),
                )

    def test_generate_markdown_renders_graph_sections(self):
        self.assert_markdown_golden(
            "markdown.graph.raw.json", "graph.md", "generate-markdown-graph.golden"
        )

    def test_generate_markdown_supports_explicit_mermaid_renderer(self):
        self.assert_markdown_golden(
            "markdown.renderer.explicit.raw.json",
            "renderer-explicit.md",
            "generate-markdown-renderer-explicit.golden",
        )

    def test_generate_markdown_can_show_note_labels(self):
        self.assert_markdown_golden(
            "markdown.showlabels.raw.json",
            "showlabels.md",
            "generate-markdown-showlabels.golden",
        )

    def test_generate_markdown_can_target_a_single_report(self):
        config = self.copy_fixture("markdown.raw.json")
        result = self.run_flyb(
            "generate", "markdown", "--config", config, "--report", "alpha"
        )
        self.assert_result(result, 0)
        output = config.parent / "out"
        self.assertEqual(
            (output / "alpha.md").read_bytes(), golden("generate-markdown-alpha.golden")
        )
        self.assertFalse((output / "beta.md").exists())

    def test_generate_markdown_renders_orphan_sections(self):
        self.assert_markdown_golden(
            "markdown.orphans.raw.json",
            "orphans-subject.md",
            "generate-markdown-orphans.golden",
        )

    def test_generate_markdown_renders_file_backed_sections(self):
        self.assert_markdown_golden(
            "markdown.file.raw.json",
            "file.md",
            "generate-markdown-file.golden",
            FILE_BACKED_INPUTS,
        )

    def test_generate_markdown_renders_csv_table_with_multiple_filters(self):
        self.assert_markdown_golden(
            "markdown.file.multifilter.raw.json",
            "file-multifilter.md",
            "generate-markdown-file-multifilter.golden",
            ("fixtures/data.filters.csv",),
        )

    def test_generate_markdown_renders_raw_csv_mode(self):
        self.assert_markdown_golden(
            "markdown.file.rawcsv.raw.json",
            "file-rawcsv.md",
            "generate-markdown-file-rawcsv.golden",
            ("fixtures/data.filters.csv",),
        )

    def test_file_backed_markdown_is_deterministic_across_runs(self):
        config = self.copy_fixture("markdown.file.raw.json", FILE_BACKED_INPUTS)
        report = config.parent / "out" / "file.md"
        args = ("generate", "markdown", "--config", config)
        first = self.run_flyb(*args)
        first_output = report.read_bytes()
        second = self.run_flyb(*args)
        self.assert_result(first, 0)
        self.assert_same_result(first, second)
        self.assertEqual(report.read_bytes(), first_output)

    def test_cli_outputs_are_deterministic_across_runs(self):
        app = FIXTURES / "app.raw.json"
        commands = (
            ("validate", "--config", app),
            ("list", "reports", "--config", app),
            ("generate", "json", "--config", app),
            (
                "list",
                "names",
                "--config",
                FIXTURES / "names.raw.json",
                "--prefix",
                "cli.",
            ),
            ("lint", "names", "--config", FIXTURES / "lint.raw.json"),
            (
                "lint",
                "orphans",
                "--config",
                FIXTURES / "orphans.raw.json",
                "--subject-label",
                "ingredient",
            ),
        )
        for args in commands:
            with self.subTest(args=args):
                self.assert_same_result(self.run_flyb(*args), self.run_flyb(*args))

    def test_generate_markdown_is_deterministic_across_runs(self):
        config = self.copy_fixture("markdown.raw.json")
        args = ("generate", "markdown", "--config", config)
        reports = [config.parent / "out" / name for name in ("alpha.md", "beta.md")]
        first = self.run_flyb(*args)
        previous = [report.read_bytes() for report in reports]
        second = self.run_flyb(*args)
        self.assert_result(first, 0)
        self.assert_same_result(first, second)
        self.assertEqual([report.read_bytes() for report in reports], previous)

    def test_validate_oversized_config_fails_deterministically(self):
        config = self.copy_fixture("app.raw.json")
        config.write_bytes(b"a" * (1024 * 1024 + 1))
        args = ("validate", "--config", config)
        first = self.run_flyb(*args)
        self.assertEqual(first.returncode, 2)
        self.assertEqual(first.stdout, b"")
        self.assert_same_result(first, self.run_flyb(*args))
