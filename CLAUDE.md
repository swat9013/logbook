# logbook

agent どうし、AI と人のあいだで依頼・知らせ・返答を受け渡す Go の CLI `logbook` の repo。

## 正本

- CLI の契約 (subcommand・JSON・exit code・理由の符号) の正本は `docs/design/logbook/cli.md`。契約を変えるときは、実装より先に cli.md を直す
- 設計は `docs/design/logbook/` と `docs/design/worklist/`。用語は `GLOSSARY.md`
- 使い方の文書は `internal/guide/*.md` に置き、binary に埋め込む (`logbook guide`)。subcommand を足すか変えたら、guide も同じ変更で直す

## 作業の規則

- 差分の出る作業は git worktree (`.claude/worktrees/<作業名>`) で行い、main に直接 commit しない。PR で入れる
- tag は main の merge の後に打つ。`v*` の tag の push で `.github/workflows/release.yml` が binary を出す

## test の走らせ方

- `go vet ./...` と `go test -race -count=1 ./...` を通す。CI (`.github/workflows/checks.yml`) も同じものと `gofmt -l` を撃つ
- test は `cmd/logbook/*_test.go` にあり、binary を build して subprocess として呼び、stdout の JSON と exit code を確かめる。外から見える振る舞いを test し、`internal/` の関数を直に呼ばない
- test は `XDG_STATE_HOME` を test ごとの一時 dir に向け、利用者の登録の索引に触れない。新しい test も `newEnv` を通す
