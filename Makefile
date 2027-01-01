SHELL := /bin/bash
VERSION := $(shell cut -d' ' -f1 VERSION)
IMAGE := ghcr.io/orchard-suite/muster
# The Orrery checkout the expression check runs against.
ORRERY ?= ../orrery
BRANCH ?=

.PHONY: docker check land scan

# The image, for linux/amd64.
docker:
	docker build --platform linux/amd64 -t $(IMAGE):$(VERSION) .

# Everything that must pass before a commit lands: the security scan, formatting, vet, the
# tests of the service and of the reader module, and every calculation
# checked in Orrery's own expression language, against the Orrery checkout in
# ORRERY. It runs here before a commit lands, and in CI on every pull request
# and release.
check: scan
	@test -z "$$(gofmt -l cmd internal scripts reader)" || { gofmt -l cmd internal scripts reader; echo "gofmt: the files above need formatting" >&2; exit 1; }
	go vet ./...
	go test ./...
	cd reader && go vet ./... && go test ./...
	go run ./scripts/blueprints > blueprints.check.json
	node scripts/check-expressions.mts blueprints.check.json $(ORRERY)

# Land the commits on main: release-damnit runs the config's check on the
# tree that lands and signs its proof.
land:
	release-damnit land $(BRANCH)

# Security flaws: the scanner reads what this change adds, and laws/caliper.yaml
# says what stops it. A machine without code-scan says so and goes on.
scan:
	@if command -v code-scan >/dev/null; then code-scan; else echo "scan: code-scan is not installed here, so the code was not scanned" >&2; fi
