# swat-skills の logbook を library として読む書き込みの箇所と、transaction が担っていたもの

- Date: 2026-12-16

## 対象と方法

- 対象: swat-skills の a0e881daa (origin/main と同じ working tree)。略記は次のとおり
  - LB = `skills/knowledge/logbook/scripts/logbook.py`
  - WL = `skills/knowledge/worklist/scripts/worklist.py`
  - GR = `skills/util/goal-drive/scripts/goal-record.py`
  - GD = `skills/util/goal-drive/scripts/goal-dashboard.py`
- 方法: 別の agent が、logbook の transaction の中で書く箇所を数え、1 行の追記で済むか (A)・冪等にして突き合わせれば済むか (B)・どちらでも済まないか (C) に分けた。本書の筆者が、下の結果に挙げた主張を file:line で読んで確かめた。分類の件数は監査の表の数で、本書の筆者は全 38 箇所を読み直していない

## 結果

### 数

- GR の `_write(` の出現: 30 (`grep -c`)。`_write` は `logbook.transaction` の別名 (GR:347)
- GR の `logbook.` の出現: 82。WL の `logbook.` の出現: 51
- GR の行数: 2121。WL の行数: 454
- 監査の分類: 書き込みの箇所 38 のうち A 23・B 11・C 4。C の 4 つ (GR の `human_reply`・`session_human_reply`・`human_screen_reply`、WL の `reply`) は、どれも「依頼の今の行 1 つに応える行は 1 つまで」の確かめで、`human_screen_reply` は `human_reply` を包むだけなので、別のコードの道は 3 つ

### transaction と行の形

- LB:96-108: `transaction` は `BEGIN IMMEDIATE` を張り、既に中に居ればその続きにする
- LB:76-79: 書き込み先は書き手ごとの表で、`id` は表ごとの `AUTOINCREMENT`
- LB:86-87: 行の時刻は秒までの UTC
- LB:73: message の種類は `request`・`notice`・`reply` の 3 つ (取り消しと acknowledgement は別の `kind` の値で書く。LB:310・LB:363)
- LB:195-202: `connect_standalone` は、`logbook_` と `sqlite_` で始まらない表を持つ file を拒む
- LB:350-365: `ack` は、既に acknowledgement が付いた行を拒む (LB:360-361)
- LB:300-313: `cancel` は、応える行か取り消しの行が既にある依頼を、自分の transaction の中で拒む

### goal の記録

- GR:276-282: 形の版は `"5"`、書き手は `driver`・`dialog`・`dashboard`、logbook の書き込み先と並べて `meta (key, value)` と `driver_rows (id, at, kind, body)` の表を持つ
- GR:222-227: invariant 10「応える行は、どちらの書き手のものも合わせて依頼の今の行 1 つに 1 つまで」
- GR:1327-1335: `_unanswered_human_request` は応える行がまだ無いかを確かめ、GR:1338-1346 (`human_reply`) と GR:1349-1360 (`session_human_reply`) は同じ `_write` の中で確かめてから書く
- GR:1373: `human_requests` は応える行を `reply_to` を鍵にした dict に `dashboard`・`driver` の順で入れる。同じ依頼に応える行が 2 つあれば、後の 1 つだけが残る
- GD:86: dashboard は `ThreadingHTTPServer` を import する (HTTP の要求を thread で並べて受ける)
- GR:918・GR:1108・GR:1359・GR:1569: `driver` が自分に宛てた知らせを書いた直後に、自分の acknowledgement を書き足す
- GR:1630: direct message への返事は、acknowledgement より前に応える行として書く。GR:1663: acknowledgement が付いた direct message は、人の言葉として使うことを拒む
- GR:717-722: `apply_command` は、Command Message の `basis` が今の `basis` と違えば当てなかった event を書き (GR:719)、同じなら `command_ref` を持つ状態の行を書き (GR:721)、どちらの後にも acknowledgement を書く (GR:722)。当てなかった event の行は `command_ref` を持たない
- GR:1730: Command Message を当てたかは、状態の行の `command_ref` から組み立てる
- GR:754: 問いの番号は `Q{len(defs) + 1}` で、`driver` の行の数から決める

### worklist

- WL:61-63: invariant 3「依頼への応えは、今の行 1 つに 1 つまで」。問いへの 2 つ目の答えは行として残す
- WL:321-330: `reply` は同じ transaction の中で、今の行に応える行が既にあれば拒む
