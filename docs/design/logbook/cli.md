# CLI の契約

`logbook` の binary が呼び出し元に約束する subcommand・引数・stdout の JSON・exit code・stderr の理由の形。[system.md](system.md) の (B77) の正本。実装は、ここに書いた形と binary に埋め込む使い方の文書 (`logbook guide`) の両方が合うことを test で確かめる。規則の根拠は [rationale.md](rationale.md) の「CLI の契約」が持つ。

## 共通の約束

- (L1) 成功した subcommand は、stdout に JSON を 1 つ出す。`watch` と `worklist wait` は JSON Lines (1 行に 1 つの JSON)、`help`・`guide`・`tail` は人が読む文を出す
- (L2) JSON の鍵は英小文字と `_` にする。人に見せる文 (stderr の理由・`help`・`guide`) は日本語にする
- (L3) exit code は 0 = 成功、1 = logbook の規則に反する操作か入出力の失敗、2 = 引数の誤り、3 = 待つ操作の時間切れ、の 4 つだけにする
- (L4) exit 1 のとき、stderr の最後の行に `{"error": <理由の符号>, "message": <日本語の理由>}` の JSON を出す。理由の符号の一覧は下の「理由の符号」
- (L5) 本文は `--file <path>` で渡す。引数で本文を受けない。`--file`・`--header-file`・`--question-file` の file が無いか UTF-8 で読めなければ、引数の誤りとして exit 2 にする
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

### ヘルプ

- (L43) `logbook -h`・`logbook --help`・`logbook help` は同じコマンド一覧を stdout に出して exit 0 で終わる。一覧は用途別の説明、`index` で登録済み DB の絶対 path を探す方法、`tail` の例、`guide` への案内を含む
- (L44) `logbook help <command>` と `logbook <command> --help` は同じ概要・構文・例を出す。`logbook worklist -h`・`logbook worklist --help`・`logbook help worklist` は配下の一覧も出す。worklist の個別のヘルプは `logbook help worklist <command>` と `logbook worklist <command> --help` で出す。`logbook help -h` と `logbook help --help` は `logbook help help` と同じヘルプを出す。個別のコマンドの引数に渡された `-h` は位置引数として扱う。ヘルプ表示に DB や索引は不要で、読み書きもしない。`--` より後の位置引数や、値を取る flag の値はヘルプ指定として扱わない
- (L45) subcommand の省略と引数の誤りでは、理由・短い構文・該当するヘルプへの案内を stderr に出して exit 2 で終わる。コマンド名が分からない場合は、該当する階層の一覧へ案内する

### logbook の操作

