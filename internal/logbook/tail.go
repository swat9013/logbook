package logbook

import (
	"context"
	"database/sql"
	"errors"
)

// TailRow は端末で行を表示するための値。OrderAt は表示順に使う時刻。
type TailRow struct {
	Writer  string
	ID      int64
	OrderAt string
	Kind    string
	To      *string
	Body    *string
}

// TailPosition は書き手の最後に読んだ番号と、そこまでの最大時刻。
type TailPosition struct {
	ID      int64
	OrderAt string
}

// TailDataVersion は同じ接続で比較する。別の接続が commit したら値が変わる。
func (b *Book) TailDataVersion() (int64, error) {
	var version int64
	if err := b.db.QueryRowContext(context.Background(), "PRAGMA data_version").Scan(&version); err != nil {
		return 0, b.dbError(err)
	}
	return version, nil
}

// RecentOpenTailRows は起動時の 1 回の snapshot から、各書き手の末尾を返す。
// 閉じている DB は行を返さない。
// limit が 0 のときは行を表示せず、各書き手の末尾を cursor にできる。
func (b *Book) RecentOpenTailRows(limit int) (rows []TailRow, positions map[string]TailPosition, closed bool, err error) {
	err = b.read(func(t *tx) error {
		writers, err := b.writers(t.ctx, t.conn)
		if err != nil {
			return err
		}
		for _, writer := range writers {
			var kind string
			err := t.conn.QueryRowContext(t.ctx, "SELECT kind FROM "+tablePrefix+writer+" ORDER BY id DESC LIMIT 1").Scan(&kind)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			// close の後には書けないので、各書き手の最後の行だけを調べる。
			if kind == "close" {
				closed = true
				return nil
			}
		}
		positions = make(map[string]TailPosition, len(writers))
		for _, writer := range writers {
			before, err := t.positionBeforeTailHistory(writer, limit)
			if err != nil {
				return err
			}
			positions[writer] = before
			if limit == 0 {
				continue
			}
			rows, err = t.appendTailRows(rows, writer, before)
			if err != nil {
				return err
			}
		}
		return nil
	})
	return rows, positions, closed, err
}

func (t *tx) positionBeforeTailHistory(writer string, limit int) (TailPosition, error) {
	table := tablePrefix + writer
	var id int64
	err := t.conn.QueryRowContext(t.ctx, "SELECT id FROM "+table+" ORDER BY id DESC LIMIT 1 OFFSET ?", limit).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return TailPosition{}, nil
	}
	if err != nil {
		return TailPosition{}, err
	}
	before := TailPosition{ID: id}
	// 省いた行の本文を読まず、時計が戻ったときの表示順は保つ。
	err = t.conn.QueryRowContext(t.ctx, "SELECT max(at) FROM "+table+" WHERE id <= ?", id).Scan(&before.OrderAt)
	return before, err
}

// TailRowsAfter は同じ読み取りの時点の全書き手から、cursor より後の行を
// 書き手名と番号の順で返す。cursor に無い書き手は最初から読む。
func (b *Book) TailRowsAfter(cursor map[string]TailPosition) ([]TailRow, error) {
	var rows []TailRow
	err := b.read(func(t *tx) error {
		writers, err := b.writers(t.ctx, t.conn)
		if err != nil {
			return err
		}
		for _, writer := range writers {
			rows, err = t.appendTailRows(rows, writer, cursor[writer])
			if err != nil {
				return err
			}
		}
		return nil
	})
	return rows, err
}

func (t *tx) appendTailRows(rows []TailRow, writer string, after TailPosition) ([]TailRow, error) {
	rs, err := t.conn.QueryContext(t.ctx,
		"SELECT id, at, kind, recipient, body FROM "+tablePrefix+writer+" WHERE id > ? ORDER BY id", after.ID)
	if err != nil {
		return nil, err
	}
	defer rs.Close()

	orderAt := after.OrderAt
	for rs.Next() {
		row := TailRow{Writer: writer}
		var at string
		if err := rs.Scan(&row.ID, &at, &row.Kind, &row.To, &row.Body); err != nil {
			return nil, err
		}
		// 時計が戻っても、同じ書き手の行を表示時に逆転させない。
		orderAt = max(orderAt, at)
		row.OrderAt = orderAt
		rows = append(rows, row)
	}
	return rows, rs.Err()
}
