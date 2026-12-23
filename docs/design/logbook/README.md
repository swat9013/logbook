# logbook の設計

> 開発を終えた。使う側が移り終えたら archive する ([決定 0007](decision/0007-retire-logbook.md))。新しい利用者は使い始めない。swat-skills・dotfiles・agent-home は、移り終えるまで今の手順で使う。

agent どうし (session どうし・親と subagent) が、依頼・知らせ・返答を受け渡す仕組みが、何を約束するかの設計。仕組みの形は、書き手と終わりを共有する 1 回の仕事ごとに 1 冊を持ち、その仕事の書き手の全員が同じ 1 冊を使う連絡帳 (logbook) である。行は宛先を 1 つ持ち、書いた行は消さず、読まれたかと依頼が閉じたかは、後から書き足した行で決まる ([usecases.md](usecases.md) の (UC1-1)、設計規則 (9)・(11)、[system.md](system.md) の (B25)・(B72))。目的 → システム関連図 → ユースケース → ドメインモデル図の順で作った。

logbook は Go の単一の binary `logbook` の CLI として配り、使う側の仕組みは subcommand だけを通して読み書きする。使い方の文書は binary に埋め込まれ、`logbook guide` で出る。swat-skills を読み込んでいない agent (agent-home の session・pstack・Codex) も、binary 1 つで同じ保証を受ける ([system.md](system.md) の (B75)〜(B83))。CLI の契約 (subcommand・JSON の出力・exit code) の正本は [cli.md](cli.md)、swat-skills の Python 版から移る道は [migration.md](migration.md) が持つ。

受け渡しを使う仕組み (goal を進める仕組み・レビュー・子の session との受け渡し) の約束は、それぞれの設計 doc が持つ。本設計はその下に立ち、使う側が何を message にするかは決めない ([system.md](system.md) の (B3))。人との通信は、本設計の上に立つ [worklist の設計 doc](../worklist/README.md) が持つ ([system.md](system.md) の (B73)・(B74))。

## 目的

目的は、agent どうしの受け渡しが届かなかったり形が変わったりして、人が手で運び直すことが無い状態を作ること。この状態を、次の表の体験 1・2 に分けて書く。

| # | 誰の | 体験 | 特性 |
|---|---|---|---|
| 1 | 直接使う人 (開発者) | agent どうしの依頼・知らせ・返答が届かなかったり形が変わったりして、自分が手で運び直すことが無い | 受容性 (トラストワージネス) |
| 2 | 保守する人 (受け渡しを足す・直す人) | 受け渡しを足す・直すとき、届く保証を経路ごとに書き直さずに済む | 便益性 (ユーザビリティの効率) |
| 3 | 直接使う人 (開発者) | swat-skills を読み込んでいない agent との受け渡しにも、同じ保証の logbook を、binary を 1 つ入れるだけで使える | 便益性 (ユーザビリティの効果) |

体験が食い違ったときの優先順位は次のとおり。

- (O1) 体験 1 と体験 2 が食い違ったら、体験 1 を優先する (保証を削って仕組みを簡素にしない)
- (O2) 体験 1 と体験 3 が食い違ったら、体験 1 を優先する (呼び出しやすさのために、確かめと書き込みを呼び出し元へ分けない)

体験を支える保証は次のとおり。

