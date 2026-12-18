package logbook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Row は cli.md の「行の JSON」。
type Row struct {
	Ref          string          `json:"ref"`
	Writer       string          `json:"writer"`
	ID           int64           `json:"id"`
	At           string          `json:"at"`
	Kind         string          `json:"kind"`
	To           *string         `json:"to"`
	Body         *string         `json:"body"`
	Header       json.RawMessage `json:"header"`
	ReplyTo      *string         `json:"reply_to"`
	Cancels      *string         `json:"cancels"`
	Acks         *string         `json:"acks"`
	Key          *string         `json:"key"`
	Acknowledged bool            `json:"acknowledged"`
	Replied      bool            `json:"replied"`
	Canceled     bool            `json:"canceled"`
}

func strp(s string) *string { return &s }

func (s *snap) view(r *row) Row {
	v := Row{Ref: r.ref(), Writer: r.Writer, ID: r.ID, At: r.At, Kind: r.Kind, To: r.To, Body: r.Body, Header: r.Header, Key: r.Key,
		Replied: s.replied[r.ref()], Canceled: s.canceled[r.ref()]}
	if of := r.of(); of != "" {
		switch r.Kind {
		case "cancel":
			v.Cancels = strp(of)
		case "ack":
			v.Acks = strp(of)
		default:
			v.ReplyTo = strp(of)
		}
	}
	if isMessage(r.Kind) && r.To != nil {
		v.Acknowledged = s.ackedBy(r.ref(), *r.To)
	}
	return v
}

func (s *snap) views(rows []*row) []Row {
	out := make([]Row, 0, len(rows))
	for _, r := range rows {
		out = append(out, s.view(r))
	}
	return out
}

// Writers は書き手を名前の順で返す。
func (b *Book) Writers() ([]string, error) {
	var out []string
	err := b.read(func(t *tx) error {
		ws, err := t.b.writers(t.ctx, t.conn)
		out = ws
		return err
	})
	return out, err
}

// Create は logbook を作る (L13)・(L28)・(L29)・(L32)。setup は一時の file の中で、名前を付ける前に足す行を書く。
// same は置き場に既にある logbook が、setup が書くものと同じかを確かめる。
func Create(path string, writers []string, label *string, setup func(t *tx) error, same func(b *Book) (bool, error)) (string, bool, error) {
	for _, w := range writers {
		if err := CheckName(w); err != nil {
			return "", false, err
		}
	}
	abs, err := AbsPath(path)
	if err != nil {
		return "", false, argErr("path を解けない (%s: %v)", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", false, argErr("置き場の dir を作れない (%s: %v)", abs, err)
	}
	abs, _ = AbsPath(abs)
	if _, err := os.Lstat(abs); err == nil {
		return abs, false, existing(abs, writers, label, same)
	}
	tmp := filepath.Join(filepath.Dir(abs), fmt.Sprintf(".%s.%d.tmp", filepath.Base(abs), os.Getpid()))
	defer func() {
		for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
			_ = os.Remove(tmp + suffix)
		}
	}()
	if err := build(tmp, writers, setup); err != nil {
		return "", false, err
	}
	if err := os.Link(tmp, abs); err != nil {
		if errors.Is(err, os.ErrExist) {
			return abs, false, existing(abs, writers, label, same)
		}
		return "", false, argErr("file を置けない (%s: %v)", abs, err)
	}
	entry, err := readEntry(abs)
	registration := newIndexEntry(abs, label)
	if err == nil && entry != nil {
		registration.CreatedAt = entry.CreatedAt
	}
	if err := writeEntry(registration); err != nil {
		return "", false, err
	}
	return abs, true, nil
}

