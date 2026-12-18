// Package logbook は、logbook (1 回の仕事の message と acknowledgement を持つ SQLite の file) と
// その上の worklist を読み書きする。契約の正本は docs/design/logbook/cli.md。
package logbook

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"modernc.org/sqlite"
)

// Error は logbook の規則に反する操作か、読めない file。Code は cli.md の「理由の符号」。
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

// ArgError は呼び出し元が渡した path などの誤り。CLI は引数の誤り (exit 2) にする。
type ArgError struct{ Message string }

func (e *ArgError) Error() string { return e.Message }

func argErr(format string, a ...any) *ArgError { return &ArgError{fmt.Sprintf(format, a...)} }

func fail(code, format string, a ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, a...)}
}

const (
	tablePrefix        = "logbook_"
	defaultBusyTimeout = 5 * time.Second
)

var (
	writerRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	refRe    = regexp.MustCompile(`^([a-z][a-z0-9_]*):([0-9]+)$`)
)

// CheckName は書き手の名前の形 (L8) を確かめる。
func CheckName(name string) error {
	if !writerRe.MatchString(name) {
		return fail("bad_name", "書き手の名前は英小文字で始まる英小文字・数字・_ にする: %s", name)
	}
	return nil
}

// ValidRef は行の番号 <書き手>:<番号> の形か。
func ValidRef(ref string) bool { return refRe.MatchString(ref) }

func splitRef(ref string) (string, int64) {
	m := refRe.FindStringSubmatch(ref)
	if m == nil {
		return "", 0
	}
	id, _ := strconv.ParseInt(m[2], 10, 64)
	return m[1], id
}

func now() string { return time.Now().UTC().Format("2006-01-02T15:04:05Z") }

// Book は開いた logbook。
type Book struct {
	Path        string
	db          *sql.DB
	busyTimeout time.Duration
}

// Close は file を閉じる。
func (b *Book) Close() error { return b.db.Close() }

// AbsPath は path を symlink を解いた絶対 path にする。file が無ければ親の dir までを解く。
func AbsPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return abs, nil
	}
	return filepath.Join(dir, filepath.Base(abs)), nil
}

// openDB は path を URI の path として escape して開く (path の ?・#・% を URI の記号として読ませない)。
func openDB(path, mode string, busyTimeout time.Duration) (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: fmt.Sprintf("mode=%s&_pragma=busy_timeout(%d)", mode, busyTimeout.Milliseconds())}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// Open は logbook を開く。無い file・logbook でない file・書き込み先のほかの表を持つ file は not_logbook。
func Open(path string) (*Book, error) {
	return openBook(path, "rw", defaultBusyTimeout)
}

// OpenReadOnly は logbook を読み取り専用で開く。
func OpenReadOnly(path string) (*Book, error) {
	return openBook(path, "ro", defaultBusyTimeout)
}

// OpenReadOnlyForPolling は横断 tail 用に、lock が空くまで待たずに開く。
func OpenReadOnlyForPolling(path string) (*Book, error) {
	return openBook(path, "ro", 0)
}