- (P1) 体験 1 を支える: 送り手は、message が受け手に届いたかを、logbook から確かめられる (設計規則 (1)、[usecases.md](usecases.md) の (UC2-2)・(UC2-M1))
- (P2) 体験 1 を支える: 受け手が読む本文は、送り手が出した本文と逐語で同じである。書けない送り手の返答は、伏せる処理が知る形の文字列 (秘密でない値も、その形に当たれば伏せる) を伏せたうえでの逐語とする ([usecases.md](usecases.md) の (UC3-1)) (設計規則 (7)・(9)、[usecases.md](usecases.md) の (G4))
- (P3) 体験 1 を支える: 合図が失われても、重ねて届いても、受け手が処理する message は 1 つである (設計規則 (2)、[usecases.md](usecases.md) の (UC2-3))
- (P4) 体験 2 を支える: (P1)〜(P3)・(P5) は、受け渡しの経路によらず、同じ設計規則で成り立つ (設計規則 (1)・(2))
- (P5) 体験 1 を支える: 依頼を読んだ受け手の実行が消えても、宛先が退いても、応える行も取り消しの行も無い依頼を logbook から組み立てられる (設計規則 (11)・(12))
- (P6) 体験 1 を支える: 書き手をまたぐ確かめ (1 つの依頼に応える行は 1 つまで、など) は、並んで書く書き手があっても破れない (設計規則 (14))
- (P7) 体験 1 を支える: 書けたかが分からないまま終わった書き込みを書き直しても、行は重ならない ([usecases.md](usecases.md) の (G8))
- (P8) 体験 3 を支える: (P1)〜(P7) は、binary 1 つと、それに埋め込んだ使い方の文書だけで成り立ち、呼び出す agent が読み込んだ plugin によらない ([system.md](system.md) の (B75)〜(B78)・(B108))

見直し条件: 置かない (体験と優先順位と保証の置き方の決定で、実挙動の監査が測れる量が無い)

根拠と退けた案: [rationale.md](rationale.md)「目的」

## 記述規約

- 担い手の名指しは [`docs/design/README.md`](../README.md) に従う
- 目的・判断基準・番号・根拠と退けた案の置き場・日付つきの観測の置き場は、設計 skill (swat-skills の sud-design) の `references/artifacts.md` の「目的」「判断基準」「番号」「rationale.md」「observations/」に従う
- ユースケースは手段を書かず、アクター・事前条件・成功保証・最低保証の 4 欄で定義する (swat-skills の plugin の設計 doc と同じ様式)
- [cli.md](cli.md) の契約の規則は `(L<n>)`、[migration.md](migration.md) の移る道の規則は `(M<n>)` の番号を振る。一意にする範囲はそれぞれの file
- ユースケースの最低保証は 1 行に 1 つ書き、`(UC<ユースケースの番号>-M<n>)` の番号を振る。一意にする範囲は設計 doc
- 用語の正本は repo 直下の [`GLOSSARY.md`](../../../GLOSSARY.md)。logbook・message・acknowledgement・合図・記録の行・閉じる行・登録の索引・冪等の鍵・Claim Check・Idempotent Receiver・Dead Letter Channel・Messaging Bridge は同書に項がある
- [decision/](decision/) の 0001・0002 と [observations/](observations/) の 2026-11-29・2026-12-02 の file は、swat-skills (a0e881daa) の `docs/design/logbook/` から写した記録 doc で、書き換えない。その中の `../../goal/`・`../goal/`・`../../swat-skills/` の link は、swat-skills の `docs/design/` の下を指す

## 省略の宣言

- 状態遷移図 (statechart.puml) は置かない。message が持つ変化は、acknowledgement が付くことと、応える行か取り消しの行が付くことの 2 つで、互いに独立している。どちらもドメインモデル図の多重度で表せる。logbook の変化は閉じる行が付くことの 1 つで、これも多重度 (0..1) で表せる

## 索引

