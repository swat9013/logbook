# agent-delegate が作った logbook で、message が受領されたかを数えた

- Date: 2026-12-23

## 対象と方法

1 台の Mac の `~/.local/state/agent-delegate/*.json` が指す logbook のうち、file が残っているものを読み取り専用で開いた。種類が依頼・知らせ・返答の行を message として数えた。message に付いた acknowledgement か応える行のうち、先に書かれた方までの時間を、受領までの時間とした。

## 結果

- 読めた logbook は 208 件。ほかに 315 件の作業は、logbook の file が無く、数えていない
- message は 775 通 (依頼 378・返答 375・知らせ 22)
- 受領の無い message は 4 通
- 受領までの時間の中央値は 23 秒
- 受領まで 10 分を超えた message は 0 通
- 本文の長さは、中央値が 1,204 字、上位 10% が 4,201 字以上
