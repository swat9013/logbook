package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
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
	first := e.post(db, "b", "a", "request", "1 行目\n2 行目\r\t\x1b[2J\u202e")
	if got, want := next(), first+` b -> a request "1 行目\n2 行目\r\t\x1b[2J\u202e"`; got != want {
		t.Fatalf("tail: got %q, want %q", got, want)
	}
	if rows := rowsOf(e.ok("unread", db, "--reader", "a")); len(rows) != 13 {
		t.Fatalf("unread after tail: got %d rows, want 13", len(rows))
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

func startTail(t *testing.T, e *env, db string) (next func() string, finish func() result, interrupt func()) {
	t.Helper()
	cmd := e.cmd("tail", db)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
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
		case <-time.After(10 * time.Second):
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
