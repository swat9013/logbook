package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRootHelpListsCommandsAndShowsHowToFindDB(t *testing.T) {
	e := newEnv(t)
	list := e.run("help")
	for _, args := range [][]string{{"help"}, {"-h"}, {"--help"}} {
		if got := e.run(args...); got.code != 0 || got.stderr != "" || got.stdout != list.stdout {
			t.Errorf("%v: %+v", args, got)
		}
	}
	for _, want := range []string{
		"  create ", "  add-writer ", "  register ", "  index ", "  post ", "  record ", "  cancel ",
		"  ack ", "  unread ", "  open-requests ", "  unhandled ", "  wait-ack ", "  watch ", "  rows ",
		"  tail ", "  close ", "  worklist ", "  guide ", "  version ", "  help ",
		"logbook index --all", "絶対", "logbook tail ", "logbook guide",
	} {
		if !strings.Contains(list.stdout, want) {
			t.Errorf("コマンド一覧に %q が無い", want)
		}
	}
}

func TestCommandHelpNeedsNoDBAndShowsUsage(t *testing.T) {
	e := newEnv(t)
	for _, topic := range []string{
		"help", "guide", "version", "create", "add-writer", "register", "index", "post", "record",
		"cancel", "ack", "close", "rows", "unread", "open-requests", "unhandled", "wait-ack", "watch", "tail",
		"worklist", "worklist create", "worklist ask", "worklist request", "worklist notify", "worklist answer",
		"worklist reply", "worklist reask", "worklist ack", "worklist pending", "worklist wait",
	} {
		t.Run(topic, func(t *testing.T) {
			path := strings.Fields(topic)
			got := e.run(append([]string{"help"}, path...)...)
			if got.code != 0 || got.stderr != "" || !strings.Contains(got.stdout, "使い方: logbook "+topic) ||
				!strings.Contains(got.stdout, "例:") {
				t.Fatalf("help %s: %+v", topic, got)
			}
			for _, flag := range []string{"-h", "--help"} {
				if alias := e.run(append(path, flag)...); alias != got {
					t.Errorf("%s %s: %+v (want %+v)", topic, flag, alias, got)
				}
			}
			switch topic {
			case "tail":
				for _, want := range []string{"logbook index", "logbook index --all", "path", "未読", "Ctrl+C", "閉じる行", "10 行"} {
					if !strings.Contains(got.stdout, want) {
						t.Errorf("tail のヘルプに %q が無い", want)
					}
				}
			case "worklist":
				for _, want := range []string{"create", "ask", "request", "notify", "answer", "reply", "reask", "ack", "pending", "wait"} {
					if !strings.Contains(got.stdout, "  "+want+" ") {
						t.Errorf("worklist の一覧に %s が無い", want)
					}
				}
			case "worklist pending":
				if !strings.Contains(got.stdout, "<db> | --all") {
					t.Error("pending の構文に <db> と --all の選択が無い")
				}
			}
		})
	}
	path := filepath.Join(e.dir, "missing.db")
	if got := e.run("create", path, "--writer", "agent", "--help"); got.code != 0 || got.stderr != "" {
		t.Fatalf("create with --help: %+v", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("help touched the DB: stat %v", err)
	}
	if entries, err := os.ReadDir(e.state); err != nil || len(entries) != 0 {
		t.Fatalf("help touched the index: %v, %v", entries, err)
	}
}

func TestHelpFlagsKeepValuesAndArgumentsAfterDoubleDash(t *testing.T) {
	e := newEnv(t)
	db := filepath.Join(e.dir, "book.db")
	e.ok("create", db, "--writer", "agent", "--label", "--help")
	entries := e.ok("index")["logbooks"].([]any)
	if len(entries) != 1 || entries[0].(map[string]any)["label"] != "--help" {
		t.Fatalf("index: %v", entries)
	}
	for _, args := range [][]string{{"guide", "--", "-h"}, {"guide", "--", "--help"}} {
		if got := e.run(args...); got.code != 2 || !strings.Contains(got.stderr, "無い topic") {
			t.Errorf("%v: %+v", args, got)
		}
	}
}

func TestUsageErrorsPointToRelevantHelp(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		args []string
		hint string
	}{
		{nil, "logbook --help"},
		{[]string{"typo"}, "logbook --help"},
		{[]string{"help", "typo"}, "logbook --help"},
		{[]string{"tail"}, "logbook tail --help"},
		{[]string{"worklist"}, "logbook worklist --help"},
		{[]string{"worklist", "typo"}, "logbook worklist --help"},
		{[]string{"help", "worklist", "typo"}, "logbook worklist --help"},
		{[]string{"worklist", "answer"}, "logbook worklist answer --help"},
	} {
		if got := e.run(tc.args...); got.code != 2 || got.stdout != "" ||
			!strings.Contains(got.stderr, "使い方:") || !strings.Contains(got.stderr, tc.hint) ||
			strings.Contains(got.stderr, "コマンド一覧:") {
			t.Errorf("%v: %+v (want short usage and %q)", tc.args, got, tc.hint)
		}
	}
}
