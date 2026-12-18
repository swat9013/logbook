# worklist

コマンド一覧は `logbook worklist -h`・`logbook worklist --help`・`logbook help worklist` で表示する。個別の構文と例は `logbook help worklist <command>` または `logbook worklist <command> --help` で表示する。

人に宛てた問いと依頼 (work item)、人に宛てた知らせ (notification) を logbook の行として積み、人は worklist handler (問いと依頼を表示し、人の答えと応えを行にして返す画面) で答える。会話の画面が流れても、端末を離れても、人は問いを見つけて答えられる。この文書が持つのは、出し手 (問い・依頼・知らせを書く agent) の手順・worklist handler が守る規則・人に見せる本文の書き方。何を問い・頼み・知らせるかは使う側の仕組みが決める。

問いは選択肢か自由な文で答える。依頼は人が手作業で済ませて応える。知らせには応える行が付かない。使う側は、問い・依頼・知らせ・問い直しの header に自分の欄を `--header-file <JSON object の file>` で足せる。worklist が予約する鍵 (`worklist`・`question`・`options`・`recommendation`・`raised_by`・`question_of`・`request`・`request_of`・`unresolved`・`option`) を持てば `reserved_key` で拒む。

行の運び (届いたか・逐語か・依頼が閉じたか) は logbook が持つ。出し手と worklist handler は、先に `logbook guide logbook` を読んで従う。合図の経路は呼び出し元が選ぶ。

## 出し手の手順

問いと依頼の今の行は、問い直しが無ければ `ask`・`request` が出した ref、あれば最後の `reask` が出した ref。出し手は work item ごとに今の行の ref を持つ。

1. **作る**: `logbook worklist create <db> --asker <出し手>... [--handler <名前>] [--label <仕事の名前>]`。handler の名前の既定は `handler` で、logbook の記録の行に残るので、ほかの subcommand には渡さない。file の path と、いつ消すかは使う側が決める。path は作業ツリーの外にする
2. **問う**: 問い 1 つにつき work item を 1 つ `logbook worklist ask <db> --from <出し手> --file <本文の file> --question-file <問いの JSON の file>` で書く。JSON は `{"options": [{"label": ..., "description": ...}], "recommendation": <label の 1 つか null>, "raised_by": <問いを上げた作業>}`。出力の `ref` が問いの最初の今の行
   - 選択肢は選択肢ごとに説明を持つ。選択肢を持たない問いも書ける。人はどの問いにも選択肢を選ぶか自由な文で答えられるので、「その他」の選択肢は足さない
   - 複数の選択肢を選ぶ答えと、複数の問いへの一括の答えは、worklist が保証しない。受けるかは使う側が決める
   - 人に手作業を頼むときは `logbook worklist request <db> --from <出し手> --file <本文の file>` で依頼を書く。人に知らせるだけなら `logbook worklist notify` (引数は `request` と同じ) で、応える行は付かない
   - 再試行で行を重ねないよう `--key` を渡せる
3. **待つ**: `logbook worklist wait <db> --reader <出し手> [--timeout <秒>]` は、出し手に宛てた acknowledgement の無い行があれば 1 行に 1 つ出して終わる。時間切れか logbook が閉じたら `{"closed": ...}` を出して exit 3。worklist handler へ合図は送らず、読まれなくても送り直さない — worklist handler は logbook を直接読む
4. **受ける**: 出た行の `reply_to` が答えた行の ref。`reply_to` が問いの今の行の ref と同じで、問いを取り消しておらず、先に別の答えを採っていないときだけ、問いへの答えとして使う。header に `option` があれば選択肢の答えで、本文はその label。無ければ本文が人の言葉の逐語で、そのまま使う。依頼への応えも本文が人の言葉の逐語で、依頼の今の行に応える行が付けば依頼は閉じる。使わない行も含め、読んだ行には `logbook ack <db> --reader <出し手> <ref>` を書く
5. **会話にも示した問い**: 会話と worklist のうち先に来た答えを採る。書き手をまたぐ時刻は比べない。会話で答えを受けたら、問いの今の行へ `logbook cancel` を書く (理由: 会話で答えを受けた)。`cancel` が `already_replied` で拒まれたら、その答えの行を会話の答えより前に読んでいたときだけ、worklist の答えを先に来た答えとして採る。読んでいなかった答えは採らず、`ack` だけ書いて会話の答えを採る。会話の答えから問いごとの答えが決まらないときは、worklist の問いを開いたままにし、会話で問い直す
6. **問い直す**: worklist の答えから問いへの答えが決まらないとき、`logbook worklist reask <db> --from <出し手> <答えの行の ref> --file <返事の file>` で、同じ問いに問い直す (新しい問いは積まない)。依頼への応えから扱いが決まらないときも同じ形に問い直す。出力の `ref` が work item の新しい今の行で、以降はその行に応える答えと応えだけを採る
7. **終える**: 答えの無い問いと応えの無い依頼を `logbook cancel` で取り消し、動いている `wait` を止める。仕事が終われば logbook を `logbook close` で閉じる

## worklist handler の規則

- `logbook worklist pending <db>` か `logbook worklist pending --all` (登録の索引に載った開いている worklist の logbook すべて) で、答えを待つ work item と、acknowledgement の無い notification を読む。item は `logbook`・`label` (仕事の名前) を持つ。取り消した work item と、今の行に応える行が (書き手によらず) ある work item は出ない。問い直しは `thread` に、元の work item と同じ thread として並ぶ
- 人が依頼に応えたら `logbook worklist reply <db> <依頼の今の行の ref> --file <応えの file>` で書く。人の言葉は打ち直さず、逐語で file にして渡す。依頼に acknowledgement が同時に付く。知らせには応える行を書かない
- 人が問いに答えたら `logbook worklist answer <db> <問いの今の行の ref> (--option <label> | --file <答えの file>)` で書く。人の言葉は打ち直さず、逐語で file にして渡す。問いに acknowledgement が同時に付く。すでに別の行が応えた問いに答えたときも `answer` で書く (後の答えは 2 つ目の答えの行として残る)。再試行で答えを重ねないよう `--key` を渡す
- 今の行でない ref を指すと `not_current_row` で拒み、理由に今の行の ref を示す
- 出し手が取り消した問いと依頼への `answer`・`reply` は `already_canceled` で拒む。人には、その work item が取り消されたことを示す
- 人が知らせか依頼を確かめたと操作したら `logbook worklist ack <db> <ref>...` で acknowledgement を書く。表示しただけでは書かない
- 人の言葉を除く本文は markdown として描く。人の言葉は markdown として描かず、素の文字で出す

## 人に見せる本文の書き方

人に見せる受け手に宛てて自分で組み立てる文面は、markdown (見出し・箇条・引用・強調・code・link・GFM の表) として読まれる前提で書く — 受け手は markdown として描く。装飾の無い文もそのまま読めるので、装飾は要るときだけ使う。人が写して打つ文 (command・path など) は code span か code block に置く — code の外では `*` や空白の並びが記法として読まれ、写した文が変わる。図は本文の code block で渡す。
