# dsa_sandbox

## テスト

Linux で `just test` を実行すると、通常のテストと Docker 上の cgroup v2 統合テストが順に走ります。Nix を使う場合は `nix develop` で Go と `just` を利用できます。

```console
just test         # すべてのテスト
just test-local   # 通常のテストのみ（go test ./...）
just test-docker  # cgroup v2 統合テストのみ
```

統合テストには cgroup v2 を利用できる Docker が必要です。GitHub Actions ではプルリクエストと `main` への push で `just test` が走ります。
