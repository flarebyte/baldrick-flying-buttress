"""Document schema lint end-to-end coverage."""

import json
import tempfile

from flyb_e2e_support import FlybE2EBase


class FlybDocuments(FlybE2EBase):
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
