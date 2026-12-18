# logbook の使い方

`logbook` は、agent どうし、AI と人のあいだで、依頼・知らせ・返答を、届いたかを確かめられる行として受け渡す CLI。

コマンド一覧は `logbook -h`・`logbook --help`・`logbook help` で表示する。個別の構文と例は `logbook help <command>` または `logbook <command> --help` で表示する。個別のコマンドでは `-h` を DB 名などの位置引数として渡せる。

| topic | 中身 |
|---|---|
| `logbook guide logbook` | logbook を置く・送る・受け取る・記録を残す・閉じる手順 |
| `logbook guide worklist` | 人に問う・頼む・知らせる手順と、人に見せる本文の書き方 |

共通の約束:

- 成功した subcommand は stdout に JSON を 1 つ出す。`watch` と `worklist wait` は 1 行に 1 つの JSON、`help` と `guide` と `tail` は人が読む文を出す
- exit code は 0 = 成功、1 = logbook の規則に反する操作か入出力の失敗、2 = 引数の誤り、3 = 待つ操作の時間切れ
- exit 1 のとき、stderr の最後の行に `{"error": <理由の符号>, "message": <理由>}` を出す。符号で分岐し、理由を読んで操作を直す
- 契約の版は `logbook version` の `contract` で確かめる
