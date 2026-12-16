package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

const wlBody = "## 決済の失敗の通知をどこに出すか\n\n  (字下げと 'quote' と末尾の改行も逐語で運ぶ)\n"

var question = map[string]any{
	"options": []any{
		map[string]any{"label": "メール", "description": "遅れても確実に届く"},
		map[string]any{"label": "push", "description": "すぐ届くが、端末の設定に左右される"},
	},
	"recommendation": "メール",
	"raised_by":      "grill-with-docs: 決済の通知",
}

var itemKeys = []string{"acknowledged", "at", "first_ref", "from", "header", "kind", "label", "logbook", "options", "raised_by", "recommendation", "ref", "text", "thread"}

func (e *env) worklistDB(label ...string) string {
	e.t.Helper()
	p := filepath.Join(e.dir, "wl.db")
	args := []string{"worklist", "create", p, "--asker", "asker"}
	if len(label) > 0 {
		args = append(args, "--label", label[0])
	}
	got := e.ok(args...)
	if got["handler"] != "handler" || got["created"] != true {
		e.t.Fatalf("worklist create %v", got)
	}
	return p
}

func (e *env) jsonFile(v any) string {
	raw, _ := json.Marshal(v)
	return e.file(string(raw))
}

func (e *env) ask(db string, extra ...string) string {
	e.t.Helper()
	args := append([]string{"worklist", "ask", db, "--from", "asker", "--file", e.file(wlBody), "--question-file", e.jsonFile(question)}, extra...)
	return e.ok(args...)["ref"].(string)
}

func (e *env) pending(db string) []map[string]any {
	e.t.Helper()
	var out []map[string]any
	for _, it := range e.ok("worklist", "pending", db)["items"].([]any) {
		out = append(out, it.(map[string]any))
	}
	return out
}

func (e *env) answerFree(db, ref, text string) string {
	e.t.Helper()
	return e.ok("worklist", "answer", db, ref, "--file", e.file(text))["ref"].(string)
}

func (e *env) reask(db, answer, text string) string {
	e.t.Helper()
	return e.ok("worklist", "reask", db, answer, "--from", "asker", "--file", e.file(text))["ref"].(string)
}

func keys(m map[string]any) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sortStrings(out)
	return out
}

func sortStrings(s []string) {
	for i := range s {
		for j := i + 1; j < len(s); j++ {
			if s[j] < s[i] {
				s[i], s[j] = s[j], s[i]
			}
		}
	}
}

func TestQuestionReachesTheHandlerInTheItemShape(t *testing.T) {
	e := newEnv(t)
	db := e.worklistDB("goal-7")
	ref := e.ask(db)
	if ref != "asker:1" {
		t.Fatalf("ref %s", ref)
	}
	items := e.pending(db)
	if len(items) != 1 {
		t.Fatalf("items %v", items)
	}
	it := items[0]
	eqList(t, keys(it), itemKeys)
	abs, _ := filepath.EvalSymlinks(db)
	if it["kind"] != "question" || it["ref"] != ref || it["first_ref"] != ref || it["text"] != wlBody || it["from"] != "asker" ||
		it["recommendation"] != "メール" || it["raised_by"] != "grill-with-docs: 決済の通知" || it["label"] != "goal-7" || it["logbook"] != abs ||
		len(it["options"].([]any)) != 2 || len(it["thread"].([]any)) != 0 || it["acknowledged"] != false {
		t.Fatalf("item %v", it)
	}
}

