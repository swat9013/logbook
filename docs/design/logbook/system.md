# システム関連図

## 1. システム境界

- (B1) 境界の内側は、logbook (message と acknowledgement の記録) と、その行を書く・読む・確かめる操作にする
- (B2) 境界の外に居るアクターは、送り手・受け手・送り手の出力を写す script・宛先が退いた行の扱い手の 4 つにする
- (B31) 人は logbook を直接は使わない
- (B32) 送り手になれるのは、agent と、logbook を使う仕組みが置く、人に代わって行を書く役である
- (B33) 受け手になれるのは、agent と、logbook を使う仕組みが置く、人に代わって行を読む役である
- (B73) logbook は、人に代わって行を読み書きする役に、agent と別の規則を持たない
- (B74) 人に宛てた行を人に見せる規則と、人の言葉を行にする規則は、logbook に置かず、[worklist の設計 doc](../worklist/README.md) に置く
- (B3) logbook は、使う側の仕組み (goal を進める仕組み・レビュー) が何を message にするかと、message を受けて何をするかを決めない
- 本文を逐語で運ぶこと: 設計規則 (7) と、[usecases.md](usecases.md) の (G4) を引く
- (B4) logbook は本文の形を検査しない
- (B39) logbook は header の中身を検査しない
- (B72) 仕組みを logbook (連絡帳) と呼ぶ

見直し条件:

- (B1)〜(B4)・(B31)〜(B33)・(B39): 置かない (境界の置き方の決定で、実挙動の監査が測れる量が無い)
- (B73)・(B74): 人に宛てた行の規則 (人に見せる・人の言葉を受ける・本文の表現を決める規則) が logbook の設計 doc に足された件数 (merge された CL が logbook の設計 doc に足した行から数える)。1 件でも出たら、人との通信を worklist に分けた決定を見直す
- (B72): 置かない (名前の決定で、実挙動の監査が測れる量が無い)

根拠と退けた案: [rationale.md](rationale.md)「システム境界」

## 2. 相手ごとの接続

| 相手 | 境界 | 経由 | 方向 | やり取りするもの |
|---|---|---|---|---|
| 送り手 ((B32)) | 外 (アクター) | logbook の操作 ((B5)) | 双方向 | 送り手 → logbook: message の行 (自分の依頼を取り消す行を含む)。logbook → 送り手: acknowledgement の有無 |
| 受け手 ((B33)) | 外 (アクター) | logbook の操作 ((B5)) | 双方向 | logbook → 受け手: 自分に宛てた行。受け手 → logbook: acknowledgement |
| 送り手の出力を写す script | 外 (アクター) | logbook の操作 ((B5)) | script → logbook | 書けない送り手の出力か、別の logbook の行を写した message の行 |
| 宛先が退いた行の扱い手 (agent) | 外 (アクター) | logbook の操作 ((B5)) | 双方向 | logbook → 扱い手: 宛先が退いた行。扱い手 → logbook: 扱った行に応える行 |
| 合図の経路 (session の host の機能・対話用の session を開く道具) | 外 | 使う側の仕組みが選ぶ ((B6)〜(B8)) | 送り手 → 受け手 | 記録を読む合図。logbook を通らない |
| logbook の置き場 | 外 | (B9) と「7. logbook の単位と置き場」が決める | 双方向 | message と acknowledgement |

- (B5) logbook の操作は port にしない
- (B6) 合図の経路は logbook の外に置く
- (B7) 合図の経路は、使う側の仕組みが選ぶ
- (B8) 合図の経路は port にしない
- (B9) logbook の置き場は port にしない
- (B10) 通信の規約は plugin の中の記録で持つ
- (B11) agent を network の endpoint として公開する protocol (A2A など) は採らない

(B12) は欠番 ([rationale.md](rationale.md)「相手ごとの接続」)。

見直し条件:

- (B5)〜(B11): 置かない (接続の経路と語の選び方の決定で、実挙動の監査が測れる量が無い)

根拠と退けた案: [rationale.md](rationale.md)「相手ごとの接続」。決定した時点の記録は [decision/0001](decision/0001-one-mailbox-for-agent-messaging.md)

## 3. 解こうとしている構造課題

