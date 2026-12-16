# システム関連図

## 1. システム境界

- (B1) 境界の内側は、人に宛てた work item と notification の形と、worklist handler がそれを人に見せて人の言葉を受ける規則にする
- (B2) 境界の外に居るアクターは、人・出し手 (work item と notification を書く、logbook の送り手である agent)・worklist handler の 3 つにする
- (B3) worklist は、使う側の仕組み (goal を進める仕組み・設計を詰める作業・子の session に作業を任せる親の session) が何を人に問い・頼み・知らせるかを決めない
- (B60) worklist は、特定の使う側の仕組み (goal など) の語と状態を持たない
- (B4) worklist は、行の運び (届いたか・逐語か・依頼が閉じたか) の規則を持たず、logbook の規則を使う
- (B5) 人は、worklist を worklist handler を通して使う
- (B6) worklist は、worklist handler が守る規則だけを持ち、worklist handler の実装 (画面の作り) を持たない
- (B7) 仕組みを worklist と呼ぶ

見直し条件:

- (B1)〜(B6)・(B60): 置かない (境界の置き方の決定で、実挙動の監査が測れる量が無い)
- (B7): 置かない (名前の決定で、実挙動の監査が測れる量が無い)

根拠と退けた案: [rationale.md](rationale.md)「システム境界」。決定した時点の記録は [decision/0001](decision/0001-worklist-over-logbook.md)

## 2. 相手ごとの接続

| 相手 | 境界 | 経由 | 方向 | やり取りするもの |
|---|---|---|---|---|
| 人 | 外 (アクター) | worklist handler ((B5)) | 双方向 | worklist handler → 人: work item・notification・thread の表示。人 → worklist handler: 答え・応え・確かめた操作 |
| 出し手 (agent) | 外 (アクター) | 書き込みの口 ((B8)〜(B11)・(B54)) | 双方向 | 出し手 → worklist: work item・notification・問い直し・取り消し。worklist → 出し手: 人の答えと応え |
| worklist handler | 外 (アクター) | 読み書きの口 ((B11)・(B54)) | 双方向 | worklist → worklist handler: 人に宛てた行と、それに付いた行。worklist handler → worklist: 人の答え・応え・acknowledgement |
| logbook | 外 | logbook の操作 ((B4)) | 双方向 | work item・notification・答え・応え・問い直し・取り消しの行 (message) と acknowledgement |

- (B8) 出し手は、work item と notification を `logbook worklist` の subcommand で書く
- (B9) 出し手は、work item と notification の本文を file で渡す
- (B10) 書き込みの口は、session の host に固有の機能に頼らない
- (B11) worklist の読み書きの口は port にしない
- (B12) 出し手は、work item への答えを、自分の session の中で動く logbook の見張りで待つ
- (B13) 出し手は、答えを待つために、session の外に常駐の process を置かない
- (B14) 出し手は、worklist handler へ合図を送らない
- (B15) 出し手は、人に宛てた行に acknowledgement が付かなくても、合図を送り直さない (logbook の (B15) を人に宛てた行には当てない)
- (B54) worklist の書き込みの口と読み込みの口は、logbook の binary の `worklist` の名前空間の subcommand に置く
- (B59) worklist の書き込みの口と読み込みの口は、同じ 1 つの名前空間に置く
- (B55) 使う側の仕組みは、worklist の口を自分の中に持たず、`logbook worklist` を呼んで work item と notification を読み書きする
- (B61) 読み込みの口は、登録の索引 (logbook の (B91)〜(B97)) に載った開いている logbook を横断して、答えを待つ work item を出せる
- (B62) 横断して出す work item には、どの logbook のものかと、その logbook の label を添える
- (B63) worklist の名前空間の subcommand は、logbook の名前空間の subcommand と同じ規則 (logbook の (B75)〜(B79)) で動く
- (B56) 読み込みの口は、work item を worklist の形 (本文・選択肢と説明・推奨・問いを上げた作業・thread) で返す
- (B58) 読み込みの口は、work item を返すとき、使う側の仕組みが header に足した欄をそのまま添える
- (B73) 読み込みの口は、答えを待つ work item と並べて、handler の acknowledgement の無い notification を返す
- (B74) worklist の口は、handler が人の確かめた操作を受けて acknowledgement を書く subcommand を持つ

見直し条件:

