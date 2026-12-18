// Command logbook は、agent どうし、AI と人のあいだで依頼・知らせ・返答を、届いたかを確かめられる行として受け渡す CLI。
// 契約の正本は docs/design/logbook/cli.md、使い方は `logbook guide`。
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/swat9013/logbook/internal/guide"
	"github.com/swat9013/logbook/internal/logbook"
)

// contract は契約の版 (L11)。
const contract = 1

// version は release の build で -ldflags -X が埋める。
var version = ""

func binaryVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

// usageError は引数の誤り (exit 2)。
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

func usagef(format string, a ...any) error { return &usageError{fmt.Sprintf(format, a...)} }

// exitError は stdout を出し終えた後の exit code (3 = 待つ操作の時間切れ)。
type exitError struct{ code int }

func (e *exitError) Error() string { return fmt.Sprintf("exit %d", e.code) }

func main() {
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "tail" {
		os.Exit(runTailUntilInterrupt(args))
	}
	os.Exit(run(args, os.Stdout, os.Stderr))
}

func runTailUntilInterrupt(args []string) int {
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)

	// stdout の書き込みが詰まっても、CLI は Ctrl+C で終了できる。
	done := make(chan int, 1)
	go func() { done <- run(args, os.Stdout, os.Stderr) }()
	select {
	case <-interrupt:
		return 0
	case code := <-done:
		return code
	}
}

func run(args []string, stdout, stderr io.Writer) int {
	err := dispatch(args, stdout, stderr)
	if errors.Is(err, errHelp) {
		err = writeHelp(stdout, helpTopic(args))
	}
	var ue *usageError
	var le *logbook.Error
	var ee *exitError
	var ae *logbook.ArgError
	if errors.As(err, &ae) {
		ue = &usageError{ae.Message}
	}
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ee):
		return ee.code
	case ue != nil || errors.As(err, &ue):
		if len(args) > 1 && args[0] == "help" && !isHelpFlag(args[1]) {
			args = args[1:]
		}
		topic := helpTopic(args)
		help := strings.TrimSpace("logbook "+strings.Join(topic, " ")) + " --help"
		fmt.Fprintf(stderr, "引数の誤り: %s\n使い方: %s\n詳細は %s\n", ue.msg, helpSynopsis(topic), help)
		if len(args) > 0 && args[0] == "tail" && (len(args) == 1 || len(args) == 2 && args[1] == "--") {
			fmt.Fprintln(stderr, "DB を探すには logbook index を使う。")
		}
		return 2
	case errors.As(err, &le):
		line, _ := json.Marshal(map[string]string{"error": le.Code, "message": le.Message})
		fmt.Fprintln(stderr, string(line))
		return 1
	default:
		line, _ := json.Marshal(map[string]string{"error": "not_logbook", "message": err.Error()})
		fmt.Fprintln(stderr, string(line))
		return 1
	}
}

// spec は subcommand の引数の形。
type spec struct {
	pos      int             // 位置引数の数。-1 は 1 つ以上、-2 は 0 個以上
	values   map[string]bool // 値を取る flag → 繰り返せるか
	bools    []string
	required []string
}

type parsed struct {
	pos    []string
	values map[string][]string
	bools  map[string]bool
}

func (p *parsed) get(name string) (string, bool) {
	v := p.values[name]
	if len(v) == 0 {
		return "", false
	}
	return v[0], true
}

func (p *parsed) opt(name string) *string {
	if v, ok := p.get(name); ok {
		return &v
	}
	return nil
}

func parse(args []string, s spec) (*parsed, error) {
	p := &parsed{values: map[string][]string{}, bools: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			p.pos = append(p.pos, args[i+1:]...)
			break
		}
		if a == "--help" {
			return nil, errHelp
		}
		if !strings.HasPrefix(a, "--") {
			p.pos = append(p.pos, a)
			continue
		}
		name, val, hasVal := strings.Cut(a[2:], "=")
		if repeat, ok := s.values[name]; ok {
			if !hasVal {
				if i+1 >= len(args) {
					return nil, usagef("--%s に値が要る", name)
				}
				i++
				val = args[i]
			}
			if !repeat && len(p.values[name]) > 0 {
				return nil, usagef("--%s は 1 つまで", name)
			}
			p.values[name] = append(p.values[name], val)
			continue
		}
		isBool := false
		for _, b := range s.bools {
			isBool = isBool || b == name
		}
		if !isBool || hasVal {
			return nil, usagef("知らない flag: %s", a)
		}
		p.bools[name] = true
	}
	if s.pos >= 0 && len(p.pos) != s.pos {
		return nil, usagef("位置引数は %d 個にする (受けたのは %d 個)", s.pos, len(p.pos))
	}
	if s.pos == -1 && len(p.pos) < 1 {
		return nil, usagef("位置引数を 1 つ以上渡す")
	}
	for _, r := range s.required {
		if len(p.values[r]) == 0 {
			return nil, usagef("--%s が要る", r)
		}
	}
	return p, nil
}

