# Shared from Baldrick Reserve (shared/go/cli/e2e/repo_organisation).
# Edit the Reserve copy first, then sync it into consuming repositories.

import json
import os
import re
import textwrap
import unittest
from urllib.request import Request, urlopen

from . import ROOT


class GitHubWorkflowsTest(unittest.TestCase):
    def test_pull_request_and_main_push_workflow_provides_the_required_ci_check(self):
        path = ROOT / ".github/workflows/ci.yml"
        self.assertTrue(
            path.is_file(), "Add the PR and main-push workflow at .github/workflows/ci.yml."
        )
        workflow = path.read_text(encoding="utf-8")
        trigger = re.search(
            r"""(?ms)^(?:on|'on'|"on"):(.*?)(?=^\S[^\n]*:|\Z)""", workflow
        )
        self.assertIsNotNone(trigger, "Declare CI triggers under on: in ci.yml.")

        events = re.sub(r"(?m)#.*$", "", trigger[1])
        inline, _, block = events.partition("\n")
        event = r"""(?:pull_request|'pull_request'|"pull_request")"""
        inline_pr = re.search(rf"(?:^|[\[,{{])\s*{event}\s*(?:$|[\],:}}])", inline)
        block_pr = re.search(
            rf"(?m)^(?:-\s+)?{event}\s*(?::|$)", textwrap.dedent(block)
        )
        self.assertTrue(inline_pr or block_pr, "Run ci.yml on pull_request.")
        self.assertRegex(trigger[1], r"(?m)^\s+push:\s*$", "Run CI after pushes to main.")
        self.assertRegex(trigger[1], r"(?m)^\s+branches:\s*\[\"main\"\]$")
        self.assertIn("gh flarebyte lint", workflow)
        self.assertRegex(workflow, r"ruff==[0-9]+\.[0-9]+\.[0-9]+")
        self.assertIn("go vet ./...", workflow)
        self.assertIn("go test -race ./...", workflow)
        self.assertIn("gh flarebyte e2e", workflow)

        jobs = re.search(r"(?ms)^jobs:[ \t]*\n(.*?)(?=^\S[^\n]*:|\Z)", workflow)
        self.assertIsNotNone(jobs, "Define the required check in a workflow job.")
        job_name = r"""(?m)^    name:[ \t]*(?:CI passed|'CI passed'|"CI passed")[ \t]*(?:#.*)?$"""
        self.assertRegex(jobs[1], job_name, 'Add a job named "CI passed" to ci.yml.')

    def test_go_workflows_do_not_use_macos_runners(self):
        workflow_dir = ROOT / ".github/workflows"
        workflow_paths = sorted(workflow_dir.glob("*.yml")) + sorted(
            workflow_dir.glob("*.yaml")
        )
        self.assertTrue(workflow_paths, "Add a GitHub Actions workflow.")

        # Go CLI release jobs cross-compile macOS artifacts with cgo disabled.
        # Keep these workflows on Linux to avoid consuming scarce macOS runners.
        runner_pattern = re.compile(
            r"(?im)^(?:\s*runs-on\s*:[^\n]*\bmacos(?:-[^\s#]+)?|"
            r"\s*-\s*macos(?:-[^\s#]+)?(?:\s+#.*)?)"
        )
        for path in workflow_paths:
            workflow = path.read_text(encoding="utf-8")
            self.assertIsNone(
                runner_pattern.search(workflow),
                f"{path.relative_to(ROOT)} must use Linux: Go CLI macOS artifacts "
                "are cross-compiled with CGO_ENABLED=0, avoiding scarce macOS VMs.",
            )

    def test_manual_release_only_runs_unit_tests_and_builds(self):
        path = ROOT / ".github/workflows/release.yml"
        self.assertTrue(path.is_file(), "Add .github/workflows/release.yml.")
        workflow = path.read_text(encoding="utf-8")
        self.assertRegex(
            workflow,
            r"(?m)^on:\s*\n\s+workflow_dispatch:\s*$",
            "The release should start from the Actions button.",
        )
        self.assertNotRegex(workflow, r"(?m)^\s+inputs:")
        self.assertIn("DEFAULT_BRANCH", workflow)
        self.assertIn("python3 release.py", workflow)
        self.assertNotIn("ruff==", workflow)
        self.assertNotIn("golangci-lint-action", workflow)
        release_script = (ROOT / "release.py").read_text(encoding="utf-8")
        self.assertIn('["gh", "flarebyte", "test"]', release_script)
        self.assertIn("--check-only", release_script)
        for extra_check in (
            '["gh", "flarebyte", "lint"]',
            '["gh", "flarebyte", "e2e"]',
            '["make", "release-check"]',
        ):
            with self.subTest(extra_check=extra_check):
                self.assertNotIn(extra_check, release_script)
        self.assertNotRegex(workflow, r"oven-sh/setup-bun|bun run")

        for action in ("actions/checkout", "actions/setup-go", "actions/setup-python"):
            with self.subTest(action=action):
                pattern = rf"(?m)^\s+- uses: {re.escape(action)}@[0-9a-f]{{40}}\s+# v7\."
                self.assertRegex(
                    workflow,
                    pattern,
                    f"Use the Node 24 compatible major release of {action}.",
                )

    def test_go_flarebyte_workflows_pin_latest_stable_extension(self):
        paths = [
            ROOT / ".github/workflows/ci.yml",
            ROOT / ".github/workflows/release.yml",
        ]
        pins = {}
        for path in paths:
            workflow = path.read_text(encoding="utf-8")
            pin = re.search(
                r"gh extension install flarebyte/gh-flarebyte --pin (v[0-9]+\.[0-9]+\.[0-9]+)",
                workflow,
            )
            self.assertIsNotNone(pin, f"Pin gh-flarebyte in {path.name}.")
            pins[path.name] = pin[1]

        request = Request(
            "https://api.github.com/repos/flarebyte/gh-flarebyte/releases/latest",
            headers={
                "Accept": "application/vnd.github+json",
                "User-Agent": "baldrick-reserve-workflow-test",
            },
        )
        token = os.environ.get("GH_TOKEN") or os.environ.get("GITHUB_TOKEN")
        if token:
            request.add_header("Authorization", f"Bearer {token}")
        try:
            with urlopen(request, timeout=10) as response:
                latest = json.load(response).get("tag_name")
        except (OSError, ValueError) as error:
            self.fail(f"Could not check the latest gh-flarebyte release: {error}")
        for path, pin in pins.items():
            with self.subTest(workflow=path):
                self.assertEqual(
                    pin,
                    latest,
                    f"Update {path} to the latest stable gh-flarebyte release.",
                )
