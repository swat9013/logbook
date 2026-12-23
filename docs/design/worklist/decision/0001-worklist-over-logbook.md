# 0001. 人との通信を、logbook の上に立つ worklist にする

- Status: Superseded by [logbook の 0007](../../logbook/decision/0007-retire-logbook.md)
- Date: 2026-12-13

## 決定

- 人との通信 (人に宛てた問い・人に宛てた依頼・人に宛てた知らせと、それへの人の答えと応え) を、logbook の上に立つ別の仕組み worklist にする。運び (届いたか・逐語・依頼が閉じたか) は logbook を使い、表現・答えの形・人の画面との取り決めは worklist が持つ
- logbook は「何を message にするかを決めない」側に戻し、人の画面向けの規則を worklist へ移す
- worklist は、問い・人に宛てた依頼・人に宛てた知らせの 3 種すべてを受け持つ
- 名前は worklist (WfMC の参照モデルの語)。問いと人に宛てた依頼を work item、人に宛てた知らせを notification、人の画面と dashboard を worklist handler と呼ぶ

## 根拠

- 人との通信は、豊かな表現と柔軟な答えを求められ、agent どうしの通信とは表現と答えの層で違うドメインになる。運びの層は同じなので、運びの保証は共有できる
- 3 種すべてを受け持てば、人の画面向けの規則が 1 つの仕組みにまとまる

## 却下した代替案

- 運びまで別にする: 届いた保証を作り直すことになり、[plugin の設計 doc の system.md](../../swat-skills/system.md) の (B202) と衝突する
- 一旦 logbook に置き、後で切り出す: 人向けの規則が logbook に積もり、切り出す範囲が広がる
- goal の記録の形を開き、goal の記録の人に宛てた依頼を goal でない作業も使う: goal でない session に goal の作法を持ち込む
- 問いだけを受け持つ: 人の画面向けの規則が 2 つの仕組みに割れる
- human-in-the-loop・elicitation・inbox・human task・Agent Inbox と呼ぶ: 理由は [rationale.md](../rationale.md)「システム境界」の却下 (B7)

## 見直し条件

置かない (境界の置き方の決定で、実挙動の監査が測れる量が無い。logbook の側に人に宛てた行の規則が戻っていないかは、[logbook の system.md](../../logbook/system.md) の (B73)・(B74) の見直し条件が測る)
