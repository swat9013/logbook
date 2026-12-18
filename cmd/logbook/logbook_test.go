package main

import (
	"bufio"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const request = "決済の失敗の通知を実装してください\n  (字下げと 'quote' と末尾の改行も逐語で運ぶ)\n"

func TestRequestReachesItsOneRecipientVerbatimAndAckTellsTheSender(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "parent", "worker", "reviewer")
	ref := e.post(db, "parent", "worker", "request", request)
	if ref != "parent:1" {
		t.Fatalf("ref %s", ref)
	}
	r := e.run("wait-ack", db, ref, "--timeout", "0")
	if r.code != 3 || decode(t, r.stdout)["acknowledged"] != false {
		t.Fatalf("wait-ack before ack: %+v", r)
	}
	unread := rowsOf(e.ok("unread", db, "--reader", "worker"))
	if len(unread) != 1 || unread[0]["body"] != request || unread[0]["to"] != "worker" || unread[0]["kind"] != "request" {
		t.Fatalf("unread %v", unread)
	}
	if len(rowsOf(e.ok("unread", db, "--reader", "reviewer"))) != 0 {
		t.Fatal("宛先は 1 つ")
	}
	got := e.ok("ack", db, "--reader", "worker", ref)
	eqList(t, toStrings(got["acked"]), []string{ref})
	if len(rowsOf(e.ok("unread", db, "--reader", "worker"))) != 0 {
		t.Fatal("ack の後も未読に出る")
	}
	st := e.ok("wait-ack", db, ref, "--timeout", "0")
	if st["acknowledged"] != true || st["closed"] != false {
		t.Fatalf("wait-ack %v", st)
	}
}

func toStrings(v any) []string {
	out := []string{}
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestAckIsIdempotent(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "parent", "worker")
	ref := e.post(db, "parent", "worker", "notice", "x")
	e.ok("ack", db, "--reader", "worker", ref)
	got := e.ok("ack", db, "--reader", "worker", ref)
	eqList(t, toStrings(got["acked"]), nil)
	eqList(t, toStrings(got["already"]), []string{ref})
	if n := e.count(db, "logbook_worker"); n != 1 {
		t.Fatalf("ack の行が %d", n)
	}
	e.refuse("not_addressed", "ack", db, "--reader", "parent", ref)
	e.refuse("not_addressed", "ack", db, "--reader", "worker", "parent:99")
}

func TestIdempotencyKey(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "a", "b")
	body := e.file("依頼")
	first := e.ok("post", db, "--from", "a", "--to", "b", "--kind", "request", "--file", body, "--key", "k1")
	again := e.ok("post", db, "--from", "a", "--to", "b", "--kind", "request", "--file", body, "--key", "k1")
	if first["ref"] != again["ref"] || first["created"] != true || again["created"] != false {
		t.Fatalf("first %v again %v", first, again)
	}
	e.refuse("key_conflict", "post", db, "--from", "a", "--to", "b", "--kind", "request", "--file", e.file("別の本文"), "--key", "k1")
	if n := e.count(db, "logbook_a"); n != 1 {
		t.Fatalf("行が %d", n)
	}
	// 同じ鍵でも書き手が違えば別の行
	e.ok("post", db, "--from", "b", "--to", "a", "--kind", "notice", "--file", body, "--key", "k1")
	rec := e.ok("record", db, "--from", "a", "--file", body, "--key", "r1", "--header-file", e.file(`{"b": 1, "a": 2}`))
	rec2 := e.ok("record", db, "--from", "a", "--file", body, "--key", "r1", "--header-file", e.file(`{"a": 2, "b": 1}`))
	if rec["ref"] != rec2["ref"] || rec2["created"] != false {
		t.Fatalf("record %v %v", rec, rec2)
	}
	c1 := e.ok("cancel", db, "a:1", "--from", "a", "--file", body, "--key", "c1")
	c2 := e.ok("cancel", db, "a:1", "--from", "a", "--file", body, "--key", "c1")
	if c1["ref"] != c2["ref"] || c2["created"] != false {
		t.Fatalf("cancel %v %v", c1, c2)
	}
}

