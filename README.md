# dsa_sandbox

## Docker でテスト

cgroup v2 の Linux ホストで実行します。

```console
docker build -t dsa-sandbox-test .
docker run --rm --privileged --cgroupns=private --network=none --memory=256m --memory-swap=256m dsa-sandbox-test
```
