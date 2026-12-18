package main

import (
	"bufio"
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestTailShowsRecentRowsAndFollowsThroughClose(t *testing.T) {
	e := newEnv(t)
	db := e.db("tail.db", "a", "z")
	for i := 1; i <= 12; i++ {
		e.post(db, "z", "a", "notice", fmt.Sprintf("本文 %d", i))
	}
	next, finish, _ := startTail(t, e, db)
	for i := 3; i <= 12; i++ {
		want := fmt.Sprintf("z:%d z -> a notice %q", i, fmt.Sprintf("本文 %d", i))
		if got := next(); got != want {
			t.Fatalf("tail: got %q, want %q", got, want)
		}
	}

	e.ok("add-writer", db, "--writer", "b")
	first := e.post(db, "b", "a", "request", "新着")
	if got, want := next(), first+` b -> a request "新着"`; got != want {
		t.Fatalf("tail: got %q, want %q", got, want)
	}
	last := e.post(db, "z", "a", "reply", "返答")
	closed := e.ok("close", db, "--by", "a")["ref"].(string)
	if got, want := next(), last+` z -> a reply "返答"`; got != want {
		t.Fatalf("tail: got %q, want %q", got, want)
	}
	if got, want := next(), closed+` a -> - close ""`; got != want {
		t.Fatalf("tail: got %q, want %q", got, want)
	}
	if got := finish(); got.code != 0 || got.stderr != "" {
		t.Fatalf("tail after close: %+v", got)
	}
}

func TestTailEscapesMultilineBodyAndTerminalControls(t *testing.T) {
	e := newEnv(t)
	db := e.db("escape.db", "a", "b")
	ref := e.post(db, "b", "a", "notice", "1 行目\n2 行目\r\t\x1b[2J\u202e")
	e.ok("close", db, "--by", "b")

	got := e.run("tail", db)
	want := ref + ` b -> a notice "1 行目\n2 行目\r\t\x1b[2J\u202e"` + "\n" + `b:2 b -> - close ""` + "\n"
	if got.code != 0 || got.stdout != want {
		t.Fatalf("tail: %+v, want stdout %q", got, want)
	}
}

func TestTailLeavesObservedNoticeUnread(t *testing.T) {
	e := newEnv(t)
	db := e.db("unread.db", "a", "b")
	ref := e.post(db, "b", "a", "notice", "本文")
	e.ok("close", db, "--by", "b")

	if got := e.run("tail", db); got.code != 0 {
		t.Fatalf("tail: %+v", got)
	}
	eqList(t, refs(rowsOf(e.ok("unread", db, "--reader", "a"))), []string{ref})
}

func TestTailDistinguishesAbsentBodyFromEmptyBody(t *testing.T) {
	e := newEnv(t)
	db := e.db("body.db", "a", "b")
	ref := e.post(db, "a", "b", "notice", "")
	e.ok("ack", db, "--reader", "b", ref)
	e.ok("close", db, "--by", "b")

	got := e.run("tail", db)
	want := "a:1 a -> b notice \"\"\nb:1 b -> - ack\nb:2 b -> - close \"\"\n"
	if got.code != 0 || got.stdout != want {
		t.Fatalf("tail: %+v, want stdout %q", got, want)
	}
}

func TestTailOrdersWritersByTimeWithoutReversingTheirRows(t *testing.T) {
	e := newEnv(t)
	db := e.db("order.db", "a", "z")
	e.post(db, "z", "a", "notice", "earliest")
	e.post(db, "a", "z", "notice", "first from a")
	e.post(db, "a", "z", "notice", "clock went backward")
	e.post(db, "z", "a", "notice", "same second as a")
	e.ok("close", db, "--by", "z")

	// 固定時刻の fixture を一時 DB に作り、システム時計には触れない。
	conn, err := sql.Open("sqlite", db)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, stmt := range []string{
		"DROP TRIGGER logbook_a_no_update",
		"DROP TRIGGER logbook_z_no_update",
		"UPDATE logbook_a SET at = CASE id WHEN 1 THEN '2026-12-18T00:00:02Z' ELSE '2026-12-18T00:00:00Z' END",
		"UPDATE logbook_z SET at = CASE id WHEN 1 THEN '2026-12-18T00:00:01Z' WHEN 2 THEN '2026-12-18T00:00:02Z' ELSE '2026-12-18T00:00:00Z' END",
	} {
		if _, err := conn.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}

	got := e.run("tail", db)
	want := strings.Join([]string{
		`z:1 z -> a notice "earliest"`,
		`a:1 a -> z notice "first from a"`,
		`a:2 a -> z notice "clock went backward"`,
		`z:2 z -> a notice "same second as a"`,
		`z:3 z -> - close ""`,
		"",
	}, "\n")
	if got.code != 0 || got.stdout != want {
		t.Fatalf("tail: %+v, want stdout %q", got, want)
	}
}

func TestTailOnClosedLogbookIncludesClose(t *testing.T) {
	e := newEnv(t)
	db := e.db("closed.db", "a", "z")
	ref := e.post(db, "z", "a", "notice", "本文")
	closed := e.ok("close", db, "--by", "a", "--file", e.file("完了"))["ref"].(string)

	next, finish, _ := startTail(t, e, db)
	for _, want := range []string{ref + ` z -> a notice "本文"`, closed + ` a -> - close "完了"`} {
		if got := next(); got != want {
			t.Fatalf("tail: got %q, want %q", got, want)
		}
	}
	if got := finish(); got.code != 0 || got.stderr != "" {
		t.Fatalf("tail on closed logbook: %+v", got)
	}
}

func TestTailCarriesWriterMaxTimeAcrossReads(t *testing.T) {
	e := newEnv(t)
	db := e.db("clock.db", "a", "z")
	conn, err := sql.Open("sqlite", db)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Exec(`INSERT INTO logbook_a (at, kind, recipient, body, header)
		VALUES ('2026-12-18T00:00:03Z', 'notice', 'z', 'first', '{}')`); err != nil {
		t.Fatal(err)
	}

	next, finish, _ := startTail(t, e, db)
	if got, want := next(), `a:1 a -> z notice "first"`; got != want {
		t.Fatalf("tail: got %q, want %q", got, want)
	}

	// 新着を同じ読み取りに含めるため、両方の行を一度に commit する。
	tx, err := conn.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		`INSERT INTO logbook_a (at, kind, recipient, body, header)
			VALUES ('2026-12-18T00:00:00Z', 'notice', 'z', 'clock went backward', '{}')`,
		`INSERT INTO logbook_z (at, kind, recipient, body, header)
			VALUES ('2026-12-18T00:00:02Z', 'notice', 'a', 'second writer', '{}')`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	e.ok("close", db, "--by", "z")

	for _, want := range []string{
		`z:1 z -> a notice "second writer"`,
		`a:2 a -> z notice "clock went backward"`,
		`z:2 z -> - close ""`,
	} {
		if got := next(); got != want {
			t.Fatalf("tail: got %q, want %q", got, want)
		}
	}
	if got := finish(); got.code != 0 || got.stderr != "" {
		t.Fatalf("tail after close: %+v", got)
	}
}

func TestTailStopsOnInterrupt(t *testing.T) {
	e := newEnv(t)
	db := e.db("interrupt.db", "a", "z")
	e.post(db, "z", "a", "notice", "本文")
	next, finish, interrupt := startTail(t, e, db)
	next()
	interrupt()
	if got := finish(); got.code != 0 || got.stderr != "" {
		t.Fatalf("tail after Ctrl+C: %+v", got)
	}
}

func TestTailStopsOnInterruptWithBlockedOutput(t *testing.T) {
	e := newEnv(t)
	db := e.db("blocked-pipe.db", "a")
	e.ok("record", db, "--from", "a", "--file", e.file(strings.Repeat("x", 2<<20)))

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	if err := reader.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}

	cmd := e.cmd("tail", db)
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = writer, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	waited := false
	defer func() {
		if !waited {
			cmd.Process.Kill()
			<-done
		}
	}()

	// 出力が始まったことだけを確かめ、pipe の残りを読まずに中断する。
	if _, err := io.ReadFull(reader, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		waited = true
		if err != nil || stderr.Len() != 0 {
			t.Fatalf("tail after Ctrl+C: %v, stderr %q", err, stderr.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("tail did not exit on Ctrl+C while stdout was blocked")
	}
}

func TestTailReportsUnreadableLogbook(t *testing.T) {
	e := newEnv(t)
	e.refuse("not_logbook", "tail", filepath.Join(e.dir, "missing.db"))
}

func TestTailReportsLogbookRemovalWhileFollowing(t *testing.T) {
	e := newEnv(t)
	db := e.db("removed.db", "a", "z")
	e.post(db, "z", "a", "notice", "本文")
	next, finish, _ := startTail(t, e, db)
	next()
	if err := os.Remove(db); err != nil {
		t.Fatal(err)
	}
	got := finish()
	if got.code != 1 || decode(t, got.stderr)["error"] != "not_logbook" {
		t.Fatalf("tail after removal: %+v", got)
	}
}

func TestTailReportsLogbookReplacementWhileFollowing(t *testing.T) {
	e := newEnv(t)
	db := e.db("original.db", "a")
	e.ok("record", db, "--from", "a", "--file", e.file("original"))
	replacement := e.db("replacement.db", "a")
	e.ok("close", replacement, "--by", "a")

	next, finish, _ := startTail(t, e, db)
	if got, want := next(), `a:1 a -> - record "original"`; got != want {
		t.Fatalf("tail: got %q, want %q", got, want)
	}
	if err := os.Rename(replacement, db); err != nil {
		t.Fatal(err)
	}

	got := finish()
	if got.code != 1 || decode(t, got.stderr)["error"] != "logbook_replaced" {
		t.Fatalf("tail after replacement: %+v", got)
	}
}

func TestTailReportsBrokenOutputPipe(t *testing.T) {
	e := newEnv(t)
	db := e.db("broken-pipe.db", "a", "z")
	e.post(db, "z", "a", "notice", "本文")
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	reader.Close()
	defer writer.Close()
	cmd := e.cmd("tail", db)
	cmd.Stdout = writer
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("tail with broken output pipe: %v, stderr %q", err, stderr.String())
	}
	if got := decode(t, stderr.String())["error"]; got != "output_error" {
		t.Fatalf("tail with broken output pipe: error %v", got)
	}
}

func TestTailWithoutDBShowsTenRowsAcrossOpenBooks(t *testing.T) {
	e := newEnv(t)
	first := e.db("first\x1b\n/shared.db", "a", "b")
	second := e.db("second/shared.db", "a", "b")
	closed := e.db("closed.db", "a")
	e.post(closed, "a", "a", "notice", "closed before startup")
	e.ok("close", closed, "--by", "a")
	for i := 1; i <= 12; i++ {
		db := first
		if i%2 == 0 {
			db = second
		}
		e.post(db, "a", "b", "notice", fmt.Sprintf("row %d", i))
	}
	for offset, db := range []string{first, second} {
		conn, err := sql.Open("sqlite", db)
		if err != nil {
			t.Fatal(err)
		}
		_, err = conn.Exec("DROP TRIGGER logbook_a_no_update; UPDATE logbook_a SET at = printf('2026-01-01T00:00:%02dZ', id*2-1+?)", offset)
		conn.Close()
		if err != nil {
			t.Fatal(err)
		}
	}

	next, finish, interrupt := startTail(t, e)
	for i := 3; i <= 12; i++ {
		db := first
		if i%2 == 0 {
			db = second
		}
		want := fmt.Sprintf("%q a:%d a -> b notice %q", canonicalTailPath(t, db), (i+1)/2, fmt.Sprintf("row %d", i))
		if got := next(); got != want {
			t.Fatalf("tail: got %q, want %q", got, want)
		}
	}
	interrupt()
	if got := finish(); got.code != 0 || got.stderr != "" {
		t.Fatalf("tail after Ctrl+C: %+v", got)
	}
}

func TestTailWithoutDBFollowsNewWriterAndLeavesNoticeUnread(t *testing.T) {
	e := newEnv(t)
	db := e.db("registered.db", "a")
	e.ok("record", db, "--from", "a", "--file", e.file("ready"))
	next, finish, interrupt := startTail(t, e)
	assertTailRow(t, next(), db, `a:1 a -> - record "ready"`)

	e.ok("add-writer", db, "--writer", "c")
	ref := e.post(db, "c", "a", "notice", "still unread")
	assertTailRow(t, next(), db, ref+` c -> a notice "still unread"`)
	eqList(t, refs(rowsOf(e.ok("unread", db, "--reader", "a"))), []string{ref})
	interrupt()
	if got := finish(); got.code != 0 || got.stderr != "" {
		t.Fatalf("tail after Ctrl+C: %+v", got)
	}
}

func TestTailWithDoubleDashFollowsNewRegistrationsAfterAllBooksClose(t *testing.T) {
	e := newEnv(t)
	first := e.db("first.db", "a", "b")
	e.post(first, "a", "b", "notice", "ready")
	next, finish, interrupt := startTail(t, e, "--")
	assertTailRow(t, next(), first, `a:1 a -> b notice "ready"`)
	e.ok("close", first, "--by", "a")
	assertTailRow(t, next(), first, `a:2 a -> - close ""`)

	second := e.db("short-lived.db", "b")
	e.ok("record", second, "--from", "b", "--file", e.file("short-lived"))
	e.ok("close", second, "--by", "b")
	assertTailRow(t, next(), second, `b:1 b -> - record "short-lived"`)
	assertTailRow(t, next(), second, `b:2 b -> - close ""`)
	interrupt()
	if got := finish(); got.code != 0 || got.stderr != "" {
		t.Fatalf("tail after Ctrl+C: %+v", got)
	}
}

func TestTailWithoutDBIsolatesBrokenBooksAndKeepsTheirRegistrations(t *testing.T) {
	e := newEnv(t)
	missing := e.db("missing.db", "a")
	replaced := e.db("replaced.db", "a")
	broken := e.db("broken.db", "a")
	healthy := e.db("healthy.db", "a", "b")
	for _, db := range []*string{&missing, &replaced, &broken} {
		*db = canonicalTailPath(t, *db)
	}
	e.post(healthy, "a", "b", "notice", "ready")
	next, finish, interrupt := startTail(t, e)
	assertTailRow(t, next(), healthy, `a:1 a -> b notice "ready"`)

	if err := os.Rename(missing, missing+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(replaced, replaced+".saved"); err != nil {
		t.Fatal(err)
	}
	brokenContents, err := os.ReadFile(broken)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(broken, []byte("invalid SQLite"), 0o600); err != nil {
		t.Fatal(err)
	}
	// 別の inode を先に用意して、追跡中の path に置く。
	other := newEnv(t)
	replacement := other.db("replacement.db", "a")
	other.ok("record", replacement, "--from", "a", "--file", other.file("replacement"))
	if err := os.Rename(replacement, replaced); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"after failures", "still following"} {
		ref := e.post(healthy, "a", "b", "notice", text)
		assertTailRow(t, next(), healthy, ref+` a -> b notice `+strconv.Quote(text))
	}
	interrupt()
	got := finish()
	if got.code != 0 {
		t.Fatalf("tail after Ctrl+C: %+v", got)
	}
	for _, db := range []string{missing, replaced, broken} {
		if count := strings.Count(got.stderr, strconv.Quote(db)); count != 1 {
			t.Errorf("tail warned about %q %d times: %q", db, count, got.stderr)
		}
	}
	for _, db := range []string{missing, replaced} {
		if err := os.Rename(db+".saved", db); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(broken, brokenContents, 0o600); err != nil {
		t.Fatal(err)
	}
	listed := e.ok("index")["logbooks"].([]any)
	var paths []string
	for _, entry := range listed {
		paths = append(paths, entry.(map[string]any)["path"].(string))
	}
	slices.Sort(paths)
	want := []string{missing, replaced, broken, canonicalTailPath(t, healthy)}
	slices.Sort(want)
	eqList(t, paths, want)
}

func TestTailWithoutDBReadsLegacyRegistration(t *testing.T) {
	e := newEnv(t)
	db := e.db("legacy.db", "a")
	e.ok("record", db, "--from", "a", "--file", e.file("legacy book"))
	dir := filepath.Join(e.state, "logbook", "index")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected one registration: %v, %v", entries, err)
	}
	item := filepath.Join(dir, entries[0].Name())
	entry, err := json.Marshal(map[string]any{
		"path":       canonicalTailPath(t, db),
		"label":      nil,
		"created_at": "2026-01-01T00:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(item, entry, 0o600); err != nil {
		t.Fatal(err)
	}

	next, finish, interrupt := startTail(t, e)
	assertTailRow(t, next(), db, `a:1 a -> - record "legacy book"`)
	interrupt()
	if got := finish(); got.code != 0 || got.stderr != "" {
		t.Fatalf("tail with a legacy registration: %+v", got)
	}
}

func TestTailWithoutDBSkipsFIFOIndexEntry(t *testing.T) {
	e := newEnv(t)
	db := e.db("healthy.db", "a")
	e.ok("record", db, "--from", "a", "--file", e.file("ready"))
	fifo := filepath.Join(e.state, "logbook", "index", "fifo.json")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	next, finish, interrupt := startTailWithTimeout(t, e, 3*time.Second)
	assertTailRow(t, next(), db, `a:1 a -> - record "ready"`)
	interrupt()
	if got := finish(); got.code != 0 || !strings.Contains(got.stderr, "fifo.json") {
		t.Fatalf("tail with a FIFO index entry: %+v", got)
	}
}

func TestTailWithoutDBKeepsFollowingDuringLockAndSkipsRecoveryHistory(t *testing.T) {
	e := newEnv(t)
	locked := e.db("locked.db", "a")
	healthy := e.db("healthy.db", "a")
	for i := range 10 {
		e.ok("record", locked, "--from", "a", "--file", e.file(fmt.Sprintf("old %d", i)))
	}
	e.ok("record", healthy, "--from", "a", "--file", e.file("ready"))
	db, err := sql.Open("sqlite", locked)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA journal_mode=DELETE; BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	next, finish, interrupt := startTailWithTimeout(t, e, 3*time.Second)
	assertTailRow(t, next(), healthy, `a:1 a -> - record "ready"`)
	e.ok("record", healthy, "--from", "a", "--file", e.file("while locked"))
	assertTailRow(t, next(), healthy, `a:2 a -> - record "while locked"`)

	if _, err := db.Exec("COMMIT"); err != nil {
		t.Fatal(err)
	}
	// Give tail a chance to establish the recovered book's cursor.
	time.Sleep(time.Second)
	e.ok("record", locked, "--from", "a", "--file", e.file("after recovery"))
	assertTailRow(t, next(), locked, `a:11 a -> - record "after recovery"`)
	interrupt()
	if got := finish(); got.code != 0 || !strings.Contains(got.stderr, "logbook の lock") || strings.Count(got.stderr, "\n") != 1 {
		t.Fatalf("tail after lock recovery: %+v", got)
	}
}

func TestTailWithoutDBFollowsReregistrationAtSamePath(t *testing.T) {
	e := newEnv(t)
	anchor := e.db("anchor.db", "a")
	db := e.db("reused.db", "a")
	e.ok("record", anchor, "--from", "a", "--file", e.file("ready"))
	next, finish, interrupt := startTailWithTimeout(t, e, 3*time.Second)
	assertTailRow(t, next(), anchor, `a:1 a -> - record "ready"`)
	e.ok("close", db, "--by", "a")
	assertTailRow(t, next(), db, `a:1 a -> - close ""`)
	if err := os.Rename(db, db+".old"); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(db + suffix); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	if listed := e.ok("index", "--all")["logbooks"].([]any); len(listed) != 1 {
		t.Fatalf("removed book is still listed: %v", listed)
	}
	e.ok("create", db, "--writer", "a")
	e.ok("record", db, "--from", "a", "--file", e.file("new registration"))
	assertTailRow(t, next(), db, `a:1 a -> - record "new registration"`)
	interrupt()
	if got := finish(); got.code != 0 || got.stderr != "" {
		t.Fatalf("tail after re-registration: %+v", got)
	}
}

func TestTailWithoutDBFollowsReplacementRegisteredOverExistingEntry(t *testing.T) {
	e := newEnv(t)
	other := newEnv(t)
	db := e.db("reused.db", "a")
	replacement := other.db("replacement.db", "a")
	other.ok("record", replacement, "--from", "a", "--file", other.file("replacement history"))
	e.ok("record", db, "--from", "a", "--file", e.file("original"))
	next, finish, interrupt := startTail(t, e)
	assertTailRow(t, next(), db, `a:1 a -> - record "original"`)
	e.ok("close", db, "--by", "a")
	assertTailRow(t, next(), db, `a:2 a -> - close ""`)

	if err := os.Rename(db, db+".old"); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(db + suffix); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	if err := os.Rename(replacement, db); err != nil {
		t.Fatal(err)
	}
	e.ok("register", db)
	assertTailRow(t, next(), db, `a:1 a -> - record "replacement history"`)
	e.ok("record", db, "--from", "a", "--file", e.file("replacement new row"))
	assertTailRow(t, next(), db, `a:2 a -> - record "replacement new row"`)
	interrupt()
	if got := finish(); got.code != 0 || got.stderr != "" {
		t.Fatalf("tail after register of replacement: %+v", got)
	}
}

func TestTailWithoutDBDoesNotReplaySameFileAfterRegister(t *testing.T) {
	e := newEnv(t)
	open := e.db("open.db", "a")
	closed := e.db("closed.db", "a")
	e.ok("record", open, "--from", "a", "--file", e.file("original"))
	e.ok("close", closed, "--by", "a")
	next, finish, interrupt := startTail(t, e)
	assertTailRow(t, next(), open, `a:1 a -> - record "original"`)

	e.ok("register", open, "--label", "renamed")
	e.ok("register", open)
	e.ok("register", closed, "--label", "closed and renamed")
	// The new book proves tail has seen the registration updates.
	barrier := e.db("barrier.db", "a")
	e.ok("record", barrier, "--from", "a", "--file", e.file("registrations seen"))
	assertTailRow(t, next(), barrier, `a:1 a -> - record "registrations seen"`)
	e.ok("record", open, "--from", "a", "--file", e.file("continued"))
	assertTailRow(t, next(), open, `a:2 a -> - record "continued"`)
	interrupt()
	if got := finish(); got.code != 0 || got.stderr != "" {
		t.Fatalf("tail after register of the same files: %+v", got)
	}
}

func TestTailWithoutDBDoesNotTreatLabelUpdateAsRegistrationOfReplacement(t *testing.T) {
	e := newEnv(t)
	other := newEnv(t)
	db := e.db("reused.db", "a")
	replacement := other.db("replacement.db", "a")
	other.ok("record", replacement, "--from", "a", "--file", other.file("unregistered replacement"))
	e.ok("record", db, "--from", "a", "--file", e.file("original"))
	cmd := e.cmd("tail")
	next, finish, interrupt := startTailCommand(t, cmd, 10*time.Second)
	assertTailRow(t, next(), db, `a:1 a -> - record "original"`)
	e.ok("close", db, "--by", "a")
	assertTailRow(t, next(), db, `a:2 a -> - close ""`)

	// Keep tail from refreshing the index until the label and path have both changed.
	if err := cmd.Process.Signal(syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	e.ok("register", db, "--label", "renamed")
	if err := os.Rename(db, db+".old"); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(db + suffix); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	if err := os.Rename(replacement, db); err != nil {
		t.Fatal(err)
	}
	barrier := e.db("barrier.db", "a")
	e.ok("record", barrier, "--from", "a", "--file", e.file("registrations seen"))
	if err := cmd.Process.Signal(syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	assertTailRow(t, next(), barrier, `a:1 a -> - record "registrations seen"`)
	interrupt()
	if got := finish(); got.code != 0 {
		t.Fatalf("tail after unregistered replacement: %+v", got)
	}
}

func TestTailWithoutDBRecoversUnreadableBookReplacedBeforeFirstRead(t *testing.T) {
	e := newEnv(t)
	db := e.db("restored.db", "a")
	anchor := e.db("anchor.db", "a")
	e.ok("record", db, "--from", "a", "--file", e.file("backup history"))
	e.ok("record", anchor, "--from", "a", "--file", e.file("ready"))
	if err := os.Rename(db, db+".backup"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(db, []byte("invalid SQLite"), 0o600); err != nil {
		t.Fatal(err)
	}
	next, finish, interrupt := startTail(t, e)
	assertTailRow(t, next(), anchor, `a:1 a -> - record "ready"`)

	if err := os.Rename(db+".backup", db); err != nil {
		t.Fatal(err)
	}
	// Allow the first successful snapshot to establish the recovered cursor.
	time.Sleep(time.Second)
	e.ok("record", db, "--from", "a", "--file", e.file("after restore"))
	assertTailRow(t, next(), db, `a:2 a -> - record "after restore"`)
	interrupt()
	if got := finish(); got.code != 0 || strings.Count(got.stderr, "\n") != 1 || strings.Contains(got.stderr, "差し替わった") {
		t.Fatalf("tail after restoration: %+v", got)
	}
}

func TestTailWithoutDBRetriesInitialIndexRead(t *testing.T) {
	e := newEnv(t)
	closed := e.db("closed.db", "a")
	e.ok("record", closed, "--from", "a", "--file", e.file("closed before startup"))
	e.ok("close", closed, "--by", "a")
	open := e.db("open.db", "a")
	e.ok("record", open, "--from", "a", "--file", e.file("open before startup"))
	index := filepath.Join(e.state, "logbook", "index")
	if err := os.Rename(index, index+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(index, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	warned := make(tailWarning, 1)
	cmd := e.cmd("tail")
	cmd.Stderr = warned
	next, finish, interrupt := startTailCommand(t, cmd, 3*time.Second)
	select {
	case <-warned:
	case <-time.After(3 * time.Second):
		t.Fatal("tail did not warn that the index was unreadable")
	}
	if err := os.Rename(index, index+".unreadable"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(index+".saved", index); err != nil {
		t.Fatal(err)
	}

	assertTailRow(t, next(), open, `a:1 a -> - record "open before startup"`)
	interrupt()
	if got := finish(); got.code != 0 || strings.Count(got.stderr, "\n") != 1 {
		t.Fatalf("tail after index recovery: %+v", got)
	}
}

type tailWarning chan struct{}

func (w tailWarning) Write(p []byte) (int, error) {
	select {
	case w <- struct{}{}:
	default:
	}
	return len(p), nil
}

func TestTailWithoutDBFollowsBooksUnderFileDescriptorLimit(t *testing.T) {
	e := newEnv(t)
	var books []string
	for i := range 40 {
		books = append(books, e.db(fmt.Sprintf("book-%02d.db", i), "a"))
	}
	e.ok("record", books[0], "--from", "a", "--file", e.file("ready"))
	cli := e.cmd("tail")
	cmd := exec.Command("sh", "-c", `ulimit -n 96 && exec "$@"`, "sh", cli.Path, "tail")
	cmd.Env = cli.Env
	next, finish, interrupt := startTailCommand(t, cmd, 5*time.Second)
	assertTailRow(t, next(), books[0], `a:1 a -> - record "ready"`)

	want := make(map[string]bool)
	body := e.file("new")
	for _, db := range books {
		ref := e.ok("record", db, "--from", "a", "--file", body)["ref"].(string)
		want[strconv.Quote(canonicalTailPath(t, db))+" "+ref+` a -> - record "new"`] = true
	}
	for range books {
		line := next()
		if !want[line] {
			t.Fatalf("unexpected or duplicate output: %q", line)
		}
		delete(want, line)
	}
	interrupt()
	if got := finish(); got.code != 0 || got.stderr != "" {
		t.Fatalf("tail under file descriptor limit: %+v", got)
	}
}

func canonicalTailPath(t *testing.T, path string) string {
	t.Helper()
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func assertTailRow(t *testing.T, got, db, row string) {
	t.Helper()
	if want := strconv.Quote(canonicalTailPath(t, db)) + " " + row; got != want {
		t.Fatalf("tail: got %q, want %q", got, want)
	}
}

func startTail(t *testing.T, e *env, args ...string) (next func() string, finish func() result, interrupt func()) {
	t.Helper()
	return startTailWithTimeout(t, e, 10*time.Second, args...)
}

func startTailWithTimeout(t *testing.T, e *env, timeout time.Duration, args ...string) (next func() string, finish func() result, interrupt func()) {
	t.Helper()
	return startTailCommand(t, e.cmd(append([]string{"tail"}, args...)...), timeout)
}

func startTailCommand(t *testing.T, cmd *exec.Cmd, timeout time.Duration) (next func() string, finish func() result, interrupt func()) {
	t.Helper()
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if cmd.Stderr == nil {
		cmd.Stderr = &stderr
	} else {
		cmd.Stderr = io.MultiWriter(&stderr, cmd.Stderr)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	})
	lines := bufio.NewScanner(out)
	scan := func() bool {
		t.Helper()
		done := make(chan bool, 1)
		go func() { done <- lines.Scan() }()
		select {
		case ok := <-done:
			if err := lines.Err(); err != nil {
				t.Fatal(err)
			}
			return ok
		case <-time.After(timeout):
			t.Fatal("tail did not produce a line or exit")
			return false
		}
	}
	next = func() string {
		t.Helper()
		if !scan() {
			err := cmd.Wait()
			t.Fatalf("tail exited before the next line: %v, stderr %q", err, stderr.String())
		}
		return lines.Text()
	}
	finish = func() result {
		t.Helper()
		if scan() {
			t.Fatalf("unexpected tail line: %q", lines.Text())
		}
		cmd.Wait()
		return result{code: cmd.ProcessState.ExitCode(), stderr: stderr.String()}
	}
	interrupt = func() {
		t.Helper()
		if err := cmd.Process.Signal(os.Interrupt); err != nil {
			t.Fatal(err)
		}
	}
	return next, finish, interrupt
}