func TestSelfAddressedMessageIsAcknowledged(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "a", "b")
	ref := e.post(db, "a", "a", "notice", "自分への知らせ")
	if len(rowsOf(e.ok("unread", db, "--reader", "a"))) != 0 {
		t.Fatal("自分宛ての行が未読に出る")
	}
	rows := rowsOf(e.ok("rows", db, "--kind", "notice"))
	if len(rows) != 1 || rows[0]["ref"] != ref || rows[0]["acknowledged"] != true {
		t.Fatalf("rows %v", rows)
	}
}

func TestRecordRowsStayOutOfReadingLists(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "owner", "worker")
	ref := e.ok("record", db, "--from", "owner", "--file", e.file("状態"), "--header-file", e.file(`{"state": "open"}`))["ref"].(string)
	for _, args := range [][]string{{"unread", db, "--reader", "worker"}, {"open-requests", db, "--to", "worker"}, {"unhandled", db, "--to", "worker"}} {
		if len(rowsOf(e.ok(args...))) != 0 {
			t.Fatalf("%v に記録の行が出る", args)
		}
	}
	rows := rowsOf(e.ok("rows", db))
	if len(rows) != 1 || rows[0]["kind"] != "record" || rows[0]["to"] != nil || rows[0]["header"].(map[string]any)["state"] != "open" {
		t.Fatalf("rows %v", rows)
	}
	e.refuse("no_row", "post", db, "--from", "worker", "--to", "owner", "--kind", "reply", "--file", e.file("x"), "--reply-to", ref)
}

func TestCloseStopsWritesAndIsIdempotent(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "a", "b")
	ref := e.post(db, "a", "b", "request", "x")
	c := e.ok("close", db, "--by", "a", "--file", e.file("終えた"))
	if c["created"] != true {
		t.Fatalf("close %v", c)
	}
	again := e.ok("close", db, "--by", "b")
	if again["ref"] != c["ref"] || again["created"] != false {
		t.Fatalf("close again %v", again)
	}
	e.refuse("closed", "post", db, "--from", "a", "--to", "b", "--kind", "notice", "--file", e.file("x"))
	e.refuse("closed", "record", db, "--from", "a", "--file", e.file("x"))
	e.refuse("closed", "ack", db, "--reader", "b", ref)
	e.refuse("closed", "add-writer", db, "--writer", "c")
	e.refuse("closed", "cancel", db, ref, "--from", "a", "--file", e.file("x"))
	if rowsOf(e.ok("rows", db))[0]["body"] != "x" || e.ok("rows", db)["closed"] != true {
		t.Fatal("閉じた後も行は残る")
	}
	r := e.run("wait-ack", db, ref, "--timeout", "5")
	if r.code != 3 || decode(t, r.stdout)["closed"] != true {
		t.Fatalf("閉じた logbook の wait-ack: %+v", r)
	}
}

func TestFirstReply(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "a", "b", "h")
	ref := e.post(db, "a", "h", "request", "人への依頼")
	e.post(db, "h", "a", "reply", "画面の応え", "--reply-to", ref, "--first-reply")
	e.refuse("already_replied", "post", db, "--from", "b", "--to", "a", "--kind", "reply", "--file", e.file("会話の応え"), "--reply-to", ref, "--first-reply")
	// --first-reply の無い応える行は拒まない
	e.post(db, "b", "a", "reply", "2 つ目", "--reply-to", ref)
	canceled := e.post(db, "a", "h", "request", "取り消す依頼")
	e.ok("cancel", db, canceled, "--from", "a", "--file", e.file("要らなくなった"))
	e.refuse("already_canceled", "post", db, "--from", "h", "--to", "a", "--kind", "reply", "--file", e.file("x"), "--reply-to", canceled, "--first-reply")
	e.post(db, "h", "a", "reply", "--first-reply の無い応えは書ける", "--reply-to", canceled)
	e.refuse("not_addressed", "post", db, "--from", "b", "--to", "h", "--kind", "reply", "--file", e.file("x"), "--reply-to", ref)
	e.refuse("no_row", "post", db, "--from", "b", "--to", "a", "--kind", "reply", "--file", e.file("x"), "--reply-to", "a:99")
}

