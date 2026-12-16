# CLI の契約

`logbook` の binary が呼び出し元に約束する subcommand・引数・stdout の JSON・exit code・stderr の理由の形。[system.md](system.md) の (B77) の正本。実装は、ここに書いた形と binary に埋め込む使い方の文書 (`logbook guide`) の両方が合うことを test で確かめる。規則の根拠は [rationale.md](rationale.md) の「CLI の契約」が持つ。

## 共通の約束

- (L1) 成功した subcommand は、stdout に JSON を 1 つ出す。`watch` と `worklist wait` だけは JSON Lines (1 行に 1 つの JSON) を出す
- (L2) JSON の鍵は英小文字と `_` にする。人に見せる文 (stderr の理由・`guide`) は日本語にする
- (L3) exit code は 0 = 成功、1 = logbook の規則に反する操作か読めない file、2 = 引数の誤り、3 = 待つ操作の時間切れ、の 4 つだけにする
- (L4) exit 1 のとき、stderr の最後の行に `{"error": <理由の符号>, "message": <日本語の理由>}` の JSON を出す。理由の符号の一覧は下の「理由の符号」
- (L5) 本文は `--file <path>` で渡す。引数で本文を受けない
- (L6) header は `--header-file <path>` で JSON の object を渡す。NaN・Infinity を含む JSON は拒む
- (L7) 行の番号 (ref) は `<書き手>:<書き込み先の中の番号>` の文字列にする
- (L8) 書き手の名前は `[a-z][a-z0-9_]*` にする
- (L9) 時刻は UTC の RFC 3339 (秒まで) にする
- (L10) 登録の索引の置き場は `${XDG_STATE_HOME:-~/.local/state}/logbook/index/` にする。環境変数 `XDG_STATE_HOME` で移せる
- (L11) 契約の版は整数で、subcommand・JSON の鍵・exit code・理由の符号の意味を変えたときだけ上げる。鍵や subcommand を足すときは上げない
- (L12) 契約の版 1 は、swat-skills の Python 版 (`logbook.py`・`worklist.py`) と互換を持たない。Python 版が作った file を開いたときの振る舞いは約束しない

見直し条件: 置かない (契約の形の決定で、実挙動の監査が測れる量が無い)

## 行の JSON

`rows`・`unread`・`open-requests`・`unhandled`・`watch` が出す行の形。

| 鍵 | 型 | 中身 |
|---|---|---|
| `ref` | string | 行の番号 `<書き手>:<番号>` |
| `writer` | string | 書いた書き手 |
| `id` | integer | 書き込み先の中の番号 |
| `at` | string | 書いた時刻 |
| `kind` | string | `request`・`notice`・`reply`・`cancel`・`ack`・`record`・`close` のどれか |
| `to` | string \| null | 宛先。`record`・`close`・`ack` は null |
| `body` | string \| null | 本文の逐語。`ack` は null |
| `header` | object | 呼び出し元が決めた欄。無ければ `{}` |
| `reply_to` | string \| null | 応える先の ref |
| `cancels` | string \| null | 取り消す依頼の ref (`cancel` だけ) |
| `acks` | string \| null | acknowledgement を付けた行の ref (`ack` だけ) |
| `key` | string \| null | 冪等の鍵 |
| `acknowledged` | boolean | 宛先の acknowledgement があるか (message だけ。ほかは false) |
| `replied` | boolean | この行に応える行があるか |
| `canceled` | boolean | この行に取り消しの行があるか |

## subcommand

### logbook の操作

