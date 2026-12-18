package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"maps"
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	// stdout の pipe が閉じた場合も、write のエラーとして報告する。
	brokenPipe := make(chan os.Signal, 1)
	signal.Notify(brokenPipe, syscall.SIGPIPE)
	defer signal.Stop(brokenPipe)

	var cursor map[string]int64
	for ctx.Err() == nil {
		batch, err := readTailRows(path, cursor)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		rows := batch.Rows
		slices.SortStableFunc(rows, compareTailRows)
		if cursor == nil {
			rows = rows[max(0, len(rows)-tailHistory):]
			cursor = make(map[string]int64)
		}
		// 初回に表示しなかった行や、今回新着が無い書き手の位置も保持する。
		maps.Copy(cursor, batch.Cursor)
		for _, row := range rows {
			if ctx.Err() != nil {
				return nil
			}
			if err := printTailRow(stdout, row); err != nil {
				return &logbook.Error{Code: "output_error", Message: fmt.Sprintf("tail の出力を書けない: %v", err)}
			}
		}
		if batch.Closed {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(tailInterval):
		}
	}
	return nil
}

func readTailRows(path string, cursor map[string]int64) (*logbook.RowsResult, error) {
	book, err := logbook.OpenReadOnly(path)
	if err != nil {
		return nil, err
	}
	defer book.Close()
	return book.Rows("", "", cursor)
}

func compareTailRows(a, b logbook.Row) int {
	// rows の書き手・番号順を同じ時刻の表示順に使う。
	switch {
	case a.Kind == "close" && b.Kind != "close":
		return 1
	case a.Kind != "close" && b.Kind == "close":
		return -1
	default:
		return cmp.Compare(a.At, b.At)
	}
}

func printTailRow(stdout io.Writer, row logbook.Row) error {
	to := "-"
	if row.To != nil {
		to = escapeTailField(*row.To)
	}
	body := ""
	if row.Body != nil {
		body = " " + strconv.Quote(*row.Body)
	}
	_, err := fmt.Fprintf(stdout, "%s %s -> %s %s%s\n", row.Ref, row.Writer, to, escapeTailField(row.Kind), body)
	return err
}

func escapeTailField(text string) string {
	quoted := strconv.Quote(text)
	return quoted[1 : len(quoted)-1]
}
