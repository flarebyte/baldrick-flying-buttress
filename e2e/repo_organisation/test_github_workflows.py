# Shared from Baldrick Reserve (shared/go/cli/e2e/repo_organisation).
# Edit the Reserve copy first, then sync it into consuming repositories.

import re
import textwrap
import unittest

from . import ROOT


class GitHubWorkflowsTest(unittest.TestCase):
    def test_pull_request_workflow_provides_the_required_ci_check(self):
        path = ROOT / ".github/workflows/ci.yml"
        self.assertTrue(
            path.is_file(), "Add the PR workflow at .github/workflows/ci.yml."
        )
        workflow = path.read_text(encoding="utf-8")
        trigger = re.search(
            r"""(?ms)^(?:on|'on'|"on"):(.*?)(?=^\S[^\n]*:|\Z)""", workflow
        )
        self.assertIsNotNone(trigger, "Declare PR triggers under on: in ci.yml.")

        events = re.sub(r"(?m)#.*$", "", trigger[1])
        inline, _, block = events.partition("\n")
        event = r"""(?:pull_request|'pull_request'|"pull_request")"""
        inline_pr = re.search(rf"(?:^|[\[,{{])\s*{event}\s*(?:$|[\],:}}])", inline)
        block_pr = re.search(
            rf"(?m)^(?:-\s+)?{event}\s*(?::|$)", textwrap.dedent(block)
        )
        self.assertTrue(inline_pr or block_pr, "Run ci.yml on pull_request.")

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
