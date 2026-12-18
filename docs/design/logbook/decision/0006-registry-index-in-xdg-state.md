# 0006. 開いている logbook を、XDG の state に置く登録の索引で引く

- Status: Accepted
- Date: 2026-12-16

## 決定

- CLI は、`create` で作った logbook を `${XDG_STATE_HOME:-~/.local/state}/logbook/index/` の索引に、logbook 1 冊ごとに 1 file の項として載せる
- 項は logbook の絶対 path・label・作った時刻・登録の識別子を持つ。識別子は横断 `tail` が同じ path への新たな登録を区別するために使う。識別子が無い旧形式の項では作った時刻で区別する。明示的な登録にはその時点の file の識別情報を持たせ、同じ file の登録更新と別の file の登録を区別する
- 索引を読む操作 (`logbook index`・`logbook worklist pending --all`) は、閉じた logbook と file が無い logbook を出さず、file が無い logbook の項を消す
- `create` で作っていない logbook は `register` で載せる

## 根拠

- logbook の置き場は使う側の仕組みが決めるので、横断して読む者は置き場を知らない。今は hook が session を登録し、使う側の口 (goal の `human logbook`) で記録を引いていた (dotfiles の `docs/adr/0034-goal-pending-in-right-sidebar.md`)
- XDG の state の置き場は claude-dispatcher の `docs/adr/0004-xdg-paths-and-settings-left-to-user.md` に倣う

## 却下した代替案

- 決まった dir の下を探す: 置き場を使う側が決めることと食い違う
- 1 つの SQLite の file に項を集める: 並んで書く process が lock を取り合う
- `unregister` を足し、使う側に消させる: 消し忘れた項が残り続ける

## 見直し条件

索引を読む操作 (`logbook index`・`logbook worklist pending --all`) 1 回にかかった時間 (横断して読む者の実行の記録から数える)。p95 が 1 秒を超えたら、索引を項ごとの file にして都度 logbook を開く決定を見直す
