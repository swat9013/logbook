// 本物の logbook の binary で、mod の呼び出しの口 (logbook.js) が契約どおりに読み書きできるかを 1 周確かめる。
// LOGBOOK_BIN に binary の path を渡したときだけ走る。索引は一時の XDG_STATE_HOME に置き、手元の索引を触らない。
import { test } from "node:test";
import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { logbookClient } from "../mods/worklist/logbook.js";

const bin = process.env.LOGBOOK_BIN;

test("本物の logbook で、問い・依頼・知らせを読み、答え・応え・確かめた印を書ける", { skip: !bin && "LOGBOOK_BIN が無い" }, async () => {
  const dir = mkdtempSync(join(tmpdir(), "worklist-real-"));
  const env = { ...process.env, XDG_STATE_HOME: join(dir, "state") };
  const run = (args) => new Promise((resolve) => {
    execFile(bin, args, { env }, (error, stdout, stderr) => resolve({ code: error ? error.code : 0, stdout, stderr }));
  });
  const must = async (args) => {
    const result = await run(args);
    assert.equal(result.code, 0, `${args.join(" ")}: ${result.stderr}`);
    return JSON.parse(result.stdout);
  };
  const put = (name, text) => {
    writeFileSync(join(dir, name), text);
    return join(dir, name);
  };
  const db = join(dir, "work.db");
  const logbook = logbookClient(run);

  await logbook.checkContract();
  await must(["worklist", "create", db, "--asker", "driver", "--label", "試しの仕事"]);
  const question = put("q.json", JSON.stringify({ options: [{ label: "-A", description: "案 A" }, { label: "B", description: "案 B" }], recommendation: "B", raised_by: "test" }));
  await must(["worklist", "ask", db, "--from", "driver", "--file", put("q.md", "どちらにする?"), "--question-file", question]);
  await must(["worklist", "request", db, "--from", "driver", "--file", put("r.md", "token を発行して")]);
  await must(["worklist", "notify", db, "--from", "driver", "--file", put("n.md", "済んだ")]);

  const { items } = await logbook.pending();
  assert.deepEqual(items.map((item) => item.kind).sort(), ["notification", "question", "request"]);
  for (const item of items) assert.equal(item.label, "試しの仕事");
  const byKind = Object.fromEntries(items.map((item) => [item.kind, item]));

  assert.equal((await logbook.answerOption(byKind.question, "-A")).json.created, true);
  // 押し直しは同じ鍵なので、2 つ目の答えを書かない (cli.md の (L37))
  assert.equal((await logbook.answerOption(byKind.question, "-A")).json.created, false);
  await logbook.reply(byKind.request, put("reply.md", "発行した"));
  await logbook.ack(byKind.notification);
  assert.deepEqual((await logbook.pending()).items, []);
});
