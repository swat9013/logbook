# herdr の worklist サイドバー

worklist の人の側の画面 (worklist handler) を、[herdr app](https://herdr.dev) の右のサイドバーに出す mod・layout と、サイドバーを出す Claude Code の Stop hook。置き方の決定は [docs/design/worklist/system.md](../../docs/design/worklist/system.md)「7. この repo が配る worklist handler」。

- サイドバーは、索引に載った開いている worklist の対応待ち (問い・依頼・知らせ) を、logbook の label ごとに card で出す。問いには選択肢か自由な文で答え、依頼には応え、知らせには確かめた印を付ける
- 初めは先頭の card が開く。対応を済ませると表示順の次に残っている card が開き、末尾からは先頭に戻る。開いている見出しを押すと、次に見出しを押すまで card は閉じたままになる
- 読み書きは `logbook` の CLI だけを通す: `version`・`worklist pending --all`・`worklist answer`・`worklist reply`・`worklist ack`。呼び出しは [`mods/worklist/logbook.js`](mods/worklist/logbook.js) の 1 か所にあり、契約 ([cli.md](../../docs/design/logbook/cli.md)) がずれたらここを直す
- mod は起動したときに `logbook version` の契約の版を確かめ、版 1 でなければ読み書きせずに理由を出す

## 置いてあるもの

| path | 中身 |
|---|---|
| `mods/worklist/` | サイドバーの mod。`main.js` (画面)・`logbook.js` (CLI の呼び出し)・`view.js` (表示の純関数)・`mod.json` (command palette の「worklist の対応待ちを出す・隠す」) |
| `layouts/main-worklist.json` | herdr app の標準の `main` の root の右端に、`worklist` mod の列 (id `worklist`、初めは隠れている) を足した layout |
| `claude-plugin/` | Stop hook の Claude Code plugin。session ごとに 1 回、答えを待つ work item (問いか依頼) があれば `herdr-app do layout.show '{"id":"worklist"}'` でサイドバーを出す。session は登録しない |
| `test/` | 偽の `logbook` (`fake-logbook`) を使う test と、本物の binary で 1 周する test |

## 入れ方

前提: `logbook` (契約の版 1) が PATH にある。herdr app の mod は利用者の環境で `logbook` を起動する。hook は `jq` も使う。

1. mod と layout を herdr app の home (`~/.config/herdr-app`) に置く

   ```sh
   cp -R integrations/herdr/mods/worklist ~/.config/herdr-app/mods/worklist
   cp integrations/herdr/layouts/main-worklist.json ~/.config/herdr-app/layouts/
   herdr-app check ~/.config/herdr-app/mods/worklist
   herdr-app do layout.switch '{"name":"main-worklist"}'
   ```

2. Stop hook の plugin を Claude Code に読ませる。試すだけなら `claude --plugin-dir integrations/herdr/claude-plugin`
3. サイドバーを key で出し入れするなら、`~/.config/herdr-app/keys.json` に `"cmd-shift-b": "layout.toggle:worklist"` のような割り当てを足す

サイドバーが隠れている間は mod が動かないので、新しい対応待ちの通知は出ない。hook は session ごとに 1 回だけサイドバーを出し、その後は key か command palette で出し入れする。

## herdr app を更新したとき

`main-worklist.json` は `main` の写しなので、app の更新で `main` が変わっても届かない。更新したら、今の `main` に worklist の列を足して作り直す:

```sh
jq --argjson column "$(jq '.children[-1]' integrations/herdr/layouts/main-worklist.json)" '.children += [$column]' \
  ~/.config/herdr-app/layouts/main.json > integrations/herdr/layouts/main-worklist.json
```

## test

```sh
node --test integrations/herdr/test/
bash integrations/herdr/test/hook.test.sh
LOGBOOK_BIN=<logbook の binary の path> node --test integrations/herdr/test/real-logbook.test.mjs
```

画面 (`main.js`) は herdr の外で動かないので、test は CLI の呼び出しの口・表示の純関数・hook を見る。`main.js` は `herdr-app check` で読み込めることを確かめる。
