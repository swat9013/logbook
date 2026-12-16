# swat-skills から CLI へ移る道

swat-skills の Python 版 (`skills/knowledge/logbook/scripts/logbook.py`・`skills/knowledge/worklist/scripts/worklist.py`) と、それを library として読む仕組みが、`logbook` の CLI へ移る道と順序。どの変更も、それぞれの repo の CL で行う。本書は何をどの順に変えるかを持ち、各 repo の規則は持たない。根拠は [rationale.md](rationale.md) の「swat-skills から移る道」が持つ。

## 前提

- (M1) 後方互換を持たない。CLI は Python 版が作った file・goal の記録 (形の版 5) を読めると約束しない ([cli.md](cli.md) の (L12))
- (M2) 版 5 の goal の記録を新しい形へ写す変換を作らない
- (M3) swat-skills の goal を進める仕組みを CLI へ切り替える前に、進行中の goal を受け入れるか取り下げる。切り替えた後に版 5 の記録は読めない
- (M4) swat-skills の skill は、`logbook` の binary を host に入れる道具として前提にする ([system.md](system.md) の (B83))。skill は起動したときに `logbook version` で有無と契約の版を確かめ、無いか版が合わなければ止めて導入を案内する (swat-skills の `.claude/rules/plugin-self-contained.md` の「利用者が host に入れるしかない道具」)

見直し条件: 置かない (切り替え方の決定で、実挙動の監査が測れる量が無い)

## 順序

```text
 1 logbook repo     Go で CLI を実装し、release を出す (契約の版 1)
        │
        ▼
 2 swat-skills      logbook と worklist の skill を、logbook guide を指す形に替え、
                    logbook.py・worklist.py を消す。ready-for-agent-review を CLI に替える
        │
        ▼
 3 swat-skills      goal の記録を、記録の行だけの logbook に替える (形の版 6)。
                    goal-record.py と dashboard を CLI 経由に書き直す
        │
        ├─────────────────────────┐
        ▼                         ▼
 4 logbook repo     herdr の mod を        5 agent-home   CLAUDE.md の logbook の行を
   + dotfiles       integrations/herdr/      logbook guide を読む形に替える
                    へ移し、dotfiles から消す
```

- (M5) 2 と 3 は同じ swat-skills の release に入れる。2 だけが入ると、goal-record.py が消えた `logbook.py` を読めない
- (M6) 4 は 3 の後に行う。mod が呼ぶ `logbook worklist pending --all` が goal の対応待ちを出すのは、goal の記録が worklist の記録の行を持った後である
- (M7) 5 は 1 の後ならいつでもよい

見直し条件: 置かない (順序の決定で、実挙動の監査が測れる量が無い)

## 1. logbook repo: CLI を実装する

- (M8) [cli.md](cli.md) の subcommand を Go で実装する。仕様の一覧は swat-skills の `skills/knowledge/logbook/scripts/tests/test_logbook.py` と worklist の test を使い、本設計で変えた振る舞い (`ack` の冪等・冪等の鍵・記録の行・閉じる行・索引・条件つきの応える行・自分宛ての行) の test を足す
- (M9) 使い方の文書を binary に埋め込む ([cli.md](cli.md) の (L24)〜(L27))
- (M10) release を OS と arch ごとに出し、`go install github.com/swat9013/logbook/cmd/logbook@<tag>` でも入るようにする

## 2. swat-skills: logbook と worklist の skill・ready-for-agent-review

- (M11) logbook の skill と worklist の skill の本文を、`logbook guide logbook`・`logbook guide worklist` を読ませる入口に替える。subcommand の正本は binary に移る
- (M12) `logbook.py`・`worklist.py` と、その test を消す
- (M13) ready-for-agent-review の `post-refuter-reply.py` は `logbook post` を、`sort-refutations.py` は `logbook rows` を呼ぶ
- (M14) swat-skills の設計 doc (`docs/design/logbook/`・`docs/design/worklist/`) は、本 repo の設計 doc を引く参照に替える。記録 doc は元の path に残す (swat-skills の `.claude/rules/record-docs.md`)

## 3. swat-skills: goal の記録を記録の行に移す

[観測](observations/2026-12-16-transaction-sites-in-swat-skills.md) が数えた書き込みの箇所ごとに、次の形に替える。

- (M15) goal の記録は `logbook worklist create` で作る。出し手は `driver`・`dialog`、handler は `dashboard`、label は goal の名前にする
- (M16) `meta` の値 (形の版・issue の置き場・CL の置き場・tracker) は、`driver` の最初の記録の行の header に置く
- (M17) `driver_rows` の行 (状態・契約・証拠・issue・event・session) は、`driver` の記録の行にし、種類を header の `kind` に置く
- (M18) 取り消しの行を写しただけの event の行は書かない。event は取り消しの行から組み立てる
- (M19) Command Message を当てた状態の行と、当てなかった event の行は、どちらも header に `command_ref` を持つ。`apply-command` を起動し直したときは、`command_ref` を持つ行があれば acknowledgement だけを書く
- (M20) 人に宛てた依頼に応える 3 つの経路 (dashboard・人の画面の `human reply`・goal を進める session の `session-reply`) は、どれも応える行を `--first-reply` で書く ([system.md](system.md) の (B103))
- (M21) 答えと acknowledgement を組で書く経路は、答えを書いてから acknowledgement を書く。起動し直したときは、答えを書いた行に acknowledgement を書き直す ([system.md](system.md) の (B84))
- (M22) 自分に宛てた知らせに acknowledgement を書き足す経路は、書き足しを消す ([system.md](system.md) の (B88))
- (M23) 一括の答えと、同じ問いの読みを書く経路は、冪等の鍵を渡す ([system.md](system.md) の (B85))
- (M24) goal が受け入れ済みか取り下げになったら、`driver` が `logbook close` で閉じる ([system.md](system.md) の (B105))
- (M25) `human logbook` (session の id から記録を引く口) を消す。人の画面は索引から引く
- (M26) goal を進める session と dashboard の操作のたびに、CLI の process を起動する。dashboard の読み直しは `logbook rows` を記録 1 つにつき 1 回呼んで、状態を組み立てる

## 4. logbook repo と dotfiles: herdr の mod

- (M27) dotfiles の `dot_config/herdr-app/mods/goal-pending/` と `dot_config/herdr-app/layouts/main-goal.json` を、本 repo の `integrations/herdr/` へ移す。置き方は [worklist の system.md](../worklist/system.md)「7. この repo が配る worklist handler」
- (M28) mod は `logbook worklist pending --all` で対応待ちを読み、`logbook worklist answer`・`reply` で書く。goal の口 (`goal-record.py human`) と、session の登録 (`~/.local/state/goal-pending/sessions/`) を使わない
- (M29) dotfiles の Stop hook (`dot_claude/skills/goal-pending-pane/`) は、本 repo の `integrations/herdr/` の hook に替え、session の登録を書かない
- (M30) dotfiles は、本 repo の `integrations/herdr/` を配る側に回る (chezmoi の external で release の tag を取る)。dotfiles の ADR 0031〜0034 は dotfiles の側で Superseded にする

## 5. agent-home

- (M31) agent-home の `CLAUDE.md` の logbook の行を、swat-skills の中の path ではなく `logbook guide` を読ませる形に替える
