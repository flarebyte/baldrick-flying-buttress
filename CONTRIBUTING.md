# Contributing

Run these commands from the repository root. Use Go 1.23 or newer, Git, Bun, Biome 2.6.10 or newer, golangci-lint, and GitHub CLI with `gh-flarebyte` installed. Go resolves dependencies from `go.mod`. The Bun E2E suite has no package dependencies.

## Build and check

```sh
go run ./cmd/flyb --version
gh flarebyte config validate
gh flarebyte lint
gh flarebyte test
gh flarebyte e2e
make release-check
```

Use `gh flarebyte format` to format source and review the resulting diff. If the formatter selects an outdated local Biome under `node_modules/.bin`, update that installation or use a clean checkout. The E2E suite in `script/e2e` builds the checkout's CLI in a temporary directory. Run a focused Go check with `go test ./internal/cli -run TestContract`. Use `gh flarebyte cov` for package coverage and `make coverage-threshold` for the separate per-function gate.

## Refresh design docs and metadata

Edit the design model under `doc/design-meta`. To regenerate the reports with the checkout's Flyb binary, run:

```sh
mkdir -p .e2e-bin
go build -o .e2e-bin/flyb ./cmd/flyb
PATH="$PWD/.e2e-bin:$PATH" gh flarebyte doc
```

Run `gh flarebyte meta` after changing Go source, Go tests, or the Bun E2E suite. It requires Thoth and npm's `npx`. Review changes under `thoth-meta` and check the pipeline summary for errors.

## Prepare a release

Use `gh flarebyte build` for an ordinary distribution build. To verify the version-stamped release binaries and checksums locally, use `bun run build-go.ts` on an Apple Silicon Mac with Clang available. Verify the checksums from `build/` with `shasum -a 256 -c checksums.txt`.

For an authorized release, update `tags.version` in `main.project.yaml` and run `bun run release-go.ts`. The script checks the version, runs lint, unit and E2E tests, and runs the contract, race, and performance checks. It builds once and publishes the resulting artifacts, including the macOS binary consumed by Homebrew. Use `bun run release-go.ts --dry-run` to review the release action locally.
