package logbook

import (
	"encoding/json"
	"sort"
	"strings"
)

// worklist が header に予約する鍵 (cli.md の「worklist が予約する header の鍵」)。
var reservedKeys = []string{"worklist", "question", "options", "recommendation", "raised_by", "question_of", "request", "request_of", "unresolved", "option"}

const (
	formQuestion = "question"
	formRequest  = "request"
)

var ofKey = map[string]string{formQuestion: "question_of", formRequest: "request_of"}

func isReserved(k string) bool {
	for _, r := range reservedKeys {
		if r == k {
			return true
		}
	}
	return false
}

func blank(v any) bool {
	s, ok := v.(string)
	return !ok || strings.TrimSpace(s) == ""
}

// ExtraHeader は使う側が header に足す欄を検査する。予約の鍵を持てば reserved_key (L38)。
func ExtraHeader(raw []byte) (map[string]any, error) {
	if raw == nil {
		return map[string]any{}, nil
	}
	h, err := ParseHeader(raw)
	if err != nil {
		return nil, err
	}
	m := headerMap(h)
	var clash []string
	for k := range m {
		if isReserved(k) {
			clash = append(clash, k)
		}
	}
	if len(clash) > 0 {
		sort.Strings(clash)
		return nil, fail("reserved_key", "header に足す欄が worklist の予約する鍵と重なる: %s", strings.Join(clash, ", "))
	}
	return m, nil
}

// ParseQuestion は --question-file の JSON を検査し、header に置く欄を返す。
func ParseQuestion(raw []byte) (map[string]any, error) {
	h, err := ParseHeader(raw)
	if err != nil {
		return nil, fail("bad_question", "問いの JSON は options・recommendation・raised_by の 3 つの鍵だけを持つ object にする")
	}
	q := headerMap(h)
	if err := checkQuestion(q); err != nil {
		return nil, err
	}
	return q, nil
}

func checkQuestion(q map[string]any) error {
	if len(q) != 3 {
		return fail("bad_question", "問いの JSON は options・recommendation・raised_by の 3 つの鍵だけを持つ object にする")
	}
	options, ok := q["options"].([]any)
	_, hasRec := q["recommendation"]
	if !ok || !hasRec || q["raised_by"] == nil {
		return fail("bad_question", "問いの JSON は options・recommendation・raised_by の 3 つの鍵だけを持つ object にする")
	}
	labels := map[string]bool{}
	for _, o := range options {
		om, ok := o.(map[string]any)
		if !ok || len(om) != 2 || blank(om["label"]) || blank(om["description"]) {
			return fail("bad_question", "options は {label, description} (どちらも空白だけでない文字列) の配列にする")
		}
		l := om["label"].(string)
		if labels[l] {
			return fail("bad_question", "options の label を重ねない: %s", l)
		}
		labels[l] = true
	}
	if rec := q["recommendation"]; rec != nil {
		s, ok := rec.(string)
		if !ok || !labels[s] {
			return fail("bad_question", "recommendation は options の label の 1 つと逐語で同じにするか null にする")
		}
	}
	if blank(q["raised_by"]) {
		return fail("bad_question", "raised_by は空白だけでない文字列にする")
	}
	return nil
}

func validRefValue(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok && ValidRef(s)
}

// firstForm は work item の最初の行の header か (問いか依頼か)。
func firstForm(h map[string]any) string {
	if _, ok := h["question_of"]; ok {
		return ""
	}
	if _, ok := h["request_of"]; ok {
		return ""
	}
	if h["question"] == true {
		q := map[string]any{}
		for _, k := range []string{"options", "recommendation", "raised_by"} {
			if v, ok := h[k]; ok {
				q[k] = v
			}
		}
		if checkQuestion(q) != nil {
			return ""
		}
		return formQuestion
	}
	if h["request"] == true {
		return formRequest
	}
	return ""
}

func reaskForm(h map[string]any) string {
	if _, ok := validRefValue(h["unresolved"]); !ok {
		return ""
	}
	for _, form := range []string{formQuestion, formRequest} {
		if _, ok := validRefValue(h[ofKey[form]]); h[form] == true && ok {
			return form
		}
	}
	return ""
}

// handler は worklist の記録の行 (L20) から handler の名前を引く。
func (s *snap) handler() (string, error) {
	for _, r := range s.rows {
		if r.Kind != "record" {
			continue
		}
		if w, ok := headerMap(r.Header)["worklist"].(map[string]any); ok && w["handler"] == r.Writer {
			return r.Writer, nil
		}
	}
	return "", fail("not_worklist", "worklist の記録の行を持たない logbook")
}

// Thread は item の thread の要素。
type Thread struct {
	Kind   string  `json:"kind"`
	From   string  `json:"from"`
	Ref    string  `json:"ref"`
	At     string  `json:"at"`
	Text   string  `json:"text"`
	Option *string `json:"option"`
}

