FROM golang:1.27.3-alpine
WORKDIR /src
COPY go.mod ./
COPY cmd/ ./cmd/
COPY runner/ ./runner/
RUN ["go", "build", "-o", "/usr/local/bin/exec", "./cmd/exec"]
RUN ["go", "test", "-tags=cgroup_integration", "-c", "-o", "/exec.test", "./cmd/exec"]
CMD ["/exec.test", "-test.run=^TestExecCgroup$", "-test.v", "-test.timeout=30s"]