| subcommand | 引数 | 成功の stdout | 拒む条件 (exit 1) |
|---|---|---|---|
| `guide [<topic>]` | topic は `logbook`・`worklist`。省くと目次 | 使う側が読む markdown (JSON でない。(L1) の例外) | – (無い topic は引数の誤りで exit 2) |
| `version` | – | `{"version": <binary の版>, "contract": <契約の版>}` | – |
| `create <db>` | `--writer <書き手>` を 1 つ以上・`[--label <文>]` | `{"path": <絶対 path>, "writers": [...], "created": <新しく作ったか>}` | 違う書き手か label の file が既にある・書き手の名前の形 |
| `add-writer <db>` | `--writer <書き手>` を 1 つ以上 | `{"writers": [...]}` | 既にある書き手・閉じた logbook |
| `register <db>` | `[--label <文>]` | `{"path": ..., "label": ...}` | logbook でない file |
| `post <db>` | `--from`・`--to`・`--kind request\|notice\|reply`・`--file`・`[--header-file]`・`[--reply-to <ref>]`・`[--first-reply]`・`[--key <鍵>]` | `{"ref": ..., "created": <新しく書いたか>}` | 書き手か宛先が無い・応える先が無い・宛先が応える先の書き手でない・`--first-reply` で応える先に応える行か取り消しの行が既にある・鍵の食い違い・閉じた logbook |
| `record <db>` | `--from`・`--file`・`[--header-file]`・`[--key]` | `{"ref": ..., "created": ...}` | 書き手が無い・鍵の食い違い・閉じた logbook |
| `cancel <db> <ref>` | `--from`・`--file` (理由)・`[--key]` | `{"ref": ..., "created": ...}` | 自分の依頼でない・応える行か取り消しの行が既にある・理由が空・閉じた logbook |
| `ack <db> <ref>...` | `--reader` | `{"acked": [<新しく付けた ref>], "already": [<既に付いていた ref>]}` | 読み手に宛てた行でない・閉じた logbook |
| `close <db>` | `--by <書き手>`・`[--file <理由>]` | `{"ref": ..., "created": <新しく閉じたか>}` | 書き手が無い |
| `rows <db>` | `[--writer <書き手>]`・`[--kind <種類>]`・`[--after <書き手>:<番号>]` (書き手ごとに 1 つまで、繰り返せる) | `{"rows": [<行の JSON>], "cursor": {<書き手>: <出した最後の番号>}, "closed": <閉じたか>}` | 読めない file (同じ書き手の `--after` が 2 つは引数の誤りで exit 2) |
| `unread <db>` | `--reader` | `{"rows": [...]}` (読み手に宛てた、acknowledgement の無い message) | 読み手が無い |
| `open-requests <db>` | `--to` | `{"rows": [...]}` (応える行も取り消しの行も無い依頼) | 宛先が無い |
| `unhandled <db>` | `--to` | `{"rows": [...]}` (acknowledgement も応える行も無い message と、応える行の無い依頼) | 宛先が無い |
| `wait-ack <db> <ref>` | `--timeout <秒>`・`[--interval <秒>]` | `{"acknowledged": ..., "replied": ..., "canceled": ..., "closed": <閉じたか>}` | 行が無い。時間切れと、どれも付かないまま閉じた logbook は exit 3 ((L30)) |
| `watch <db>` | `--reader`・`[--interval <秒>]` | 起動したときの acknowledgement の無い行と、その後に書かれた宛てた行を、1 行ずつ行の JSON で。閉じる行が書かれたら、その行を出して exit 0 | logbook が読めなくなった |
| `tail [<db>]` | – | DB を省くと、索引に登録された開いている DB 全体の直近 10 行と新着を表示し、Ctrl+C まで待つ。DB を指定すると、その DB の直近 10 行と新着を表示し、閉じる行まで出すか Ctrl+C で終了する。どちらも Ctrl+C で stdout の書き込み待ちを中断して exit 0 | 指定した DB が読めないか差し替わった、または stdout に書けない |
| `index` | `[--all]` (閉じた logbook も出す) | `{"logbooks": [{"path", "label", "created_at", "closed"}]}` | – |

