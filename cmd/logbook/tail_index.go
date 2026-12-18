package main

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/swat9013/logbook/internal/logbook"
)

const tailIndexInterval = time.Second

type indexedTailRow struct {
	path string
	logbook.TailRow
}

type indexedTailBook struct {
	path    string
	file    os.FileInfo
	book    *logbook.Book
	cursor  map[string]logbook.TailPosition
	version int64
	initial bool
	warned  string
}

func tailIndex(stdout, stderr io.Writer) error {
	stop := notifyBrokenTailPipe()
	defer stop()

	seen := make(map[string]bool)
	active := make(map[string]*indexedTailBook)
	defer func() {
		for _, book := range active {
			book.disconnect()
		}
	}()
	var indexWarnings map[string]bool
	var lastRefresh time.Time
	initial := true
	for {
		if time.Since(lastRefresh) >= tailIndexInterval {
			lastRefresh = time.Now()
			entries, warnings := tailIndexEntries(stderr, indexWarnings)
			indexWarnings = warnings
			for _, entry := range entries {
				if !seen[entry.Path] {
					seen[entry.Path] = true
					active[entry.Path] = &indexedTailBook{
						path: entry.Path, initial: initial, cursor: make(map[string]logbook.TailPosition),
					}
				}
			}
		}
		var rows []indexedTailRow
		for path, book := range active {
			batch, closed, err := book.poll()
			if err != nil {
				code := "not_logbook"
				var refusal *logbook.Error
				if asErr(err, &refusal) {
					code = refusal.Code
				}
				if book.warned != code {
					warnTailIndex(stderr, path, err)
					book.warned = code
				}
				book.disconnect()
				if code == "logbook_replaced" {
					delete(active, path)
				}
				continue
			}
			book.warned = ""
			for _, row := range batch {
				rows = append(rows, indexedTailRow{path: path, TailRow: row})
			}
			if closed {
				book.disconnect()
				delete(active, path)
			}
		}
		slices.SortFunc(rows, compareIndexedTailRows)
		if initial {
			rows = rows[max(0, len(rows)-tailHistory):]
			initial = false
		}
		for _, row := range rows {
			if err := printTailRow(stdout, strconv.Quote(row.path)+" ", row.TailRow); err != nil {
				return err
			}
		}
		time.Sleep(tailInterval)
	}
}

func tailIndexEntries(stderr io.Writer, warned map[string]bool) ([]logbook.Entry, map[string]bool) {
	warnings := make(map[string]bool)
	report := func(path string, err error) {
		if !warned[path] {
			warnTailIndex(stderr, path, err)
		}
		warnings[path] = true
	}
	entries, err := logbook.ReadIndexEntries(report)
	if err != nil {
		report("index", err)
	}
	return slices.DeleteFunc(entries, func(entry logbook.Entry) bool {
		if filepath.IsAbs(entry.Path) {
			return false
		}
		report(entry.Path, fmt.Errorf("索引の DB の path は絶対 path である必要がある"))
		return true
	}), warnings
}

func warnTailIndex(stderr io.Writer, path string, err error) {
	fmt.Fprintf(stderr, "tail: %q: %q\n", path, err.Error())
}

func (b *indexedTailBook) poll() ([]logbook.TailRow, bool, error) {
	if b.file == nil {
		file, err := statTailFile(b.path)
		if err != nil {
			return nil, false, err
		}
		b.file = file
	}
	if err := checkTailFile(b.path, b.file); err != nil {
		return nil, false, err
	}
	connected := b.book != nil
	if !connected {
		book, err := logbook.OpenReadOnly(b.path)
		if err != nil {
			return nil, false, err
		}
		b.book = book
	}
	version, err := b.book.TailDataVersion()
	if err != nil || connected && version == b.version {
		return nil, false, err
	}
	// snapshot より先に version を読む。並行する commit は次回にも検出できる。
	var rows []logbook.TailRow
	var closed bool
	if b.initial {
		rows, closed, err = b.book.RecentOpenTailRows(tailHistory)
	} else {
		rows, err = b.book.TailRowsAfter(b.cursor)
	}
	if fileErr := checkTailFile(b.path, b.file); fileErr != nil {
		return nil, false, fileErr
	}
	if err != nil {
		return nil, false, err
	}
	b.initial = false
	b.version = version
	advanceTailCursor(b.cursor, rows)
	for i := range rows {
		if rows[i].Kind == "close" {
			closed = true
			// 時計が戻っていても、閉じる行を同じ DB の残りの行より後に出す。
			for _, position := range b.cursor {
				rows[i].OrderAt = max(rows[i].OrderAt, position.OrderAt)
			}
		}
	}
	return rows, closed, nil
}

func (b *indexedTailBook) disconnect() {
	if b.book != nil {
		b.book.Close()
		b.book = nil
	}
}

func compareIndexedTailRows(a, b indexedTailRow) int {
	if order := cmp.Compare(a.OrderAt, b.OrderAt); order != 0 {
		return order
	}
	if order := cmp.Compare(a.path, b.path); order != 0 {
		return order
	}
	if order := compareTailRows(a.TailRow, b.TailRow); order != 0 {
		return order
	}
	if order := cmp.Compare(a.Writer, b.Writer); order != 0 {
		return order
	}
	return cmp.Compare(a.ID, b.ID)
}