func TestOptionAnswerReachesTheAskerAndClosesTheQuestion(t *testing.T) {
	e := newEnv(t)
	db := e.worklistDB()
	ref := e.ask(db)
	got := e.ok("worklist", "answer", db, ref, "--option", "push")
	if got["ref"] != "handler:2" { // handler:1 は worklist の記録の行
		t.Fatalf("answer %v", got)
	}
	rows := rowsOf(e.ok("unread", db, "--reader", "asker"))
	if len(rows) != 1 || rows[0]["body"] != "push" || rows[0]["reply_to"] != ref || rows[0]["header"].(map[string]any)["option"] != "push" {
		t.Fatalf("rows %v", rows)
	}
	if len(e.pending(db)) != 0 {
		t.Fatal("答えた問いが待つものに出る")
	}
	if len(rowsOf(e.ok("unread", db, "--reader", "handler"))) != 0 {
		t.Fatal("答えと同じ transaction で acknowledgement を書かない")
	}
	// 2 つ目の答えは行として残る
	e.ok("worklist", "answer", db, ref, "--option", "メール")
	if n := len(rowsOf(e.ok("unread", db, "--reader", "asker"))); n != 2 {
		t.Fatalf("答えの行が %d", n)
	}
}

func TestFreeTextAnswerIsVerbatimAndKeyStopsDuplicates(t *testing.T) {
	e := newEnv(t)
	db := e.worklistDB()
	ref := e.ask(db)
	text := "どちらでもなく *両方* を\n  ```\n  code のまま\n"
	f := e.file(text)
	a := e.ok("worklist", "answer", db, ref, "--file", f, "--key", "k")
	b := e.ok("worklist", "answer", db, ref, "--file", f, "--key", "k")
	if a["ref"] != b["ref"] || b["created"] != false {
		t.Fatalf("鍵の書き直し %v %v", a, b)
	}
	rows := rowsOf(e.ok("unread", db, "--reader", "asker"))
	if len(rows) != 1 || rows[0]["body"] != text || len(rows[0]["header"].(map[string]any)) != 0 {
		t.Fatalf("rows %v", rows)
	}
}

func TestAnswerThatIsNotAnAnswerIsRefused(t *testing.T) {
	e := newEnv(t)
	db := e.worklistDB()
	ref := e.ask(db)
	e.refuse("empty_body", "worklist", "answer", db, ref, "--file", e.file(" \n"))
	e.refuse("bad_question", "worklist", "answer", db, ref, "--option", "電報")
	req := e.ok("worklist", "request", db, "--from", "asker", "--file", e.file("手作業"))["ref"].(string)
	e.refuse("not_work_item", "worklist", "answer", db, req, "--option", "push")
	e.refuse("not_work_item", "worklist", "reply", db, ref, "--file", e.file("x"))
	if len(e.pending(db)) != 2 {
		t.Fatal("拒んだ答えで work item が閉じた")
	}
	if r := e.run("worklist", "answer", db, ref); r.code != 2 {
		t.Fatalf("--option も --file も無い: %+v", r)
	}
}

func TestQuestionWithAWrongFormIsNotWritten(t *testing.T) {
	e := newEnv(t)
	db := e.worklistDB()
	opts := question["options"].([]any)
	for _, q := range []any{
		map[string]any{"options": opts, "recommendation": "電報", "raised_by": "x"},
		map[string]any{"options": opts, "recommendation": nil, "raised_by": "  "},
		map[string]any{"options": []any{map[string]any{"label": "メール"}}, "recommendation": nil, "raised_by": "x"},
		map[string]any{"options": []any{opts[0], opts[0]}, "recommendation": nil, "raised_by": "x"},
		map[string]any{"options": []any{"メール"}, "recommendation": nil, "raised_by": "x"},
		map[string]any{"options": opts, "raised_by": "x"},
		[]any{},
	} {
		e.refuse("bad_question", "worklist", "ask", db, "--from", "asker", "--file", e.file(wlBody), "--question-file", e.jsonFile(q))
	}
	e.refuse("empty_body", "worklist", "ask", db, "--from", "asker", "--file", e.file("\n"), "--question-file", e.jsonFile(question))
	e.refuse("unknown_writer", "worklist", "ask", db, "--from", "handler", "--file", e.file(wlBody), "--question-file", e.jsonFile(question))
	if len(e.pending(db)) != 0 {
		t.Fatal("拒んだ問いが積まれた")
	}
}

