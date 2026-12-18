package main

import (
	"fmt"
	"io"
	"sort"
	"time"

	"github.com/swat9013/logbook/internal/logbook"
)

func worklist(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return usagef("worklist の subcommand を渡す")
	}
	if len(args) == 1 && isHelpFlag(args[0]) {
		return errHelp
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "create":
		p, err := parse(rest, spec{pos: 1, values: vals("asker...", "handler", "label"), required: []string{"asker"}})
		if err != nil {
			return err
		}
		if err := checkWriters(p.values["asker"]); err != nil {
			return err
		}
		handler := "handler"
		if h, ok := p.get("handler"); ok {
			handler = h
		}
		path, created, err := logbook.CreateWorklist(p.pos[0], p.values["asker"], handler, p.opt("label"))
		if err != nil {
			return err
		}
		askers := append([]string(nil), p.values["asker"]...)
		sort.Strings(askers)
		return emit(stdout, map[string]any{"path": path, "askers": askers, "handler": handler, "created": created})
	case "ask", "request", "notify":
		names := []string{"from", "file", "header-file", "key"}
		required := []string{"from", "file"}
		if cmd == "ask" {
			names = append(names, "question-file")
			required = append(required, "question-file")
		}
		p, err := parse(rest, spec{pos: 1, values: vals(names...), required: required})
		if err != nil {
			return err
		}
		bodyPath, _ := p.get("file")
		text, err := readText(bodyPath)
		if err != nil {
			return err
		}
		extra, err := readExtra(p)
		if err != nil {
			return err
		}
		var question map[string]any
		if cmd == "ask" {
			qPath, _ := p.get("question-file")
			raw, err := readText(qPath)
			if err != nil {
				return err
			}
			if question, err = logbook.ParseQuestion([]byte(raw)); err != nil {
				return err
			}
		}
		from, _ := p.get("from")
		return withBook(p.pos[0], func(b *logbook.Book) error {
			ref, created, err := b.Raise(cmd, from, text, question, extra, p.opt("key"))
			if err != nil {
				return err
			}
			return emit(stdout, written{ref, created})
		})
	case "answer":
		p, err := parse(rest, spec{pos: 2, values: vals("option", "file", "key")})
		if err != nil {
			return err
		}
		if err := checkRef(p.pos[1]); err != nil {
			return err
		}
		option := p.opt("option")
		text, err := readOptText(p, "file")
		if err != nil {
			return err
		}
		if (option == nil) == (text == nil) {
			return usagef("--option か --file のどちらか 1 つを渡す")
		}
		return withBook(p.pos[0], func(b *logbook.Book) error {
			ref, created, err := b.Answer(p.pos[1], option, text, p.opt("key"))
			if err != nil {
				return err
			}
			return emit(stdout, written{ref, created})
		})
	case "reply":
		p, err := parse(rest, spec{pos: 2, values: vals("file", "key"), required: []string{"file"}})
		if err != nil {
			return err
		}
		if err := checkRef(p.pos[1]); err != nil {
			return err
		}
		path, _ := p.get("file")
		text, err := readText(path)
		if err != nil {
			return err
		}
		return withBook(p.pos[0], func(b *logbook.Book) error {
			ref, created, err := b.Reply(p.pos[1], text, p.opt("key"))
			if err != nil {
				return err
			}
			return emit(stdout, written{ref, created})
		})
	case "reask":
		p, err := parse(rest, spec{pos: 2, values: vals("from", "file", "header-file", "key"), required: []string{"from", "file"}})
		if err != nil {
			return err
		}
		if err := checkRef(p.pos[1]); err != nil {
			return err
		}
		path, _ := p.get("file")
		text, err := readText(path)
		if err != nil {
			return err
		}
		extra, err := readExtra(p)
		if err != nil {
			return err
		}
		from, _ := p.get("from")
		return withBook(p.pos[0], func(b *logbook.Book) error {
			ref, created, err := b.Reask(from, p.pos[1], text, extra, p.opt("key"))
			if err != nil {
				return err
			}
			return emit(stdout, written{ref, created})
		})
	case "ack":
		p, err := parse(rest, spec{pos: -1})
		if err != nil {
			return err
		}
		if len(p.pos) < 2 {
			return usagef("worklist ack <db> <ref>... の形にする")
		}
		for _, r := range p.pos[1:] {
			if err := checkRef(r); err != nil {
				return err
			}
		}
		return withBook(p.pos[0], func(b *logbook.Book) error {
			acked, already, err := b.WorklistAck(p.pos[1:])
			if err != nil {
				return err
			}
			return emit(stdout, ackResult{acked, already})
		})
	case "pending":
		p, err := parse(rest, spec{pos: -2, bools: []string{"all"}})
		if err != nil {
			return err
		}
		if p.bools["all"] == (len(p.pos) == 1) || len(p.pos) > 1 {
			return usagef("<db> か --all のどちらか 1 つを渡す")
		}
		items := []logbook.Item{}
		if !p.bools["all"] {
			err := withBook(p.pos[0], func(b *logbook.Book) error {
				var err error
				items, err = b.Pending()
				return err
			})
			if err != nil {
				return err
			}
			return emit(stdout, map[string]any{"items": items})
		}
		warn := func(msg string) { fmt.Fprintln(stderr, msg) }
		list, err := logbook.Index(false, warn)
		if err != nil {
			return err
		}
		for _, l := range list {
			err := withBook(l.Path, func(b *logbook.Book) error {
				got, err := b.Pending()
				items = append(items, got...)
				return err
			})
			var le *logbook.Error
			if err != nil {
				if asErr(err, &le) && le.Code == "not_worklist" {
					continue
				}
				warn(fmt.Sprintf("logbook を読めない: %v", err))
			}
		}
		return emit(stdout, map[string]any{"items": items})
	case "wait":
		p, err := parse(rest, spec{pos: 1, values: vals("reader", "interval", "timeout"), required: []string{"reader"}})
		if err != nil {
			return err
		}
		interval, err := seconds(p, "interval", 2, false)
		if err != nil {
			return err
		}
		timeout, err := seconds(p, "timeout", 0, true)
		if err != nil {
			return err
		}
		_, hasTimeout := p.get("timeout")
		reader, _ := p.get("reader")
		return wait(p.pos[0], reader, dur(interval), dur(timeout), hasTimeout, stdout)
	}
	return usagef("知らない worklist の subcommand: %s", cmd)
}

func wait(path, reader string, interval, timeout time.Duration, hasTimeout bool, stdout io.Writer) error {
	deadline := time.Now().Add(timeout)
	for {
		var rows []logbook.Row
		var closed bool
		err := withBook(path, func(b *logbook.Book) error {
			var err error
			rows, closed, err = b.UnreadAndClosed(reader)
			return err
		})
		if err != nil {
			return err
		}
		if len(rows) > 0 {
			for _, r := range rows {
				if err := emit(stdout, r); err != nil {
					return err
				}
			}
			return nil
		}
		if closed || (hasTimeout && !time.Now().Before(deadline)) {
			if err := emit(stdout, map[string]bool{"closed": closed}); err != nil {
				return err
			}
			return &exitError{3}
		}
		sleep := interval
		if hasTimeout {
			sleep = min(sleep, time.Until(deadline))
		}
		time.Sleep(sleep)
	}
}
