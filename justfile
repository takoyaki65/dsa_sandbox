test_image := "dsa-sandbox-test"

# Run lint and the local and Docker integration tests.
test: lint test-local test-docker

# Check Go formatting and package import rules.
lint:
    golangci-lint run ./...

# Format Go source files.
fmt:
    golangci-lint fmt

# Run Go tests on the host.
test-local:
    go test ./...

# Run the cgroup v2 integration tests.
test-docker:
    docker build -t {{test_image}} .
    docker run --rm --privileged --cgroupns=private --network=none --memory=256m --memory-swap=256m {{test_image}}
