# logbook

agent どうし (session どうし・親と subagent・並列に動く実装役) が依頼・知らせ・返答を受け渡す記録。載せるのは、受け手が逐語で使う message と、送り手が届いたかを確かめる message。どちらでもない受け渡し (親が読んで終わる subagent の返り値など) は載せない。

読み書きは `logbook` の subcommand だけで行う。exit 1 で終えたら、stderr の最後の行の JSON の `error` (理由の符号) と `message` を読んで操作を直す。`busy` は lock を取れなかったことを表し、同じ鍵 (`--key`) で書き直せる。行の番号 (ref) は `<書き手>:<番号>`。

## logbook を置く

- 書き手と終わりを共有する 1 回の仕事ごとに 1 つ作る。仕事の大きさは問わない — 数日続く目標 1 つも、数分で終わるレビューの実行 1 回も、1 回の仕事に数える
- 終わりが別々の仕事で 1 つを共有しない。前の仕事を終えた後に始める仕事と、ある仕事の途中で始まって先に終わる仕事にも、別に 1 つ作る
- file の path と、いつ消すかは呼び出し元が決める。path は作業ツリーの外にする — 中に置くと、対象 repo に無視の設定が要る
- `logbook create <db> --writer <書き手>... [--label <仕事の名前>]` に、送り手と受け手の全員を書き手として挙げる。書き手の名前は `[a-z][a-z0-9_]*`。受け手は読んだ行の acknowledgement を自分の書き込み先に書くので、書き手に数える。同じ引数で書き直すと `created: false` で成功する
- 仕事の途中で加わる送り手・受け手は、その書き手が行を書く前と、誰かがその書き手に宛てて行を書く前に、`logbook add-writer <db> --writer <書き手>` で足す。1 つの書き手の名前で書く役は 1 つにする
- `create` は logbook を登録の索引に載せる。`logbook index` で開いている logbook の一覧を引ける。`create` で作っていない logbook は `logbook register <db> [--label <文>]` で載せる

## 送る

1. 本文を作業ツリーの外の file に書き、`logbook post <db> --from <自分> --to <宛先> --kind request|notice|reply --file <本文の file>` で書く — 引数に載せると shell の quote で文が変わる。受け取った本文を別の相手へ運ぶときは、打ち直さずにその file を渡す。本文に置くのは文面だけにし、呼び出し元が添える欄は JSON の object にして `--header-file` で渡す — 本文に混ぜると、受け手が逐語で使える文面でなくなる
2. 書けたかが分からないまま終わる書き込みを書き直すときに備え、`--key <鍵>` を渡す。同じ書き手の同じ鍵の行が既にあれば、書かずにその ref を `created: false` で返す。中身が違えば `key_conflict` で拒む
3. 宛先は 1 つにする。全員へ知らせるときは、宛先ごとに 1 行書く — 1 行に複数の宛先があると、誰が読んだかを行から言えない。宛先を自分にした行には、同じ transaction で自分の acknowledgement が付く
4. 相手へ直接送るのは、行を読む合図 (logbook の path と行の番号) だけにし、本文は合図に含めない。合図の経路は呼び出し元が選ぶ
5. 合図を送り直すかは `logbook wait-ack <db> <ref> --timeout <秒>` で決める。exit 0 (acknowledgement か、その行に応える行か取り消しの行が付いた) なら送り直さない。exit 3 なら合図だけを送り直し、行は書き直さない — 書き直すと同じ依頼が 2 行になる。exit 3 の JSON の `closed` が true なら logbook が閉じているので送り直さない。acknowledgement の無い行は、届いたものとして扱わない
6. 待つ理由の無くなった自分の依頼は、`logbook cancel <db> <ref> --from <自分> --file <理由の file>` で取り消す。取り消せるのは、応える行の無い自分の依頼だけ — 取り消した依頼は `open-requests` と `unhandled` から外れ、受け手は果たさない。取り消しの行も、手順 4・5 と同じに合図で読ませる

## 受け取る