- **受け渡しを経路ごとに作ると、届いたかを確かめる手段と逐語を保つ手段を持つ経路と、持たない経路が分かれる** ([観測](observations/2026-11-29-route-specific-delivery-defects.md))。規則は設計規則 (1)・(2) と (B13)・(B14) が持つ
- **受け手が受け取った本文を打ち直すと、形が変わる**。親が subagent の返答を写すとき、逐語を保つ手段が無い。規則は設計規則 (7) と (B24) と、[usecases.md](usecases.md) の (UC3-1)・(G5) が持つ
- **読まれた依頼が果たされたかを、記録から言えない**。acknowledgement は読んだことだけを表し、読んだ実行が消えるか宛先が退くと、果たされていない依頼が誰の未読にも出ない。規則は設計規則 (11)・(12) と (B44)・(B48)・(B52) と、[usecases.md](usecases.md) の (UC2-4)・(UC2-5)・UC5 が持つ
- **logbook をまたぐ本文を agent が運ぶと、打ち直しが入りうる**。規則は設計規則 (7) と、[usecases.md](usecases.md) の (UC4-1)・(UC4-2) が持つ
- **送り手の側で待つ理由が無くなった依頼を、閉じる手段が無い**。受け手が応えるまで依頼が開いたまま残り、使う側の仕組みが自分の記録で閉じると、依頼が開いているかの答えが logbook と食い違う ([goal の設計 doc の観測](../goal/observations/2026-12-06-pending-cards-without-exit.md))。規則は設計規則 (11) と (B67)〜(B69) と、[usecases.md](usecases.md) の (UC2-M4)・UC6 が持つ
- **届く保証を、経路を足すたびに書き直すことになる**。規則は (B13) と、[plugin の設計 doc の system.md](../swat-skills/system.md)「logbook」の (B202)・(B277) が持つ

見直し条件: 置かない (規則を持たず、課題を挙げて規則の番号へ引く節である)

## 4. logbook に載せる受け渡し

- 受け手が逐語で使う message と、送り手が届いたかを確かめる message を、行にすること: 設計規則 (1) を引く
- 相手へ直接送るのを合図だけにすること: 設計規則 (2) を引く
- (B13) 載せるかは、message の性質 (設計規則 (1) の 2 つ) で決め、受け渡しの経路では決めない
- (B14) 設計規則 (1) のどちらの性質も持たない受け渡し (親が読んで終わる subagent の返り値など) は、logbook に載せない
- (B58) 新しく起動する subagent へ起動の入力で渡す受け渡しは、message に数えず、logbook に載せない
- (B59) 起動の入力で渡す本文のうち受け手が逐語で使うものは、script が元の記録 (host の記録か logbook の行) から作業ツリーの外の file へ写し、起動の入力にはその file の path を置く

見直し条件:

- (B13)・(B14): 設計規則 (1)・(2) の見直し条件 ([README](README.md)「設計規則と検査」) を引く
- (B58)・(B59): 置かない (本文が逐語で保たれたかは、実行の記録から数えられない)

根拠と退けた案: [rationale.md](rationale.md)「logbook に載せる受け渡し」

## 5. 配達の保証

- 行の宛先を 1 つにすること: [usecases.md](usecases.md) の (UC1-1) を引く
- 読んだ行に acknowledgement を書くこと: [usecases.md](usecases.md) の (UC2-2) を引く
- 読んでいない行に acknowledgement を書かないこと: [usecases.md](usecases.md) の (UC2-M1) を引く
- 書いた行を書き換えないこと: [usecases.md](usecases.md) の (G4) を引く
- 行を消さないこと: 設計規則 (9) を引く
- 同じ行を 2 回処理しないこと: [usecases.md](usecases.md) の (UC2-3) を引く
- (B15) 送り手は、行に acknowledgement も応える行も付かなければ、合図を送り直す。取り消しの行を付けた依頼には送り直さない
- 届いたかを確かめるために行を書き直さないこと: [usecases.md](usecases.md) の (UC1-M1) を引く
- 合図で起きた受け手が、自分に宛てた行のうち acknowledgement の無いものをすべて読むこと: [usecases.md](usecases.md) の (UC2-1) を引く
- 順序を同じ書き手の行どうしだけ保つこと: [usecases.md](usecases.md) の (G6) を引く
- 配達を at-least-once にすること: [usecases.md](usecases.md) の (G7) を引く

(B16)〜(B21)・(B53)・(B54)・(B56)・(B57) は欠番 ([rationale.md](rationale.md)「配達の保証」)。

見直し条件:

- (B15): 設計規則 (1)・(2) の見直し条件 ([README](README.md)「設計規則と検査」) を引く

根拠と退けた案: [rationale.md](rationale.md)「配達の保証」

## 6. 行の書き手

- 行の本文を書ける者を限ること: 設計規則 (7) を引く
- 1 つの書き込み先に書く役を 1 つにすること: [usecases.md](usecases.md) の (G2) を引く
- 受け取った本文を、agent が打ち直して行にしないこと: [usecases.md](usecases.md) の (G5) を引く
- 書けない送り手の返答を、script が実行の記録から写して行にすること: [usecases.md](usecases.md) の (UC3-1) を引く
- (B24) logbook に書けない送り手に、書き込みの手段は足さない
- 別の logbook の行の本文を、script が写して先の logbook の行にすること: [usecases.md](usecases.md) の (UC4-1) を引く
- 運びを頼んだ役が、script を自分の書き込みの手段として起動し、写した行を自分の書き込み先に書くこと: [usecases.md](usecases.md) の (UC4-2) を引く

