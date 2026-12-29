# Project-specific checks. See CONTRIBUTING.md for shared Flarebyte commands.

.PHONY: release-check lint-go-extra contract-snapshots test-race perf-smoke coverage-threshold

release-check: lint-go-extra contract-snapshots test-race perf-smoke

lint-go-extra:
	golangci-lint run

contract-snapshots:
	go test -run 'TestContract|TestContractSnapshot' ./internal/...

test-race:
	go test -race ./...

perf-smoke:
	go test -run PerfSmoke ./internal/cli

coverage-threshold:
	mkdir -p temp
	go test -coverprofile=temp/test-unit.coverage.out -covermode=count ./...
	go tool cover -func=temp/test-unit.coverage.out > temp/test-unit.coverage.txt
	awk '/^[^[:space:]].*:[0-9]+:/ { pct = $$NF; sub(/%$$/, "", pct); if (pct + 0 < 90) { print; failed = 1 } } END { exit failed }' temp/test-unit.coverage.txt
