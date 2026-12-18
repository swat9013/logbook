// worklist の対応待ち (人が答える問い・人に宛てた依頼・人への知らせ) を logbook ごとに card で出し、
// その場で答え・応え・確かめた印を書ける右のサイドバー。layout main-worklist の worklist 列に置く。
//
// 読み書きは logbook の CLI だけを通し (docs/design/worklist/system.md の (B67))、呼び出しは ./logbook.js に置く。
// 起動したときに契約の版を確かめ、合わなければ読み書きをしない ((B69))。
// 対応待ちが増えたら通知を出し、見出しに件数を出す。
import { View, div } from "gpui-kit";
import { v_flex, h_flex, TextView, TextareaState, Textarea } from "gpui-base";
import { exec, writeTextFile, theme, notify, checking, window } from "herdr";
import { logbookClient } from "./logbook.js";
import { keyOf, firstLine, KIND_LABELS, groupByLogbook, nextOpen, newKeys, threadMarkdown, diffLines } from "./view.js";

const TITLE = "worklist の対応待ち";
const POLL_MS = 10000;
// window が見えていないときの読み直しの間隔。通知は止めないので、読むこと自体はやめない
const HIDDEN_POLL_MS = 60000;

// logbook は PATH から引く (herdr の exec は利用者の環境で走る)
const logbook = logbookClient((args) => exec("logbook", args));

export default class WorklistSidebar extends View {
  init(_props, cx) {
    this.items = null; // 読み込む前は null
    this.warnings = []; // pending --all が飛ばした logbook の理由
    this.seen = null; // 前回までに見た item の key。初回の読み込みでは通知しない
    this.error = null;
    this.stopped = false; // 契約の版が合わない・確かめられないなら真。読み書きを止める
    this.open = null; // 開いている card の key。手動で閉じたら false
    this.sending = false;
    this.reading = 0; // 走っている読み直しの数
    this.latestRead = 0; // 最後に始めた読み直しの番号。古い番号の結果は捨てる
    this.closed = false;
    this.lastRead = 0;
    this.textarea = TextareaState.new({ placeholder: "自由な文", rows: 4 });
    this.textarea.on("change", (_event, cx) => cx.notify());

    // herdr-app check は init を実際に走らせる。exec と timer はここで止める
    if (checking()) return;
    cx.spawn(async (cx) => {
      try {
        await logbook.checkContract();
      } catch (error) {
        this.stopped = true;
        if (!this.closed) {
          this.fail("logbook を使えません", error);
          cx.notify();
        }
        return;
      }
      if (this.closed) return;
      cx.timer.every(POLL_MS, (cx) => this.poll(cx));
      this.poll(cx);
    });
  }

  async close() {
    this.closed = true;
    this.textarea.release();
  }

  // 読み直しが終わっていなければ重ねない。window が見えていなければ間隔を伸ばす
  poll(cx) {
    if (this.closed || this.stopped || this.sending || this.reading > 0) return;
    if (window()?.visible === false && Date.now() - this.lastRead < HIDDEN_POLL_MS) return;
    cx.spawn(async (cx) => {
      await this.refresh();
      if (!this.closed) cx.notify();
    });
  }

  // 対応待ちを読み直す。失敗時は表示と通知を出し、書き込みが済んだ card だけを外す。
  // 待っている間に閉じたら、または、より新しい読み直しが始まっていたら、この結果は何も更新しない
  async refresh(completedKey = null) {
    const ticket = ++this.latestRead;
    this.lastRead = Date.now();
    this.reading += 1;
    let read;
    let failure = null;
    try {
      read = await logbook.pending();
    } catch (error) {
      failure = error;
    } finally {
      this.reading -= 1;
    }
    if (this.closed || ticket !== this.latestRead) return;
    if (failure) {
      if (completedKey !== null) this.updateItems(this.items.filter((item) => keyOf(item) !== completedKey));
      this.failPoll("対応待ちを読めません", failure);
      return;
    }
    const { items, warnings } = read;
    this.error = null;
    this.updateItems(items);
    this.warnings = warnings;
    const keys = items.map(keyOf);

    const fresh = newKeys(this.seen, keys);
    if (fresh.length > 0) {
      const first = items[keys.indexOf(fresh[0])];
      notify({ title: TITLE, body: `${fresh.length} 件: ${firstLine(first.text)}`, level: "info" });
    }
    this.seen = new Set(keys);
  }

  updateItems(items) {
    const open = nextOpen(this.open, this.items ?? [], items);
    if (open !== this.open) this.textarea.set_value("");
    this.open = open;
    this.items = items;
  }

  fail(what, error) {
    this.error = failureText(what, error);
    notify({ title: TITLE, body: this.error, level: "error" });
  }

  // poll の失敗は 10 秒ごとに繰り返すので、理由が変わったときだけ通知する
  failPoll(what, error) {
    if (failureText(what, error) !== this.error) this.fail(what, error);
  }

  // 書き込みを 1 つずつ走らせ、済んだら読み直す (書いた card は対応待ちから外れて消える)
  submit(item, write, cx) {
    if (this.sending || this.stopped) return;
    this.sending = true;
    // 送る前に始まった読み直しで、送信中の card や下書きを入れ替えない。
    this.latestRead += 1;
    cx.notify();
    const key = keyOf(item);
    cx.spawn(async (cx) => {
      try {
        try {
          await write();
        } catch (error) {
          if (!this.closed) this.fail("書き込めません", error);
          return;
        }
        if (!this.closed) await this.refresh(key);
      } finally {
        this.sending = false;
        if (!this.closed) cx.notify();
      }
    });
  }