| file | 中身 |
|---|---|
| 本書 | 目的・設計規則と検査・検証シナリオ |
| [system.md](system.md) | 境界・相手ごとの接続 (CLI と配り方)・解こうとしている構造課題・logbook に載せる受け渡し・配達の保証 (冪等)・行の書き手・logbook の単位と置き場 (登録の索引)・message の形 (記録の行)・依頼の決着と宛先が退いた行 (条件つきの応える行)・logbook の終わり |
| [cli.md](cli.md) | CLI の契約: subcommand・引数・stdout の JSON・exit code・stderr の理由の形・埋め込む使い方の文書。system.md の (B77) の正本 |
| [migration.md](migration.md) | swat-skills の Python 版と、それを使う仕組みが CLI へ移る道と順序 |
| [usecases.md](usecases.md) | アクター・ユースケース (事前条件・成功保証・最低保証)・共通の保証 |
| [domain.puml](domain.puml) / [domain.svg](domain.svg) | entity・多重度 |
| [rationale.md](rationale.md) | 目的・設計規則・system.md の各節の決定の根拠と退けた案。決定を変えるときに読む |
| [observations/](observations/) | 根拠が引く日付つきの観測の記録 |
| [decision/](decision/) | 設計局所の決定記録。決定した時点の記録で、覆した経緯を辿るときに読む |

## ドメインモデル図

[![logbook のドメインモデル図](domain.svg)](domain.svg)

正本は `domain.puml` で、`domain.svg` は描画結果 (生成物)。直すのは source 側で、直したら描き直す。

## 設計規則と検査

| 設計規則 | 持つ entity | 本文 | 検査 |
| --- | --- | --- | --- |
| (1) | logbook | 受け手が逐語で使う message と、送り手が届いたかを確かめる message は、 logbook の行を正本にする | レビュー (何を行にするかは、使う側の手順の文面の意味で決まる) |
| (2) | logbook | 相手へ直接送るのは合図だけにする | レビュー (何を相手へ送るかは実行時に決まる) |
| (7) | message | 行の本文を書くのは、送り手自身か、 送り手の出力を host の記録か別の logbook の行から写す script に限る | レビュー (誰が本文を書くかは、使う側の手順の文面の意味で決まる) |
| (9) | message | logbook の寿命の間は、行を消さない | レビュー (行の書き込みは実行時のもので、本 repo の検査は届かない) |
| (11) | message | 依頼の行は、その依頼に応える行か、 送り手が書く取り消しの行で閉じる | レビュー (応える行と取り消しの行を書くかは実行時の処理で、本 repo の検査は届かない) |
| (12) | message | message が別の message に応えるときは、応える先の id を message に持つ | レビュー (行の書き込みは実行時のもので、本 repo の検査は届かない) |
| (13) | logbook | logbook の file は、書き込み先のほかの表を持たない | Go の test (`create` が作る表と、ほかの表を持つ file を開く操作が拒むことを確かめる。`cmd/logbook/logbook_test.go` の `TestFileThatIsNotALogbookIsNotRead`) |
| (14) | logbook | 確かめてから書く操作は、確かめと書き込みを CLI の 1 つの書き込みの transaction で行う | Go の test (並んで走る 2 つの process が同じ条件で書き、片方だけが通ることを確かめる。`cmd/logbook/logbook_test.go` の `TestConcurrentFirstRepliesLetOnlyOneThrough`) |

(3)〜(6)・(8)・(10) は欠番 ([rationale.md](rationale.md)「設計規則」)。

見直し条件:

- (1)・(2): 行が書かれてから 10 分を超えて、acknowledgement も応える行も持たなかった件数 (logbook から数える。人に代わって行を読む役に宛てた行は数えない)。logbook を使う仕組みの実行 1 回あたり 1 件を超えたら、行を合図で読ませる経路を見直す
- (9)・(12): 置かない (行の形と受け手の作りの決定で、実挙動の監査が測れる量が無い)
- (11): logbook の寿命の終わりまで応える行も取り消しの行も持たなかった依頼の件数 (logbook から数える)。logbook を使う仕組みの実行 1 回あたり 1 件を超えたら、依頼を応える行か取り消しの行で閉じる決定を見直す
- (7): 置かない (本文が逐語で保たれたかは、送り手の出力と行を人が照らさないと決まらず、実行の記録から数えられない)
- (13): 置かない (記録の置き方の決定で、実挙動の監査が測れる量が無い)
- (14): 条件で拒まれた書き込みの件数 (使う側の仕組みの実行の記録から数える)。使う側の仕組みの実行 10 回で 0 件が 3 か月続いたら、条件を CLI に持たせる決定を見直す (競合が起きないなら、条件は使う側の確かめで足りる)

