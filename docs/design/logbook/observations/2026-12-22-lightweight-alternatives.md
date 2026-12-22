# 軽量な agent 間 messaging の道具 5 つの比較 (一次ソース)

- Date: 2026-12-22

## 対象と方法

fujibee/agmsg・slima4/agent-message・tanguc/agent-bus・aannoo/hcom・heurema/mycel の既定ブランチの先頭を取得し、README・仕様の文書・送信と受信の実装を読んだ。版は GitHub API の releases・tags で確かめた。どの道具も導入・実行していない。herdr は、この Mac の `hc` 0.1.23 の `--help` を読んだ (固定リンクは無い)。

表の語は次のとおりに使い分ける。

- 非対応: 一次ソースが持たないと述べているか、該当する実装を読んで無いことを確かめた
- 未確認: 読んだ範囲では決められない

## 結果

### 版

| 道具 | 読んだ commit | 版 | license |
|---|---|---|---|
| agmsg | [`c3ba0e2`](https://github.com/fujibee/agmsg/tree/c3ba0e2e73a4d2ee1688c24d7bfd4b7450cdc647) | 1.9.5 (安定版 v1.9.5 の 4 commit 後)。prerelease の v1.10.0-rc.27 は読んでいない | MIT |
| agent-message | [`c7e86a4`](https://github.com/slima4/agent-message/tree/c7e86a48df5581bb0a2b6db8aaa1b0507266615f) | source の表記は 1.3.0。最新の release は v1.2.1 で、その 10 commit 後 | MIT |
| agent-bus | [`dadabec`](https://github.com/tanguc/agent-bus/tree/dadabec159218a6ecdf8e90cb719be11b8ee8576) | tag v0.2.30 と同じ commit。GitHub の release は無い | MIT |
| hcom | [`47e6d9f`](https://github.com/aannoo/hcom/tree/47e6d9f94618e695f2e6125c2fe1553149dd62eb) | 0.7.31 (v0.7.31 の 1 commit 後) | MIT |
| mycel | [`4ffa460`](https://github.com/heurema/mycel/tree/4ffa460f3f5efe36f31ef064f26c514ac703ae7b) | 0.4.1 (v0.4.1 の 2 commit 後)。README は Alpha と述べる | MIT |

### 依存・常駐・保存・通知

| 道具 | 依存 | 常駐 | 保存 | 通知 |
|---|---|---|---|---|
| agmsg | bash と `sqlite3` ([README](https://github.com/fujibee/agmsg/blob/c3ba0e2e73a4d2ee1688c24d7bfd4b7450cdc647/README.md#L636-L638))。任意の agmsgd は Node 22.13 以上 ([README](https://github.com/fujibee/agmsg/blob/c3ba0e2e73a4d2ee1688c24d7bfd4b7450cdc647/README.md#L298)) | 必須ではない。agmsgd を選ぶと login 時に起動する service が入る ([README](https://github.com/fujibee/agmsg/blob/c3ba0e2e73a4d2ee1688c24d7bfd4b7450cdc647/README.md#L292)) | 既定は local の SQLite (WAL) ([README](https://github.com/fujibee/agmsg/blob/c3ba0e2e73a4d2ee1688c24d7bfd4b7450cdc647/README.md#L634))。任意で JSONL も選べ、`jq` を使う ([jsonl.sh](https://github.com/fujibee/agmsg/blob/c3ba0e2e73a4d2ee1688c24d7bfd4b7450cdc647/scripts/drivers/storage/jsonl.sh#L2-L14)) | agmsgd・Monitor・Stop hook・無しから選ぶ ([README](https://github.com/fujibee/agmsg/blob/c3ba0e2e73a4d2ee1688c24d7bfd4b7450cdc647/README.md#L290-L296))。agmsgd は保存に JSONL を選ぶと使えない ([README](https://github.com/fujibee/agmsg/blob/c3ba0e2e73a4d2ee1688c24d7bfd4b7450cdc647/README.md#L298)) |
| agent-message | `python3` ([wrapper](https://github.com/slima4/agent-message/blob/c7e86a48df5581bb0a2b6db8aaa1b0507266615f/bin/agent-message-cmd#L1-L6)) と、人が使う shell 関数 ([msg.sh](https://github.com/slima4/agent-message/blob/c7e86a48df5581bb0a2b6db8aaa1b0507266615f/shell/msg.sh#L1-L4)) | 無し ([README](https://github.com/slima4/agent-message/blob/c7e86a48df5581bb0a2b6db8aaa1b0507266615f/README.md#L142)) | 書き手ごとの追記専用 JSONL ([SPEC §5](https://github.com/slima4/agent-message/blob/c7e86a48df5581bb0a2b6db8aaa1b0507266615f/SPEC.md#L94-L106)) | push は非対応。受け手が読みに行く。人向けの `msg tail` は前面で既存の log を追い、起動後に増えた書き手の log を拾うには起動し直す ([limits](https://github.com/slima4/agent-message/blob/c7e86a48df5581bb0a2b6db8aaa1b0507266615f/docs/limits.md#L42-L44)) |
| agent-bus | Rust の単一 binary。SQLite は同梱 ([Cargo.toml](https://github.com/tanguc/agent-bus/blob/dadabec159218a6ecdf8e90cb719be11b8ee8576/Cargo.toml#L17-L20)) | 共有の daemon と port は無し。session ごとに MCP server (stdio) が動く ([README](https://github.com/tanguc/agent-bus/blob/dadabec159218a6ecdf8e90cb719be11b8ee8576/README.md#L3)) | local の SQLite (WAL) 1 file ([README](https://github.com/tanguc/agent-bus/blob/dadabec159218a6ecdf8e90cb719be11b8ee8576/README.md#L3)) | Monitor で動かす doorbell か、Claude Code の `asyncRewake` hook。Codex・Copilot は turn の初めに poll する ([README](https://github.com/tanguc/agent-bus/blob/dadabec159218a6ecdf8e90cb719be11b8ee8576/README.md#L149-L157)) |
| hcom | Rust の単一 binary。SQLite は同梱 ([Cargo.toml](https://github.com/aannoo/hcom/blob/47e6d9f94618e695f2e6125c2fe1553149dd62eb/Cargo.toml#L22))。agent を `hcom` 経由で起動すると hook が働く ([README](https://github.com/aannoo/hcom/blob/47e6d9f94618e695f2e6125c2fe1553149dd62eb/README.md#L108)) | 端末間の relay を設定したときに relay-worker が動く ([daemon.rs](https://github.com/aannoo/hcom/blob/47e6d9f94618e695f2e6125c2fe1553149dd62eb/src/commands/daemon.rs#L1-L4)・[relay](https://github.com/aannoo/hcom/blob/47e6d9f94618e695f2e6125c2fe1553149dd62eb/src/relay/mod.rs#L101-L103))。local だけで使うときの process の構成は未確認 | local の SQLite ([README](https://github.com/aannoo/hcom/blob/47e6d9f94618e695f2e6125c2fe1553149dd62eb/README.md#L102-L106)) | hook が turn の途中に届け、待機中の agent も起こす ([README](https://github.com/aannoo/hcom/blob/47e6d9f94618e695f2e6125c2fe1553149dd62eb/README.md#L92)) |
| mycel | Rust の単一 binary。SQLite は同梱し、Nostr の client と鍵の保管を含む ([Cargo.toml](https://github.com/heurema/mycel/blob/4ffa460f3f5efe36f31ef064f26c514ac703ae7b/Cargo.toml#L18-L40)) | 無し ([README](https://github.com/heurema/mycel/blob/4ffa460f3f5efe36f31ef064f26c514ac703ae7b/README.md#L160))。`mycel watch` は前面で 30 秒ごとに poll する ([watch.rs](https://github.com/heurema/mycel/blob/4ffa460f3f5efe36f31ef064f26c514ac703ae7b/src/cli/watch.rs#L7-L11)) | local の SQLite。既定では Nostr の relay を経由し、同じ機械の宛先には相手の SQLite へ直接書ける ([README](https://github.com/heurema/mycel/blob/4ffa460f3f5efe36f31ef064f26c514ac703ae7b/README.md#L120-L130)) | `mycel watch` が端末の bell と件数を出す ([watch.rs](https://github.com/heurema/mycel/blob/4ffa460f3f5efe36f31ef064f26c514ac703ae7b/src/cli/watch.rs#L155-L158))。agent の context への自動の注入は非対応 ([README](https://github.com/heurema/mycel/blob/4ffa460f3f5efe36f31ef064f26c514ac703ae7b/README.md#L225)) |

### 既読・未回答の依頼の抽出・再送の冪等性

| 道具 | 既読 | 未回答の依頼の抽出 | 再送の冪等性 |
|---|---|---|---|
| agmsg | 受け手ごとに持つ。表示した行を既読にする ([inbox.sh](https://github.com/fujibee/agmsg/blob/c3ba0e2e73a4d2ee1688c24d7bfd4b7450cdc647/scripts/inbox.sh#L119-L134))。送り手は履歴の印で読む ([history.sh](https://github.com/fujibee/agmsg/blob/c3ba0e2e73a4d2ee1688c24d7bfd4b7450cdc647/scripts/history.sh#L81-L87)) | 非対応。message の event に、依頼の種類も返信先の欄も無い ([schema](https://github.com/fujibee/agmsg/blob/c3ba0e2e73a4d2ee1688c24d7bfd4b7450cdc647/scripts/drivers/storage/sqlite.sh#L207-L217)) | 非対応。送るたびに新しい id を振り、鍵を受け取らない ([storage_send](https://github.com/fujibee/agmsg/blob/c3ba0e2e73a4d2ee1688c24d7bfd4b7450cdc647/scripts/drivers/storage/sqlite.sh#L367-L398)) |
| agent-message | 受け手の側の watermark だけを持つ ([SPEC §6](https://github.com/slima4/agent-message/blob/c7e86a48df5581bb0a2b6db8aaa1b0507266615f/SPEC.md#L114-L131))。送り手への受信の確認は非対応で、計画でも退けている ([limits](https://github.com/slima4/agent-message/blob/c7e86a48df5581bb0a2b6db8aaa1b0507266615f/docs/limits.md#L36-L38)・[ROADMAP](https://github.com/slima4/agent-message/blob/c7e86a48df5581bb0a2b6db8aaa1b0507266615f/ROADMAP.md#L31)) | 非対応。`thread` はあるが、依頼の種類と返信先の message の id は無い ([SPEC §7](https://github.com/slima4/agent-message/blob/c7e86a48df5581bb0a2b6db8aaa1b0507266615f/SPEC.md#L145-L153)) | 部分的。id は `ts` (秒) を含む内容の hash なので ([wrapper](https://github.com/slima4/agent-message/blob/c7e86a48df5581bb0a2b6db8aaa1b0507266615f/bin/agent-message-cmd#L45-L48))、同じ行の写しは読むときに 1 つになる ([SPEC §8](https://github.com/slima4/agent-message/blob/c7e86a48df5581bb0a2b6db8aaa1b0507266615f/SPEC.md#L157))。秒が変わってから送り直すと別の message になる |
| agent-bus | 受け手ごとの cursor と receipt を持つ ([poll](https://github.com/tanguc/agent-bus/blob/dadabec159218a6ecdf8e90cb719be11b8ee8576/src/mailbox.rs#L261-L291))。`peek` の `read_by` で送り手も読める ([README](https://github.com/tanguc/agent-bus/blob/dadabec159218a6ecdf8e90cb719be11b8ee8576/README.md#L121)) | 部分的。`tasks` は終わっていない task を出す ([tasks](https://github.com/tanguc/agent-bus/blob/dadabec159218a6ecdf8e90cb719be11b8ee8576/src/mailbox.rs#L402-L427))。終わりは返答の有無ではなく `state` で決まる。自分宛てと未完了を同時に絞る filter は無い | 非対応。送るたびに行を足し、鍵を受け取らない ([insert_message](https://github.com/tanguc/agent-bus/blob/dadabec159218a6ecdf8e90cb719be11b8ee8576/src/mailbox.rs#L140-L159))。`task_id` は会話を束ねる値で、重複を拒まない |
| hcom | 届けた event から read receipt を組み立てる ([messages.rs](https://github.com/aannoo/hcom/blob/47e6d9f94618e695f2e6125c2fe1553149dd62eb/src/messages.rs#L763-L785))。`hcom list` が出す ([help](https://github.com/aannoo/hcom/blob/47e6d9f94618e695f2e6125c2fe1553149dd62eb/src/commands/help.rs#L227)) | 部分的。`--intent request` で名指しした相手が、返答せずに待機か停止になると送り手へ知らせる ([send.rs](https://github.com/aannoo/hcom/blob/47e6d9f94618e695f2e6125c2fe1553149dd62eb/src/commands/send.rs#L462-L479)・[監視の作成](https://github.com/aannoo/hcom/blob/47e6d9f94618e695f2e6125c2fe1553149dd62eb/src/db/subscriptions.rs#L322-L357))。相手の読んだ位置が依頼に達していなければ知らせない ([通知前の条件](https://github.com/aannoo/hcom/blob/47e6d9f94618e695f2e6125c2fe1553149dd62eb/src/db/subscriptions.rs#L880-L915))。返信先の id が無い message でも、相手から送り手へ名指しで届けば、送り手がその相手に掛けた監視をすべて解除しうる ([監視の解除](https://github.com/aannoo/hcom/blob/47e6d9f94618e695f2e6125c2fe1553149dd62eb/src/db/subscriptions.rs#L1054-L1085))。依頼 1 件ごとに返答があったことは保証しない。未回答の依頼を一覧する専用の口は未確認 | 非対応。`send` の引数に鍵が無い ([SendArgs](https://github.com/aannoo/hcom/blob/47e6d9f94618e695f2e6125c2fe1553149dd62eb/src/commands/send.rs#L60-L141)) |
| mycel | 欄はあるが、受信した行を既読に変える処理は `src/` に無い ([schema](https://github.com/heurema/mycel/blob/4ffa460f3f5efe36f31ef064f26c514ac703ae7b/src/store/mod.rs#L14-L31))。送り手への ACK は未完成 ([README](https://github.com/heurema/mycel/blob/4ffa460f3f5efe36f31ef064f26c514ac703ae7b/README.md#L104)) | 非対応。thread の送信は `reply_to` を持つ ([thread.rs](https://github.com/heurema/mycel/blob/4ffa460f3f5efe36f31ef064f26c514ac703ae7b/src/cli/thread.rs#L27-L36)) が、依頼の種類と未回答の抽出は無い | 部分的。outbox の再送は同じ `msg_id` を使い、受け手が重複を除く ([store](https://github.com/heurema/mycel/blob/4ffa460f3f5efe36f31ef064f26c514ac703ae7b/src/store/mod.rs#L715-L741))。`send` の command を打ち直すと新しい `msg_id` になる ([send.rs](https://github.com/heurema/mycel/blob/4ffa460f3f5efe36f31ef064f26c514ac703ae7b/src/cli/send.rs#L61-L62)) |

### メモリ

5 つとも未計測。常駐の有無は上の表のとおりだが、使用量の大小はこの観測からは言えない。

### herdr との重複と、補う機能

`hc` 0.1.23 の help にあるのは、端末の起動と親子の関係・`send` (本文を貼り付けて Enter)・`wait`・`read`・親への通知・file の受け渡し・別の機械の端末の操作である。message の id・既読・返信先・送信の鍵は、読んだ help (`hc`・`send`・`wait`・`run`・`events`) に無い。

| 道具 | herdr と重なる機能 | herdr を補う機能 |
|---|---|---|
| agmsg | agent の起動・画面の読み取り・入力の送信。herdr を操作する driver を持つ ([terminal.conf](https://github.com/fujibee/agmsg/blob/c3ba0e2e73a4d2ee1688c24d7bfd4b7450cdc647/scripts/drivers/terminals/herdr/terminal.conf#L1-L14)) | 残る message・既読・履歴 |
| agent-message | 無し | 残る message・未読の抽出・file の同期で別の機械へ渡すこと |
| agent-bus | 待機中の session を起こすこと | 残る message・既読・task の状態 |
| hcom | agent の起動・停止・画面の読み取り・入力の送信・状態の監視・別の機械との接続 ([README](https://github.com/aannoo/hcom/blob/47e6d9f94618e695f2e6125c2fe1553149dd62eb/README.md#L90-L98))。5 つの中で最も広く重なる | 残る message・read receipt・返答の無い依頼の知らせ (上の表の条件つき) |
| mycel | 別の機械へ届けること | 残る message・暗号化・署名 |

agmsg の driver は `herdr` という名の command を呼ぶ。この Mac の PATH にあるのは `hc` と `herdr-app` で、`herdr` は無い。driver がこの環境で動くかは未確認。

logbook が herdr を補うのは、残る行・acknowledgement・`open-requests`・`cancel`・送信の鍵 (`--key`) である ([cli.md](../cli.md))。

## 言えること

- 未回答の依頼を返答の行の有無で引く口と、送り手が渡す鍵で再送を 1 つにする口を、両方とも確かめられた道具は無い。乗り換えるときは、選んだ道具の既存の機能で足りない部分だけを外に補う
- agent-bus と hcom は、未回答の依頼の一部を扱う。agent-bus は `state` の更新に頼り、hcom の知らせは条件つきで、依頼ごとの返答を保証しない。hcom は agent の起動を `hcom` 経由にすることも求める
- 現状 (herdr と logbook の併用) を続ける。[rationale.md](../rationale.md) の (B10) の判断は変えない
- logbook の保守の負担が増えたら、agmsg と agent-message を優先して再評価する。どちらも常駐を必須とせず、local の file だけで動く。agmsg は既読と通知を持ち、agent-message は実装が小さい (wrapper と shell 関数で 819 行)
- 再評価するときは、使用メモリの計測、`hc` の端末での通知の動作、既存の機能で足りない部分を外に補う費用を確かめる
