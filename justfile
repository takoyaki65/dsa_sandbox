test_image := "dsa-sandbox-test"

# Run lint and the local and Docker integration tests.
test: lint test-local test-docker

# Check Go formatting, imports, and struct literals.
[script]
lint:
    set -eu
    golangci-lint run ./...
    lint_dir=$(mktemp -d)
    trap 'rm -f -- "$lint_dir/structlint"; rmdir -- "$lint_dir"' EXIT
    go -C tools/structlint build -buildvcs=false -o "$lint_dir/structlint" .
    go vet -vettool="$lint_dir/structlint" ./...

# Format Go source files.
fmt:
    golangci-lint fmt

# Run Go tests on the host.
test-local:
    go test ./...
    go -C tools/structlint test ./...

# Run the cgroup v2 integration tests.
test-docker:
    docker build -t {{test_image}} .
    docker run --rm --privileged --cgroupns=private --network=none --memory=256m --memory-swap=256m {{test_image}}