- (B8)〜(B11): 置かない (接続の経路の決定で、実挙動の監査が測れる量が無い)
- (B12)〜(B15): 置かない (答えの待ち方と合図の宛先の決定で、実挙動の監査が測れる量が無い)
- (B54)・(B55)・(B59)・(B63): 置かない (口の置き場の決定で、実挙動の監査が測れる量が無い)
- (B61)・(B62): logbook の system.md の (B91)〜(B97) の見直し条件を引く (同じ操作 `logbook worklist pending --all` を数える)
- (B56)・(B58)・(B73)・(B74): 置かない (口が返す形の決定で、実挙動の監査が測れる量が無い)

根拠と退けた案: [rationale.md](rationale.md)「相手ごとの接続」。決定した時点の記録は [decision/0002](decision/0002-worklist-in-logbook-binary-for-any-user.md)

## 3. 記録の単位と置き場

- 記録の単位を、書き手と終わりを共有する 1 回の仕事ごとに logbook 1 冊にすること: logbook の (B25) を引く
- 記録の置き場と寿命を使う側の仕組みが決めること: logbook の (B26) を引く
- 記録を作業ツリーの外の local に置くこと: logbook の (B29) を引く
- (B16) worklist は、使う側の仕組みが渡した logbook に行を書く
- (B57) worklist handler が行を書く書き込み先の名前は、使う側の仕組みが logbook を作るときに worklist の口に渡す
- (B64) worklist の口は、handler の書き込み先の名前を、logbook の記録の行に残す
- (B65) worklist の口は、logbook を作った後の操作で、handler の書き込み先の名前を記録の行から引き、呼び出し元から受けない
- logbook の外に別の記録を持たないこと: 設計規則 (2) を引く

見直し条件:

- (B16): 置かない (記録の置き場の決定で、実挙動の監査が測れる量が無い)
- (B57)・(B64)・(B65): 置かない (書き込み先の名前の渡し方の決定で、実挙動の監査が測れる量が無い)

根拠と退けた案: [rationale.md](rationale.md)「記録の単位と置き場」

## 4. worklist handler の表示と受け取り

- (B17) worklist handler は、人に宛てた work item と notification を人に表示する
- (B18) worklist handler は、人がその行を確かめたか行に応えたと画面で操作したときに限り、その行に acknowledgement を書く
- (B19) worklist handler が行を人に表示することは、行を読むことにも処理することにも数えない
- (B20) worklist handler は、人が入力した言葉を逐語で行の本文にする
- (B21) worklist handler は、人が work item に応えたときに、その work item の今の行 ((B39)) に応える行を、work item の出し手に宛てて書く
- (B22) worklist handler は、notification に応える行を書かない
- どの問いにも自由な文の答えを受けること: [usecases.md](usecases.md) の (UC4-3) を引く
- 問い直しと返事を元の問いと同じ thread に並べること: [usecases.md](usecases.md) の (UC5-1) を引く。並べる順は設計規則 (3) を引く
- (B23) worklist handler は、取り消しの行が付いた work item を、答えを待つものとして出さない
- (B24) worklist handler は、人の言葉を除く文面を markdown として描く

見直し条件:

- (B17)〜(B23): 置かない (人に宛てた行の受け方の決定で、worklist の記録だけでは測れない。測れる量は使う側の仕組みが持つ)
- (B24): 置かない (読みやすさの決定で、記録から測れる量が無い)

根拠と退けた案: [rationale.md](rationale.md)「worklist handler の表示と受け取り」

## 5. work item と notification の形

