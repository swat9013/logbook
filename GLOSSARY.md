# 用語集

本 repo の設計 doc が使う語の正本。swat-skills (a0e881daa) の `GLOSSARY.md` から logbook と worklist の項を写し、Go の CLI に移した後の意味に合わせて直した。

**logbook**:
agent どうしが依頼・知らせ・返答を受け渡すための local の記録 (連絡帳)。書き手と終わりを共有する 1 回の仕事 (goal 1 つ・レビューの実行 1 回・子の session に任せる作業 1 つなど) ごとに 1 冊を持ち、その仕事の書き手の全員が同じ 1 冊を使う。書いた行は消さず、読まれたかと依頼が閉じたかは、後から書き足した行で決まる。送り手が宛先を 1 つ持つ **message** を行として書き、受け手が読んだ行に **acknowledgement** を書く。常駐の process を持たず、1 つの記録を複数の宛先が共有する。Go の単一 binary `logbook` の CLI だけで読み書きする。人に宛てた行と人の言葉を運ぶ行も載るが、logbook はその運びだけを受け持ち、人に見せる表現と答えの形は上に立つ **worklist** が受け持つ。
_Avoid_: mailbox (旧称。受け手ごとの箱と、出したら取り戻せない配達を連想させる), inbox (旧 dispatch v2 の escalation inbox と衝突), blackboard (宛先の無い知識の共有を指す), message queue (broker が配る仕組みを指し、取り出すと消える), Message Channel (Enterprise Integration Patterns の語。message を運ぶ経路を指し、行が残ることを言わない), Message Store (同。配達とは別に取っておく写しを指す), engagement book (予定を書く手帳を指す語として定着していて、持ち主 1 人が消して書き直すものを連想させる), 受け渡し基盤 (作語)

**worklist**:
人に宛てた問い・依頼・知らせ (**work item** と **notification**) を **worklist handler** で人に見せ、人の答えと応えを agent へ返す、AI と人のあいだの messaging の汎用の仕組み。どの仕事 (goal・設計の作業・子の session) も使え、使う側の語を持たない。**logbook** の上に立ち、運び (届いたか・逐語か・依頼が閉じたか) は logbook に任せ、本文の表現・答えの形 (選択肢か自由な文)・worklist handler との取り決めを受け持つ。語は WfMC (Workflow Management Coalition) の参照モデルから採った。agent の分野で定着した語ではない。
_Avoid_: human-in-the-loop (本書で steering の loop の型を指す), elicitation (人に答えを求めることだけを指し、人への作業の引き渡しを含まない), inbox (旧 dispatch v2 の escalation inbox と衝突), human task (WS-HumanTask の語で、work item 1 件を指し、一覧も仕組みも指さない), Agent Inbox (製品名)

**work item**:
**worklist** に載る、人の対応を待つ 1 件。人に宛てた問いと、人に宛てた依頼の 2 種で、どちらも logbook の依頼の **message** として載る。問いは本文 (markdown)・選択肢 (選択肢ごとの説明つき)・推奨・問いを上げた作業を持てて、人は選択肢を選ぶか自由な文で答える。問い直しと問い直しへの返事は、同じ work item の thread に並ぶ。WfMC の参照モデルの語。
_Avoid_: human task (WS-HumanTask の語。本書では work item を使う), タスク (Claude Code の task と紛れる), 判断待ち 単独 (goal の問いだけを指す **判断待ち (goal の)** と紛れる)

**notification**:
**worklist** に載る、人に宛てた知らせ。人の答えを待たず、人が確かめたと操作したときに **acknowledgement** が付く。logbook の知らせの **message** として載る。WS-HumanTask の語。
_Avoid_: 通知 (OS や画面が出す通知の表示と紛れる), **合図** (本文を持たず、logbook に残らない)

**worklist handler**:
**work item** と **notification** を人に見せ、人の答え・応え・確かめた操作を logbook の行にする画面。goal の dashboard と herdr app の右のサイドバーの mod はこの役に当たる。worklist はこの役が守る規則だけを持ち、画面の作りは持たない。WfMC の参照モデルの語。
_Avoid_: 人の言葉を受ける画面 (旧称), dashboard 単独 (goal の画面の 1 つを指す)

**message**:
**logbook** の 1 行。宛先を 1 つ持ち、本文は送り手が出したものと逐語で同じ。種類は依頼・知らせ・返答・取り消し。宛先を持たない **記録の行** と **閉じる行** は message でない。本文のほかに header (logbook を使う仕組みが決める欄。Enterprise Integration Patterns の Message Header) を持つ。別の message に応えるときは、応える先の id を持つ (同 Correlation Identifier)。依頼は、その依頼に応える行か、送り手が書く取り消しの行 (依頼の宛先に宛て、理由を本文に持つ) で閉じる。
_Avoid_: 通知 (本文を持たない **合図** と紛れる), メッセージ (Claude Code の SendMessage の 1 通と紛れる)