(B22)・(B23)・(B34)・(B49)・(B50) は欠番 ([rationale.md](rationale.md)「行の書き手」)。

見直し条件:

- (B24): 置かない (外部の文を読む役に書き込みの手段を持たせない決定で、実挙動の監査が測れる量が無い)

根拠と退けた案: [rationale.md](rationale.md)「行の書き手」

## 7. logbook の単位と置き場

- (B25) logbook は、書き手と終わりを共有する 1 回の仕事ごとに 1 つにする
- (B70) 1 回の仕事の大きさは問わない (数日続く goal 1 つも、数分で終わるレビューの実行 1 回も、1 回の仕事である)
- (B26) logbook の置き場と寿命は、使う側の仕組みが決める
- (B27) logbook は、渡された置き場を読み書きするだけにする
- (B28) 終わりが別々の仕事で、1 つの logbook を共有しない
- (B29) logbook は作業ツリーの外の local に置く
- (B30) logbook は database file にする
- (B38) 使う側の仕組みが自分の記録の file の中に置いた logbook は、その仕組みの操作からだけ読み書きする
- (B71) file の中の書き込み先の名前は、`logbook_<書き手>` とする

見直し条件:

- (B25)〜(B30)・(B38)・(B70)・(B71): 置かない (記録の分け方と置き場の決定で、実挙動の監査が測れる量が無い)

根拠と退けた案: [rationale.md](rationale.md)「logbook の単位と置き場」

## 8. message の形

- (B35) message は、本文のほかに header を持つ
- (B36) header の欄は使う側の仕組みが決める
- (B37) 使う側の仕組みが message に添える欄は header に置く
- (B40) 使う側の仕組みが message に添える欄を本文に置かない
- message が別の message に応えるときに、応える先の id を message に持つこと: 設計規則 (12) を引く
- (B51) 応える先の id は header に置かない

(B60)〜(B66) は欠番 ([rationale.md](rationale.md)「message の形」)。

見直し条件:

- (B35)〜(B37)・(B40)・(B51): 置かない (行の形の決定で、実挙動の監査が測れる量が無い)

根拠と退けた案: [rationale.md](rationale.md)「message の形」

## 9. 依頼の決着と宛先が退いた行

- 依頼を、応える行か取り消しの行で閉じること: 設計規則 (11) を引く
- 送り手が自分の依頼を取り消すこと: [usecases.md](usecases.md) の (UC6-1)〜(UC6-3)・(UC6-M1)・(UC6-M2) を引く
- 取り消しの行が付いた依頼を「応える行の無い依頼」に数えないこと: [usecases.md](usecases.md) の (UC6-4) を引く
- 受け手が、取り消しの行が付いた依頼を果たさないこと: [usecases.md](usecases.md) の (UC2-M4) を引く
- (B67) 取り消しの行は、依頼にも知らせにも返答にも数えず、応える行にも数えない
- (B68) 取り消しの行が付いた依頼にも、応える行は書ける
- (B69) 取り消しの行が付いた依頼に応える行を書かせないかは、使う側の仕組みが決める
- 依頼を果たしたか断った受け手が、その依頼に応える行を書くこと: [usecases.md](usecases.md) の (UC2-4) を引く
- 起動し直した受け手が、自分に宛てた依頼のうち応える行の無いものを、acknowledgement の有無によらずすべて読むこと: [usecases.md](usecases.md) の (UC2-5) を引く
- (B44) 受け手は、同じ実行の中では、acknowledgement を書いた行を読み直さない
- 宛先が退いた行の扱い手が読む行・acknowledgement を書かないこと・応える行を書くこと: [usecases.md](usecases.md) の (UC5-1)・(UC5-M1)・(UC5-2) を引く
- (B48) 宛先が退いたとする条件と扱い手は、使う側の仕組みが決める
- (B52) 宛先が退いた行は、別の記録へ移さず、扱い手が同じ logbook から読む

(B41)〜(B43)・(B45)〜(B47)・(B55) は欠番 ([rationale.md](rationale.md)「依頼の決着と宛先が退いた行」)。

見直し条件:

- (B44)・(B48)・(B52)・(B67)〜(B69): 設計規則 (11) の見直し条件 ([README](README.md)「設計規則と検査」) を引く

根拠と退けた案: [rationale.md](rationale.md)「依頼の決着と宛先が退いた行」