| subcommand | 引数 | 成功の stdout | 拒む条件 (exit 1) |
|---|---|---|---|
| `guide [<topic>]` | topic は `logbook`・`worklist`。省くと目次 | 使う側が読む markdown (JSON でない。(L1) の例外) | 無い topic |
| `version` | – | `{"version": <binary の版>, "contract": <契約の版>}` | – |
| `create <db>` | `--writer <書き手>` を 1 つ以上・`[--label <文>]` | `{"path": <絶対 path>, "writers": [...], "registered": true}` | file が既にある・書き手の名前の形 |
| `add-writer <db>` | `--writer <書き手>` を 1 つ以上 | `{"writers": [...]}` | 既にある書き手・閉じた logbook |
| `register <db>` | `[--label <文>]` | `{"path": ..., "label": ...}` | logbook でない file |
| `post <db>` | `--from`・`--to`・`--kind request\|notice\|reply`・`--file`・`[--header-file]`・`[--reply-to <ref>]`・`[--first-reply]`・`[--key <鍵>]` | `{"ref": ..., "created": <新しく書いたか>}` | 書き手か宛先が無い・応える先が無い・宛先が応える先の書き手でない・`--first-reply` で応える先に応える行が既にある・鍵の食い違い・閉じた logbook |
| `record <db>` | `--from`・`--file`・`[--header-file]`・`[--key]` | `{"ref": ..., "created": ...}` | 書き手が無い・鍵の食い違い・閉じた logbook |
| `cancel <db> <ref>` | `--from`・`--file` (理由)・`[--key]` | `{"ref": ..., "created": ...}` | 自分の依頼でない・応える行か取り消しの行が既にある・理由が空・閉じた logbook |
| `ack <db> <ref>...` | `--reader` | `{"acked": [<新しく付けた ref>], "already": [<既に付いていた ref>]}` | 読み手に宛てた行でない・閉じた logbook |
| `close <db>` | `--by <書き手>`・`[--file <理由>]` | `{"ref": ..., "created": <新しく閉じたか>}` | 書き手が無い |
| `rows <db>` | `[--writer <書き手>]`・`[--kind <種類>]`・`[--after <ref>]` | `{"rows": [<行の JSON>], "closed": <閉じたか>}` | 読めない file |
| `unread <db>` | `--reader` | `{"rows": [...]}` (読み手に宛てた、acknowledgement の無い message) | 読み手が無い |
| `open-requests <db>` | `--to` | `{"rows": [...]}` (応える行も取り消しの行も無い依頼) | 宛先が無い |
| `unhandled <db>` | `--to` | `{"rows": [...]}` (acknowledgement も応える行も無い message と、応える行の無い依頼) | 宛先が無い |
| `wait-ack <db> <ref>` | `--timeout <秒>` | `{"acknowledged": ..., "replied": ..., "canceled": ...}` | 行が無い。時間切れは exit 3 |
| `watch <db>` | `--reader`・`[--interval <秒>]` | 起動したときの acknowledgement の無い行と、その後に書かれた宛てた行を、1 行ずつ行の JSON で | logbook が読めなくなった |
| `index` | `[--all]` (閉じた logbook も出す) | `{"logbooks": [{"path", "label", "created_at", "closed"}]}` | – |

- (L13) `create` は、書き手の書き込み先と、行の書き換えと削除を拒む trigger を作り、索引に項を書く。作りかけの file を置き場に残さない
- (L14) `post` で宛先が書き手自身のときは、同じ transaction で書き手の acknowledgement を書く ([system.md](system.md) の (B88))
- (L15) `--key` を渡した `post`・`record`・`cancel` は、同じ書き手が同じ鍵で書いた行があれば、書かずにその ref を `created: false` で返す。既にある行と中身が違えば `key_conflict` で拒む
- (L16) `ack` は、既に acknowledgement が付いた行を `already` に入れ、行を書かずに成功にする
- (L17) `close` は、既に閉じた logbook には書かずに、閉じる行の ref を `created: false` で返す
- (L18) 確かめてから書く subcommand (`post`・`record`・`cancel`・`ack`・`close`・`add-writer`) は、確かめと書き込みを 1 つの `BEGIN IMMEDIATE` の transaction で行う
- (L19) `index` は、file が無い logbook の項を消し、閉じた logbook を `--all` が無ければ出さない。読めない項は飛ばし、理由を stderr に 1 行出す (exit code は変えない)

見直し条件: 置かない (契約の形の決定で、実挙動の監査が測れる量が無い)

### worklist の操作

`logbook worklist <subcommand>`。規則の正本は [worklist の設計 doc](../worklist/README.md)。