// 設計規則 (14): 並んで走る 2 つの process が同じ条件で書き、片方だけが通る。
func TestConcurrentFirstRepliesLetOnlyOneThrough(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "a", "h", "b")
	for round := 0; round < 5; round++ {
		ref := e.post(db, "a", "h", "request", "依頼")
		var wg sync.WaitGroup
		results := make([]result, 2)
		body := e.file("応え")
		for i, w := range []string{"h", "b"} {
			wg.Add(1)
			go func(i int, w string) {
				defer wg.Done()
				results[i] = e.run("post", db, "--from", w, "--to", "a", "--kind", "reply", "--file", body, "--reply-to", ref, "--first-reply")
			}(i, w)
		}
		wg.Wait()
		okCount := 0
		for _, r := range results {
			switch {
			case r.code == 0:
				okCount++
			case r.code == 1 && strings.Contains(r.stderr, "already_replied"):
			default:
				t.Fatalf("想定外の結果: %+v", r)
			}
		}
		if okCount != 1 {
			t.Fatalf("round %d: %d 件通った", round, okCount)
		}
	}
}

func TestCancel(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "parent", "worker", "reviewer")
	ref := e.post(db, "parent", "worker", "request", request)
	c := e.ok("cancel", db, ref, "--from", "parent", "--file", e.file("要らなくなった\n"))
	if c["ref"] != "parent:2" {
		t.Fatalf("cancel %v", c)
	}
	unread := rowsOf(e.ok("unread", db, "--reader", "worker"))
	if len(unread) != 2 || unread[0]["canceled"] != true || unread[1]["kind"] != "cancel" || unread[1]["cancels"] != ref || unread[1]["reply_to"] != nil {
		t.Fatalf("unread %v", unread)
	}
	if len(rowsOf(e.ok("open-requests", db, "--to", "worker"))) != 0 {
		t.Fatal("取り消した依頼が open-requests に出る")
	}
	eqList(t, refs(rowsOf(e.ok("unhandled", db, "--to", "worker"))), []string{"parent:2"})
	e.ok("wait-ack", db, ref, "--timeout", "0")
	e.refuse("already_canceled", "cancel", db, ref, "--from", "parent", "--file", e.file("再び"))
	e.refuse("empty_body", "cancel", db, ref, "--from", "parent", "--file", e.file(" \n"))
	other := e.post(db, "parent", "worker", "request", "2 つ目")
	e.refuse("not_own_request", "cancel", db, other, "--from", "reviewer", "--file", e.file("x"))
	notice := e.post(db, "parent", "worker", "notice", "知らせ")
	e.refuse("not_own_request", "cancel", db, notice, "--from", "parent", "--file", e.file("x"))
	e.post(db, "worker", "parent", "reply", "果たした", "--reply-to", other)
	e.refuse("already_replied", "cancel", db, other, "--from", "parent", "--file", e.file("x"))
}

func TestOpenRequestsAndUnhandled(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "parent", "worker", "reviewer")
	done := e.post(db, "parent", "worker", "request", "1")
	pending := e.post(db, "parent", "worker", "request", "2")
	notice := e.post(db, "parent", "worker", "notice", "3")
	unreadNotice := e.post(db, "parent", "worker", "notice", "4")
	e.ok("ack", db, "--reader", "worker", done, pending, notice)
	e.post(db, "worker", "parent", "reply", "果たした", "--reply-to", done)
	eqList(t, refs(rowsOf(e.ok("open-requests", db, "--to", "worker"))), []string{pending})
	eqList(t, refs(rowsOf(e.ok("unhandled", db, "--to", "worker"))), []string{pending, unreadNotice})
	e.post(db, "reviewer", "parent", "reply", "扱った", "--reply-to", unreadNotice)
	eqList(t, refs(rowsOf(e.ok("unhandled", db, "--to", "worker"))), []string{pending})
	e.refuse("unknown_writer", "unread", db, "--reader", "nobody")
}

