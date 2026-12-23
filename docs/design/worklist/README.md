# worklist の設計

> 開発を終えた。使う側が移り終えたら archive する ([決定 0007](../logbook/decision/0007-retire-logbook.md))。新しい利用者は使い始めない。swat-skills・dotfiles・agent-home は、移り終えるまで今の手順で使う。

agent が人に宛てた問い・依頼・知らせを人に見せ、人の答えと応えを agent へ返す、AI と人のあいだの messaging の汎用の仕組みが、何を約束するかの設計。仕組みの名前は worklist で、人の対応を待つ 1 件を work item、人に宛てた知らせを notification、それを人に見せる画面を worklist handler と呼ぶ。目的 → システム関連図 → ユースケース → ドメインモデル図の順で作った。

worklist は [logbook の設計 doc](../logbook/README.md) の上に立つ。work item・notification・人の答えと応えは logbook の message として運ばれ、届いたか・逐語か・依頼が閉じたかの保証は logbook が持つ ([system.md](system.md) の (B4))。worklist が持つのは、本文の表現・答えの形・worklist handler との取り決めである ([system.md](system.md) の (B1)・(B6))。何を人に問い・頼み・知らせるかは、worklist を使う側の仕組み (goal を進める仕組み・設計を詰める作業・子の session に作業を任せる親の session) が決め、worklist はどの使う側の語も持たない ([system.md](system.md) の (B3)・(B60))。worklist の口は logbook の binary の `logbook worklist` の subcommand で、契約の正本は [logbook の cli.md](../logbook/cli.md) が持つ ([system.md](system.md) の (B54)・(B63))。

## 目的

目的は、agent が人に問い・頼み・知らせたことを、人が会話の画面の外でも見落とさずに受け取り、表現を崩さずに読み、選択肢か自分の言葉で答えられる状態を作ること。この状態を、次の表の体験 1〜4 に分けて書く。

| # | 誰の | 体験 | 特性 |
|---|---|---|---|
| 1 | 直接使う人 (開発者) | agent の問い・依頼・知らせを、会話の画面が流れた後も、端末を離れて戻った後も、worklist handler で見つけて答えられる | 便益性 (ユーザビリティの効果) |
| 2 | 直接使う人 (開発者) | 問いを、本文の見出し・箇条・code・図が崩れない形で読み、選択肢の説明と推奨を見比べて、選ぶか自分の言葉で答えられる | 便益性 (ユーザビリティの効率) |
| 3 | 保守する人 (人との受け渡しを足す・直す人) | 人に問う仕組みを足すとき、表現と答えの形と画面との取り決めを、仕組みごとに書き直さずに済む | 便益性 (ユーザビリティの効率) |
| 4 | 直接使う人 (開発者) | どの仕事 (goal・設計の作業・子の session) から来た問い・依頼・知らせも、1 つの worklist handler でまとめて見つけて答えられる | 便益性 (ユーザビリティの効果) |

体験が食い違ったときの優先順位は次のとおり。

- (O1) 体験 1・2・4 と体験 3 が食い違ったら、体験 1・2・4 を優先する (人の受け取りと答えやすさを削って仕組みを簡素にしない)

体験を支える保証は次のとおり。

- (P1) 体験 1 を支える: 人に宛てた行は、届いたか・逐語か・依頼が閉じたかを、logbook の保証 ([logbook の README](../logbook/README.md)「目的」の (P1)〜(P5)) で持つ ([system.md](system.md) の (B4))
- (P2) 体験 2 を支える: 問いは、本文 (markdown)・選択肢 (選択肢ごとの説明つき)・推奨・問いを上げた作業を持てる ([system.md](system.md) の (B30)〜(B33)・(B40))
- (P3) 体験 2 を支える: 人は、どの問いにも、選択肢を選ぶか自由な文で答えられる ([usecases.md](usecases.md) の (UC4-3))
- (P4) 体験 2 を支える: 問い直しと問い直しへの返事は、問いと同じ thread に並ぶ ([usecases.md](usecases.md) の (UC5-1)、設計規則 (3))
- (P5) 体験 3 を支える: (P2)〜(P4) は、worklist を使う仕組みによらず、同じ規則で成り立つ (設計規則 (1)・(2))
- (P6) 体験 4 を支える: worklist handler は、登録の索引に載った開いている logbook のすべてから、答えを待つ work item を仕事の label を添えて引ける ([system.md](system.md) の (B61)・(B62)、[usecases.md](usecases.md) の UC6)

見直し条件: 置かない (体験と優先順位と保証の置き方の決定で、実挙動の監査が測れる量が無い)

根拠と退けた案: [rationale.md](rationale.md)「目的」

## 記述規約

