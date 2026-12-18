// worklist mod の表示の純関数。herdr を import しないので、node のテストから直接読める。

// item の key。サイドバーは複数の logbook を並べるので、logbook の path も含める。
// 問い直されると今の行 (ref) が替わるので、新しい対応待ちとして通知し直す
export const keyOf = (item) => `${item.logbook}|${item.ref}`;
export const firstLine = (text) => text.split("\n")[0];

export const KIND_LABELS = { question: "問い", request: "依頼", notification: "知らせ" };

// item を logbook ごとにまとめる。順は pending が出した順の最初の出現に従う。見出しは label、無ければ file 名
export function groupByLogbook(items) {
  const groups = new Map();
  for (const item of items) {
    if (!groups.has(item.logbook)) {
      groups.set(item.logbook, { logbook: item.logbook, title: item.label ?? item.logbook.split("/").pop(), items: [] });
    }
    groups.get(item.logbook).items.push(item);
  }
  return [...groups.values()];
}

// false は手動で閉じた状態、null は開ける card が無かった状態。
// 開いていた card が消えたら、直前の表示順で次に残っている card を開く。末尾からは先頭へ戻る。
export function nextOpen(open, previousItems, items) {
  if (open === false) return false;
  const keys = new Set(items.map(keyOf));
  if (keys.has(open)) return open;
  if (open !== null) {
    const previousKeys = groupByLogbook(previousItems).flatMap((group) => group.items.map(keyOf));
    const index = previousKeys.indexOf(open);
    const remaining = [...previousKeys.slice(index + 1), ...previousKeys.slice(0, index + 1)];
    const next = remaining.find((key) => keys.has(key));
    if (next !== undefined) return next;
  }
  // 表示順の先頭は pending の先頭と同じ。
  return keys.values().next().value ?? null;
}

// 前回までに見ていない key。見た key が null (初回の読み込み) なら、通知の対象にしないので空を返す
export function newKeys(seenKeys, keys) {
  if (!seenKeys) return [];
  return keys.filter((key) => !seenKeys.has(key));
}

// 連なり (答えと問い直し) を、本文の下に出す markdown にする
export function threadMarkdown(thread) {
  return thread
    .map((entry) => {
      const head = entry.kind === "reask" ? `**問い直し** (${entry.from})` : `**答え** (${entry.from})`;
      return `${head}\n\n${entry.option ?? entry.text}`;
    })
    .join("\n\n---\n\n");
}

// markdown の \`\`\`diff の code block の中で、+ と - と @@ で始まる行の範囲。
// TextView の highlight_range に渡すので、offset は markdown の文字列の UTF-16 の位置
export function diffLines(markdown) {
  const lines = [];
  let fence = null; // 開いている code block の fence (\`\`\` か ~~~ の並び)。閉じていれば null
  let inDiff = false;
  let at = 0;
  for (const line of markdown.split("\n")) {
    const opener = /^ {0,3}(`{3,}|~{3,})\s*(\S*)/.exec(line);
    if (fence === null && opener) {
      fence = opener[1];
      inDiff = opener[2].toLowerCase() === "diff";
    } else if (fence !== null && new RegExp(`^ {0,3}${fence[0]}{${fence.length},}\\s*$`).test(line)) {
      fence = null;
      inDiff = false;
    } else if (inDiff) {
      const sign = line.startsWith("@@") ? "@" : line[0];
      if (sign === "+" || sign === "-" || sign === "@") lines.push({ start: at, end: at + line.length, sign });
    }
    at += line.length + 1;
  }
  return lines;
}