type item struct {
	form     string
	first    *row
	current  *row
	chain    []*row
	thread   []Thread
	answers  []*row // 今の行に応えた handler の返答の行
	answered bool
	canceled bool
}

func body(r *row) string {
	if r.Body == nil {
		return ""
	}
	return *r.Body
}

func threadRow(kind string, r *row) Thread {
	t := Thread{Kind: kind, From: r.Writer, Ref: r.ref(), At: r.At, Text: body(r)}
	if kind == "answer" {
		if o, ok := headerMap(r.Header)["option"].(string); ok {
			t.Option = &o
		}
	}
	return t
}

func (s *snap) items(h string) []*item {
	var toHandler []*row
	replies := map[string][]*row{}
	responses := map[string][]*row{}
	type key struct{ form, unresolved string }
	reasks := map[key][]*row{}
	for _, r := range s.rows {
		if r.Kind == "request" && r.To != nil && *r.To == h {
			toHandler = append(toHandler, r)
			hm := headerMap(r.Header)
			if f := reaskForm(hm); f != "" {
				k := key{f, hm["unresolved"].(string)}
				reasks[k] = append(reasks[k], r)
			}
		}
		if r.answers() {
			responses[r.of()] = append(responses[r.of()], r)
			if r.Writer == h && r.Kind == "reply" {
				replies[r.of()] = append(replies[r.of()], r)
			}
		}
	}
	var out []*item
	for _, first := range toHandler {
		form := firstForm(headerMap(first.Header))
		if form == "" {
			continue
		}
		it := &item{form: form, first: first, current: first, chain: []*row{first}}
		for !s.canceled[it.current.ref()] {
			var next *row
			for _, rep := range replies[it.current.ref()] {
				for _, c := range reasks[key{form, rep.ref()}] {
					if c.Writer == first.Writer && headerMap(c.Header)[ofKey[form]] == first.ref() {
						next = c
						break
					}
				}
				if next != nil {
					break
				}
			}
			if next == nil {
				break
			}
			it.current = next
			it.chain = append(it.chain, next)
		}
		for n, r := range it.chain {
			rs := append([]*row(nil), responses[r.ref()]...)
			sort.SliceStable(rs, func(i, j int) bool {
				a, b := rs[i], rs[j]
				if (a.Writer == h) != (b.Writer == h) {
					return a.Writer == h
				}
				if a.Writer != b.Writer {
					return a.Writer < b.Writer
				}
				return a.ID < b.ID
			})
			for _, x := range rs {
				it.thread = append(it.thread, threadRow("answer", x))
			}
			if n+1 < len(it.chain) {
				it.thread = append(it.thread, threadRow("reask", it.chain[n+1]))
			}
		}
		it.answers = replies[it.current.ref()]
		it.answered = s.replied[it.current.ref()]
		it.canceled = s.canceled[it.current.ref()]
		out = append(out, it)
	}
	return out
}

// Item は cli.md の「item の JSON」。
type Item struct {
	Logbook        string          `json:"logbook"`
	Label          *string         `json:"label"`
	Kind           string          `json:"kind"`
	Ref            string          `json:"ref"`
	FirstRef       string          `json:"first_ref"`
	From           string          `json:"from"`
	Text           string          `json:"text"`
	Options        any             `json:"options"`
	Recommendation any             `json:"recommendation"`
	RaisedBy       any             `json:"raised_by"`
	At             string          `json:"at"`
	Acknowledged   bool            `json:"acknowledged"`
	Thread         []Thread        `json:"thread"`
	Header         json.RawMessage `json:"header"`
}

func userHeader(rows ...*row) json.RawMessage {
	m := map[string]any{}
	for _, r := range rows {
		for k, v := range headerMap(r.Header) {
			if !isReserved(k) {
				m[k] = v
			}
		}
	}
	out, _ := canonical(m)
	return out
}