func TestHeader(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "a", "b")
	e.post(db, "a", "b", "request", request, "--header-file", e.file(`{"issue": "o/r#230", "n": 1.50}`))
	h := rowsOf(e.ok("unread", db, "--reader", "b"))[0]["header"].(map[string]any)
	if h["issue"] != "o/r#230" || h["n"] != 1.5 {
		t.Fatalf("header %v", h)
	}
	for _, bad := range []string{"[]", "0", "null", `{"score": NaN}`, "{", `{"x": Infinity}`} {
		e.refuse("bad_header", "post", db, "--from", "a", "--to", "b", "--kind", "notice", "--file", e.file("x"), "--header-file", e.file(bad))
	}
}

func TestPostNeedsWritersThatHaveASlot(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "a", "b")
	e.refuse("unknown_writer", "post", db, "--from", "a", "--to", "everyone", "--kind", "notice", "--file", e.file("x"))
	e.refuse("unknown_writer", "post", db, "--from", "stranger", "--to", "b", "--kind", "notice", "--file", e.file("x"))
}

func TestWrittenRowsAreNeitherRewrittenNorDeleted(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "a", "b")
	e.post(db, "a", "b", "notice", "x")
	conn, err := sql.Open("sqlite", db)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, stmt := range []string{"UPDATE logbook_a SET body = 'y'", "DELETE FROM logbook_a"} {
		if _, err := conn.Exec(stmt); err == nil || !strings.Contains(err.Error(), "書き換えも消しもしない") {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	var mode string
	if err := conn.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal_mode %s %v", mode, err)
	}
}

// 設計規則 (13): logbook の file は書き込み先のほかの表を持たず、持つ file は拒む。
func TestFileThatIsNotALogbookIsNotRead(t *testing.T) {
	e := newEnv(t)
	e.refuse("not_logbook", "unread", filepath.Join(e.dir, "none.db"), "--reader", "a")
	other := filepath.Join(e.dir, "other.db")
	conn, _ := sql.Open("sqlite", other)
	if _, err := conn.Exec("CREATE TABLE logbook_a (id INTEGER); CREATE TABLE notes (text TEXT)"); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	e.refuse("not_logbook", "unread", other, "--reader", "a")
	e.refuse("exists", "create", other, "--writer", "a")

	db := e.db("w.db", "a", "b")
	conn, _ = sql.Open("sqlite", db)
	defer conn.Close()
	rs, _ := conn.Query("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
	var names []string
	for rs.Next() {
		var n string
		rs.Scan(&n)
		names = append(names, n)
	}
	rs.Close()
	eqList(t, names, []string{"logbook_a", "logbook_b"})
}

func TestCreate(t *testing.T) {
	e := newEnv(t)
	p := filepath.Join(e.dir, "work", "w.db")
	first := e.ok("create", p, "--writer", "b", "--writer", "a", "--label", "issue-42")
	if first["created"] != true || first["path"] == "" {
		t.Fatalf("create %v", first)
	}
	eqList(t, toStrings(first["writers"]), []string{"a", "b"})
	again := e.ok("create", p, "--writer", "a", "--writer", "b", "--label", "issue-42")
	if again["created"] != false {
		t.Fatalf("create again %v", again)
	}
	e.refuse("exists", "create", p, "--writer", "a")
	e.refuse("exists", "create", p, "--writer", "a", "--writer", "b", "--label", "other")
	e.refuse("bad_name", "create", filepath.Join(e.dir, "bad.db"), "--writer", "Bad-Name")
	entries, _ := os.ReadDir(filepath.Join(e.dir, "work"))
	if len(entries) != 1 {
		t.Fatalf("置き場に一時の file が残る: %v", entries)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "bad.db")); err == nil {
		t.Fatal("書き手の名前が違う create が file を残した")
	}
}

func TestAddWriter(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "parent", "worker")
	ref := e.post(db, "parent", "worker", "request", "x")
	got := e.ok("add-writer", db, "--writer", "late")
	eqList(t, toStrings(got["writers"]), []string{"late", "parent", "worker"})
	to := e.post(db, "parent", "late", "notice", "足した行")
	e.ok("ack", db, "--reader", "late", to)
	e.post(db, "late", "parent", "reply", "受けた")
	e.refuse("writer_exists", "add-writer", db, "--writer", "other", "--writer", "worker")
	if rows := rowsOf(e.ok("rows", db, "--writer", "other")); len(rows) != 0 {
		t.Fatal("一部だけ足した")
	}
	if rowsOf(e.ok("unread", db, "--reader", "worker"))[0]["ref"] != ref {
		t.Fatal("足す前の行が残らない")
	}
}