func build(tmp string, writers []string, setup func(t *tx) error) error {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		_ = os.Remove(tmp + suffix)
	}
	db, err := openDB(tmp, "rwc", defaultBusyTimeout)
	if err != nil {
		return argErr("一時の file を作れない (%s: %v)", tmp, err)
	}
	defer db.Close()
	b := &Book{Path: tmp, db: db, busyTimeout: defaultBusyTimeout}
	if _, err := db.ExecContext(context.Background(), "PRAGMA journal_mode=WAL"); err != nil {
		return argErr("一時の file を作れない (%s: %v)", tmp, err)
	}
	return b.write(func(t *tx) error {
		if err := t.install(writers); err != nil {
			return err
		}
		if setup != nil {
			return setup(t)
		}
		return nil
	})
}

// existing は置き場に既にある file が、同じ書き手の並びと label の logbook なら索引の項を書き直す (L29)。
// label は索引の項にだけ持つので、項と比べる。項が無ければ label は比べない。
func existing(abs string, writers []string, label *string, same func(b *Book) (bool, error)) error {
	b, err := Open(abs)
	if err != nil {
		return fail("exists", "logbook でない file が既にある: %s", abs)
	}
	defer b.Close()
	have, err := b.Writers()
	if err != nil {
		return err
	}
	want := append([]string(nil), writers...)
	sort.Strings(want)
	if strings.Join(have, ",") != strings.Join(want, ",") {
		return fail("exists", "書き手の違う logbook が既にある: %s (書き手: %s)", abs, strings.Join(have, ", "))
	}
	if same != nil {
		ok, err := same(b)
		if err != nil {
			return err
		}
		if !ok {
			return fail("exists", "中身の違う logbook が既にある: %s", abs)
		}
	}
	entry, err := readEntry(abs)
	registration := newIndexEntry(abs, label)
	if err == nil && entry != nil {
		if !eqStr(entry.Label, label) {
			return fail("exists", "label の違う logbook が既にある: %s", abs)
		}
		registration.CreatedAt = entry.CreatedAt
		registration.Registration = entry.Registration
	}
	return writeEntry(registration)
}

// AddWriter は作った後の logbook に書き手を足す。どれかが既にあれば、どれも足さない。
func (b *Book) AddWriter(names []string) ([]string, error) {
	for _, w := range names {
		if err := CheckName(w); err != nil {
			return nil, err
		}
	}
	var out []string
	err := b.write(func(t *tx) error {
		s, err := t.load()
		if err != nil {
			return err
		}
		if err := s.closedErr(); err != nil {
			return err
		}
		for _, w := range names {
			if s.hasWriter(w) {
				return fail("writer_exists", "書き手 %s の書き込み先が既にある", w)
			}
		}
		if err := t.install(names); err != nil {
			return err
		}
		out = append(append([]string(nil), s.writers...), names...)
		sort.Strings(out)
		return nil
	})
	return out, err
}

// PostArgs は post の引数。
type PostArgs struct {
	From, To, Kind string
	Body           string
	Header         json.RawMessage
	ReplyTo        string
	FirstReply     bool
	Key            *string
}

// Post は message を書く。宛先が書き手自身なら、同じ transaction で acknowledgement も書く (L14)。
func (b *Book) Post(a PostArgs) (string, bool, error) {
	var ref string
	var created bool
	err := b.write(func(t *tx) error {
		s, err := t.load()
		if err != nil {
			return err
		}
		ref, created, err = t.post(s, a)
		return err
	})
	return ref, created, err
}