- 担い手の名指しは [`docs/design/README.md`](../README.md) に従う
- 目的・判断基準・番号・根拠と退けた案の置き場・日付つきの観測の置き場は、設計 skill (swat-skills の sud-design) の `references/artifacts.md` の「目的」「判断基準」「番号」「rationale.md」「observations/」に従う
- ユースケースは手段を書かず、アクター・事前条件・成功保証・最低保証の 4 欄で定義する ([logbook の設計 doc](../logbook/README.md) と同じ様式)
- ユースケースの最低保証は 1 行に 1 つ書き、`(UC<ユースケースの番号>-M<n>)` の番号を振る。一意にする範囲は設計 doc
- logbook の規則を引くときは「logbook の (B<n>)」のように設計 doc の名前を添え、本設計の規則と番号を分ける
- rationale.md は、ユースケースの成功保証・最低保証と共通の保証の根拠を、1 つの見出し「ユースケース」にまとめる
- [decision/0001](decision/0001-worklist-over-logbook.md) は swat-skills (a0e881daa) の `docs/design/worklist/` から写した記録 doc で、書き換えない。その中の `../../swat-skills/` の link は swat-skills の `docs/design/` の下を指す
- 用語の正本は repo 直下の [`GLOSSARY.md`](../../../GLOSSARY.md)。worklist・work item・notification・worklist handler・logbook・message・acknowledgement は同書に項がある

## 省略の宣言

- 状態遷移図 (statechart.puml) は置かない。work item が閉じたかは、logbook の依頼の決着 (応える行か取り消しの行) で決まり、worklist は状態を足さない

## 索引

| file | 中身 |
|---|---|
| 本書 | 目的・設計規則と検査・検証シナリオ |
| [system.md](system.md) | 境界・相手ごとの接続 (口の置き場と横断の読み込み)・記録の単位と置き場・worklist handler の表示と受け取り・work item と notification の形・会話と worklist の両方に出した問い・この repo が配る worklist handler |
| [usecases.md](usecases.md) | アクター・ユースケース (事前条件・成功保証・最低保証)・共通の保証 |
| [domain.puml](domain.puml) / [domain.svg](domain.svg) | entity・多重度 |
| [rationale.md](rationale.md) | 目的・設計規則・system.md の各節・ユースケースの決定の根拠と退けた案。決定を変えるときに読む |
| [decision/](decision/) | 設計局所の決定記録。決定した時点の記録で、覆した経緯を辿るときに読む |

## ドメインモデル図

[![worklist のドメインモデル図](domain.svg)](domain.svg)

正本は `domain.puml` で、`domain.svg` は描画結果 (生成物)。直すのは source 側で、直したら描き直す。

## 設計規則と検査

| 設計規則 | 持つ entity | 本文 | 検査 |
| --- | --- | --- | --- |
| (1) | work item | work item・notification・人の答えと応え・問い直しは、logbook の message として書く | レビュー (何を行にするかは、使う側の手順の文面の意味で決まる) |
| (2) | work item | worklist は、logbook の外に別の記録を持たない | レビュー (記録の置き場は使う側の手順の文面で決まり、本 repo の検査は届かない) |
| (3) | work item | 問いの thread の順は、応える先と、問い直しが header に持つ決まらなかった答えの連なりで決め、書いた時刻で比べない | レビュー (並べ方は worklist handler の実装で決まり、本 repo の検査は届かない) |

見直し条件:

- (1)・(2): 置かない (記録の置き場の決定で、実挙動の監査が測れる量が無い)
- (3): 置かない (並べ方の決定で、実挙動の監査が測れる量が無い)

根拠と退けた案: [rationale.md](rationale.md)「設計規則」

## 検証シナリオ

**S1. 会話と worklist の両方に出した問いに、worklist から先に答えが来る**

前提: 出し手 `A` が、1 回の仕事の logbook `LB1` を持つ。`A` は人と会話している。

1. `A` が問い `Q1` を、本文・選択肢 2 つ (それぞれ説明つき)・推奨・問いを上げた作業を持つ work item として、worklist handler に宛てて書く (設計規則 (1)、[system.md](system.md) の (B26)・(B27)・(B30)〜(B33))。同じ設問を会話にも示し、logbook の見張りで答えを待つ ([system.md](system.md) の (B12))
2. 人は端末を離れ、会話の画面は流れる。戻った人が worklist handler で `Q1` を見つける ([usecases.md](usecases.md) の (UC4-1))。worklist handler は `Q1` を表示しただけでは acknowledgement を書かない ([system.md](system.md) の (B19))
3. 人が、選択肢に無い自分の言葉で答える ([usecases.md](usecases.md) の (UC4-3))。worklist handler が、人の言葉を逐語で本文にした答え `A1` を、`Q1` に応える行として `A` に宛てて書き、`Q1` に acknowledgement を書く ([system.md](system.md) の (B18)・(B20)・(B21))
4. `A` が見張りで `A1` を受ける。会話の答えより先に来たので、`A1` を採る ([usecases.md](usecases.md) の (UC1-4))。後から会話で同じ設問に答えが来ても、`Q1` への答えとして採らない ([system.md](system.md) の (B53))