func TestRowsCursor(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "a", "b")
	e.post(db, "a", "b", "notice", "1")
	e.post(db, "b", "a", "notice", "2")
	first := e.ok("rows", db)
	cur := first["cursor"].(map[string]any)
	if cur["a"] != 1.0 || cur["b"] != 1.0 || first["closed"] != false {
		t.Fatalf("cursor %v", first)
	}
	e.post(db, "a", "b", "notice", "3")
	next := rowsOf(e.ok("rows", db, "--after", "a:1", "--after", "b:1"))
	eqList(t, refs(next), []string{"a:2"})
	if r := e.run("rows", db, "--after", "a:1", "--after", "a:2"); r.code != 2 {
		t.Fatalf("同じ書き手の --after 2 つ: %+v", r)
	}
	eqList(t, refs(rowsOf(e.ok("rows", db, "--writer", "a", "--kind", "notice"))), []string{"a:1", "a:2"})
}

func TestArgumentErrorsExit2(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "a", "b")
	for _, args := range [][]string{
		{"post", db, "--from", "a", "--to", "b", "--kind", "shout", "--file", e.file("x")},
		{"post", db, "--from", "a", "--to", "b", "--kind", "notice"},
		{"post", db, "--from", "a", "--to", "b", "--kind", "notice", "--file", filepath.Join(e.dir, "none.txt")},
		{"post", db, "--from", "a", "--to", "b", "--kind", "notice", "--file", e.file("x"), "--header-file", filepath.Join(e.dir, "none.json")},
		{"guide", "nothing"},
		{"nothing"},
		{"ack", db, "--reader", "b", "not-a-ref"},
		{"wait-ack", db, "a:1", "--timeout", "-1"},
	} {
		if r := e.run(args...); r.code != 2 {
			t.Fatalf("%v: exit %d (want 2) %s", args, r.code, r.stderr)
		}
	}
}

func TestIndex(t *testing.T) {
	e := newEnv(t)
	a := e.db("a.db", "o")
	b := filepath.Join(e.dir, "b.db")
	e.ok("create", b, "--writer", "o", "--label", "issue-42")
	list := e.ok("index")["logbooks"].([]any)
	if len(list) != 2 {
		t.Fatalf("index %v", list)
	}
	labels := map[string]any{}
	for _, l := range list {
		m := l.(map[string]any)
		labels[m["path"].(string)] = m["label"]
		if len(m) != 4 || m["closed"] != false || m["created_at"] == "" {
			t.Fatalf("項 %v", m)
		}
	}
	ra, _ := filepath.EvalSymlinks(a)
	rb, _ := filepath.EvalSymlinks(b)
	if labels[rb] != "issue-42" || labels[ra] != nil {
		t.Fatalf("labels %v", labels)
	}
	e.ok("close", b, "--by", "o")
	if l := e.ok("index")["logbooks"].([]any); len(l) != 1 {
		t.Fatalf("閉じた logbook が出る: %v", l)
	}
	if l := e.ok("index", "--all")["logbooks"].([]any); len(l) != 2 {
		t.Fatalf("--all: %v", l)
	}
	os.Remove(a)
	if l := e.ok("index", "--all")["logbooks"].([]any); len(l) != 1 {
		t.Fatalf("file の無い項: %v", l)
	}
	entries, _ := os.ReadDir(filepath.Join(e.state, "logbook", "index"))
	if len(entries) != 1 {
		t.Fatalf("file の無い項が消えない: %v", entries)
	}
	os.WriteFile(filepath.Join(e.state, "logbook", "index", "broken.json"), []byte("{"), 0o644)
	r := e.run("index", "--all")
	if r.code != 0 || !strings.Contains(r.stderr, "broken.json") {
		t.Fatalf("読めない項: %+v", r)
	}
	// register
	plain := filepath.Join(e.dir, "plain.db")
	conn, _ := sql.Open("sqlite", plain)
	conn.Exec("CREATE TABLE logbook_x (id INTEGER PRIMARY KEY AUTOINCREMENT, at TEXT NOT NULL, kind TEXT NOT NULL, recipient TEXT, body TEXT, header TEXT NOT NULL, of_writer TEXT, of_id INTEGER, key TEXT)")
	conn.Close()
	reg := e.ok("register", plain, "--label", "手で作った")
	if len(reg) != 2 || reg["path"] != canonicalTailPath(t, plain) || reg["label"] != "手で作った" {
		t.Fatalf("register %v", reg)
	}
	e.refuse("not_logbook", "register", filepath.Join(e.dir, "none.db"))
}

