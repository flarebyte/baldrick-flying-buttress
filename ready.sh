#!/usr/bin/env bash
set -eu

repo_root=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
cd "$repo_root"

gh arrow sync check
gh flarebyte config validate
gh flarebyte lint
gh flarebyte test
gh flarebyte e2e
make release-check
