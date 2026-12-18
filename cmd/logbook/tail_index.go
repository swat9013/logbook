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

const (
	tailIndexInterval = time.Second
	// A WAL connection can hold the database, WAL and shared-memory files open.
	tailIndexConnectionLimit = 24
)

type indexedTailRow struct {
	path string
	logbook.TailRow
}

type indexedTailBook struct {
	path     string
	file     os.FileInfo
	book     *logbook.Book
	cursor   map[string]logbook.TailPosition
	version  int64
	initial  bool
	warned   string
	nextPoll time.Time
}

func tailIndex(stdout, stderr io.Writer) error {
	stop := notifyBrokenTailPipe()
	defer stop()

	seen := make(map[string]string)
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
		firstSnapshot := false
		if time.Since(lastRefresh) >= tailIndexInterval {
			lastRefresh = time.Now()
			entries, warnings, err := tailIndexEntries(stderr, indexWarnings)
			indexWarnings = warnings
			firstSnapshot = initial && err == nil
			for _, entry := range entries {
				registration := entry.Registration
				if registration == "" {
					registration = entry.CreatedAt
				}
				if previous, ok := seen[entry.Path]; !ok || previous != registration {
					seen[entry.Path] = registration
					if book := active[entry.Path]; book != nil {
						book.disconnect()
					}
					active[entry.Path] = &indexedTailBook{
						path: entry.Path, initial: firstSnapshot, cursor: make(map[string]logbook.TailPosition),
					}
				}
			}
		}
		history := 0
		if firstSnapshot {
			history = tailHistory
		}
		var connections int
		for _, book := range active {
			if book.book != nil {
				connections++
			}
		}
		var rows []indexedTailRow
		for path, book := range active {
			if time.Now().Before(book.nextPoll) {
				continue
			}
			connected := book.book != nil
			batch, closed, err := book.poll(history)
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
			} else if !connected {
				if connections >= tailIndexConnectionLimit {
					book.disconnect()
					book.nextPoll = time.Now().Add(tailIndexInterval)
				} else {
					connections++
				}
			}
		}
		slices.SortFunc(rows, compareIndexedTailRows)
		if firstSnapshot {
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

func tailIndexEntries(stderr io.Writer, warned map[string]bool) ([]logbook.Entry, map[string]bool, error) {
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
	}), warnings, err
}

func warnTailIndex(stderr io.Writer, path string, err error) {
	fmt.Fprintf(stderr, "tail: %q: %q\n", path, err.Error())
}

func (b *indexedTailBook) poll(history int) ([]logbook.TailRow, bool, error) {
	if b.file == nil {
		file, err := statTailFile(b.path)
		if err != nil {
			return nil, false, err
		}
		if !file.Mode().IsRegular() {
			return nil, false, fmt.Errorf("logbook の file は通常ファイルである必要がある")
		}
		b.file = file
	}
	if err := checkTailFile(b.path, b.file); err != nil {
		return nil, false, err
	}
	connected := b.book != nil
	if !connected {
		book, err := logbook.OpenReadOnlyForPolling(b.path)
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
	var positions map[string]logbook.TailPosition
	if b.initial {
		rows, positions, closed, err = b.book.RecentOpenTailRows(history)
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
	if positions != nil {
		b.cursor = positions
	}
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