**S2. 会話で先に答えが来た問いを、出し手が閉じる**

前提: S1 の 1 と同じ。

1. 人が会話で `Q1` に答える。`A` は会話の答えを採る ([usecases.md](usecases.md) の (UC1-4))
2. `A` が、会話で答えを受けたことを理由の本文にした取り消しの行を、`Q1` に書く ([system.md](system.md) の (B52)、logbook の (UC6-1))
3. worklist handler は、取り消しの行が付いた `Q1` を、答えを待つものとして出さない ([system.md](system.md) の (B23))
4. 行き違いに、人が worklist handler で `Q1` に答えると、CLI が `already_canceled` で拒み、答えは書かれない ([logbook の cli.md](../logbook/cli.md) の (L40))。worklist handler は、`Q1` が取り消されたことを人に示す

**S3. 決まらなかった答えを問い直し、同じ thread で決まる**

前提: logbook `LB3` に、出し手 `A` の問い `Q3` と、人の答え `A3` がある。

1. `A` が `A3` から答えを決められず、問い直しの行 `Q3a` を、`A3` を header に持つ依頼として worklist handler に宛てて書く ([system.md](system.md) の (B36)〜(B38))
2. worklist handler は、`Q3`・`A3`・`Q3a` を、応える先と header の連なりの順に 1 つの thread として表示する (設計規則 (3)、[usecases.md](usecases.md) の (UC5-1))
3. 人が `Q3a` に返事をする。worklist handler が、返事を `Q3a` に応える行 `A3a` として書く ([system.md](system.md) の (B21))
4. `A` は、`Q3` への答えを `A3a` で決め、`A3` を答えとして渡さない ([usecases.md](usecases.md) の (UC5-2)・(UC5-M1))

**S4. 人に宛てた依頼と notification を、人が確かめる**

前提: logbook `LB4` がある。出し手 `A` が、人に宛てた依頼 `R4` と notification `N4` を書いている ([system.md](system.md) の (B26)〜(B29))。

1. worklist handler が `R4` と `N4` を人に表示する ([system.md](system.md) の (B17))。`A` は worklist handler へ合図を送らず、acknowledgement が付かなくても合図を送り直さない ([system.md](system.md) の (B14)・(B15))
2. 人が `N4` を確かめたと操作する。worklist handler が `N4` に acknowledgement を書き、応える行は書かない ([system.md](system.md) の (B18)・(B22))
3. 人が作業を済ませ、`R4` に応える。worklist handler が、人の言葉を逐語で本文にした応える行を `A` に宛てて書く ([system.md](system.md) の (B20)・(B21))。`R4` は閉じる (logbook の設計規則 (11))

**S5. 2 つの仕事の問いを、1 つの worklist handler で答える**

前提: 出し手 `A` が logbook `LB5` を label `goal-7` で、出し手 `C` が logbook `LB6` を label `design-grill` で、どちらも `logbook worklist create` で作った。どちらも登録の索引に載る (logbook の (B91))。

1. `A` が `LB5` に問い `Q5` を、`C` が `LB6` に人に宛てた依頼 `R6` を書く (設計規則 (1))
2. worklist handler が、索引の開いている logbook を横断して読む ([system.md](system.md) の (B61))。`Q5` は `goal-7` の、`R6` は `design-grill` の label を添えて並ぶ ([system.md](system.md) の (B62)、[usecases.md](usecases.md) の (UC6-1)・(UC6-2))
3. 人が `Q5` に答える。worklist handler は、`LB5` の記録の行から handler の書き込み先の名前を引き、答えの行を書く ([system.md](system.md) の (B65))
4. `A` が仕事を終えて `LB5` を閉じる (logbook の (B105))。worklist handler が次に読むと、`LB5` の work item は出ない ([usecases.md](usecases.md) の (UC6-M1))。`R6` は出続ける

検証の結論: S1〜S5 はドメインモデル図で矛盾なく表現できる。work item・notification・答え・問い直しはどれも logbook の message で (設計規則 (1)・(2))、問い 1 つに付く答えは、問いの今の行ごとに応える行で決まる (S1 の 3、S3 の 3)。会話で決まった問いは、出し手が取り消しの行で閉じるので、記録から組み立てられる (S2 の 2)。thread の順は応える先と header の連なりで決まり、書き手をまたぐ時刻を使わない (S3 の 2)。 仕事をまたぐ一覧は索引の項と logbook の label から組み立てられ、handler の書き込み先の名前は logbook の記録の行から引ける (S5 の 2・3)。