| subcommand | 引数 | 成功の stdout | 拒む条件 (exit 1) |
|---|---|---|---|
| `create <db>` | `--asker <出し手>` を 1 つ以上・`[--handler <名前>]` (既定 `handler`)・`[--label <文>]` | `{"path": ..., "askers": [...], "handler": ...}` | file が既にある・出し手と handler の名前が重なる |
| `ask <db>` | `--from`・`--file`・`--question-file`・`[--header-file]`・`[--key]` | `{"ref": ..., "created": ...}` | 問いの JSON の形・本文が空 |
| `request <db>` | `--from`・`--file`・`[--header-file]`・`[--key]` | 同上 | 本文が空 |
| `notify <db>` | `--from`・`--file`・`[--header-file]`・`[--key]` | 同上 | 本文が空 |
| `answer <db> <ref>` | `--option <label>` か `--file` | `{"ref": ...}` | 問いの今の行でない・選択肢に無い label・空の答え |
| `reply <db> <ref>` | `--file` | `{"ref": ...}` | 依頼の今の行でない・応える行が既にある (`--first-reply` と同じ確かめ)・空の応え |
| `reask <db> <ref>` | `--from`・`--file`・`[--header-file]` | `{"ref": ...}` | 今の行への返答でない・取り消した work item |
| `pending [<db>]` | `<db>` か `--all` のどちらか | `{"items": [<work item>]}` | 読めない file (`--all` では飛ばして stderr に 1 行) |
| `wait <db>` | `--reader`・`[--interval]`・`[--timeout]` | 宛てた acknowledgement の無い行を 1 行ずつ行の JSON で出して終わる | 時間切れは exit 3 |

- (L20) `worklist create` は、出し手と handler を書き手にした logbook を作り、handler の書き込み先に `{"worklist": {"handler": <名前>}}` を header に持つ記録の行を書く。ほかの worklist の操作は handler の名前をこの記録の行から引き、`--handler` を受けない
- (L21) work item の JSON は `{"logbook", "label", "kind", "ref", "id", "text", "options", "recommendation", "raised_by", "at", "thread", "header"}`。`logbook` と `label` は `--all` でも 1 冊の指定でも付ける。ほかの鍵の意味は [worklist の system.md](../worklist/system.md) の (B56)・(B58)
- (L22) `pending --all` は、索引に載った開いている logbook のうち、worklist の記録の行を持つものだけを読む
- (L23) `answer` と `reply` は、同じ transaction で今の行に handler の acknowledgement が無ければ書く

見直し条件: 置かない (契約の形の決定で、実挙動の監査が測れる量が無い)

## 理由の符号

| 符号 | 意味 |
|---|---|
| `not_logbook` | logbook として読めない file・無い file・書き込み先のほかの表を持つ file |
| `exists` | `create` の置き場に file が既にある |
| `unknown_writer` | 書き手か宛先の書き込み先が無い |
| `bad_name` | 書き手の名前の形が違う |
| `writer_exists` | `add-writer` の書き手が既にある |
| `no_row` | 指した行が無い |
| `not_addressed` | 読み手に宛てた行でない・応える行の宛先が応える先の書き手でない |
| `already_replied` | 応える行が既にある (`--first-reply`・`cancel`・`worklist reply`) |
| `already_canceled` | 取り消しの行が既にある |
| `not_own_request` | 自分が書いた依頼でない |
| `closed` | 閉じた logbook に書こうとした |
| `key_conflict` | 同じ鍵の行があり、中身が違う |
| `bad_header` | header が JSON の object でない・NaN か Infinity を含む |
| `empty_body` | 本文か理由か答えが空 |
| `not_work_item` | worklist の work item でない行 |
| `not_current_row` | work item の今の行でない (理由に今の行の ref を示す) |
| `bad_question` | 問いの JSON の形が違う・選択肢に無い label |
| `not_worklist` | worklist の記録の行を持たない logbook |

## 埋め込む使い方の文書

- (L24) `logbook guide logbook` は、logbook を置く・送る・受け取る・記録を残す・閉じる手順を、swat-skills の `skills/knowledge/logbook/SKILL.md` (a0e881daa) の節の順で持つ
- (L25) `logbook guide worklist` は、人に問う・頼む・知らせる手順と、人に見せる本文の書き方を、swat-skills の `skills/knowledge/worklist/SKILL.md` (a0e881daa) の節の順で持つ
- (L26) 使い方の文書は、host の機能 (Claude Code の skill・hook) と plugin の path を前提にしない。合図の経路は呼び出し元が選ぶ、とだけ書く
- (L27) 使い方の文書は、binary の版と同じ版の契約だけを書く

見直し条件: 置かない (文書の中身の決定で、実挙動の監査が測れる量が無い)