func (t *tx) post(s *snap, a PostArgs) (string, bool, error) {
	if err := s.requireWriter(a.From, "書き手"); err != nil {
		return "", false, err
	}
	if err := s.requireWriter(a.To, "宛先"); err != nil {
		return "", false, err
	}
	d := &draft{writer: a.From, kind: a.Kind, to: strp(a.To), body: strp(a.Body), header: a.Header, of: a.ReplyTo, key: a.Key}
	if d.header == nil {
		d.header = json.RawMessage("{}")
	}
	if r, err := s.keyed(d); r != nil || err != nil {
		if err != nil {
			return "", false, err
		}
		return r.ref(), false, nil
	}
	if err := s.closedErr(); err != nil {
		return "", false, err
	}
	if a.ReplyTo != "" {
		target := s.message(a.ReplyTo)
		if target == nil {
			return "", false, fail("no_row", "%s の行が無い", a.ReplyTo)
		}
		if a.To != target.Writer {
			return "", false, fail("not_addressed", "応える行は、応える先 %s の書き手 %s に宛てる", a.ReplyTo, target.Writer)
		}
		if a.FirstReply && s.replied[a.ReplyTo] {
			return "", false, fail("already_replied", "%s には応える行が既にある", a.ReplyTo)
		}
		if a.FirstReply && s.canceled[a.ReplyTo] {
			return "", false, fail("already_canceled", "%s には取り消しの行が既にある", a.ReplyTo)
		}
	}
	ref, err := t.insert(d)
	if err != nil {
		return "", false, err
	}
	if a.To == a.From {
		if _, err := t.insert(&draft{writer: a.From, kind: "ack", of: ref}); err != nil {
			return "", false, err
		}
	}
	return ref, true, nil
}

// Record は宛先を持たない記録の行を書く。
func (b *Book) Record(from, body string, header json.RawMessage, key *string) (string, bool, error) {
	var ref string
	var created bool
	err := b.write(func(t *tx) error {
		s, err := t.load()
		if err != nil {
			return err
		}
		if err := s.requireWriter(from, "書き手"); err != nil {
			return err
		}
		if header == nil {
			header = json.RawMessage("{}")
		}
		d := &draft{writer: from, kind: "record", body: strp(body), header: header, key: key}
		if r, err := s.keyed(d); r != nil || err != nil {
			if r != nil {
				ref = r.ref()
			}
			return err
		}
		if err := s.closedErr(); err != nil {
			return err
		}
		ref, err = t.insert(d)
		created = err == nil
		return err
	})
	return ref, created, err
}

// Cancel は送り手が自分の依頼を取り消しの行で閉じる。取り消しの行は依頼の宛先に宛てる。
func (b *Book) Cancel(from, target, reason string, key *string) (string, bool, error) {
	if strings.TrimSpace(reason) == "" {
		return "", false, fail("empty_body", "取り消す理由が空")
	}
	var ref string
	var created bool
	err := b.write(func(t *tx) error {
		s, err := t.load()
		if err != nil {
			return err
		}
		if err := s.requireWriter(from, "書き手"); err != nil {
			return err
		}
		req := s.message(target)
		if req == nil {
			return fail("no_row", "%s の行が無い", target)
		}
		d := &draft{writer: from, kind: "cancel", to: req.To, body: strp(reason), header: json.RawMessage("{}"), of: target, key: key}
		if r, err := s.keyed(d); r != nil || err != nil {
			if r != nil {
				ref = r.ref()
			}
			return err
		}
		if err := s.closedErr(); err != nil {
			return err
		}
		if req.Writer != from || req.Kind != "request" {
			return fail("not_own_request", "%s は %s が書いた依頼でない", target, from)
		}
		if s.replied[target] {
			return fail("already_replied", "%s には応える行が既にある", target)
		}
		if s.canceled[target] {
			return fail("already_canceled", "%s には取り消しの行が既にある", target)
		}
		ref, err = t.insert(d)
		created = err == nil
		return err
	})
	return ref, created, err
}

// Ack は読み手に宛てた行に acknowledgement を書く。既に付いた行は already に入れる (L16)。
func (b *Book) Ack(reader string, refs []string) (acked, already []string, err error) {
	acked, already = []string{}, []string{}
	err = b.write(func(t *tx) error {
		s, err := t.load()
		if err != nil {
			return err
		}
		if err := s.requireWriter(reader, "読み手"); err != nil {
			return err
		}
		return t.ack(s, reader, refs, func(r *row) bool { return true }, &acked, &already)
	})
	return acked, already, err
}

