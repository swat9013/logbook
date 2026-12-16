# 0003. logbook を Go の単一 binary の CLI にし、使い方の文書を埋め込む

- Status: Accepted
- Date: 2026-12-16

## 決定

- logbook を swat-skills の Python の script から、独立した repo の Go の単一 binary `logbook` に移す。SQLite は cgo の要らない `modernc.org/sqlite` で読み書きし、OS と arch ごとの release と `go install` で配る
- 契約は CLI の subcommand・stdout の JSON・exit code にする。library として読み込む口は持たない
- 使い方の文書を binary に埋め込み、`logbook guide` で出す
- MCP server にしない。既製の道具 (agmsg・mcp_agent_mail_rust・Claude Code の SendMessage と agent teams) に乗り換えない
- 使う側の仕組みは、binary を host に入れる道具として前提にする。swat-skills の skill は起動したときに `logbook version` で確かめ、無ければ止めて導入を案内する
- swat-skills の Python 版と互換を持たない

## 根拠

- agent-home・pstack・Codex の agent は swat-skills を読み込まないので、plugin の中の script は使えない
- 人が 2026-12-16 に、Go の単一 binary・契約の埋め込み・MCP にしない・乗り換えない・host に入れる道具・後方互換は不要、を決めた
- 契約と CLI を 1 つの成果物に揃える発想は claude-dispatcher の `docs/adr/0003-go-binary-with-embedded-contract.md` と同じ

## 却下した代替案

- Python の package にする: 利用者に uv と Python を求める
- MCP server にする: Python の script から呼べない・`watch` の流し続ける出力が MCP の形に合わない・常時 context に載る
- 既製の道具に乗り換える: 依頼が閉じるまでを扱う部分を持つものが無かった
- skill が実行時に release の binary を取りに行く: network が要り、PATH の binary と版が割れうる

## 見直し条件

置かない (配り方と道具の選び方の決定で、実挙動の監査が測れる量が無い)