// Pending は答えを待つ work item と、handler の acknowledgement の無い notification (L35)。閉じた logbook は何も出さない。
func (b *Book) Pending() ([]Item, error) {
	out := []Item{}
	label := LabelOf(b.Path)
	err := b.read(func(t *tx) error {
		s, err := t.load()
		if err != nil {
			return err
		}
		h, err := s.handler()
		if err != nil {
			return err
		}
		if s.closeRow != nil {
			return nil
		}
		byFirst := map[*row]*item{}
		for _, it := range s.items(h) {
			byFirst[it.first] = it
		}
		for _, r := range s.rows {
			if r.To == nil || *r.To != h {
				continue
			}
			if it := byFirst[r]; it != nil && !it.answered && !it.canceled {
				fh := headerMap(it.first.Header)
				x := Item{Logbook: b.Path, Label: label, Kind: it.form, Ref: it.current.ref(), FirstRef: it.first.ref(), From: it.first.Writer,
					Text: body(it.first), Options: []any{}, At: it.first.At, Acknowledged: s.ackedBy(it.current.ref(), h),
					Thread: append([]Thread{}, it.thread...), Header: userHeader(it.chain...)}
				if it.form == formQuestion {
					x.Options, x.Recommendation, x.RaisedBy = fh["options"], fh["recommendation"], fh["raised_by"]
				}
				out = append(out, x)
			}
			if r.Kind == "notice" && !s.ackedBy(r.ref(), h) {
				out = append(out, Item{Logbook: b.Path, Label: label, Kind: "notification", Ref: r.ref(), FirstRef: r.ref(), From: r.Writer,
					Text: body(r), Options: []any{}, At: r.At, Thread: []Thread{}, Header: userHeader(r)})
			}
		}
		return nil
	})
	return out, err
}

// CreateWorklist は出し手と handler を書き手にした logbook を作り、handler の記録の行を書く (L20)。
func CreateWorklist(path string, askers []string, handler string, label *string) (string, bool, error) {
	for _, a := range askers {
		if a == handler {
			return "", false, fail("bad_name", "出し手の名前に handler の名前 %s は使えない", handler)
		}
	}
	header, _ := canonical(map[string]any{"worklist": map[string]any{"handler": handler}})
	setup := func(t *tx) error {
		_, err := t.insert(&draft{writer: handler, kind: "record", body: strp(""), header: header})
		return err
	}
	same := func(b *Book) (bool, error) {
		var ok bool
		err := b.read(func(t *tx) error {
			s, err := t.load()
			if err != nil {
				return err
			}
			h, err := s.handler()
			ok = err == nil && h == handler
			return nil
		})
		return ok, err
	}
	return Create(path, append(append([]string(nil), askers...), handler), label, setup, same)
}

func (b *Book) worklistWrite(fn func(t *tx, s *snap, h string) error) error {
	return b.write(func(t *tx) error {
		s, err := t.load()
		if err != nil {
			return err
		}
		h, err := s.handler()
		if err != nil {
			return err
		}
		return fn(t, s, h)
	})
}

// Raise は出し手が handler に宛てて、問い (question)・依頼 (request)・知らせ (notify) を書く。
func (b *Book) Raise(what, from, text string, question, extra map[string]any, key *string) (string, bool, error) {
	if strings.TrimSpace(text) == "" {
		return "", false, fail("empty_body", "本文が空")
	}
	header := map[string]any{}
	for k, v := range extra {
		header[k] = v
	}
	kind := "request"
	switch what {
	case "ask":
		header["question"] = true
		for k, v := range question {
			header[k] = v
		}
	case "request":
		header["request"] = true
	case "notify":
		kind = "notice"
	}
	raw, err := canonical(header)
	if err != nil {
		return "", false, err
	}
	var ref string
	var created bool
	err = b.worklistWrite(func(t *tx, s *snap, h string) error {
		if from == h {
			return fail("unknown_writer", "%s は worklist handler で、出し手でない", from)
		}
		ref, created, err = t.post(s, PostArgs{From: from, To: h, Kind: kind, Body: text, Header: raw, Key: key})
		return err
	})
	return ref, created, err
}

func (s *snap) currentItem(items []*item, form, ref string) (*item, error) {
	for _, it := range items {
		if it.form == form && it.current.ref() == ref {
			return it, nil
		}
	}
	for _, it := range items {
		for _, r := range it.chain {
			if it.form == form && r.ref() == ref {
				return nil, fail("not_current_row", "%s は work item の今の行でない (今の行は %s)", ref, it.current.ref())
			}
		}
	}
	what := map[string]string{formQuestion: "問い", formRequest: "依頼"}[form]
	return nil, fail("not_work_item", "%s は%sの work item の行でない", ref, what)
}

func (t *tx) answerRow(s *snap, h, target, text string, header json.RawMessage, key *string, check func(it *item) error, form string) (string, bool, error) {
	w, _ := splitRef(target)
	d := &draft{writer: h, kind: "reply", to: strp(w), body: strp(text), header: header, of: target, key: key}
	if r, err := s.keyed(d); r != nil || err != nil {
		if err != nil {
			return "", false, err
		}
		return r.ref(), false, nil
	}
	if err := s.closedErr(); err != nil {
		return "", false, err
	}
	it, err := s.currentItem(s.items(h), form, target)
	if err != nil {
		return "", false, err
	}
	if it.canceled {
		return "", false, fail("already_canceled", "%s には取り消しの行が既にある", target)
	}
	if err := check(it); err != nil {
		return "", false, err
	}
	ref, err := t.insert(d)
	if err != nil {
		return "", false, err
	}
	if !s.ackedBy(target, h) {
		if _, err := t.insert(&draft{writer: h, kind: "ack", of: target}); err != nil {
			return "", false, err
		}
	}
	return ref, true, nil
}

