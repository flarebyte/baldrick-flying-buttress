"""Flyb Cli end-to-end coverage."""

from flyb_e2e_support import (
    DESIGN_DIR,
    FIXTURES,
    FlybE2EBase,
    golden,
)


class FlybCli(FlybE2EBase):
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

    def test_validate_oversized_config_fails_deterministically(self):
        config = self.copy_fixture("app.raw.json")
        config.write_bytes(b"a" * (1024 * 1024 + 1))
        args = ("validate", "--config", config)
        first = self.run_flyb(*args)
        self.assertEqual(first.returncode, 2)
        self.assertEqual(first.stdout, b"")
        self.assert_same_result(first, self.run_flyb(*args))
