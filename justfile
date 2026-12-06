test_image := "dsa-sandbox-test"

# Check imports and run the local and Docker integration tests.
test: lint test-local test-docker

# Check the package import rules.
lint:
    golangci-lint run ./...

# Run Go tests on the host.
test-local:
    go test ./...

# Run the cgroup v2 integration tests.
test-docker:
    docker build -t {{test_image}} .
    docker run --rm --privileged --cgroupns=private --network=none --memory=256m --memory-swap=256m {{test_image}}