- (L13) `create` は、一時の file に書き込み先と、行の書き換えと削除を拒む trigger を作り終えてから、置き場に file が無いときだけ一時の file にその名前を付ける。作りかけの file を置き場に残さない
- (L28) `create` は、置き場に名前を付けた後に索引の項を書く。索引の項は、指す file が置き場にある間にだけ書かれる
- (L29) `create` は、置き場に同じ書き手の並びと label の logbook が既にあれば、作らずに索引の項を書き直し、`created: false` で成功にする。書き手か label が違えば `exists` で拒む (書けたかが分からないまま終わった `create` を書き直せる)。label は登録の索引の項と比べ、項が無ければ比べない
- (L39) label は logbook の file に置かず ((B89))、登録の索引の項にだけ持つ。`worklist pending` の `label` も索引の項から引き、項が無ければ null
- (L31) 索引の項の file 名は、logbook の絶対 path (symlink を解いた形) の SHA-256 の 16 進に `.json` を付けたものにする。項は一時の file に書いてから名前を付ける。新しい登録と明示的な `register` には索引内部の識別子 `registration` を発行する。`register` は登録した file を区別するための情報も項に記録する。既存項を `register` で更新するときは作った時刻を保ち、label を省けば既存の label も保つ。旧形式の項には識別子が無いため、横断 `tail` は `created_at` を使う。公開 JSON の `index` と `register` の欄は上の表に従う
- (L32) `create` は、logbook の file を WAL の journal mode にする
- (L33) どの subcommand も、SQLite の lock を 5 秒まで待つ (busy_timeout)。待っても取れなければ、書かずに `busy` で exit 1 にする。呼び出し元は、同じ鍵で書き直せる
- (L14) `post` で宛先が書き手自身のときは、同じ transaction で書き手の acknowledgement を書く ([system.md](system.md) の (B88))
- (L15) `--key` を渡した `post`・`record`・`cancel` は、同じ書き手が同じ鍵で書いた行があれば、書かずにその ref を `created: false` で返す。既にある行と中身が違えば `key_conflict` で拒む
- (L16) `ack` は、既に acknowledgement が付いた行を `already` に入れ、行を書かずに成功にする
- (L17) `close` は、既に閉じた logbook には書かずに、閉じる行の ref を `created: false` で返す
- (L18) 確かめてから書く subcommand (`post`・`record`・`cancel`・`ack`・`close`・`add-writer` と、`worklist` の `ask`・`request`・`notify`・`answer`・`reply`・`reask`・`ack`) は、確かめと書き込みを 1 つの `BEGIN IMMEDIATE` の transaction で行う
- (L19) `index` は、file が無い logbook の項を消し、閉じた logbook を `--all` が無ければ出さない。読めない項は飛ばし、理由を stderr に 1 行出す (exit code は変えない)
- (L30) 待つ subcommand (`wait-ack`・`worklist wait`) は、待つ間に logbook が閉じたら、時間切れを待たずに終わる。exit 3 のときも、stdout に成功のときと同じ形の JSON を出し、`closed` で閉じたかを示す
- (L34) `rows` の `cursor` は、出した行の書き手ごとの最後の番号を持つ。続きを読む呼び出し元は、`cursor` の書き手ごとに `--after <書き手>:<番号>` を渡す。`--after` の無い書き手は最初から出す
- (L41) `tail` は DB と索引を読み取り専用で扱い、acknowledgement を書かない。DB ごと、書き手ごとに最後に読んだ番号とそこまでの最大時刻を cursor に保持する。各読み取り transaction はその時点の書き手を列挙し、cursor より後の行だけを読む。表示順には各行と同じ書き手のその行までの最大時刻を使う。同じ時刻なら DB の絶対 path、書き手の名前、番号の順に出す。閉じる行はその DB の同じ読み取りで得た行の最後に出す。DB を指定した場合は既に閉じていても直近 10 行に含め、path が別の file を指すようになったと検知したら、差し替え先の行を表示せず exit 1 (`logbook_replaced`)
- (L42) `tail` は `<ref> <書き手> -> <宛先> <種類> [<引用した本文>]` の形で 1 行ずつ出す。宛先が無ければ `-`、本文が無ければ省く。本文は二重引用符で囲み、改行や端末の制御文字などをエスケープする。DB を省いた場合は、同名の DB も区別できるよう、各行の先頭に二重引用符で囲んでエスケープした DB の絶対 path と空白を付ける
- (L46) `tail` と `tail --` は、最初に読み取れた索引にある DB のうち、その回に読み取れて開いているものから、全 DB 合計で直近 10 行を時刻順に表示する。索引全体を読めない間はこの初回処理を待つ。初回に読めなかった DB は、復旧後の最初の読み取り時点までを cursor に記録し、それより後の行を表示する。その時点で閉じていれば追跡を終える。その後索引に加わった登録は、同じ path への新たな登録も含め、発見時に閉じていても先頭から表示する。個々の DB は閉じる行まで追い、開いている DB が無い間も新しい登録を待つ。通常ファイルでない索引の項は飛ばす。索引や DB の読み取りエラーは stderr に警告を出してほかの DB の追跡を続け、同じ障害の継続中は警告を繰り返さない。DB の lock が取れないときは、待たずに次回に再試行する。常時保持する接続数には上限を設け、残りの DB は約 1 秒おきに接続を開閉して読む。いったん読み取れた DB が登録を更新せずに差し替わったら、その登録の追跡を止める。既読の同じ file を `register` し直した場合は cursor を引き継ぎ、閉じた DB も再表示しない。別の DB を同じ path に置いて `register` した場合は新しい登録として追う。

見直し条件: 置かない (契約の形の決定で、実挙動の監査が測れる量が無い)

### worklist の操作

`logbook worklist <subcommand>`。規則の正本は [worklist の設計 doc](../worklist/README.md)。