func TestReservedHeaderKeysAreRefused(t *testing.T) {
	e := newEnv(t)
	db := e.worklistDB()
	for _, h := range []string{`{"question": false}`, `{"options": []}`, `{"request": 1}`, `{"unresolved": "asker:1"}`, `{"option": "x"}`, `{"worklist": {}}`} {
		e.refuse("reserved_key", "worklist", "ask", db, "--from", "asker", "--file", e.file(wlBody), "--question-file", e.jsonFile(question), "--header-file", e.file(h))
		e.refuse("reserved_key", "worklist", "notify", db, "--from", "asker", "--file", e.file("x"), "--header-file", e.file(h))
	}
	e.refuse("bad_header", "worklist", "request", db, "--from", "asker", "--file", e.file("x"), "--header-file", e.file("[]"))
	e.ask(db, "--header-file", e.file(`{"qid": "Q1", "item": {"number": 2}}`))
	h := e.pending(db)[0]["header"].(map[string]any)
	if h["qid"] != "Q1" || len(h) != 2 {
		t.Fatalf("header %v", h)
	}
}

func TestReaskThread(t *testing.T) {
	e := newEnv(t)
	db := e.worklistDB()
	first := e.ask(db)
	human := e.answerFree(db, first, "両方")
	if len(e.pending(db)) != 0 {
		t.Fatal("答えた問いが出る")
	}
	current := e.reask(db, human, "どちらを先にしますか")
	items := e.pending(db)
	if len(items) != 1 || items[0]["ref"] != current || items[0]["first_ref"] != first || items[0]["text"] != wlBody {
		t.Fatalf("items %v", items)
	}
	thread := items[0]["thread"].([]any)
	if len(thread) != 2 {
		t.Fatalf("thread %v", thread)
	}
	t0, t1 := thread[0].(map[string]any), thread[1].(map[string]any)
	if t0["kind"] != "answer" || t0["from"] != "handler" || t0["ref"] != human || t0["text"] != "両方" || t0["option"] != nil ||
		t1["kind"] != "reask" || t1["from"] != "asker" || t1["ref"] != current {
		t.Fatalf("thread %v", thread)
	}
	r := e.refuse("not_current_row", "worklist", "answer", db, first, "--option", "push")
	if !strings.Contains(r.stderr, current) {
		t.Fatalf("今の行を示さない: %s", r.stderr)
	}
	e.refuse("not_current_row", "worklist", "reask", db, human, "--from", "asker", "--file", e.file("再び"))
	e.refuse("not_current_row", "worklist", "reask", db, first, "--from", "asker", "--file", e.file("再び"))
	last := e.ok("worklist", "answer", db, current, "--option", "push")["ref"].(string)
	if len(e.pending(db)) != 0 {
		t.Fatal("今の行に答えた後も出る")
	}
	e.refuse("not_own_item", "worklist", "reask", db, last, "--from", "handler", "--file", e.file("x"))
	e.refuse("empty_body", "worklist", "reask", db, last, "--from", "asker", "--file", e.file(" "))
	again := e.reask(db, last, "もう一度")
	thread = e.pending(db)[0]["thread"].([]any)
	var kinds []string
	for _, x := range thread {
		kinds = append(kinds, x.(map[string]any)["kind"].(string))
	}
	eqList(t, kinds, []string{"answer", "reask", "answer", "reask"})
	if thread[2].(map[string]any)["option"] != "push" {
		t.Fatalf("option %v", thread[2])
	}
	e.ok("cancel", db, again, "--from", "asker", "--file", e.file("会話で答えを受けた"))
	if len(e.pending(db)) != 0 {
		t.Fatal("取り消した問いが出る")
	}
}