- 合図で起きたら、`logbook unread <db> --reader <自分>` で自分に宛てた acknowledgement の無い行をすべて読む。合図が名指した行だけにしない — 失われた合図の行もここで拾う
- 読んだ行に `logbook ack <db> --reader <自分> <ref>...` で acknowledgement を書く。読んでいない行には書かない。既に付いた行は `already` に入り、書き直しても行は増えない
- 行の番号で見分け、同じ行を 2 回処理しない。本文は逐語で使う
- 依頼を果たしたときと断るときは、その依頼に応える行を、依頼の行の書き手に宛てて `post` の `--reply-to <ref>` で書く。応える先は header に置かない — 応える行の無い依頼は、果たされていないものとして読み直される。ほかの書き手と同じ依頼に応えうるときは `--first-reply` を付ける。応える行が既にあれば `already_replied`、取り消しの行が既にあれば `already_canceled` で拒まれるので、先の応えか取り消しを読む
- `replied` が true の行は、宛先が退いた間に扱い手が扱った行なので、用件として果たさずに acknowledgement だけ書く。`canceled` が true の依頼も、送り手が取り消した依頼なので同じに扱う。取り消しの行 (`kind` が `cancel`) を読んだら、`cancels` が指す依頼の作業を止め、取り消しの行に acknowledgement を書く。果たし終えていた依頼には、応える行を書いてよい
- 起動し直したときは、`unread` に加えて `logbook open-requests <db> --to <自分>` で、自分に宛てた依頼のうち応える行も取り消しの行も無いものを読む。acknowledgement の有無は問わない — 前の実行が読んだまま果たさずに終わった依頼を拾う
- 宛先が退いた行の扱い手は、`logbook unhandled <db> --to <退いた宛先>` で読む。宛先が退いたかと扱い手は、呼び出し元が決める。扱い手は acknowledgement を書かず、扱った行ごとにその行の送り手へ応える行を書く — acknowledgement は宛先が読んだ印なので。取り消しの行を扱うときは、`cancels` が指す依頼の作業を止めてから応える
- 機械が読む本文の形は、読む側が確かめる。形が崩れた本文を受け取らないと決めても、行は残る
- 合図で session を起こす経路を持たない呼び出し元は、合図を待つ間 `logbook watch <db> --reader <自分>` を動かす。起動したときに acknowledgement の無い行と、その後に書かれた自分宛ての行を、1 行に 1 つの行の JSON で出す。切れたら張り直す。閉じる行が書かれたら、その行を出して終わる

## 記録を残す

- 端末でやり取りを眺めるには `logbook tail` を使う。登録済みの開いている DB 全体の直近 10 行を時刻順に表示し、その後の新着と新しい登録を追う。初回に読めなかった DB は、復旧後の最初の読み取りより後の行から表示する。新しく登録された DB は、発見時に閉じていても先頭から表示する。同じ path に別の DB を置いたら `logbook register <db>` で追跡を始められる。各行に DB の絶対 path が付き、空になっても Ctrl+C まで待つ。1 冊だけ追うには `logbook tail <db>` に path を渡す。閉じる行まで表示して終了し、指定した path の file の差し替えを検知すると `logbook_replaced` で終了する
- 行には ref・書き手・宛先・種類・本文が並ぶ。DB の path や本文の改行と制御文字はエスケープされる。acknowledgement は付かない。同じ書き手の行は番号順を保つ。出力先が詰まっている間も Ctrl+C で終了できる

- 仕事の状態・契約・設定など、使う側の仕組みが記録に要る値は、`logbook record <db> --from <自分> --file <本文の file> [--header-file <JSON の file>] [--key <鍵>]` で、宛先を持たない記録の行に置く。logbook の file にほかの表を足さない
- 記録の行は、どの受け手の `unread`・`open-requests`・`unhandled`・`watch` にも出ない。acknowledgement・応える行・取り消しの行の対象にもならない
- 全行は `logbook rows <db> [--writer <書き手>] [--kind <種類>] [--after <書き手>:<番号>]...` で読む。続きを読むときは、出力の `cursor` の書き手ごとに `--after` を渡す
- 1 冊に絞るときは、`logbook index`（閉じた DB も探すには `logbook index --all`）の `path` に出る絶対 path を `logbook tail <db>` に渡す

## 閉じる

- 仕事が終わったら、書き手の 1 つが `logbook close <db> --by <自分> [--file <理由の file>]` で閉じる。既に閉じていれば `created: false` で成功する
- 閉じた logbook には、どの行も書けない (`closed` で拒む)。行は消えずに残る
- 閉じた logbook は `logbook index` に出ない (`--all` で出る)