func TestWatch(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "parent", "worker", "reviewer")
	before := e.post(db, "worker", "parent", "notice", "終えた")
	e.post(db, "parent", "worker", "request", "他の宛先")
	c := e.cmd("watch", db, "--reader", "parent", "--interval", "0.1")
	out, _ := c.StdoutPipe()
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer c.Process.Kill()
	lines := bufio.NewScanner(out)
	next := func() map[string]any {
		t.Helper()
		done := make(chan bool)
		go func() { done <- lines.Scan() }()
		select {
		case ok := <-done:
			if !ok {
				t.Fatal("watch が止まった")
			}
		case <-time.After(10 * time.Second):
			t.Fatal("watch が出さない")
		}
		return decode(t, lines.Text())
	}
	if got := next(); got["ref"] != before {
		t.Fatalf("起動したときの行 %v", got)
	}
	after := e.post(db, "reviewer", "parent", "reply", "指摘なし")
	if got := next(); got["ref"] != after {
		t.Fatalf("後の行 %v", got)
	}
	e.ok("close", db, "--by", "worker")
	if got := next(); got["kind"] != "close" {
		t.Fatalf("閉じる行 %v", got)
	}
	if err := c.Wait(); err != nil {
		t.Fatalf("閉じた後の exit: %v", err)
	}
}

func TestWaitAckTimesOut(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "a", "b")
	ref := e.post(db, "a", "b", "request", "x")
	start := time.Now()
	r := e.run("wait-ack", db, ref, "--timeout", "0.3", "--interval", "0.1")
	if r.code != 3 || time.Since(start) < 300*time.Millisecond {
		t.Fatalf("wait-ack: %+v", r)
	}
	e.post(db, "b", "a", "reply", "断る", "--reply-to", ref)
	if st := e.ok("wait-ack", db, ref, "--timeout", "0"); st["replied"] != true || st["acknowledged"] != false {
		t.Fatalf("応える行の後: %v", st)
	}
	e.refuse("no_row", "wait-ack", db, "a:99", "--timeout", "0")
}

func TestVersionAndGuide(t *testing.T) {
	e := newEnv(t)
	v := e.ok("version")
	if v["contract"] != 1.0 || v["version"] == "" {
		t.Fatalf("version %v", v)
	}
	toc := e.run("guide")
	if toc.code != 0 || !strings.Contains(toc.stdout, "logbook guide worklist") {
		t.Fatalf("guide: %+v", toc)
	}
	// 契約の subcommand が使い方の文書に載る
	lb := e.run("guide", "logbook").stdout
	for _, sub := range []string{"create", "add-writer", "register", "post", "record", "cancel", "ack", "close", "rows", "tail", "unread", "open-requests", "unhandled", "wait-ack", "watch", "index"} {
		if !strings.Contains(lb, "logbook "+sub+" ") && !strings.Contains(lb, "logbook "+sub+"`") {
			t.Errorf("guide logbook に logbook %s が無い", sub)
		}
	}
	wl := e.run("guide", "worklist").stdout
	for _, sub := range []string{"create", "ask", "request", "notify", "answer", "reply", "reask", "ack", "pending", "wait"} {
		if !strings.Contains(wl, "logbook worklist "+sub+" ") && !strings.Contains(wl, "logbook worklist "+sub+"`") {
			t.Errorf("guide worklist に logbook worklist %s が無い", sub)
		}
	}
	for _, s := range []string{lb, wl} {
		if strings.Contains(s, "CLAUDE_SKILL_DIR") || strings.Contains(s, "SKILL.md") {
			t.Error("使い方の文書が host の機能を前提にしている")
		}
	}
}
