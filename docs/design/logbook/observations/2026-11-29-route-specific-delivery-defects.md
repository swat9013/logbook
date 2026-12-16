# 経路ごとの受け渡しで、届かなかった・形が変わった出来事

- Date: 2026-11-29

## 対象と方法

本 repo の tracker の swat9013/swat-skills#2810 の本文と、そこから引かれる issue を読み、agent どうしの受け渡しで、届かなかったか形が変わった出来事を、経路ごとに数えた。

## 結果

- 親と subagent の経路: 1 件。親が反証の返答を打ち直し、返答の形が変わった (swat9013/swat-skills#2808)
- 自分の pane への送信の経路: 1 件。slash command の送信が失敗し、人が手で打った (swat9013/swat-skills#2802)
- session どうしの経路: 3 件。[goal の設計 doc の観測](../../goal/observations/2026-11-29-cross-session-delivery-issues.md) が挙げる
- 並列の実装役どうしと親の間の経路: 0 件
- 届いたかを確かめる手段と逐語を保つ手段の両方を持つ経路: 1 つ (session どうし)
