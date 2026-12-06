FROM golang:1.27.3-alpine
RUN apk add --no-cache util-linux-misc
WORKDIR /src
COPY go.mod ./
COPY runner/ ./runner/
RUN ["go", "test", "-c", "-o", "/runner.test", "./runner"]
# Move PID 1 into a leaf before enabling controllers in Docker's private cgroup root.
CMD ["/bin/sh", "-ec", "\
mkdir /sys/fs/cgroup/test-runner\n\
echo 0 > /sys/fs/cgroup/test-runner/cgroup.procs\n\
echo '+memory +pids' > /sys/fs/cgroup/cgroup.subtree_control\n\
exec /runner.test -test.run='^TestRunWithCgroup$' -test.v -test.timeout=30s"]