- (B25) work item の種類は、問いと人に宛てた依頼の 2 つにする
- (B26) work item は、message の種類を依頼にする
- (B27) work item は、worklist handler に宛てる
- (B28) notification は、message の種類を知らせにする
- (B29) notification は、worklist handler に宛てる
- (B30) 問いは、問いを上げた作業を header に持つ
- (B31) 問いは、選択肢を 0 個以上 header に持つ
- (B32) 選択肢は、選択肢ごとに説明を持つ
- (B33) 問いは、推奨を 0 個か 1 個 header に持つ
- (B34) 人の答えは、message の種類を返答にする
- 人の答えが問いの今の行に応えること: (B21) を引く
- (B35) 選択肢を選んだ答えは、選んだ選択肢を header に持つ
- 自由な文の答えの本文を、人の言葉の逐語にすること: (B20) を引く
- (B36) 問い直しは、出し手が書く、種類を依頼にした message にする
- (B37) 問い直しは、worklist handler に宛てる
- (B38) 問い直しは、決まらなかった答えの行を header に持つ
- (B39) work item の今の行は、その work item に問い直しの行があれば最後の問い直しの行、無ければ work item の行とする
- (B40) work item と notification の本文は、markdown (見出し・箇条・引用・強調・code・link・GFM の表) として読まれる
- (B41) 文面を組み立てる出し手は、本文を markdown として読まれる前提で書く
- (B42) 文面を組み立てる出し手は、本文のうち、人が写して打つ文 (command・path など) を code span か code block に置く
- (B43) worklist は、本文に見出しや箇条の装飾を求めない
- (B44) 人の言葉 ((B20)) は、markdown として読まれず、逐語のまま素の文字で読まれる
- worklist handler が人の言葉を除く文面を markdown として描くこと: (B24) を引く
- (B45) script が写す本文 (logbook の (UC3-1)・(UC4-1)) は、元の出し手が組み立てた文面として (B41)〜(B43)・(B24) を当てる
- (B46) 図は、本文の markdown の code block で渡す
- (B47) 図の描き方は、使う側の仕組みが、使う worklist handler と組で決める
- (B48) worklist は、1 つの問いに複数の選択肢を選ぶ答えを保証しない
- (B49) 1 つの問いに複数の選択肢を選ぶ答えを受けるかは、使う側の仕組みが決める
- (B50) worklist は、複数の問いへの一括の答えを保証しない
- (B51) 複数の問いへの一括の答えを受けるかは、使う側の仕組みが決める
- 本文が markdown に沿うかを検査しないこと: logbook の (B4) を引く

見直し条件:

- (B25)〜(B39): 置かない (行の形の決定で、実挙動の監査が測れる量が無い)
- (B40)〜(B47): 置かない (読みやすさの決定で、記録から測れる量が無い)
- (B48)〜(B51): 使う側の仕組みが、複数選択か一括の答えを受けるために worklist の外に足した欄か行の種類の数 (使う側の設計 doc から数える)。2 つ目の仕組みが同じものを足したら、worklist の保証の外に置く決定を見直す

根拠と退けた案: [rationale.md](rationale.md)「work item と notification の形」

## 6. 会話と worklist の両方に出した問い

- 会話と worklist のうち先に来た答えを採ること: [usecases.md](usecases.md) の (UC1-4) を引く
- (B52) 出し手は、会話で先に答えを受けた問いの今の行に、会話で答えを受けたことを理由の本文にした取り消しの行を書く (logbook の (UC6-1))
- (B53) 出し手は、先に採った答えの後に来た、同じ問いへの答えを、問いへの答えとして採らない

見直し条件:

- (B52)・(B53): [usecases.md](usecases.md) の (UC1-4) の見直し条件を引く

根拠と退けた案: [rationale.md](rationale.md)「会話と worklist の両方に出した問い」

## 7. この repo が配る worklist handler

worklist は worklist handler の実装を持たない ((B6))。この節は、logbook の repo が使う側の 1 つとして配る handler の置き場と呼ぶ口を決める。

- (B66) logbook の repo は、herdr app の右のサイドバーに出す worklist handler (mod と layout) を `integrations/herdr/` に置く
- (B67) `integrations/herdr/` の handler は、`logbook worklist` と `logbook index` の subcommand だけを呼び、logbook の file と、使う側の仕組みの口を直に読まない
- (B68) `integrations/herdr/` の handler は、どの使う側の仕組みの work item も、仕事の label を添えて同じ形で出す
- (B69) `integrations/herdr/` の handler は、起動したときに `logbook version` の契約の版を確かめ、合わなければ書き込まずに理由を出す
- (B70) サイドバーを出す Claude Code の Stop hook は、`integrations/herdr/` に置く
- (B71) Stop hook は、session ごとに 1 回だけ、答えを待つ work item があればサイドバーを出し、出し手の session を登録しない
- (B72) logbook の binary は、`integrations/herdr/` の file を埋め込まず、置く subcommand も持たない

見直し条件:

- (B66)〜(B68)・(B70)・(B72): 置かない (置き場と呼ぶ口の決定で、実挙動の監査が測れる量が無い)
- (B69): 契約の版が合わずに handler が書き込みを止めた件数 (handler の通知の記録から数える)。月に 1 件を超えたら、handler を binary と別に配る決定 ((B72)) を見直す
- (B71): 置かない (サイドバーを出す時機の決定で、実挙動の監査が測れる量が無い)

根拠と退けた案: [rationale.md](rationale.md)「この repo が配る worklist handler」。決定した時点の記録は [decision/0002](decision/0002-worklist-in-logbook-binary-for-any-user.md)
