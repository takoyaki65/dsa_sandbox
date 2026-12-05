test_image := "dsa-sandbox-test"

# Run the local tests and the Docker integration tests.
test: test-local test-docker

# Run Go tests on the host. Cgroup tests require root.
test-local:
    go test ./...

# Run the cgroup v2 integration tests.
test-docker:
    docker build -t {{test_image}} .
    docker run --rm --privileged --cgroupns=private --network=none --memory=256m --memory-swap=256m {{test_image}}
