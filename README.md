# dsa_sandbox

## テスト

```console
just --list
```

`go test ./...` は Runner の通常テストを実行します。cgroup v2 統合テストは
root 権限があるときだけ実行されます。ホストで実行するには、子 cgroup に
`memory` と `pids` コントローラーが有効な、書き込み可能な `/sys/fs/cgroup`
が必要です。

```console
sudo "$(command -v go)" test -count=1 ./...
```

ホストを設定せずに統合テストを実行する場合は `just test-docker` を使えます。
