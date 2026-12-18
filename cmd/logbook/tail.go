package main

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/swat9013/logbook/internal/logbook"
)

const (
	tailHistory  = 10
	tailInterval = 250 * time.Millisecond
)

func tail(path string, stdout io.Writer) error {
	stop := notifyBrokenTailPipe()
	defer stop()

	original, err := statTailFile(path)
	if err != nil {
		return err
	}
	cursor := make(map[string]logbook.TailPosition)
	for initial := true; ; initial = false {
		if err := checkTailFile(path, original); err != nil {
			return err
		}
		rows, err := readTailRows(path, cursor)
		// 読み取り中に差し替わった場合も、行を表示する前に止める。
		if fileErr := checkTailFile(path, original); fileErr != nil {
			return fileErr
		}
		if err != nil {
			return err
		}
		// 初回に表示しない行も含め、書き手ごとの番号と最大時刻を覚える。
		advanceTailCursor(cursor, rows)
		slices.SortStableFunc(rows, compareTailRows)
		if initial {
			rows = rows[max(0, len(rows)-tailHistory):]
		}
		for _, row := range rows {
			if err := printTailRow(stdout, "", row); err != nil {
				return err
			}
		}
		if len(rows) > 0 && rows[len(rows)-1].Kind == "close" {
			return nil
		}
		time.Sleep(tailInterval)
	}
}

func notifyBrokenTailPipe() func() {
	// stdout の pipe が閉じた場合も、write のエラーとして報告する。
	brokenPipe := make(chan os.Signal, 1)
	signal.Notify(brokenPipe, syscall.SIGPIPE)
	return func() { signal.Stop(brokenPipe) }
}

func advanceTailCursor(cursor map[string]logbook.TailPosition, rows []logbook.TailRow) {
	for _, row := range rows {
		cursor[row.Writer] = logbook.TailPosition{ID: row.ID, OrderAt: row.OrderAt}
	}
}

func statTailFile(path string) (os.FileInfo, error) {
	file, err := os.Stat(path)
	if err != nil {
		return nil, &logbook.Error{Code: "not_logbook", Message: fmt.Sprintf("logbook の file を確認できない (%s: %v)", path, err)}
	}
	return file, nil
}

func checkTailFile(path string, original os.FileInfo) error {
	current, err := statTailFile(path)
	if err != nil {
		return err
	}
	if !os.SameFile(original, current) {
		return &logbook.Error{Code: "logbook_replaced", Message: fmt.Sprintf("logbook の file が差し替わった: %s", path)}
	}
	return nil
}

func readTailRows(path string, cursor map[string]logbook.TailPosition) ([]logbook.TailRow, error) {
	book, err := logbook.OpenReadOnly(path)
	if err != nil {
		return nil, err
	}
	defer book.Close()
	return book.TailRowsAfter(cursor)
}

func compareTailRows(a, b logbook.TailRow) int {
	// 同じ時刻では、読み取ったときの書き手・番号順を保つ。
	switch {
	case a.Kind == "close" && b.Kind != "close":
		return 1
	case a.Kind != "close" && b.Kind == "close":
		return -1
	default:
		return cmp.Compare(a.OrderAt, b.OrderAt)
	}
}

func printTailRow(stdout io.Writer, prefix string, row logbook.TailRow) error {
	to := "-"
	if row.To != nil {
		to = escapeTailField(*row.To)
	}
	body := ""
	if row.Body != nil {
		body = " " + strconv.Quote(*row.Body)
	}
	if _, err := fmt.Fprintf(stdout, "%s%s:%d %s -> %s %s%s\n", prefix, row.Writer, row.ID, row.Writer, to, escapeTailField(row.Kind), body); err != nil {
		return &logbook.Error{Code: "output_error", Message: fmt.Sprintf("tail の出力を書けない: %v", err)}
	}
	return nil
}

func escapeTailField(text string) string {
	quoted := strconv.Quote(text)
	return quoted[1 : len(quoted)-1]
}
