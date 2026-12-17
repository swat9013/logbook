#!/bin/bash
# Claude Code の Stop hook。worklist に答えを待つ work item (問いか依頼) があれば、
# herdr app の右のサイドバー (layout main-worklist の worklist 列) を出す。
# docs/design/worklist/system.md の (B70)・(B71): session ごとに 1 回だけ出し、出し手の session を登録しない。
#
# 次のどれかなら何もせず exit 0 する: herdr app の外 (HC_TERMINAL_ID が無い) / session_id が無い /
# 同じ session で出した後 / 答えを待つ work item が無い。
# 読むのは `logbook worklist pending --all` だけで、logbook の file を直に読まない ((B67))。
# logbook が無い・呼び出しが失敗した・サイドバーを出せないときは、理由を stderr に出して exit 1 にする。
# Stop hook の stdout は使わないので、何も出さない。

set -uo pipefail

input="$(</dev/stdin)"

[ -n "${HC_TERMINAL_ID:-}" ] || exit 0

session_id="$(printf '%s' "$input" | jq -r '.session_id // empty')" || {
  echo "worklist-sidebar: stdin の JSON から session_id を読めない" >&2
  exit 1
}
[ -n "$session_id" ] || exit 0

# 出した印。session の登録ではなく、この hook が 2 回出さないための印
marker="${TMPDIR:-/tmp}/logbook-worklist-sidebar/$session_id"
[ -e "$marker" ] && exit 0

command -v logbook >/dev/null || {
  echo "worklist-sidebar: logbook が PATH に無い" >&2
  exit 1
}

if ! pending="$(logbook worklist pending --all)"; then
  echo "worklist-sidebar: logbook worklist pending --all が失敗した" >&2
  exit 1
fi

# 答えを待つ work item は question と request。notification は答えを待たないので数えない
printf '%s' "$pending" | jq -e 'any(.items[]; .kind == "question" or .kind == "request")' >/dev/null
case $? in
0) ;;
1) exit 0 ;;
*)
  echo "worklist-sidebar: logbook worklist pending --all の出力を JSON として読めない" >&2
  exit 1
  ;;
esac

herdr-app do layout.show '{"id":"worklist"}' >/dev/null || {
  echo "worklist-sidebar: herdr-app do layout.show が失敗した。表示中の layout が main-worklist か確かめる (herdr-app do layout.switch '{\"name\":\"main-worklist\"}')" >&2
  exit 1
}

# 印はサイドバーを出せた後にだけ作る。失敗なら次の Stop でやり直せる
mkdir -p "${marker%/*}" && touch "$marker"