| subcommand | 引数 | 成功の stdout | 拒む条件 (exit 1) |
|---|---|---|---|
| `create <db>` | `--asker <出し手>` を 1 つ以上・`[--handler <名前>]` (既定 `handler`)・`[--label <文>]` | `{"path": ..., "askers": [...], "handler": ..., "created": ...}` | 違う出し手・handler・label の file が既にある・出し手と handler の名前が重なる |
| `ask <db>` | `--from`・`--file`・`--question-file`・`[--header-file]`・`[--key]` | `{"ref": ..., "created": ...}` | 問いの JSON の形・本文が空 |
| `request <db>` | `--from`・`--file`・`[--header-file]`・`[--key]` | 同上 | 本文が空 |
| `notify <db>` | `--from`・`--file`・`[--header-file]`・`[--key]` | 同上 | 本文が空 |
| `answer <db> <ref>` | `--option <label>` か `--file`・`[--key]` | `{"ref": ..., "created": ...}` | 問いの今の行でない・取り消した問い・選択肢に無い label・空の答え・鍵の食い違い |
| `reply <db> <ref>` | `--file`・`[--key]` | `{"ref": ..., "created": ...}` | 依頼の今の行でない・応える行か取り消しの行が既にある (`--first-reply` と同じ確かめ。同じ鍵の行なら拒まずにその ref を返す)・空の応え・鍵の食い違い |
| `reask <db> <ref>` | `--from`・`--file`・`[--header-file]`・`[--key]` | `{"ref": ..., "created": ...}` | 今の行への返答でない・`--from` の出し手の work item でない・取り消した work item・鍵の食い違い |
| `ack <db> <ref>...` | – | `{"acked": [...], "already": [...]}` | handler に宛てた notification・work item の行でない |
| `pending [<db>]` | `<db>` か `--all` のどちらか | `{"items": [<item>]}` | 読めない file (`--all` では飛ばして stderr に 1 行) |
| `wait <db>` | `--reader`・`[--interval]`・`[--timeout]` | 宛てた acknowledgement の無い行を 1 行ずつ行の JSON で出して終わる | 時間切れと閉じた logbook は exit 3。stdout に `{"closed": <閉じたか>}` を 1 行出す ((L30)) |

- (L20) `worklist create` は、出し手と handler を書き手にした logbook を作り、handler の書き込み先に `{"worklist": {"handler": <名前>}}` を header に持つ記録の行を書く。ほかの worklist の操作は handler の名前をこの記録の行から引き、`--handler` を受けない
- (L21) `pending` の item の形は下の「item の JSON」にする。`logbook` と `label` は `--all` でも 1 冊の指定でも付ける
- (L35) `pending` は、答えを待つ work item と、handler の acknowledgement の無い notification を出す
- (L36) `worklist ack` は、handler の書き込み先に acknowledgement を書く。handler の名前は (L20) の記録の行から引く。既に付いた行は (L16) と同じに扱う
- (L37) `worklist` の書き込む subcommand の `--key` は、logbook の (L15) と同じに扱う。`answer` は 2 つ目の答えを拒まないので、再試行で答えを重ねないには鍵を渡す
- (L38) `ask`・`request`・`notify`・`reask` の `--header-file` は、下の「worklist が予約する header の鍵」を持てない。持てば `reserved_key` で拒む
- (L22) `pending --all` は、索引に載った開いている logbook のうち、worklist の記録の行を持つものだけを読む
- (L40) `post --first-reply`・`worklist answer`・`worklist reply` は、応える先に取り消しの行が既にあれば `already_canceled` で拒む。確かめは書き込みと同じ transaction で行い ((L18))、取り消しと並んでも片方だけが通る
- (L23) `answer` と `reply` は、同じ transaction で今の行に handler の acknowledgement が無ければ書く

見直し条件: 置かない (契約の形の決定で、実挙動の監査が測れる量が無い)

### item の JSON

| 鍵 | 型 | 中身 |
|---|---|---|
| `logbook` | string | logbook の絶対 path |
| `label` | string \| null | logbook の label |
| `kind` | string | `question`・`request`・`notification` のどれか |
| `ref` | string | 今の行の ref (答え・応え・acknowledgement を書く先)。notification は行そのもの |
| `first_ref` | string | 最初の行の ref (work item を見分ける鍵)。行の JSON の整数の `id` と別の名前にする |
| `from` | string | 出し手 |
| `text` | string | 最初の行の本文 (markdown) |
| `options` | array | `[{"label": string, "description": string}]`。question のほかは `[]` |
| `recommendation` | string \| null | 推奨の label。question のほかは null |
| `raised_by` | string \| null | 問いを上げた作業。question のほかは null |
| `at` | string | 最初の行の時刻 |
| `acknowledged` | boolean | 今の行に handler の acknowledgement があるか |
| `thread` | array | 最初の行より後の行を、連なりの順に並べた列 (要素は下の表)。notification は `[]` |
| `header` | object | 連なりの全行の header のうち、予約の鍵でない欄。後の行の値を優先する |

