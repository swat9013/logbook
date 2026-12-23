# 0002. worklist を logbook の binary の名前空間に入れ、どの仕事にも使う人と AI の messaging にする

- Status: Superseded by [logbook の 0007](../../logbook/decision/0007-retire-logbook.md)
- Date: 2026-12-16

## 決定

- worklist の口を、logbook の binary の `logbook worklist` の名前空間の subcommand (`create|ask|request|notify|answer|reply|reask|pending|wait`) にする
- worklist は、goal の対応待ちを出すためだけのものにせず、AI と人のあいだの messaging の汎用の仕組みにする。goal を進める仕組みは、その上に乗る使う側の 1 つである
- handler の書き込み先の名前は、`worklist create` が logbook の記録の行に残し、ほかの操作はそこから引く
- `worklist pending --all` は、登録の索引の開いている logbook を横断して、答えを待つ work item を logbook の label を添えて出す
- herdr の右のサイドバーの mod と layout と Stop hook を、dotfiles から logbook の repo の `integrations/herdr/` に移す。mod は `logbook worklist` と `logbook index` だけを呼び、goal の口と session の登録を使わない。binary は mod を埋め込まない

## 根拠

- 人が 2026-12-16 に、同じ binary の名前空間にすること・汎用の messaging にすること・mod を `integrations/herdr/` に置くことを決めた
- worklist は独自の表を持たないので、確かめと書き込みを logbook と同じ process の transaction で行える
- サイドバーは goal の対応待ちしか出せなかった (dotfiles の `docs/adr/0033-goal-pending-mod-uses-goal-api.md`)

## 却下した代替案

- worklist を別の binary にする: 確かめが logbook の transaction の外に出て、版も割れる
- mod を dotfiles に残す: logbook を単独で使う人に届かない
- binary に mod を埋め込んで置く subcommand を足す: logbook の binary が特定の画面の実装を持つ

## 見直し条件

契約の版が合わずに handler が書き込みを止めた件数 (handler の通知の記録から数える)。月に 1 件を超えたら、handler を binary と別に配る決定を見直す