根拠と退けた案: [rationale.md](rationale.md)「設計規則」

## 検証シナリオ

**S1. 依頼が、合図を失っても届き、重ねて届いても 1 回だけ処理される**

前提: logbook `LB1` がある。書き手は送り手 `A` と受け手 `B` の 2 つで、書き込み先は書き手ごとに分かれている。

1. `A` が、`B` に宛てた依頼の行 `M1` を自分の書き込み先に書き、`B` へ合図を送る (設計規則 (1)・(2)、[usecases.md](usecases.md) の (UC1-1))。合図は届かない
2. `A` が `M1` の acknowledgement を確かめる。付いていないので、合図だけを送り直す。`M1` は書き直さない ([system.md](system.md) の (B15)、[usecases.md](usecases.md) の (UC1-M1))
3. `B` が合図で起き、自分に宛てた行のうち acknowledgement の無い `M1` を読み、`M1` に acknowledgement `K1` を自分の書き込み先に書く ([usecases.md](usecases.md) の (UC2-1)・(UC2-2)・(G2))
4. 遅れていた 1 回目の合図が `B` に届く。`B` が読むと、自分に宛てた acknowledgement の無い行は無い。`M1` を 2 回処理しない ([usecases.md](usecases.md) の (UC2-3))
5. `A` が `K1` を見て、`M1` が届いたと確かめる

**S2. 書けない送り手の返答が、伏せ字のうえで逐語で受け手に渡る**

前提: logbook `LB2` がある。送り手 `R` は読み取り専用で、logbook に書けない。受け手 `P` は `R` を起こした親である。

1. `R` が作業を終え、返答を返して終わる。返答は host の実行の記録に残る
2. script が、`R` の実行の記録から最後の返答を写し、`P` に宛てた行 `M2` として、`R` の出力のための書き込み先に書く (設計規則 (7)、[usecases.md](usecases.md) の (UC3-1)・(G2))。`P` は返答を打ち直さない
3. `P` が `M2` を読み、acknowledgement `K2` を書く。`P` が読む本文は、`R` が出した返答と、伏せる処理が知る形の文字列を伏せたうえで逐語で同じである
4. `P` は、`M2` の本文を、自分の入口で形に照らして検査する (logbook は本文の形を検査しない。[system.md](system.md) の (B4))。形が崩れていれば受け取らず、`M2` はそのまま残る (設計規則 (9))

**S3. 全員への知らせが、宛先ごとの行になる**

前提: logbook `LB3` がある。送り手 `L` が、受け手 `C1`・`C2` に同じ知らせを届ける。

1. `L` が、`C1` に宛てた行 `M3` と、`C2` に宛てた行 `M4` を書く ([usecases.md](usecases.md) の (UC1-1))。それぞれに合図を送る
2. `C1` が `M3` を読んで `K3` を書く。`C2` はまだ読まず、`M4` に acknowledgement は付かない ([usecases.md](usecases.md) の (UC2-M1))
3. `L` が確かめると、`M3` には acknowledgement があり、`M4` には無い。`L` は `C2` にだけ合図を送り直す

**S4. 依頼を読んだ実行が消えても、起動し直した受け手が依頼を果たす**

前提: logbook `LB4` がある。書き手は送り手 `A` と受け手 `B` の 2 つである。

