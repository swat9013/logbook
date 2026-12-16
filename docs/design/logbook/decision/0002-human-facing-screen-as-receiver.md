# 0002. 人の言葉を受ける画面を、人に宛てた行の受け手にする

- Status: Superseded by [worklist の 0001](../../worklist/decision/0001-worklist-over-logbook.md)
- Date: 2026-12-02

## 決定

- 受け手になれる者に、人の言葉を受ける画面を足す。画面は人に宛てた行を表示し、人が確かめたと操作したときに acknowledgement を、人が依頼に応えたときに応える行を書く。正本は [system.md](../system.md) の (B33)・(B53)〜(B55)
- 人は mailbox を直接は使わない ((B31)) ことは変えない

## 根拠

- 画面は既に人の代わりの送り手である ((B32))。受け手の側にも置くと、人との受け渡しが両方向とも同じ保証に載る
- agent が人に頼む作業は、読まれたかと果たされたかを送り手が確かめる行で、設計規則 (1) の性質を持つ ([goal の設計 doc の観測](../../goal/observations/2026-12-02-human-requests-scroll-away.md))

## 却下した代替案

- 受け手を agent に限ったままにし、人宛の待ちを使う側の記録に持つ: agent は当初これを推奨したが、人が覆した。確かめたかと応えたかの印を、使う側の設計 doc に書き直すことになる
- 画面が表示したときに acknowledgement を書く: 読まれていない行が届いたと扱われる ([観測](../observations/2026-11-29-agmsg-primary-sources.md))

## 見直し条件

置かない (境界の置き方の決定で、mailbox から測れる量は使う側の仕組みが持つ。[goal の決定 0009](../../goal/decision/0009-human-requests-on-mailbox-and-derived-waits.md) の見直し条件を引く)