func asErr(err error, target **logbook.Error) bool { return errors.As(err, target) }

func vals(m ...string) map[string]bool {
	out := map[string]bool{}
	for _, n := range m {
		repeat := strings.HasSuffix(n, "...")
		out[strings.TrimSuffix(n, "...")] = repeat
	}
	return out
}

// readText は --file などの本文の file を逐語で読む。読めない file は引数の誤り。
func readText(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", usagef("file を読めない (%s: %v)", path, err)
	}
	if !utf8.Valid(raw) {
		return "", usagef("file が UTF-8 でない: %s", path)
	}
	return string(raw), nil
}

func readOptText(p *parsed, name string) (*string, error) {
	path, ok := p.get(name)
	if !ok {
		return nil, nil
	}
	s, err := readText(path)
	return &s, err
}

func readHeader(p *parsed) (json.RawMessage, error) {
	path, ok := p.get("header-file")
	if !ok {
		return nil, nil
	}
	raw, err := readText(path)
	if err != nil {
		return nil, err
	}
	return logbook.ParseHeader([]byte(raw))
}

func readExtra(p *parsed) (map[string]any, error) {
	path, ok := p.get("header-file")
	if !ok {
		return nil, nil
	}
	raw, err := readText(path)
	if err != nil {
		return nil, err
	}
	return logbook.ExtraHeader([]byte(raw))
}

func checkRef(ref string) error {
	if !logbook.ValidRef(ref) {
		return usagef("行の番号は <書き手>:<番号> の形にする: %s", ref)
	}
	return nil
}

func checkWriters(ws []string) error {
	seen := map[string]bool{}
	for _, w := range ws {
		if seen[w] {
			return usagef("同じ書き手が 2 度挙がっている: %s", w)
		}
		seen[w] = true
	}
	return nil
}

