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
	// stdout の pipe が閉じた場合も、write のエラーとして報告する。
	brokenPipe := make(chan os.Signal, 1)
	signal.Notify(brokenPipe, syscall.SIGPIPE)
	defer signal.Stop(brokenPipe)

	cursor := make(map[string]int64)
	for initial := true; ; initial = false {
		rows, err := readTailRows(path, cursor)
		if err != nil {
			return err
		}
		// 初回に表示しない行も含め、書き手ごとの最後の番号を覚える。
		for _, row := range rows {
			cursor[row.Writer] = row.ID
		}
		slices.SortStableFunc(rows, compareTailRows)
		if initial {
			rows = rows[max(0, len(rows)-tailHistory):]
		}
		for _, row := range rows {
			if err := printTailRow(stdout, row); err != nil {
				return &logbook.Error{Code: "output_error", Message: fmt.Sprintf("tail の出力を書けない: %v", err)}
			}
		}
		if len(rows) > 0 && rows[len(rows)-1].Kind == "close" {
			return nil
		}
		time.Sleep(tailInterval)
	}
}

func readTailRows(path string, cursor map[string]int64) ([]logbook.TailRow, error) {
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

func printTailRow(stdout io.Writer, row logbook.TailRow) error {
	to := "-"
	if row.To != nil {
		to = escapeTailField(*row.To)
	}
	body := ""
	if row.Body != nil {
		body = " " + strconv.Quote(*row.Body)
	}
	_, err := fmt.Fprintf(stdout, "%s:%d %s -> %s %s%s\n", row.Writer, row.ID, row.Writer, to, escapeTailField(row.Kind), body)
	return err
}

func escapeTailField(text string) string {
	quoted := strconv.Quote(text)
	return quoted[1 : len(quoted)-1]
}