func (t *tx) ack(s *snap, reader string, refs []string, allowed func(r *row) bool, acked, already *[]string) error {
	seen := map[string]bool{}
	var todo []string
	for _, ref := range refs {
		if seen[ref] {
			continue
		}
		seen[ref] = true
		r := s.message(ref)
		if r == nil || r.To == nil || *r.To != reader || !allowed(r) {
			return fail("not_addressed", "%s は %s に宛てた行でない", ref, reader)
		}
		if s.ackedBy(ref, reader) {
			*already = append(*already, ref)
		} else {
			todo = append(todo, ref)
		}
	}
	if len(todo) > 0 {
		if err := s.closedErr(); err != nil {
			return err
		}
	}
	for _, ref := range todo {
		if _, err := t.insert(&draft{writer: reader, kind: "ack", of: ref}); err != nil {
			return err
		}
		*acked = append(*acked, ref)
	}
	return nil
}

// CloseBook は閉じる行を書く。既に閉じていれば、閉じる行の ref を created: false で返す (L17)。
func (b *Book) CloseBook(by, reason string) (string, bool, error) {
	var ref string
	var created bool
	err := b.write(func(t *tx) error {
		s, err := t.load()
		if err != nil {
			return err
		}
		if err := s.requireWriter(by, "書き手"); err != nil {
			return err
		}
		if s.closeRow != nil {
			ref = s.closeRow.ref()
			return nil
		}
		ref, err = t.insert(&draft{writer: by, kind: "close", body: strp(reason), header: json.RawMessage("{}")})
		created = err == nil
		return err
	})
	return ref, created, err
}

// RowsResult は rows の出力。
type RowsResult struct {
	Rows   []Row            `json:"rows"`
	Cursor map[string]int64 `json:"cursor"`
	Closed bool             `json:"closed"`
}

// Rows は行を書き手の名前の順、番号の順で返す。after は書き手ごとに、その番号より後だけに絞る (L34)。
func (b *Book) Rows(writer, kind string, after map[string]int64) (*RowsResult, error) {
	res := &RowsResult{Rows: []Row{}, Cursor: map[string]int64{}}
	err := b.read(func(t *tx) error {
		s, err := t.load()
		if err != nil {
			return err
		}
		for _, r := range s.rows {
			if (writer != "" && r.Writer != writer) || (kind != "" && r.Kind != kind) || r.ID <= after[r.Writer] {
				continue
			}
			res.Rows = append(res.Rows, s.view(r))
			res.Cursor[r.Writer] = r.ID
		}
		res.Closed = s.closeRow != nil
		return nil
	})
	return res, err
}

func (b *Book) list(who, role string, keep func(s *snap, r *row) bool) ([]Row, error) {
	var out []Row
	err := b.read(func(t *tx) error {
		s, err := t.load()
		if err != nil {
			return err
		}
		if err := s.requireWriter(who, role); err != nil {
			return err
		}
		var rows []*row
		for _, r := range s.rows {
			if isMessage(r.Kind) && r.To != nil && *r.To == who && keep(s, r) {
				rows = append(rows, r)
			}
		}
		out = s.views(rows)
		return nil
	})
	return out, err
}

// Unread は読み手に宛てた、acknowledgement の無い message。
func (b *Book) Unread(reader string) ([]Row, error) {
	return b.list(reader, "読み手", func(s *snap, r *row) bool { return !s.ackedBy(r.ref(), reader) })
}

// OpenRequests は宛先に宛てた依頼のうち、応える行も取り消しの行も無いもの。
func (b *Book) OpenRequests(to string) ([]Row, error) {
	return b.list(to, "宛先", func(s *snap, r *row) bool {
		return r.Kind == "request" && !s.replied[r.ref()] && !s.canceled[r.ref()]
	})
}

