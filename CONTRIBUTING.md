# Contributing

See the [README](README.md) for installation and CLI usage. The generated
[flow design](doc/design/FLOW_DESIGN.md) traces the validation and reporting paths.

Run these commands from the repository root. Use Go 1.24 or newer, Git, Python 3, Ruff, Biome 2.6.10 or newer, golangci-lint, and GitHub CLI with `gh-flarebyte` installed. Go resolves dependencies from `go.mod`. The E2E suite and release scripts use Python’s standard library.

## Build and check

```sh
go run ./cmd/flyb --version
gh flarebyte config validate
gh flarebyte lint
gh flarebyte test
gh flarebyte e2e
make release-check
```

Use `gh flarebyte format` to format source and review the resulting diff. If the formatter selects an outdated local Biome under `node_modules/.bin`, update that installation or use a clean checkout. The E2E suite in `e2e` builds the checkout's CLI in a temporary directory. Run it directly with `python3 -B -m unittest discover -s e2e -v`, or select
the repository checks with `python3 -B -m unittest discover -s e2e/repo_organisation -t e2e -v`. Run a focused Go check with `go test ./internal/cli -run TestContract`. Use `gh flarebyte cov` for package coverage and `make coverage-threshold` for the separate per-function gate.

## Check pull request readiness

Run `bash ./ready.sh` on a feature branch with GitHub CLI and `gh-flarebyte`
installed. The shared Reserve script formats the checkout, then checks lint,
coverage, duplication, complexity, metadata, E2E tests, and the release
version against `main`. It also uses `jscpd`, `scc`, and the metadata tools
listed below. Run `make release-check` for the additional Flyb contract,
race, and performance checks.

## Default branch protection

GitHub Actions runs the Go and Python checks on pull requests and reports
them as `CI passed`. Before applying the branch policy declared in
`.gh-flarebyte.cue`, verify that check on a real PR. A repository administrator
can then run `gh flarebyte repo update` and verify the result with
`gh flarebyte repo audit`. The declared safety rules require PRs and block
force pushes and branch deletion. As in the shared Go extension profile,
administrators can explicitly bypass CI when merging a PR.

## Sync shared files from Reserve

[`sync.gh-arrow.cue`](sync.gh-arrow.cue) maps the Go metadata pipelines from
Reserve’s `go/all` profile and the shared `ready.sh` and repository checks
from `go/cli`, including the config and PR workflow safeguards plus the
manual release workflow and Python release scripts. It also maps
the Python test metadata pipeline from
`python/all`. The remaining repository checks cover Flyb’s own CLI layout.

```sh
gh arrow sync check
gh arrow sync diff
gh arrow sync
```

Run `gh arrow sync diff` to inspect drift before applying it. Use
`bash ./ready.sh` after syncing because Arrow does not preserve the
executable bit when replacing files. After applying a pipeline update,
run `gh flarebyte meta` and review the metadata diff.

## Refresh design docs and metadata

Edit the design model under `doc/design-meta`. To regenerate the reports with the checkout's Flyb binary, run:

```sh
mkdir -p .e2e-bin
go build -o .e2e-bin/flyb ./cmd/flyb
PATH="$PWD/.e2e-bin:$PATH" gh flarebyte doc
```

Run `gh flarebyte meta` after changing Go source, Go tests, or the Python E2E suite. It requires Thoth and npm's `npx`. Review changes under `thoth-meta` and check the pipeline summary for errors.

Flyb E2E coverage is split by command area across `e2e/test_flyb_*.py`; shared subprocess and fixture helpers live in `e2e/flyb_e2e_support.py`.

## Prepare a release

Use `gh flarebyte build` for an ordinary distribution build. To verify the version-stamped release binaries and checksums locally, use `python3 build_release.py`; the macOS Apple Silicon binary is cross-compiled with cgo disabled. Verify the checksums from `build/` with `shasum -a 256 -c checksums.txt`.

For an authorized release, update `release.version` in `.gh-flarebyte.cue`, commit the change to the default branch, and use the **Manual release** workflow in GitHub Actions. It has no parameters and only runs from the default branch. CI runs lint, Go vet, race tests, and E2E on pull requests and pushes to `main`; the release workflow then runs unit tests and builds the release assets before publishing. Use `python3 release.py --check-only` locally to run the release tests and builds without publishing. Use `python3 release.py --dry-run` to review the configured tag without running checks.

Existing checkouts can also set `release.versionSource` to a YAML project file that contains a `version` field. Set one version source in the release block.
