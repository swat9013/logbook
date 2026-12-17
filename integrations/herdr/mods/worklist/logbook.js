// logbook の CLI の呼び出しを、この 1 か所にまとめる。契約 (subcommand・JSON の形・exit code) の正本は
// docs/design/logbook/cli.md。契約がずれたら、ここだけを直す。
// herdr を import しないので、node のテストから fake の logbook で直接走らせられる。

// この mod が従う契約の版 (cli.md の (L11))
export const CONTRACT = 1;

export class LogbookError extends Error {
  // code は cli.md の「理由の符号」。exit 1 でない失敗と、契約の版の食い違いは独自の符号にする
  constructor(message, code) {
    super(message);
    this.code = code;
  }
}

// run(args) は logbook を args で起動し、{code, stdout, stderr} を返す (herdr の exec と同じ形)
export function logbookClient(run) {
  async function call(args) {
    const result = await run(args);
    if (result.code !== 0) throw failure(args, result);
    try {
      return { json: JSON.parse(result.stdout), stderr: result.stderr };
    } catch {
      throw new LogbookError(`logbook ${args.slice(0, 2).join(" ")} の出力を JSON として読めません`, "bad_output");
    }
  }

  // 同じ行への書き込みを、押し直しで重ねない (cli.md の (L37))。答えたら行は対応待ちから外れるので、行ごとに 1 つの鍵で足りる
  const keyFor = (item) => `herdr:${item.ref}`;

  return {
    // (B69) 契約の版が合わなければ投げる。呼び出し元は読み書きを止める
    async checkContract() {
      const { json } = await call(["version"]);
      if (json.contract !== CONTRACT) {
        throw new LogbookError(
          `logbook ${json.version} の契約の版は ${json.contract}、この mod は版 ${CONTRACT} に従います。mod と logbook の版を揃えてください`,
          "contract_mismatch",
        );
      }
      return json;
    },

    // 索引に載った開いている worklist の対応待ち。読めずに飛ばした logbook の理由は warnings に入る
    async pending() {
      const { json, stderr } = await call(["worklist", "pending", "--all"]);
      return { items: json.items, warnings: stderr.split("\n").map((line) => line.trim()).filter(Boolean) };
    },

    // 問いに選択肢の label で答える。label が - で始まっても引数と取り違えないよう = で繋ぐ
    answerOption(item, label) {
      return call(["worklist", "answer", item.logbook, item.ref, `--option=${label}`, "--key", keyFor(item)]);
    },

    // 問いに自由な文で答える。file は答えを書いた file の path
    answerText(item, file) {
      return call(["worklist", "answer", item.logbook, item.ref, "--file", file, "--key", keyFor(item)]);
    },

    // 依頼に応える。file は応えを書いた file の path
    reply(item, file) {
      return call(["worklist", "reply", item.logbook, item.ref, "--file", file, "--key", keyFor(item)]);
    },

    // 知らせを確かめた印を付ける
    ack(item) {
      return call(["worklist", "ack", item.logbook, item.ref]);
    },
  };
}

// exit 1 は stderr の最後の行の {"error", "message"} を理由にする (cli.md の (L4))。ほかの exit は stderr をそのまま出す
function failure(args, { code, stdout, stderr }) {
  const what = `logbook ${args.slice(0, 2).join(" ")}`;
  const last = stderr.trim().split("\n").pop() ?? "";
  if (code === 1) {
    try {
      const { error, message } = JSON.parse(last);
      if (typeof error === "string") return new LogbookError(`${what}: ${message} (${error})`, error);
    } catch {
      // 理由の JSON が無い。下でそのまま出す
    }
  }
  return new LogbookError(`${what}: ${stderr.trim() || stdout.trim() || `exit ${code}`}`, `exit_${code}`);
}