func openBook(path, mode string, busyTimeout time.Duration) (*Book, error) {
	abs, err := AbsPath(path)
	if err != nil {
		return nil, fail("not_logbook", "path を解けない (%s: %v)", path, err)
	}
	fi, err := os.Stat(abs)
	if err != nil || !fi.Mode().IsRegular() {
		return nil, fail("not_logbook", "logbook の file が無い: %s", abs)
	}
	db, err := openDB(abs, mode, busyTimeout)
	if err != nil {
		return nil, fail("not_logbook", "logbook として開けない (%s: %v)", abs, err)
	}
	b := &Book{Path: abs, db: db, busyTimeout: busyTimeout}
	if _, err := b.writers(context.Background(), db); err != nil {
		db.Close()
		return nil, err
	}
	return b, nil
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// writers は書き込み先の書き手を名前の順で返す。書き込み先が無いか、ほかの表があれば not_logbook。
func (b *Book) writers(ctx context.Context, q querier) ([]string, error) {
	rs, err := q.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name")
	if err != nil {
		return nil, b.dbError(err)
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var name string
		if err := rs.Scan(&name); err != nil {
			return nil, b.dbError(err)
		}
		if strings.HasPrefix(name, "sqlite_") {
			continue
		}
		w, ok := strings.CutPrefix(name, tablePrefix)
		if !ok || !writerRe.MatchString(w) {
			return nil, fail("not_logbook", "logbook として読めない (%s: 書き込み先のほかの表 %s がある)", b.Path, name)
		}
		out = append(out, w)
	}
	if err := rs.Err(); err != nil {
		return nil, b.dbError(err)
	}
	if len(out) == 0 {
		return nil, fail("not_logbook", "logbook として読めない (%s: 書き込み先が無い)", b.Path)
	}
	return out, nil
}

func (b *Book) dbError(err error) error {
	var le *Error
	if errors.As(err, &le) {
		return le
	}
	var se *sqlite.Error
	if errors.As(err, &se) && (se.Code()&0xff == 5 || se.Code()&0xff == 6) {
		if b.busyTimeout == 0 {
			return fail("busy", "logbook の lock を取れなかった (%s)", b.Path)
		}
		return fail("busy", "logbook の lock を 5 秒待っても取れなかった (%s)。同じ鍵で書き直せる", b.Path)
	}
	return fail("not_logbook", "logbook として読めない (%s: %v)", b.Path, err)
}

// tx は 1 つの transaction の中の読み書き。
type tx struct {
	ctx  context.Context
	conn *sql.Conn
	b    *Book
}

func (b *Book) run(begin string, fn func(t *tx) error) error {
	ctx := context.Background()
	conn, err := b.db.Conn(ctx)
	if err != nil {
		return b.dbError(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, begin); err != nil {
		return b.dbError(err)
	}
	if err := fn(&tx{ctx: ctx, conn: conn, b: b}); err != nil {
		_, _ = conn.ExecContext(ctx, "ROLLBACK")
		return b.dbError(err)
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		_, _ = conn.ExecContext(ctx, "ROLLBACK")
		return b.dbError(err)
	}
	return nil
}

// write は確かめと書き込みを 1 つの BEGIN IMMEDIATE の transaction で行う (L18)。
func (b *Book) write(fn func(t *tx) error) error { return b.run("BEGIN IMMEDIATE", fn) }

// read は同じ時点の logbook を読む。
func (b *Book) read(fn func(t *tx) error) error { return b.run("BEGIN", fn) }

const columns = "id INTEGER PRIMARY KEY AUTOINCREMENT, at TEXT NOT NULL, kind TEXT NOT NULL, recipient TEXT, " +
	"body TEXT, header TEXT NOT NULL, of_writer TEXT, of_id INTEGER, key TEXT"

func (t *tx) install(writers []string) error {
	for _, w := range writers {
		table := tablePrefix + w
		stmts := []string{fmt.Sprintf("CREATE TABLE %s (%s)", table, columns)}
		for _, op := range []string{"UPDATE", "DELETE"} {
			stmts = append(stmts, fmt.Sprintf(
				"CREATE TRIGGER %s_no_%s BEFORE %s ON %s BEGIN SELECT RAISE(ABORT, 'logbook の行は書き換えも消しもしない'); END",
				table, strings.ToLower(op), op, table))
		}
		for _, s := range stmts {
			if _, err := t.conn.ExecContext(t.ctx, s); err != nil {
				return err
			}
		}
	}
	return nil
}

// row は書き込み先の 1 行。
type row struct {
	Writer   string
	ID       int64
	At       string
	Kind     string
	To       *string
	Body     *string
	Header   json.RawMessage
	OfWriter *string
	OfID     *int64
	Key      *string
}

func (r *row) ref() string { return fmt.Sprintf("%s:%d", r.Writer, r.ID) }

func (r *row) of() string {
	if r.OfWriter == nil || r.OfID == nil {
		return ""
	}
	return fmt.Sprintf("%s:%d", *r.OfWriter, *r.OfID)
}

func isMessage(kind string) bool {
	return kind == "request" || kind == "notice" || kind == "reply" || kind == "cancel"
}

// answers は応える行か (応える先を持つ、取り消しでない message)。
func (r *row) answers() bool {
	return (r.Kind == "request" || r.Kind == "notice" || r.Kind == "reply") && r.of() != ""
}

// snap は 1 つの transaction の中で読んだ logbook の全行。
type snap struct {
	writers  []string
	rows     []*row // 書き手の名前の順、書き込み先の中の番号の順
	byRef    map[string]*row
	replied  map[string]bool
	canceled map[string]bool
	acked    map[string]map[string]bool // 行の ref → acknowledgement を書いた読み手
	closeRow *row
}

func (t *tx) load() (*snap, error) {
	ws, err := t.b.writers(t.ctx, t.conn)
	if err != nil {
		return nil, err
	}
	s := &snap{writers: ws, byRef: map[string]*row{}, replied: map[string]bool{}, canceled: map[string]bool{}, acked: map[string]map[string]bool{}}
	for _, w := range ws {
		rs, err := t.conn.QueryContext(t.ctx, "SELECT id, at, kind, recipient, body, header, of_writer, of_id, key FROM "+tablePrefix+w+" ORDER BY id")
		if err != nil {
			return nil, err
		}
		for rs.Next() {
			r := &row{Writer: w}
			var header string
			if err := rs.Scan(&r.ID, &r.At, &r.Kind, &r.To, &r.Body, &header, &r.OfWriter, &r.OfID, &r.Key); err != nil {
				rs.Close()
				return nil, err
			}
			r.Header = json.RawMessage(header)
			s.rows = append(s.rows, r)
			s.byRef[r.ref()] = r
		}
		if err := rs.Err(); err != nil {
			rs.Close()
			return nil, err
		}
		rs.Close()
	}
	for _, r := range s.rows {
		switch {
		case r.answers():
			s.replied[r.of()] = true
		case r.Kind == "cancel" && r.of() != "":
			s.canceled[r.of()] = true
		case r.Kind == "ack" && r.of() != "":
			if s.acked[r.of()] == nil {
				s.acked[r.of()] = map[string]bool{}
			}
			s.acked[r.of()][r.Writer] = true
		case r.Kind == "close" && s.closeRow == nil:
			s.closeRow = r
		}
	}
	return s, nil
}

func (s *snap) hasWriter(w string) bool {
	i := sort.SearchStrings(s.writers, w)
	return i < len(s.writers) && s.writers[i] == w
}

func (s *snap) requireWriter(w, role string) error {
	if !s.hasWriter(w) {
		return fail("unknown_writer", "%s %s の書き込み先が logbook に無い", role, w)
	}
	return nil
}

func (s *snap) message(ref string) *row {
	r := s.byRef[ref]
	if r == nil || !isMessage(r.Kind) {
		return nil
	}
	return r
}

func (s *snap) ackedBy(ref, reader string) bool { return s.acked[ref][reader] }

func (s *snap) byKey(writer, key string) *row {
	for _, r := range s.rows {
		if r.Writer == writer && r.Key != nil && *r.Key == key {
			return r
		}
	}
	return nil
}

func (s *snap) closedErr() error {
	if s.closeRow != nil {
		return fail("closed", "logbook は閉じている (%s)", s.closeRow.ref())
	}
	return nil
}

// draft は書こうとする行。
type draft struct {
	writer string
	kind   string
	to     *string
	body   *string
	header json.RawMessage
	of     string
	key    *string
}

func eqStr(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// sameAs は同じ鍵の既にある行と、種類・宛先・本文・header・応える先・取り消す先が同じか (B87)。
func (d *draft) sameAs(r *row) bool {
	return d.kind == r.Kind && eqStr(d.to, r.To) && eqStr(d.body, r.Body) && bytes.Equal(d.header, r.Header) && d.of == r.of()
}

// keyed は鍵の付いた書き込みで既にある行を返す (B86)。中身が違えば key_conflict。無ければ nil。
func (s *snap) keyed(d *draft) (*row, error) {
	if d.key == nil {
		return nil, nil
	}
	r := s.byKey(d.writer, *d.key)
	if r == nil {
		return nil, nil
	}
	if !d.sameAs(r) {
		return nil, fail("key_conflict", "鍵 %s の行 %s が既にあり、中身が違う", *d.key, r.ref())
	}
	return r, nil
}

func (t *tx) insert(d *draft) (string, error) {
	header := d.header
	if header == nil {
		header = json.RawMessage("{}")
	}
	var ofWriter *string
	var ofID *int64
	if d.of != "" {
		w, id := splitRef(d.of)
		ofWriter, ofID = &w, &id
	}
	res, err := t.conn.ExecContext(t.ctx,
		"INSERT INTO "+tablePrefix+d.writer+" (at, kind, recipient, body, header, of_writer, of_id, key) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		now(), d.kind, d.to, d.body, string(header), ofWriter, ofID, d.key)
	if err != nil {
		return "", err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s:%d", d.writer, id), nil
}

// ParseHeader は header の JSON を検査し、鍵の順をそろえた形にする。object でない・NaN か Infinity を含めば bad_header。
func ParseHeader(raw []byte) (json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fail("bad_header", "header が JSON でない: %v", err)
	}
	if dec.More() {
		return nil, fail("bad_header", "header の JSON の後に余りがある")
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, fail("bad_header", "header は JSON の object にする")
	}
	return canonical(obj)
}

func canonical(v any) (json.RawMessage, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, fail("bad_header", "header を JSON として書けない: %v", err)
	}
	return json.RawMessage(bytes.TrimRight(buf.Bytes(), "\n")), nil
}

func headerMap(raw json.RawMessage) map[string]any {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil || m == nil {
		return map[string]any{}
	}
	return m
}