**acknowledgement**:
**logbook** の行 (**message**) を読んだ側が、読んだ時刻を記録に書くこと。行が相手に届いたかは、acknowledgement の有無で決まる。人に宛てた行では、人が画面で操作した時刻を指す。_Avoid_: 既読 (画面に表示しただけのことも指し、読んだ側が書く印と紛れる), 到達確認 (画面の表示から届いたかを推し量る確かめを指してきた), 確かめ (人の操作を名詞で呼んだ旧称。記録に何を書くかを語が示さず、**confirmation (goal の画面の)** とも紛れる。動詞の「人が確かめた」は、acknowledgement を書かせる人の操作を言うのに使う)

**合図**:
受け手を起こして **logbook** を読ませるために、相手へ直接送る、本文を持たない短い知らせ。logbook には残らず、失われても行は残る。
_Avoid_: doorbell (hardware の層の語で、agent 間の知らせと結び付きにくい), notification (**worklist** で人に宛てた知らせを指す語。本文を持つ **message** である), ping (応答を待つ疎通の確かめを指す)

**Claim Check**:
本文を **logbook** に置き、相手へは **合図** だけを送る受け渡しの形 (Enterprise Integration Patterns の語)。本 repo では、相手へ送るものに行を引く鍵を含めず、受け手は自分に宛てた **acknowledgement** の無い行をすべて読む。
_Avoid_: 参照渡し (pass-by-reference。メッセージングに限らない), Event Notification (本文を共有の記録に置くことまでは指さない)

**Idempotent Receiver**:
同じ **message** を 2 回受けても、1 回受けたときと同じ結果になる受け手 (Enterprise Integration Patterns の語)。本 repo では、受け手が行の id で見分けて、同じ行を 2 回処理しないことを指す。
_Avoid_: 冪等 (操作一般の性質に広がる), exactly-once (基盤の側の保証を指し、本 repo は約束しない)

**Dead Letter Channel**:
配達できない **message** を、宛先とは別の扱い手へ回す形 (Enterprise Integration Patterns の語)。本 repo では、行を別の記録へ移さず、**logbook** を使う仕組みが決めた扱い手が、宛先が退いた行を同じ logbook から読む。
_Avoid_: 不達 (**合図** が届かないことと紛れる), 孤児 (process の語で、行に宛先が残ることを言わない)

**Messaging Bridge**:
2 つの messaging の仕組みをつなぎ、**message** を写して運ぶ形 (Enterprise Integration Patterns の語)。本 repo では、script が別の **logbook** の行の本文を逐語で写し、運びを頼んだ役の書き込み先に行を書くことを指す。

**記録の行**:
**logbook** に、使う側の仕組みが仕事の状態を組み立てるのに要る値 (状態・契約・設定など) を残す行。宛先を持たず、**message** でない。**acknowledgement**・応える行・取り消しの行の対象にならず、受け手の読む一覧に出ない。CLI の `kind` は `record`。
_Avoid_: 自分宛ての知らせ (宛先を持つ message で、未読に出る), meta (使う側の別の表を連想させる)

**閉じる行**:
**logbook** が受け持つ仕事が終わったことを、書き手の 1 つが書く行。閉じた logbook に CLI は行を書かず、**登録の索引** を読む操作は閉じた logbook を出さない。CLI の `kind` は `close`。
_Avoid_: 削除 (行も file も消さない), archive (別の置き場へ移すことを連想させる)

**登録の索引**:
`logbook` の CLI が作った logbook の置き場を、`${XDG_STATE_HOME:-~/.local/state}/logbook/index/` に 1 冊ごとの項として持つ一覧。項は path と label だけを持ち、行を写さない。横断して読む者 (**worklist handler** など) が、置き場を知らずに開いている logbook を引くのに使う。
_Avoid_: registry 単独 (Windows の registry・package の registry と紛れる), session の登録 (dotfiles の herdr の hook が書いていた、session ごとの旧い登録)

**冪等の鍵**:
書き込みを書き直しても行を重ねないために、呼び出し元が `post`・`record`・`cancel` に渡す文字列。同じ書き手が同じ鍵で書いた行があれば、CLI は書かずに既にある行を返す。HTTP の Idempotency-Key と同じ形。
_Avoid_: dedupe key (重複を後から消すことを連想させる), 冪等 単独 (操作一般の性質に広がる)
