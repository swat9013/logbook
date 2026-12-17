package main

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// parallel は同じ引数の呼び出しを n 個の process で並べて走らせる。
func (e *env) parallel(n int, args ...string) []result {
	out := make([]result, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c := e.cmd(args...)
			var so, se bytes.Buffer
			c.Stdout, c.Stderr = &so, &se
			err := c.Run()
			code := 0
			if c.ProcessState != nil {
				code = c.ProcessState.ExitCode()
			} else if err != nil {
				code = -1
			}
			out[i] = result{code, so.String(), se.String()}
		}(i)
	}
	wg.Wait()
	return out
}

// oneCreated は全部が exit 0 で、created: true が 1 つだけ、ref がそろうことを確かめる。
func oneCreated(t *testing.T, rs []result, key string) {
	t.Helper()
	created, ref := 0, ""
	for _, r := range rs {
		if r.code != 0 {
			t.Fatalf("exit %d: %s", r.code, r.stderr)
		}
		m := decode(t, r.stdout)
		if m["created"] == true {
			created++
		}
		if key != "" {
			if ref != "" && m[key] != ref {
				t.Fatalf("%s がそろわない: %v / %s", key, m[key], ref)
			}
			ref, _ = m[key].(string)
		}
	}
	if created != 1 {
		t.Fatalf("created: true が %d", created)
	}
}

func TestParallelRetriesDoNotDuplicateRows(t *testing.T) {
	e := newEnv(t)
	db := e.db("w.db", "a", "b")
	body := e.file("依頼")
	oneCreated(t, e.parallel(6, "post", db, "--from", "a", "--to", "b", "--kind", "request", "--file", body, "--key", "k"), "ref")
	if n := e.count(db, "logbook_a"); n != 1 {
		t.Fatalf("鍵の post の行が %d", n)
	}
	acked := 0
	for _, r := range e.parallel(6, "ack", db, "--reader", "b", "a:1") {
		if r.code != 0 {
			t.Fatalf("ack exit %d: %s", r.code, r.stderr)
		}
		acked += len(decode(t, r.stdout)["acked"].([]any))
	}
	if acked != 1 || e.count(db, "logbook_b") != 1 {
		t.Fatalf("ack が %d 件、行が %d", acked, e.count(db, "logbook_b"))
	}
	oneCreated(t, e.parallel(6, "close", db, "--by", "a"), "ref")
	if rows := rowsOf(e.ok("rows", db, "--kind", "close")); len(rows) != 1 {
		t.Fatalf("閉じる行が %d", len(rows))
	}
}

func TestParallelCreate(t *testing.T) {
	e := newEnv(t)
	p := filepath.Join(e.dir, "c", "w.db")
	oneCreated(t, e.parallel(6, "create", p, "--writer", "a", "--writer", "b", "--label", "x"), "path")
	entries, _ := os.ReadDir(filepath.Dir(p))
	if len(entries) != 1 {
		t.Fatalf("置き場に残った file: %v", entries)
	}
	q := filepath.Join(e.dir, "c", "wl.db")
	oneCreated(t, e.parallel(6, "worklist", "create", q, "--asker", "asker"), "path")
	if rows := rowsOf(e.ok("rows", q, "--kind", "record")); len(rows) != 1 {
		t.Fatalf("worklist の記録の行が %d", len(rows))
	}
}

func TestParallelWorklistReplyAndReask(t *testing.T) {
	e := newEnv(t)
	db := e.worklistDB()
	ref := e.ok("worklist", "request", db, "--from", "asker", "--file", e.file("頼む"))["ref"].(string)
	ok := 0
	for _, r := range e.parallel(6, "worklist", "reply", db, ref, "--file", e.file("済んだ")) {
		switch {
		case r.code == 0:
			ok++
		case r.code == 1 && strings.Contains(r.stderr, "already_replied"):
		default:
			t.Fatalf("reply: %+v", r)
		}
	}
	if ok != 1 {
		t.Fatalf("reply が %d 件通った", ok)
	}
	answer := rowsOf(e.ok("rows", db, "--writer", "handler", "--kind", "reply"))[0]["ref"].(string)
	ok = 0
	for _, r := range e.parallel(6, "worklist", "reask", db, answer, "--from", "asker", "--file", e.file("いつ")) {
		switch {
		case r.code == 0:
			ok++
		case r.code == 1 && strings.Contains(r.stderr, "not_current_row"):
		default:
			t.Fatalf("reask: %+v", r)
		}
	}
	if ok != 1 {
		t.Fatalf("reask が %d 件通った", ok)
	}
}