1. `A` が、`B` に宛てた依頼の行 `M5` を書く。`B` の実行 `B#1` が `M5` を読み、acknowledgement `K5` を書く
2. `B#1` が、`M5` を果たす前に終わる。`M5` には `K5` があり、応える行は無い
3. `B` の名前で実行 `B#2` が起動する。`B#2` は、`B` に宛てた依頼のうち応える行の無い `M5` を、`K5` があっても読む ([usecases.md](usecases.md) の (UC2-5))。`M5` には `K5` が既にあるので、`B#2` は acknowledgement を書かない
4. `B#2` が `M5` を果たし、`M5` に応える返答の行 `M6` を `A` に宛てて書く (設計規則 (11)・(12)、[usecases.md](usecases.md) の (UC2-4))。`M5` は閉じる
5. `B` の名前で実行 `B#3` が起動する。`M5` は応える行を持つので、`B#3` は `M5` を読まない

**S5. 宛先が退いた依頼を、扱い手が扱う**

前提: logbook `LB5` がある。書き手は `A`・`B`・`H` の 3 つである。使う側の仕組みは、`H` を宛先が退いた行の扱い手に決めている。

1. `A` が、`B` に宛てた依頼の行 `M7` を書く。`B` は `M7` を読まないまま退く (使う側の仕組みが、`B` を起動し直さないと決める)
2. `H` が、`B` に宛てた、acknowledgement も応える行も無い `M7` を読む ([usecases.md](usecases.md) の (UC5-1))。`H` は `M7` に acknowledgement を書かない ([usecases.md](usecases.md) の (UC5-M1))
3. `H` が `M7` を扱い、`M7` に応える返答の行 `M8` を `A` に宛てて書く ([usecases.md](usecases.md) の (UC5-2))。`M7` は閉じる
4. `H` が次に確かめると、`M7` は応える行を持つ。`H` は `M7` を 2 回扱わない
5. `A` が `M7` の acknowledgement を確かめる。付いていないので、`M7` を届いたものとして扱わない。`M7` には応える行 `M8` があるので、`A` は合図を送り直さない ([system.md](system.md) の (B15))。`A` は `M8` を読み、用件の行き先を知る

**S6. 別の logbook の行が、script で逐語のまま運ばれる**

前提: logbook `LB6` に、送り手 `D` が `P` に宛てた行 `M9` がある。別の仕事の logbook `LB7` がある。`LB7` の書き手は `P` と `C` の 2 つである。

1. `P` が `M9` を読み、acknowledgement を書く
2. `P` が、`M9` の本文を `LB7` の `C` に宛てて運ぶために、script を自分の書き込みの手段として起動する。script は `M9` の本文を写し、`LB7` の `P` の書き込み先に行 `M10` を書く (設計規則 (7)、[usecases.md](usecases.md) の (UC4-1)・(UC4-2))。`P` の書き込み先に書く役は `P` のままである ([usecases.md](usecases.md) の (G2))。`P` は本文を打ち直さない
3. `C` が `M10` を読む。`M10` の本文は、`M9` の本文と逐語で同じである

**S7. 待つ理由の無くなった依頼を、送り手が取り消す**

前提: logbook `LB8` がある。書き手は送り手 `A` と受け手 `B` の 2 つである。

1. `A` が、`B` に宛てた依頼の行 `M11` を書く。`B` はまだ `M11` を果たしていない
2. `A` の側で、`M11` を待つ理由が無くなる。`A` が、`M11` を取り消す行 `X1` を、理由を本文にして `B` に宛てて書く (設計規則 (11)、[usecases.md](usecases.md) の (UC6-1)〜(UC6-3))。`M11` は閉じる
3. `B` が `X1` を読み、acknowledgement を書く。`B` は `M11` を果たさない ([usecases.md](usecases.md) の (UC2-M4))
4. `B` の名前で実行 `B#2` が起動する。`M11` は取り消しの行を持つので、`B#2` は応える行の無い依頼として `M11` を読まない ([usecases.md](usecases.md) の (UC6-4))
5. `A` が `M11` をもう一度取り消そうとしても、取り消しの行は増えない ([usecases.md](usecases.md) の (UC6-M2))

**S8. 並んで応える 2 つの書き手のうち、1 つだけが依頼を閉じる**

