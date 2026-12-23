# 0007. logbook と worklist の開発をやめ、使う側が移り終えたら repo を閉じる

- Status: Accepted
- Date: 2026-12-23

## 決定

- **logbook と worklist に機能を足さない。** 使う側の今の利用と移行を妨げる欠陥だけを直す
- **後継の仕組みは作らない。** agent どうしの依頼と報告は、使う側が `hc wait` と file で受け渡す。人への問いは Plannotator Inbox に出す
- **swat-skills・dotfiles・agent-home が使わなくなったら、repo を archive する。** それまで、CLI の契約の版 1 と release は残す
- **残っている DB は変換しない。** 読む必要があるときは、最後の release の binary で読む

[0001](0001-one-mailbox-for-agent-messaging.md) と [worklist の 0001](../../worklist/decision/0001-worklist-over-logbook.md)・[worklist の 0002](../../worklist/decision/0002-worklist-in-logbook-binary-for-any-user.md) を置き換える。

## 根拠

- 使う側の利用者が、自作の範囲を減らし、保守されている道具に乗ると決めた
- [2026-12-22 の比較](../observations/2026-12-22-lightweight-alternatives.md)は、logbook の保証をすべて持つ道具が無いことを理由に併用を続けた。この判断は、保証がすべて要ることを前提にしていた。届いたかは、子の終わりと成果物の有無で確かめられる
- DB が残る 208 件の作業では、受領の確認が無い message は 775 通のうち 4 通だった。315 件は DB が無く、数えていない ([観測](../observations/2026-12-23-delegate-message-delivery.md))
- Plannotator Inbox は、返信を待機中の Claude Code と Codex に届け、画面から送られた返信と agent が tool で書いた message を見分ける ([swat-skills の観測](https://github.com/swat9013/swat-skills/blob/main/docs/design/goal/observations/2026-12-23-plannotator-inbox-trial.md))

## 却下した代替案

- agmsg・agent-message などの messaging の道具へ移る: `hc` と file で足りる受け渡しに層を足す
- worklist だけを切り出して続ける: 問いの表示・HTML の添付・返信の到達を自作で足し続けることになる
- すぐに archive する: 使う側が移り終えるまでの欠陥を直せない

## 見直し条件

- 移り終える前に、使う側が `hc` と file の受け渡しをやめて logbook に戻した件数 (使う側の repo の CL から数える)。0 件を超えたら、閉じる決定を見直す
