# agmsg が持つ配達の保証 (一次ソース)

- Date: 2026-11-29

## 対象と方法

https://github.com/fujibee/agmsg の README・ARCHITECTURE.md・SKILL.md・`scripts/` の `inbox.sh`・`send.sh`・`history.sh`・`api.sh`・`team.sh`・`peek.sh`・`package.json` と、GitHub API の repo・releases・commits を読んだ。`lib/storage.sh`・`docs/spec/driver-interface.md`・LICENSE の本文は読んでいない。

## 結果

- acknowledgement: 受け手ごとの既読の印を持つ (`inbox.sh` が表示した行の id を既読にする)
- 送り手が既読を問う専用の口: 見つからなかった。`history.sh` の表示に既読と未読の印が出る
- 再送: メッセージの自動再送は無い。未読は残り、次の `inbox.sh` か Stop hook が拾う
- 重複: `send.sh` に冪等 key は無く、同じ本文を 2 回送ると別の id の 2 件になる
- 逐語: `send.sh` は本文を切り詰めない。storage の層の加工は未確認
- 本文の schema の検査: 無い
- license: MIT (GitHub API の SPDX と `package.json`)
- 依存: bash と `sqlite3`。導入先は `~/.agents/skills/agmsg/`
- 受け手を起こす方法: Monitor tool・Stop hook・常駐の service のいずれか
- 版: v1.9.2 (2026-11-27)。2026-11-24 から 2026-11-27 の間に release が 3 つある