func seconds(p *parsed, name string, def float64, allowZero bool) (float64, error) {
	v, ok := p.get(name)
	if !ok {
		return def, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || (f == 0 && !allowZero) {
		return 0, usagef("--%s は%s有限の秒数にする: %s", name, map[bool]string{true: "0 以上の", false: "正の"}[allowZero], v)
	}
	return f, nil
}

func dur(f float64) time.Duration { return time.Duration(f * float64(time.Second)) }

func emit(w io.Writer, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	_, err := w.Write(buf.Bytes())
	return err
}

func withBook(path string, fn func(b *logbook.Book) error) error {
	b, err := logbook.Open(path)
	if err != nil {
		return err
	}
	defer b.Close()
	return fn(b)
}

type written struct {
	Ref     string `json:"ref"`
	Created bool   `json:"created"`
}

type ackResult struct {
	Acked   []string `json:"acked"`
	Already []string `json:"already"`
}

func dispatch(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return usagef("subcommand を渡す")
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "-h", "--help":
		if len(rest) != 0 {
			return usagef("%s に追加の引数を渡さない", cmd)
		}
		return writeHelp(stdout, nil)
	case "help":
		if len(rest) == 1 && isHelpFlag(rest[0]) {
			return errHelp
		}
		topic := helpTopic(rest)
		if len(topic) != len(rest) {
			return usagef("ヘルプに対応するコマンドが無い: %s", strings.Join(rest, " "))
		}
		return writeHelp(stdout, topic)
	case "guide":
		p, err := parse(rest, spec{pos: -2})
		if err != nil {
			return err
		}
		topic := ""
		if len(p.pos) > 0 {
			if len(p.pos) > 1 {
				return usagef("topic は 1 つ")
			}
			topic = p.pos[0]
		}
		text, ok := guide.Topic(topic)
		if !ok {
			return usagef("無い topic: %s (logbook guide で目次を出す)", topic)
		}
		_, err = io.WriteString(stdout, text)
		return err
	case "version":
		if _, err := parse(rest, spec{pos: 0}); err != nil {
			return err
		}
		return emit(stdout, map[string]any{"version": binaryVersion(), "contract": contract})
	case "create":
		p, err := parse(rest, spec{pos: 1, values: vals("writer...", "label"), required: []string{"writer"}})
		if err != nil {
			return err
		}
		if err := checkWriters(p.values["writer"]); err != nil {
			return err
		}
		path, created, err := logbook.Create(p.pos[0], p.values["writer"], p.opt("label"), nil, nil)
		if err != nil {
			return err
		}
		ws := append([]string(nil), p.values["writer"]...)
		sort.Strings(ws)
		return emit(stdout, map[string]any{"path": path, "writers": ws, "created": created})
	case "add-writer":
		p, err := parse(rest, spec{pos: 1, values: vals("writer..."), required: []string{"writer"}})
		if err != nil {
			return err
		}
		if err := checkWriters(p.values["writer"]); err != nil {
			return err
		}
		return withBook(p.pos[0], func(b *logbook.Book) error {
			ws, err := b.AddWriter(p.values["writer"])
			if err != nil {
				return err
			}
			return emit(stdout, map[string]any{"writers": ws})
		})
	case "register":
		p, err := parse(rest, spec{pos: 1, values: vals("label")})
		if err != nil {
			return err
		}
		e, err := logbook.Register(p.pos[0], p.opt("label"))
		if err != nil {
			return err
		}
		return emit(stdout, map[string]any{"path": e.Path, "label": e.Label})
	case "post":
		p, err := parse(rest, spec{pos: 1, values: vals("from", "to", "kind", "file", "header-file", "reply-to", "key"), bools: []string{"first-reply"},
			required: []string{"from", "to", "kind", "file"}})
		if err != nil {
			return err
		}
		kind, _ := p.get("kind")
		if kind != "request" && kind != "notice" && kind != "reply" {
			return usagef("--kind は request・notice・reply のどれか: %s", kind)
		}
		replyTo, _ := p.get("reply-to")
		if replyTo != "" {
			if err := checkRef(replyTo); err != nil {
				return err
			}
		}
		if p.bools["first-reply"] && replyTo == "" {
			return usagef("--first-reply は --reply-to と組で渡す")
		}
		bodyPath, _ := p.get("file")
		text, err := readText(bodyPath)
		if err != nil {
			return err
		}
		header, err := readHeader(p)
		if err != nil {
			return err
		}
		from, _ := p.get("from")
		to, _ := p.get("to")
		return withBook(p.pos[0], func(b *logbook.Book) error {
			ref, created, err := b.Post(logbook.PostArgs{From: from, To: to, Kind: kind, Body: text, Header: header, ReplyTo: replyTo,
				FirstReply: p.bools["first-reply"], Key: p.opt("key")})
			if err != nil {
				return err
			}
			return emit(stdout, written{ref, created})
		})
	case "record":
		p, err := parse(rest, spec{pos: 1, values: vals("from", "file", "header-file", "key"), required: []string{"from", "file"}})
		if err != nil {
			return err
		}
		bodyPath, _ := p.get("file")
		text, err := readText(bodyPath)
		if err != nil {
			return err
		}
		header, err := readHeader(p)
		if err != nil {
			return err
		}
		from, _ := p.get("from")
		return withBook(p.pos[0], func(b *logbook.Book) error {
			ref, created, err := b.Record(from, text, header, p.opt("key"))
			if err != nil {
				return err
			}
			return emit(stdout, written{ref, created})
		})
	case "cancel":
		p, err := parse(rest, spec{pos: 2, values: vals("from", "file", "key"), required: []string{"from", "file"}})
		if err != nil {
			return err
		}
		if err := checkRef(p.pos[1]); err != nil {
			return err
		}
		reasonPath, _ := p.get("file")
		reason, err := readText(reasonPath)
		if err != nil {
			return err
		}
		from, _ := p.get("from")
		return withBook(p.pos[0], func(b *logbook.Book) error {
			ref, created, err := b.Cancel(from, p.pos[1], reason, p.opt("key"))
			if err != nil {
				return err
			}
			return emit(stdout, written{ref, created})
		})
	case "ack":
		p, err := parse(rest, spec{pos: -1, values: vals("reader"), required: []string{"reader"}})
		if err != nil {
			return err
		}
		if len(p.pos) < 2 {
			return usagef("ack <db> <ref>... の形にする")
		}
		for _, r := range p.pos[1:] {
			if err := checkRef(r); err != nil {
				return err
			}
		}
		reader, _ := p.get("reader")
		return withBook(p.pos[0], func(b *logbook.Book) error {
			acked, already, err := b.Ack(reader, p.pos[1:])
			if err != nil {
				return err
			}
			return emit(stdout, ackResult{acked, already})
		})
	case "close":
		p, err := parse(rest, spec{pos: 1, values: vals("by", "file"), required: []string{"by"}})
		if err != nil {
			return err
		}
		reason, err := readOptText(p, "file")
		if err != nil {
			return err
		}
		if reason == nil {
			empty := ""
			reason = &empty
		}
		by, _ := p.get("by")
		return withBook(p.pos[0], func(b *logbook.Book) error {
			ref, created, err := b.CloseBook(by, *reason)
			if err != nil {
				return err
			}
			return emit(stdout, written{ref, created})
		})
	case "rows":
		p, err := parse(rest, spec{pos: 1, values: vals("writer", "kind", "after...")})
		if err != nil {
			return err
		}
		after := map[string]int64{}
		for _, a := range p.values["after"] {
			if err := checkRef(a); err != nil {
				return err
			}
			w, n, _ := strings.Cut(a, ":")
			if _, dup := after[w]; dup {
				return usagef("書き手 %s の --after が 2 つある", w)
			}
			after[w], _ = strconv.ParseInt(n, 10, 64)
		}
		kind, _ := p.get("kind")
		switch kind {
		case "", "request", "notice", "reply", "cancel", "ack", "record", "close":
		default:
			return usagef("--kind は行の種類のどれか: %s", kind)
		}
		writer, _ := p.get("writer")
		return withBook(p.pos[0], func(b *logbook.Book) error {
			res, err := b.Rows(writer, kind, after)
			if err != nil {
				return err
			}
			return emit(stdout, res)
		})
	case "tail":
		p, err := parse(rest, spec{pos: 1})
		if err != nil {
			return err
		}
		return tail(p.pos[0], stdout)
	case "unread", "open-requests", "unhandled":
		flag := map[string]string{"unread": "reader", "open-requests": "to", "unhandled": "to"}[cmd]
		p, err := parse(rest, spec{pos: 1, values: vals(flag), required: []string{flag}})
		if err != nil {
			return err
		}
		who, _ := p.get(flag)
		return withBook(p.pos[0], func(b *logbook.Book) error {
			list := map[string]func(string) ([]logbook.Row, error){"unread": b.Unread, "open-requests": b.OpenRequests, "unhandled": b.Unhandled}[cmd]
			rows, err := list(who)
			if err != nil {
				return err
			}
			if rows == nil {
				rows = []logbook.Row{}
			}
			return emit(stdout, map[string]any{"rows": rows})
		})
	case "wait-ack":
		p, err := parse(rest, spec{pos: 2, values: vals("timeout", "interval"), required: []string{"timeout"}})
		if err != nil {
			return err
		}
		if err := checkRef(p.pos[1]); err != nil {
			return err
		}
		timeout, err := seconds(p, "timeout", 0, true)
		if err != nil {
			return err
		}
		interval, err := seconds(p, "interval", 1, false)
		if err != nil {
			return err
		}
		return waitAck(p.pos[0], p.pos[1], dur(timeout), dur(interval), stdout)
	case "watch":
		p, err := parse(rest, spec{pos: 1, values: vals("reader", "interval"), required: []string{"reader"}})
		if err != nil {
			return err
		}
		interval, err := seconds(p, "interval", 2, false)
		if err != nil {
			return err
		}
		reader, _ := p.get("reader")
		return watch(p.pos[0], reader, dur(interval), stdout)
	case "index":
		p, err := parse(rest, spec{pos: 0, bools: []string{"all"}})
		if err != nil {
			return err
		}
		list, err := logbook.Index(p.bools["all"], func(msg string) { fmt.Fprintln(stderr, msg) })
		if err != nil {
			return err
		}
		return emit(stdout, map[string]any{"logbooks": list})
	case "worklist":
		return worklist(rest, stdout, stderr)
	}
	return usagef("知らない subcommand: %s", cmd)
}

func waitAck(path, ref string, timeout, interval time.Duration, stdout io.Writer) error {
	deadline := time.Now().Add(timeout)
	for {
		var st logbook.Status
		err := withBook(path, func(b *logbook.Book) error {
			var err error
			st, err = b.StatusOf(ref)
			return err
		})
		if err != nil {
			return err
		}
		if st.Settled() {
			return emit(stdout, st)
		}
		if st.Closed || !time.Now().Before(deadline) {
			if err := emit(stdout, st); err != nil {
				return err
			}
			return &exitError{3}
		}
		time.Sleep(min(interval, time.Until(deadline)))
	}
}

func watch(path, reader string, interval time.Duration, stdout io.Writer) error {
	var cursor map[string]int64
	for {
		var st *logbook.WatchState
		err := withBook(path, func(b *logbook.Book) error {
			var err error
			st, err = b.Watch(reader, cursor)
			return err
		})
		if err != nil {
			return err
		}
		for _, r := range st.Rows {
			if err := emit(stdout, r); err != nil {
				return err
			}
		}
		if st.Close != nil {
			return emit(stdout, st.Close)
		}
		cursor = st.Cursor
		time.Sleep(interval)
	}
}
