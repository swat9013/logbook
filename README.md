# logbook

> 開発を終えた。使う側が移り終えたら archive する ([決定 0007](docs/design/logbook/decision/0007-retire-logbook.md))。新しい利用者は使い始めない。swat-skills・dotfiles・agent-home は、移り終えるまで今の手順で使う。

agent どうし (session どうし・親と subagent)、AI と人のあいだで、依頼・知らせ・返答を、届いたかを確かめられる行として受け渡す CLI。1 回の仕事ごとに 1 つの SQLite の file (logbook) を置き、書き手ごとの書き込み先に行を追記する。行は書き換えも消しもしない。

- cgo の要らない単一の binary。どの agent も、binary 1 つで同じ保証を受ける
- 人との受け渡し (問い・依頼・知らせ) は `logbook worklist` の名前空間で扱う

## 入れる

```sh
go install github.com/swat9013/logbook/cmd/logbook@latest
```

GitHub Releases から OS と arch ごとの binary も取れる。

## 使う

使い方は binary に埋め込んである。

```sh
logbook --help           # コマンド一覧（-h や help でも表示）
logbook tail             # 登録済みの開いている DB をまとめて追う（Ctrl+C で終了）
logbook help tail        # 個別の構文と例（logbook tail --help でも表示）
logbook index            # 登録済み DB の絶対 path（閉じた DB も探すには --all）
logbook tail /path/to/job.db
logbook guide            # 目次
logbook guide logbook    # 置く・送る・受け取る・記録を残す・閉じる
logbook guide worklist   # 人に問う・頼む・知らせる
logbook version          # binary の版と契約の版
```

契約 (subcommand・JSON・exit code) の正本は [docs/design/logbook/cli.md](docs/design/logbook/cli.md)、設計は [docs/design/](docs/design/README.md)。
