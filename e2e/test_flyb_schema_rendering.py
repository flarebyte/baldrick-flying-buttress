"""Schema annotation rendering end-to-end coverage."""

import json

from flyb_e2e_support import FlybE2EBase


class FlybSchemaRendering(FlybE2EBase):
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