前提: logbook `LB9` がある。書き手 `A` が、人に宛てた依頼の行 `M12` を、worklist handler の書き手 `H` に宛てて書いている。`A` も、人が会話で言った応えを `M12` に応える行として書ける。

1. 人が画面で応え、同じころ会話でも応える。`H` と `A` が、`M12` に応える行を、応える行が既にあれば拒む条件を付けて書く ([system.md](system.md) の (B103))
2. CLI は、2 つの書き込みを順に transaction に通す (設計規則 (14)、[system.md](system.md) の (B104))。先の `H` の行 `M13` が書け、後の `A` の書き込みは応える行が既にあるので拒まれる ([usecases.md](usecases.md) の (UC2-M5))
3. `A` は拒まれた理由を読み、`M13` を `M12` への応えとして読む。`M12` に応える行は `M13` の 1 つである

**S9. 書けたかが分からない書き込みを書き直しても、行は重ならない**

前提: logbook `LB10` がある。書き手は `A`・`B` の 2 つである。

1. `A` が、鍵 `k1` を付けて `B` に宛てた依頼 `M14` を書く ([system.md](system.md) の (B85))。CLI は書き終えたが、`A` の process が出力を読む前に止まる
2. 起動し直した `A` が、同じ鍵 `k1` と同じ本文で書き直す。CLI は行を書かず、`M14` の番号を返す ([system.md](system.md) の (B86)、[usecases.md](usecases.md) の (G8))
3. `B` が `M14` を読み、acknowledgement を書く。`B` の process が止まり、起動し直した `B` がもう一度 acknowledgement を書く。CLI は行を増やさずに成功を返す ([system.md](system.md) の (B84))

**S10. 仕事の記録を残し、閉じた logbook が横断の一覧から外れる**

前提: 仕事の持ち主 `O` が、logbook `LB11` を label `issue-42` で作る。CLI は `LB11` を登録の索引に載せる ([system.md](system.md) の (B91))。

1. `O` が、仕事の状態を header に持つ記録の行 `R1` を書く ([usecases.md](usecases.md) の (UC7-1))。`R1` は宛先を持たず、どの受け手の `unread` にも出ない ([system.md](system.md) の (B99)・(B102))
2. 横断して読む者 `W` が索引を読む。`LB11` の path と label `issue-42` が出る ([usecases.md](usecases.md) の (UC9-1))
3. `O` が仕事を終え、閉じる行を書く ([usecases.md](usecases.md) の (UC8-1))。`W` が次に索引を読むと、`LB11` は出ない ([system.md](system.md) の (B95))
4. 遅れて動いた書き手が `LB11` に行を書こうとする。CLI は拒む ([system.md](system.md) の (B106))。`R1` と閉じる前の行は残る

検証の結論: S1〜S10 はドメインモデル図で矛盾なく表現できる。行 1 つに acknowledgement は 0..1 で、どの手順も 2 つ目を要しない (S1 の 4、S3 の 2、S4 の 3、S5 の 2)。合図は logbook に残らないので、失われても重ねて届いても、行の数は変わらない (S1 の 2・4)。message 1 つが応える先は 0..1 で、依頼が閉じたかは、その依頼に応える行か取り消しの行があるかで決まる (S4 の 2・4、S5 の 3、S7 の 2)。依頼 1 つを取り消す行は 0..1 である (S7 の 5)。logbook をまたぐ行は、先の logbook の新しい行になり、元の行は変わらない (S6 の 2)。条件つきの応える行は、確かめと書き込みが 1 つの transaction なので、依頼 1 つに応える行を 2 つにしない (S8 の 2)。同じ鍵の書き直しと acknowledgement の書き直しは、行の数を変えない (S9 の 2・3)。記録の行は宛先を持たないので受け手の一覧に出ず、logbook に閉じる行は 0..1 で、閉じた後に行は増えない (S10 の 1・4)。
