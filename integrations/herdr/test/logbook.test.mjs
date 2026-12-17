// logbook.js (CLI の呼び出しの口) を、偽の logbook (fake-logbook) を実際に起動して確かめる。
// 引数の形は docs/design/logbook/cli.md の契約に合わせる。
import { test, beforeEach } from "node:test";
import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { mkdtempSync, writeFileSync, readFileSync, existsSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";
import { logbookClient, CONTRACT, LogbookError } from "../mods/worklist/logbook.js";

const fake = join(dirname(fileURLToPath(import.meta.url)), "fake-logbook");
let dir;
let logbook;

// herdr の exec と同じ {code, stdout, stderr} を返す
function runFake(args) {
  return new Promise((resolve) => {
    execFile(fake, args, { env: { ...process.env, FAKE_LOG: join(dir, "log"), FAKE_RESPONSES: join(dir, "responses.json") } },
      (error, stdout, stderr) => resolve({ code: error ? error.code : 0, stdout, stderr }));
  });
}
const respond = (responses) => writeFileSync(join(dir, "responses.json"), JSON.stringify(responses));
const calls = () => (existsSync(join(dir, "log")) ? readFileSync(join(dir, "log"), "utf8").trim().split("\n").map((line) => JSON.parse(line)) : []);

const item = { logbook: "/x/goal.db", ref: "driver:3", kind: "question" };

beforeEach(() => {
  dir = mkdtempSync(join(tmpdir(), "worklist-mod-"));
  logbook = logbookClient(runFake);
});

test("checkContract は version を呼び、契約の版が合えば版を返す", async () => {
  respond({ version: { stdout: JSON.stringify({ version: "1.0.0", contract: CONTRACT }) } });
  assert.deepEqual(await logbook.checkContract(), { version: "1.0.0", contract: CONTRACT });
  assert.deepEqual(calls(), [["version"]]);
});

test("checkContract は契約の版が違えば contract_mismatch で投げる", async () => {
  respond({ version: { stdout: JSON.stringify({ version: "2.0.0", contract: CONTRACT + 1 }) } });
  await assert.rejects(logbook.checkContract(), (error) => error instanceof LogbookError && error.code === "contract_mismatch");
});

test("pending は worklist pending --all を呼び、items と stderr の各行を warnings で返す", async () => {
  const items = [{ ...item, first_ref: "driver:3", text: "q", options: [], thread: [] }];
  respond({ "worklist pending": { stdout: JSON.stringify({ items }), stderr: "/y/broken.db: 読めない\n" } });
  assert.deepEqual(await logbook.pending(), { items, warnings: ["/y/broken.db: 読めない"] });
  assert.deepEqual(calls(), [["worklist", "pending", "--all"]]);
});

test("answerOption は label を --option= で繋ぎ、今の行ごとの鍵を渡す", async () => {
  respond({ "worklist answer": { stdout: JSON.stringify({ ref: "handler:1", created: true }) } });
  await logbook.answerOption(item, "-v で始まる案");
  assert.deepEqual(calls(), [["worklist", "answer", "/x/goal.db", "driver:3", "--option=-v で始まる案", "--key", "herdr:driver:3"]]);
});

test("answerText・reply・ack は契約の引数で呼ぶ", async () => {
  respond({
    "worklist answer": { stdout: "{}" },
    "worklist reply": { stdout: "{}" },
    "worklist ack": { stdout: JSON.stringify({ acked: ["driver:3"], already: [] }) },
  });
  await logbook.answerText(item, "/tmp/a");
  await logbook.reply(item, "/tmp/b");
  await logbook.ack(item);
  assert.deepEqual(calls(), [
    ["worklist", "answer", "/x/goal.db", "driver:3", "--file", "/tmp/a", "--key", "herdr:driver:3"],
    ["worklist", "reply", "/x/goal.db", "driver:3", "--file", "/tmp/b", "--key", "herdr:driver:3"],
    ["worklist", "ack", "/x/goal.db", "driver:3"],
  ]);
});

test("exit 1 は stderr の最後の行の理由の符号と message を投げる", async () => {
  respond({ "worklist reply": { code: 1, stderr: "途中の行\n" + JSON.stringify({ error: "already_replied", message: "応える行が既にある" }) + "\n" } });
  await assert.rejects(logbook.reply(item, "/tmp/b"), (error) =>
    error.code === "already_replied" && error.message === "logbook worklist reply: 応える行が既にある (already_replied)");
});

test("exit 1 で理由の JSON が無い・exit 2 は stderr をそのまま投げる", async () => {
  respond({ "worklist ack": { code: 1, stderr: "panic\n" }, "worklist pending": { code: 2, stderr: "unknown flag\n" } });
  await assert.rejects(logbook.ack(item), (error) => error.code === "exit_1" && error.message.endsWith("panic"));
  await assert.rejects(logbook.pending(), (error) => error.code === "exit_2" && error.message.endsWith("unknown flag"));
});

test("成功でも stdout が JSON でなければ bad_output で投げる", async () => {
  respond({ "worklist pending": { stdout: "not json" } });
  await assert.rejects(logbook.pending(), (error) => error.code === "bad_output");
});