// Unhandled は宛先に宛てた、acknowledgement も応える行も無い message と、応える行の無い依頼。取り消した依頼は出さない。
func (b *Book) Unhandled(to string) ([]Row, error) {
	return b.list(to, "宛先", func(s *snap, r *row) bool {
		if s.replied[r.ref()] || s.canceled[r.ref()] {
			return false
		}
		return r.Kind == "request" || !s.ackedBy(r.ref(), to)
	})
}

// Status は wait-ack の出力。
type Status struct {
	Acknowledged bool `json:"acknowledged"`
	Replied      bool `json:"replied"`
	Canceled     bool `json:"canceled"`
	Closed       bool `json:"closed"`
}

// Settled は送り手が合図を送り直さなくてよいか。
func (st Status) Settled() bool { return st.Acknowledged || st.Replied || st.Canceled }

// StatusOf は message に宛先の acknowledgement・応える行・取り消しの行があるかと、logbook が閉じたかを返す。
func (b *Book) StatusOf(ref string) (Status, error) {
	var st Status
	err := b.read(func(t *tx) error {
		s, err := t.load()
		if err != nil {
			return err
		}
		r := s.message(ref)
		if r == nil {
			return fail("no_row", "%s の行が無い", ref)
		}
		st = Status{Acknowledged: s.ackedBy(ref, *r.To), Replied: s.replied[ref], Canceled: s.canceled[ref], Closed: s.closeRow != nil}
		return nil
	})
	return st, err
}

// WatchState は見張りの 1 回の読み。
type WatchState struct {
	Rows   []Row
	Cursor map[string]int64
	Close  *Row
}

// Watch は、cursor が nil なら読み手に宛てた acknowledgement の無い行を、そうでなければ cursor より後に書かれた宛てた行を返す。
// 閉じる行があれば Close に入れる (起動したときと、cursor より後に書かれたとき)。
func (b *Book) Watch(reader string, cursor map[string]int64) (*WatchState, error) {
	st := &WatchState{Cursor: map[string]int64{}}
	err := b.read(func(t *tx) error {
		s, err := t.load()
		if err != nil {
			return err
		}
		if err := s.requireWriter(reader, "読み手"); err != nil {
			return err
		}
		for _, r := range s.rows {
			st.Cursor[r.Writer] = r.ID
			addressed := isMessage(r.Kind) && r.To != nil && *r.To == reader
			if cursor == nil {
				if addressed && !s.ackedBy(r.ref(), reader) {
					st.Rows = append(st.Rows, s.view(r))
				}
			} else if r.ID > cursor[r.Writer] && addressed {
				st.Rows = append(st.Rows, s.view(r))
			}
		}
		if s.closeRow != nil && (cursor == nil || s.closeRow.ID > cursor[s.closeRow.Writer]) {
			v := s.view(s.closeRow)
			st.Close = &v
		}
		return nil
	})
	return st, err
}

// UnreadAndClosed は Unread と、閉じる行があるかを、同じ時点の logbook から読む。
func (b *Book) UnreadAndClosed(reader string) ([]Row, bool, error) {
	var out []Row
	var closed bool
	err := b.read(func(t *tx) error {
		s, err := t.load()
		if err != nil {
			return err
		}
		if err := s.requireWriter(reader, "読み手"); err != nil {
			return err
		}
		var rows []*row
		for _, r := range s.rows {
			if isMessage(r.Kind) && r.To != nil && *r.To == reader && !s.ackedBy(r.ref(), reader) {
				rows = append(rows, r)
			}
		}
		out, closed = s.views(rows), s.closeRow != nil
		return nil
	})
	return out, closed, err
}

// IsClosed は閉じる行があるか。
func (b *Book) IsClosed() (bool, error) {
	var closed bool
	err := b.read(func(t *tx) error {
		s, err := t.load()
		closed = err == nil && s.closeRow != nil
		return err
	})
	return closed, err
}
