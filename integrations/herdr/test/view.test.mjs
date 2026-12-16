// view.js (表示の純関数) のテスト
import { test } from "node:test";
import assert from "node:assert/strict";
import { keyOf, firstLine, groupByLogbook, newKeys, threadMarkdown, diffLines } from "../mods/worklist/view.js";

test("keyOf は logbook の path と今の行の ref で item を見分ける", () => {
  assert.equal(keyOf({ logbook: "/x/a.db", ref: "w:1" }), "/x/a.db|w:1");
});

test("firstLine は複数行の text の 1 行目だけを返す", () => {
  assert.equal(firstLine("1 行目\n2 行目"), "1 行目");
});

test("groupByLogbook は最初の出現の順に logbook ごとにまとめ、見出しは label か file 名", () => {
  const items = [
    { logbook: "/x/a.db", label: null, ref: "w:1" },
    { logbook: "/x/b.db", label: "goal b", ref: "w:2" },
    { logbook: "/x/a.db", label: null, ref: "w:3" },
  ];
  assert.deepEqual(groupByLogbook(items), [
    { logbook: "/x/a.db", title: "a.db", items: [items[0], items[2]] },
    { logbook: "/x/b.db", title: "goal b", items: [items[1]] },
  ]);
});

test("newKeys は初回 (見た key が null) は空、以後は見ていない key だけを返す", () => {
  assert.deepEqual(newKeys(null, ["a"]), []);
  assert.deepEqual(newKeys(new Set(["a"]), ["a", "b"]), ["b"]);
});

test("threadMarkdown は答え (選択肢なら label) と問い直しを順に並べる", () => {
  const thread = [
    { kind: "answer", from: "handler", text: "A", option: "A" },
    { kind: "reask", from: "driver", text: "A の理由は?", option: null },
  ];
  assert.equal(threadMarkdown(thread), "**答え** (handler)\n\nA\n\n---\n\n**問い直し** (driver)\n\nA の理由は?");
});

test("diffLines は diff の code block の中の +・-・@@ の行だけを返す", () => {
  const md = "+ 外\n```diff\n@@ -1 +1 @@\n-old\n+new\n ctx\n```\n+ 外";
  const lines = diffLines(md);
  assert.deepEqual(lines.map((l) => l.sign), ["@", "-", "+"]);
  assert.deepEqual(lines.map((l) => md.slice(l.start, l.end)), ["@@ -1 +1 @@", "-old", "+new"]);
});