func TestCanceledQuestionAndLateAnswer(t *testing.T) {
	e := newEnv(t)
	db := e.worklistDB()
	ref := e.ask(db)
	e.ok("cancel", db, ref, "--from", "asker", "--file", e.file("会話で答えを受けた"))
	if len(e.pending(db)) != 0 {
		t.Fatal("取り消した問いが出る")
	}
	e.refuse("already_canceled", "worklist", "answer", db, ref, "--option", "push")
	e.refuse("already_canceled", "worklist", "answer", db, ref, "--file", e.file("自由な文"))
	if n := len(rowsOf(e.ok("unread", db, "--reader", "asker"))); n != 0 {
		t.Fatalf("取り消した問いへの答えが書かれた: %d", n)
	}
	req := e.ok("worklist", "request", db, "--from", "asker", "--file", e.file("頼む"))["ref"].(string)
	e.ok("cancel", db, req, "--from", "asker", "--file", e.file("要らなくなった"))
	e.refuse("already_canceled", "worklist", "reply", db, req, "--file", e.file("済んだ"))
	// 応えた後に取り消された依頼は無い (cancel が already_replied で拒む) ので、reask の already_canceled は問い直しの後の取り消しで確かめる
	q := e.ask(db)
	human := e.answerFree(db, q, "両方")
	current := e.reask(db, human, "どちらを")
	e.ok("cancel", db, current, "--from", "asker", "--file", e.file("会話で受けた"))
	e.refuse("already_canceled", "worklist", "answer", db, current, "--option", "push")
}

func TestRequestAndReply(t *testing.T) {
	e := newEnv(t)
	db := e.worklistDB()
	ref := e.ok("worklist", "request", db, "--from", "asker", "--file", e.file("手作業で画面を開いてほしい"), "--header-file", e.file(`{"issue": "o/r#3"}`))["ref"].(string)
	it := e.pending(db)[0]
	if it["kind"] != "request" || it["header"].(map[string]any)["issue"] != "o/r#3" || len(it["options"].([]any)) != 0 || it["recommendation"] != nil || it["raised_by"] != nil {
		t.Fatalf("item %v", it)
	}
	e.refuse("empty_body", "worklist", "reply", db, ref, "--file", e.file(" "))
	f := e.file("済んだ")
	a := e.ok("worklist", "reply", db, ref, "--file", f, "--key", "r")
	b := e.ok("worklist", "reply", db, ref, "--file", f, "--key", "r")
	if a["ref"] != b["ref"] || b["created"] != false {
		t.Fatalf("鍵の書き直し %v %v", a, b)
	}
	e.refuse("already_replied", "worklist", "reply", db, ref, "--file", e.file("2 つ目"))
	if len(e.pending(db)) != 0 || len(rowsOf(e.ok("unread", db, "--reader", "handler"))) != 0 {
		t.Fatal("応えた依頼が残る")
	}
	current := e.reask(db, a["ref"].(string), "いつやりますか")
	e.refuse("not_current_row", "worklist", "reply", db, ref, "--file", e.file("x"))
	e.ok("worklist", "reply", db, current, "--file", e.file("今日"))
}

func TestNotificationAndWorklistAck(t *testing.T) {
	e := newEnv(t)
	db := e.worklistDB()
	ref := e.ok("worklist", "notify", db, "--from", "asker", "--file", e.file("決済の画面を見ました"), "--header-file", e.file(`{"session": "s1"}`))["ref"].(string)
	items := e.pending(db)
	if len(items) != 1 || items[0]["kind"] != "notification" || items[0]["ref"] != ref || items[0]["first_ref"] != ref || items[0]["header"].(map[string]any)["session"] != "s1" {
		t.Fatalf("items %v", items)
	}
	e.refuse("not_work_item", "worklist", "reply", db, ref, "--file", e.file("x"))
	got := e.ok("worklist", "ack", db, ref)
	eqList(t, toStrings(got["acked"]), []string{ref})
	got = e.ok("worklist", "ack", db, ref)
	eqList(t, toStrings(got["already"]), []string{ref})
	if len(e.pending(db)) != 0 {
		t.Fatal("確かめた知らせが出る")
	}
	q := e.ask(db)
	e.ok("worklist", "ack", db, q)
	if it := e.pending(db)[0]; it["acknowledged"] != true {
		t.Fatalf("acknowledged %v", it)
	}
	e.refuse("not_work_item", "worklist", "ack", db, "handler:1")
}

