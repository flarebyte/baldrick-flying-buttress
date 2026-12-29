"""Flyb Markdown end-to-end coverage."""

from flyb_e2e_support import (
    FILE_BACKED_INPUTS,
    FlybE2EBase,
    golden,
)


class FlybMarkdown(FlybE2EBase):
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