thread の要素:

| 鍵 | 型 | 中身 |
|---|---|---|
| `kind` | string | `answer` (行に応えた返答の行) か `reask` (問い直しの行) |
| `from` | string | 書いた書き手 |
| `ref` | string | その行の ref |
| `at` | string | 書いた時刻 |
| `text` | string | 本文 |
| `option` | string \| null | 選択肢で答えた行の label。ほかは null |

同じ行に応えた行は、時刻を比べず、handler の行、ほかの書き手の行 (名前の順) の順にまとめ、書き手の中は番号の順に並べる。

### `--question-file` の JSON

`{"options": [{"label": string, "description": string}, ...], "recommendation": string | null, "raised_by": string}` の 3 つの鍵だけを持つ object。`label`・`description`・`raised_by` は空白だけでない文字列、`label` は重ねない、`recommendation` は `label` の 1 つと逐語で同じか null。違えば `bad_question` で拒む。

### worklist が予約する header の鍵

`worklist`・`question`・`options`・`recommendation`・`raised_by`・`question_of`・`request`・`request_of`・`unresolved`・`option`。notification も同じ鍵を予約する。

## 理由の符号

| 符号 | 意味 |
|---|---|
| `not_logbook` | logbook として読めない file・無い file・書き込み先のほかの表を持つ file |
| `logbook_replaced` | `tail` の path が起動時と別の file を指す |
| `output_error` | ヘルプまたは `tail` の出力を stdout に書けない |
| `exists` | `create` の置き場に file が既にある |
| `unknown_writer` | 書き手か宛先の書き込み先が無い |
| `bad_name` | 書き手の名前の形が違う |
| `writer_exists` | `add-writer` の書き手が既にある |
| `no_row` | 指した行が無い |
| `not_addressed` | 読み手に宛てた行でない・応える行の宛先が応える先の書き手でない |
| `already_replied` | 応える行が既にある (`--first-reply`・`cancel`・`worklist reply`) |
| `already_canceled` | 取り消しの行が既にある (`cancel`・`--first-reply`・`worklist answer`・`worklist reply`・`worklist reask`) |
| `not_own_request` | 自分が書いた依頼でない |
| `closed` | 閉じた logbook に書こうとした |
| `key_conflict` | 同じ鍵の行があり、中身が違う |
| `bad_header` | header が JSON の object でない・NaN か Infinity を含む |
| `empty_body` | 本文か理由か答えが空 |
| `not_work_item` | worklist の work item でない行 |
| `not_current_row` | work item の今の行でない (理由に今の行の ref を示す) |
| `bad_question` | 問いの JSON の形が違う・選択肢に無い label |
| `not_worklist` | worklist の記録の行を持たない logbook |
| `not_own_item` | `reask` の `--from` の出し手の work item でない |
| `reserved_key` | header に worklist が予約する鍵がある |
| `busy` | SQLite の lock を 5 秒待っても取れなかった |

## 埋め込む使い方の文書

- (L24) `logbook guide logbook` は、logbook を置く・送る・受け取る・記録を残す・閉じる手順を、swat-skills の `skills/knowledge/logbook/SKILL.md` (a0e881daa) の節の順で持つ
- (L25) `logbook guide worklist` は、人に問う・頼む・知らせる手順と、人に見せる本文の書き方を、swat-skills の `skills/knowledge/worklist/SKILL.md` (a0e881daa) の節の順で持つ
- (L26) 使い方の文書は、host の機能 (Claude Code の skill・hook) と plugin の path を前提にしない。合図の経路は呼び出し元が選ぶ、とだけ書く
- (L27) 使い方の文書は、binary の版と同じ版の契約だけを書く

見直し条件: 置かない (文書の中身の決定で、実挙動の監査が測れる量が無い)