  // 自由な文は一時の file に書いて渡す (cli.md の (L5): 本文は --file で渡す)
  async withFile(words, use) {
    const file = await check(exec("mktemp", []));
    try {
      await writeTextFile(file, words, "");
      await use(file);
    } finally {
      await check(exec("rm", ["-f", file])).catch((error) => this.fail("答えの file を消せません", error));
    }
  }

  toggle(key, cx) {
    this.open = this.open === key ? false : key;
    this.textarea.set_value("");
    cx.notify();
  }

  render() {
    const t = theme();
    const items = this.items ?? [];
    return v_flex().id("wl-root").size_full().bg(t.chrome).text_size(13).text_color(t.foreground)
      .child(h_flex().h(46).flex_none().px(12).items_center().font_semibold()
        .child(items.length > 0 ? `${TITLE} (${items.length})` : TITLE))
      .child(v_flex().id("wl-list").flex_1().min_h(0).px(10).pb(10).gap(8).overflow_y_scroll()
        .when(this.error !== null, (el) => el.child(div().text_color(t.blocked).child(this.error)))
        .children(this.warnings.map((warning, index) => div().id(`wl-warn-${index}`).text_size(12).text_color(t.muted).child(warning)))
        .when(this.items === null && this.error === null, (el) => el.child(div().text_color(t.dim).child("読み込み中")))
        .when(this.items !== null && items.length === 0, (el) => el.child(div().text_color(t.dim).child("対応待ちはありません")))
        .children(groupByLogbook(items).map((group) => this.group(t, group))));
  }

  group(t, group) {
    return v_flex().gap(6)
      .child(div().pt(4).text_size(12).text_color(t.muted).truncate().child(group.title))
      .children(group.items.map((item) => this.card(t, item)));
  }

  card(t, item) {
    const key = keyOf(item);
    const opened = this.open === key;
    return v_flex().id(`wl-card-${key}`).rounded(8).border_1().border_color(t.border).bg(t.raised)
      .child(
        h_flex().id(`wl-head-${key}`).gap(8).px(10).py(8).items_center()
          .hover((s) => s.bg(t.hover))
          .on_click((_event, cx) => this.toggle(key, cx))
          .child(div().font_semibold().text_color(t.accent).child(KIND_LABELS[item.kind] ?? item.kind))
          .child(div().flex_1().min_w(0).truncate().child(firstLine(item.text))),
      )
      .when(opened, (el) => el.child(this.body(t, item, key)));
  }

  body(t, item, key) {
    const idle = !this.sending && !this.stopped;
    const el = v_flex().gap(8).px(10).pb(10)
      .child(div().text_size(11).text_color(t.dim).child(`${item.from} · ${item.at}`))
      .child(markdown(t, `wl-text-${key}`, item.text))
      .when(item.thread.length > 0, (el) => el.child(markdown(t, `wl-thread-${key}`, threadMarkdown(item.thread))));
    if (item.kind === "notification") {
      return el.child(this.button(t, `wl-ack-${key}`, "確かめた", idle, (cx) => this.submit(item, () => logbook.ack(item), cx)));
    }
    const labels = item.options.map((option) => option.label);
    const words = this.textarea.value().trim();
    const send = item.kind === "question"
      ? () => this.withFile(words, (file) => logbook.answerText(item, file))
      : () => this.withFile(words, (file) => logbook.reply(item, file));
    return el
      .when(labels.length > 0, (el) => el.child(v_flex().gap(4).children(
        labels.map((label, index) => this.button(t, `wl-opt-${key}-${index}`, label, idle,
          (cx) => this.submit(item, () => logbook.answerOption(item, label), cx), label === item.recommendation)),
      )))
      .child(Textarea.new(this.textarea).h(90).px(8).py(6).rounded(6).border_1().border_color(t.input).bg(t.background).text_color(t.foreground))
      .child(this.button(t, `wl-send-${key}`, item.kind === "question" ? "答える" : "応える", idle && words !== "", (cx) => this.submit(item, send, cx)));
  }

  // enabled のときだけ押せる。mark が真なら「推奨」の印を付ける
  button(t, id, label, enabled, onClick, mark = false) {
    return h_flex().id(id).gap(8).items_center().px(10).py(6).rounded(6).border_1().border_color(t.border)
      .bg(t.surface).text_color(enabled ? t.foreground : t.dim)
      .when(enabled, (el) => el.hover((s) => s.bg(t.hover)).on_click((_event, cx) => onClick(cx)))
      .child(div().child(label))
      .when(mark, (el) => el.child(div().px(6).rounded(4).text_size(11).bg(t.accent).text_color(t.accent_foreground).child("推奨")));
  }
}

// \`\`\`diff の code block の行に、足した行は緑、消した行は赤、hunk の見出しは accent の背景を塗る
const DIFF_COLORS = { "+": (t) => `${t.ansi2}30`, "-": (t) => `${t.ansi1}30`, "@": (t) => `${t.accent}30` };
function markdown(t, id, text) {
  return diffLines(text).reduce(
    (view, { start, end, sign }) => view.highlight_range(start, end, DIFF_COLORS[sign](t)),
    TextView.markdown(id, text).selectable(true),
  );
}

const failureText = (what, error) => `${what}: ${String(error?.message ?? error)}`;

// mktemp・rm の失敗を投げる
async function check(pending) {
  const result = await pending;
  if (result.code !== 0) throw new Error(result.stderr.trim() || result.stdout.trim() || `exit ${result.code}`);
  return result.stdout.trim();
}
