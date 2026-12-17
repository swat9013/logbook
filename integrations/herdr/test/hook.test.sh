#!/usr/bin/env bash
# open-worklist-sidebar.sh (Stop hook) の分かれ目を、偽の logbook (fake-logbook) と偽の herdr-app で確かめる。
# 実物の herdr app と logbook は触らない。
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
hook="$here/../claude-plugin/hooks/open-worklist-sidebar.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin" "$work/tmp"
ln -s "$here/fake-logbook" "$work/bin/logbook"
cat >"$work/bin/herdr-app" <<'FAKE'
#!/bin/bash
printf '%s\n' "$*" >>"$FAKE_HERDR_LOG"
[ -z "${FAKE_HERDR_FAIL:-}" ]
FAKE
chmod +x "$work/bin/herdr-app"

failures=0
check() { # <名前> <期待> <実際>
  if [ "$2" == "$3" ]; then
    printf 'ok - %s\n' "$1"
  else
    printf 'not ok - %s\n  期待: %s\n  実際: %s\n' "$1" "$2" "$3"
    failures=$((failures + 1))
  fi
}
respond() { printf '%s' "$1" >"$work/responses.json"; }
pending_with() { # <kind>...: その kind の item を返す pending の応答を置く
  respond "$(jq -cn --args '{"worklist pending": {stdout: ({items: [$ARGS.positional[] | {kind: ., ref: "w:1"}]} | tojson)}}' "$@")"
}
# run <session_id か空> [env...]: code・err・herdr (herdr-app の呼び出し)・logbook (logbook の呼び出し) を置く
run() {
  local stdin='{}'
  [ -n "$1" ] && stdin="{\"session_id\":\"$1\"}"
  shift
  : >"$work/herdr.log"
  : >"$work/logbook.log"
  set +e
  printf '%s' "$stdin" | env -u HC_TERMINAL_ID PATH="$work/bin:$PATH" TMPDIR="$work/tmp" \
    FAKE_HERDR_LOG="$work/herdr.log" FAKE_LOG="$work/logbook.log" FAKE_RESPONSES="$work/responses.json" \
    "$@" bash "$hook" >"$work/out" 2>"$work/err"
  code=$?
  set -e
  err="$(cat "$work/err")"
  herdr="$(cat "$work/herdr.log")"
  logbook="$(cat "$work/logbook.log")"
}
show='do layout.show {"id":"worklist"}'

pending_with question
run s1
check "herdr app の外では exit 0" 0 "$code"
check "herdr app の外では logbook を呼ばない" "" "$logbook"

run "" HC_TERMINAL_ID=t1
check "session_id が無ければ exit 0" 0 "$code"
check "session_id が無ければサイドバーを出さない" "" "$herdr"

pending_with notification
run s-notice HC_TERMINAL_ID=t1
check "知らせだけなら exit 0" 0 "$code"
check "知らせだけならサイドバーを出さない" "" "$herdr"
check "pending は --all で読む" '["worklist","pending","--all"]' "$logbook"

respond '{"worklist pending":{"stdout":"{\"items\":[]}"}}'
run s-empty HC_TERMINAL_ID=t1
check "対応待ちが無ければサイドバーを出さない" "" "$herdr"

pending_with notification request
run s-open HC_TERMINAL_ID=t1
check "依頼があれば exit 0" 0 "$code"
check "依頼があればサイドバーを 1 回出す" "$show" "$herdr"
check "stdout は空" "" "$(cat "$work/out")"
run s-open HC_TERMINAL_ID=t1
check "同じ session の 2 回目は logbook も呼ばない" "" "$logbook"
check "同じ session の 2 回目は出さない" "" "$herdr"

pending_with question
run s-fail HC_TERMINAL_ID=t1 FAKE_HERDR_FAIL=1
check "layout.show が失敗したら exit 1" 1 "$code"
check "layout.show の失敗に main-worklist への切り替えを添える" yes "$(grep -q main-worklist <<<"$err" && echo yes || echo no)"
run s-fail HC_TERMINAL_ID=t1
check "失敗した session は次の Stop でやり直して出す" "$show" "$herdr"

respond '{"worklist pending":{"code":1,"stderr":"{\"error\":\"busy\",\"message\":\"lock\"}\n"}}'
run s-lbfail HC_TERMINAL_ID=t1
check "pending が失敗したら exit 1" 1 "$code"
check "pending が失敗したら出さない" "" "$herdr"

respond '{"worklist pending":{"stdout":"not json"}}'
run s-bad HC_TERMINAL_ID=t1
check "pending の出力が JSON でなければ exit 1" 1 "$code"

run s-nobin HC_TERMINAL_ID=t1 PATH="/usr/bin:/bin"
check "logbook が PATH に無ければ exit 1" 1 "$code"
check "logbook が無い理由を出す" yes "$(grep -q 'logbook が PATH に無い' <<<"$err" && echo yes || echo no)"

[ "$failures" -eq 0 ]