func TestWorklistCreate(t *testing.T) {
	e := newEnv(t)
	p := filepath.Join(e.dir, "g.db")
	got := e.ok("worklist", "create", p, "--asker", "driver", "--asker", "dialog", "--handler", "dashboard", "--label", "goal")
	eqList(t, toStrings(got["askers"]), []string{"dialog", "driver"})
	again := e.ok("worklist", "create", p, "--asker", "dialog", "--asker", "driver", "--handler", "dashboard", "--label", "goal")
	if again["created"] != false {
		t.Fatalf("書き直し %v", again)
	}
	e.refuse("exists", "worklist", "create", p, "--asker", "dialog", "--asker", "driver", "--label", "goal")
	e.refuse("bad_name", "worklist", "create", filepath.Join(e.dir, "x.db"), "--asker", "handler")
	rec := rowsOf(e.ok("rows", p, "--kind", "record"))
	if len(rec) != 1 || rec[0]["writer"] != "dashboard" || rec[0]["header"].(map[string]any)["worklist"].(map[string]any)["handler"] != "dashboard" {
		t.Fatalf("記録の行 %v", rec)
	}
	plain := e.db("plain.db", "a", "b")
	e.refuse("not_worklist", "worklist", "pending", plain)
}

func TestPendingAllAcrossLogbooks(t *testing.T) {
	e := newEnv(t)
	a := filepath.Join(e.dir, "a.db")
	b := filepath.Join(e.dir, "b.db")
	e.ok("worklist", "create", a, "--asker", "asker", "--label", "goal-7")
	e.ok("worklist", "create", b, "--asker", "asker", "--label", "design-grill")
	e.db("plain.db", "x")
	e.ask(a)
	e.ok("worklist", "request", b, "--from", "asker", "--file", e.file("頼む"))
	items := e.ok("worklist", "pending", "--all")["items"].([]any)
	labels := map[string]bool{}
	for _, it := range items {
		labels[it.(map[string]any)["label"].(string)] = true
	}
	if len(items) != 2 || !labels["goal-7"] || !labels["design-grill"] {
		t.Fatalf("items %v", items)
	}
	e.ok("close", a, "--by", "asker")
	items = e.ok("worklist", "pending", "--all")["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["label"] != "design-grill" {
		t.Fatalf("閉じた logbook の item %v", items)
	}
	if got := e.ok("worklist", "pending", a)["items"].([]any); len(got) != 0 {
		t.Fatalf("閉じた logbook の pending %v", got)
	}
	if r := e.run("worklist", "pending"); r.code != 2 {
		t.Fatalf("<db> も --all も無い: %+v", r)
	}
}

func TestWorklistWait(t *testing.T) {
	e := newEnv(t)
	db := e.worklistDB()
	ref := e.ask(db)
	r := e.run("worklist", "wait", db, "--reader", "asker", "--timeout", "0.2", "--interval", "0.05")
	if r.code != 3 || decode(t, r.stdout)["closed"] != false {
		t.Fatalf("時間切れ %+v", r)
	}
	e.ok("worklist", "answer", db, ref, "--option", "push")
	r = e.run("worklist", "wait", db, "--reader", "asker")
	lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if r.code != 0 || len(lines) != 1 || decode(t, lines[0])["body"] != "push" {
		t.Fatalf("wait %+v", r)
	}
	e.ok("ack", db, "--reader", "asker", decode(t, lines[0])["ref"].(string))
	e.ok("close", db, "--by", "asker")
	r = e.run("worklist", "wait", db, "--reader", "asker")
	if r.code != 3 || decode(t, r.stdout)["closed"] != true {
		t.Fatalf("閉じた logbook %+v", r)
	}
	e.refuse("not_logbook", "worklist", "wait", filepath.Join(e.dir, "none.db"), "--reader", "asker")
}
