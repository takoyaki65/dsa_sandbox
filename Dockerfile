FROM golang:1.27.3-alpine
WORKDIR /src
COPY go.mod ./
COPY pkg/ ./pkg/
COPY runner/ ./runner/
RUN ["go", "test", "-c", "-o", "/cgroupv2.test", "./pkg/cgroupv2"]
RUN ["go", "test", "-c", "-o", "/runner.test", "./runner"]
ENV DSA_REQUIRE_CGROUP_TESTS=1
# Move PID 1 into a leaf before enabling controllers in Docker's private cgroup root.
CMD ["/bin/sh", "-ec", "\
mkdir /sys/fs/cgroup/test-runner\n\
echo 0 > /sys/fs/cgroup/test-runner/cgroup.procs\n\
echo '+memory +pids' > /sys/fs/cgroup/cgroup.subtree_control\n\
/cgroupv2.test -test.run='^TestGroupLimits$' -test.v -test.timeout=30s\n\
exec /runner.test -test.run='^TestRunWithCgroup$' -test.v -test.timeout=30s"]