// Answer は問いの今の行に、選択肢 (option) か自由な文 (text) で答える (L23)。
func (b *Book) Answer(target string, option, text *string, key *string) (string, bool, error) {
	var body string
	header := json.RawMessage("{}")
	if option != nil {
		body = *option
		header, _ = canonical(map[string]any{"option": *option})
	} else {
		if text == nil || strings.TrimSpace(*text) == "" {
			return "", false, fail("empty_body", "答えが空")
		}
		body = *text
	}
	var ref string
	var created bool
	err := b.worklistWrite(func(t *tx, s *snap, h string) error {
		var err error
		ref, created, err = t.answerRow(s, h, target, body, header, key, func(it *item) error {
			if option == nil {
				return nil
			}
			for _, o := range headerMap(it.first.Header)["options"].([]any) {
				if o.(map[string]any)["label"] == *option {
					return nil
				}
			}
			return fail("bad_question", "%s の選択肢に無い label: %s", target, *option)
		}, formQuestion)
		return err
	})
	return ref, created, err
}

// Reply は依頼の今の行に、人の言葉を逐語で本文にした応える行を書く。応える行が既にあれば already_replied。
func (b *Book) Reply(target, text string, key *string) (string, bool, error) {
	if strings.TrimSpace(text) == "" {
		return "", false, fail("empty_body", "応えが空")
	}
	var ref string
	var created bool
	err := b.worklistWrite(func(t *tx, s *snap, h string) error {
		var err error
		ref, created, err = t.answerRow(s, h, target, text, json.RawMessage("{}"), key, func(it *item) error {
			if it.answered {
				return fail("already_replied", "%s には応える行が既にある", target)
			}
			return nil
		}, formRequest)
		return err
	})
	return ref, created, err
}

// Reask は handler の返答から決められない work item に、出し手が問い直しを書く。
func (b *Book) Reask(from, answerRef, text string, extra map[string]any, key *string) (string, bool, error) {
	if strings.TrimSpace(text) == "" {
		return "", false, fail("empty_body", "問い直しの本文が空")
	}
	var ref string
	var created bool
	err := b.worklistWrite(func(t *tx, s *snap, h string) error {
		items := s.items(h)
		var found *item
		current := false
		for _, it := range items {
			for _, r := range it.chain {
				for _, rep := range s.rows {
					if rep.Writer == h && rep.Kind == "reply" && rep.of() == r.ref() && rep.ref() == answerRef {
						found, current = it, r == it.current
					}
				}
			}
		}
		if found == nil {
			return fail("not_current_row", "%s は work item の今の行に応えた handler の返答の行でない", answerRef)
		}
		header := map[string]any{}
		for k, v := range extra {
			header[k] = v
		}
		header[found.form] = true
		header[ofKey[found.form]] = found.first.ref()
		header["unresolved"] = answerRef
		raw, err := canonical(header)
		if err != nil {
			return err
		}
		d := &draft{writer: from, kind: "request", to: strp(h), body: strp(text), header: raw, key: key}
		if r, err := s.keyed(d); r != nil || err != nil {
			if r != nil {
				ref = r.ref()
			}
			return err
		}
		if !current {
			return fail("not_current_row", "%s は work item の今の行への返答でない (今の行は %s)", answerRef, found.current.ref())
		}
		if found.first.Writer != from {
			return fail("not_own_item", "%s が応えた work item は %s の work item でない", answerRef, from)
		}
		if found.canceled {
			return fail("already_canceled", "%s が応えた work item は取り消されている", answerRef)
		}
		ref, created, err = t.post(s, PostArgs{From: from, To: h, Kind: "request", Body: text, Header: raw, Key: key})
		return err
	})
	return ref, created, err
}

// WorklistAck は handler の書き込み先に、notification か work item の行の acknowledgement を書く (L36)。
func (b *Book) WorklistAck(refs []string) (acked, already []string, err error) {
	acked, already = []string{}, []string{}
	err = b.worklistWrite(func(t *tx, s *snap, h string) error {
		for _, ref := range refs {
			r := s.message(ref)
			ok := r != nil && r.To != nil && *r.To == h &&
				(r.Kind == "notice" || (r.Kind == "request" && (firstForm(headerMap(r.Header)) != "" || reaskForm(headerMap(r.Header)) != "")))
			if !ok {
				return fail("not_work_item", "%s は handler に宛てた notification・work item の行でない", ref)
			}
		}
		return t.ack(s, h, refs, func(*row) bool { return true }, &acked, &already)
	})
	return acked, already, err
}