// (L40): 取り消しと応える行が並んでも、片方だけが通る。
func TestCancelRacesWithRepliesAndOnlyOneWins(t *testing.T) {
	e := newEnv(t)
	db := e.worklistDB()
	cancelBody, replyBody := e.file("要らなくなった"), e.file("済んだ")
	for round := 0; round < 5; round++ {
		ref := e.ok("worklist", "request", db, "--from", "asker", "--file", e.file("頼む"))["ref"].(string)
		q := e.ask(db)
		var rs [4]result
		var wg sync.WaitGroup
		calls := [][]string{
			{"cancel", db, ref, "--from", "asker", "--file", cancelBody},
			{"worklist", "reply", db, ref, "--file", replyBody},
			{"cancel", db, q, "--from", "asker", "--file", cancelBody},
			{"post", db, "--from", "asker", "--to", "asker", "--kind", "reply", "--file", replyBody, "--reply-to", q, "--first-reply"},
		}
		for i, args := range calls {
			wg.Add(1)
			go func(i int, args []string) {
				defer wg.Done()
				rs[i] = e.parallel(1, args...)[0]
			}(i, args)
		}
		wg.Wait()
		for pair := 0; pair < 2; pair++ {
			a, b := rs[pair*2], rs[pair*2+1]
			if (a.code == 0) == (b.code == 0) {
				t.Fatalf("round %d pair %d: 片方だけが通らない: %+v / %+v", round, pair, a, b)
			}
			loser := a
			if a.code == 0 {
				loser = b
			}
			if loser.code != 1 || !(strings.Contains(loser.stderr, "already_replied") || strings.Contains(loser.stderr, "already_canceled")) {
				t.Fatalf("round %d pair %d: 負けた側の理由 %+v", round, pair, loser)
			}
		}
	}
}

// (L33): lock を 5 秒待っても取れなければ、書かずに busy で exit 1。
func TestBusy(t *testing.T) {
	if testing.Short() {
		t.Skip("lock を 5 秒待つ")
	}
	e := newEnv(t)
	db := e.db("w.db", "a", "b")
	conn, err := sql.Open("sqlite", db)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if _, err := conn.Exec("BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	e.refuse("busy", "post", db, "--from", "a", "--to", "b", "--kind", "notice", "--file", e.file("x"), "--key", "k")
	if time.Since(start) < 4*time.Second {
		t.Fatalf("lock を待たずに諦めた: %v", time.Since(start))
	}
	if _, err := conn.Exec("ROLLBACK"); err != nil {
		t.Fatal(err)
	}
	if n := e.count(db, "logbook_a"); n != 0 {
		t.Fatalf("busy で行を書いた: %d", n)
	}
	e.ok("post", db, "--from", "a", "--to", "b", "--kind", "notice", "--file", e.file("x"), "--key", "k")
}

// (L30): 待つ間に logbook が閉じたら、時間切れを待たずに exit 3 で closed を示す。
func TestWaitingCommandsEndWhenTheLogbookCloses(t *testing.T) {
	e := newEnv(t)
	db := e.worklistDB()
	ref := e.ask(db)
	type waited struct {
		r       result
		elapsed time.Duration
	}
	start := func(args ...string) chan waited {
		ch := make(chan waited, 1)
		go func() {
			s := time.Now()
			rs := e.parallel(1, args...)
			ch <- waited{rs[0], time.Since(s)}
		}()
		return ch
	}
	ack := start("wait-ack", db, ref, "--timeout", "30", "--interval", "0.1")
	wait := start("worklist", "wait", db, "--reader", "asker", "--timeout", "30", "--interval", "0.1")
	time.Sleep(500 * time.Millisecond)
	e.ok("close", db, "--by", "asker")
	for name, ch := range map[string]chan waited{"wait-ack": ack, "worklist wait": wait} {
		select {
		case w := <-ch:
			if w.r.code != 3 || decode(t, strings.TrimSpace(w.r.stdout))["closed"] != true || w.elapsed > 10*time.Second {
				t.Fatalf("%s: %+v (%v)", name, w.r, w.elapsed)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("%s が閉じた後も待ち続けた", name)
		}
	}
}

func TestPathsWithURIMeaningfulCharacters(t *testing.T) {
	for _, name := range []string{"h#x.db", "q?mode=ro.db", "x%41.db", "sp ace.db"} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			dir := filepath.Join(e.dir, "d")
			p := filepath.Join(dir, name)
			e.ok("create", p, "--writer", "a", "--writer", "b")
			ref := e.post(p, "a", "b", "notice", "x")
			if got := rowsOf(e.ok("unread", p, "--reader", "b")); len(got) != 1 || got[0]["ref"] != ref {
				t.Fatalf("unread %v", got)
			}
			entries, _ := os.ReadDir(dir)
			var names []string
			for _, en := range entries {
				names = append(names, en.Name())
			}
			for _, n := range names {
				if n != name && !strings.HasPrefix(n, name+"-") {
					t.Fatalf("置き場に別の file がある: %v", names)
				}
			}
		})
	}
}

func TestCreateInAPlaceThatCannotHoldAFileIsAnArgumentError(t *testing.T) {
	e := newEnv(t)
	if r := e.run("create", "/dev/null/x.db", "--writer", "a"); r.code != 2 {
		t.Fatalf("create /dev/null/x.db: %+v", r)
	}
}
