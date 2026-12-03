# Include toolbox tasks
include ./.toolbox.mk

# Run go golanci-lint
lint: tb.golangci-lint
	$(TB_GOLANGCI_LINT) run --fix

# Run go mod tidy
tidy:
	go mod tidy

# Run tests
test:
	go test ./... -cover -coverprofile=coverage.out

# Tag a new release; the release is built, attested and published by the GitHub 'Release' workflow
release: tb.semver
	@version=$$($(TB_SEMVER)); \
	git tag -s $$version -m"Release $$version" && \
	git push origin $$version

# Build and publish the release (used by the GitHub 'Release' workflow)
ci-release: tb.goreleaser tb.syft
	PATH=$(TB_LOCALBIN):$${PATH} $(TB_GORELEASER) release --clean

test-release: tb.goreleaser tb.syft
	PATH=$(TB_LOCALBIN):$${PATH} $(TB_GORELEASER) --skip=publish --snapshot --clean

check-vulnerabilities:
	go run golang.org/x/vuln/cmd/govulncheck@latest -show verbose,color ./...
