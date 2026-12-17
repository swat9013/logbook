package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "logbook-test")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, "logbook")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// env は 1 つの test の置き場 (logbook の dir と索引の XDG_STATE_HOME)。
type env struct {
	t     *testing.T
	dir   string
	state string
	n     int
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return &env{t: t, dir: t.TempDir(), state: t.TempDir()}
}

type result struct {
	code   int
	stdout string
	stderr string
}

func (e *env) cmd(args ...string) *exec.Cmd {
	c := exec.Command(binary, args...)
	c.Env = append(os.Environ(), "XDG_STATE_HOME="+e.state)
	return c
}

func (e *env) run(args ...string) result {
	e.t.Helper()
	c := e.cmd(args...)
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	err := c.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		e.t.Fatal(err)
	}
	return result{code, out.String(), errb.String()}
}

// ok は exit 0 を確かめ、stdout の JSON を返す。
func (e *env) ok(args ...string) map[string]any {
	e.t.Helper()
	r := e.run(args...)
	if r.code != 0 {
		e.t.Fatalf("%v: exit %d, stderr %s", args, r.code, r.stderr)
	}
	return decode(e.t, r.stdout)
}

// refuse は exit 1 と理由の符号を確かめる。
func (e *env) refuse(code string, args ...string) result {
	e.t.Helper()
	r := e.run(args...)
	if r.code != 1 {
		e.t.Fatalf("%v: exit %d (want 1), stdout %s stderr %s", args, r.code, r.stdout, r.stderr)
	}
	lines := strings.Split(strings.TrimSpace(r.stderr), "\n")
	got := decode(e.t, lines[len(lines)-1])
	if got["error"] != code {
		e.t.Fatalf("%v: error %v (want %s): %s", args, got["error"], code, r.stderr)
	}
	return r
}

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("JSON でない: %q (%v)", s, err)
	}
	return m
}

func (e *env) file(text string) string {
	e.n++
	p := filepath.Join(e.dir, fmt.Sprintf("f%d.txt", e.n))
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		e.t.Fatal(err)
	}
	return p
}

func (e *env) db(name string, writers ...string) string {
	e.t.Helper()
	p := filepath.Join(e.dir, name)
	args := []string{"create", p}
	for _, w := range writers {
		args = append(args, "--writer", w)
	}
	e.ok(args...)
	return p
}

func (e *env) post(db, from, to, kind, text string, extra ...string) string {
	e.t.Helper()
	args := append([]string{"post", db, "--from", from, "--to", to, "--kind", kind, "--file", e.file(text)}, extra...)
	return e.ok(args...)["ref"].(string)
}

func rowsOf(m map[string]any) []map[string]any {
	var out []map[string]any
	for _, r := range m["rows"].([]any) {
		out = append(out, r.(map[string]any))
	}
	return out
}

func refs(rows []map[string]any) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r["ref"].(string))
	}
	return out
}

func (e *env) count(db, table string) int {
	e.t.Helper()
	conn, err := sql.Open("sqlite", db)
	if err != nil {
		e.t.Fatal(err)
	}
	defer conn.Close()
	var n int
	if err := conn.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func eqList(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v, want %v", got, want)
	}
}
