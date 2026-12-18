package logbook

// TailRow は端末で行を表示するための値。OrderAt は表示順に使う時刻。
type TailRow struct {
	Writer  string
	ID      int64
	OrderAt string
	Kind    string
	To      *string
	Body    *string
}

// TailRowsAfter は同じ読み取りの時点の全書き手から、cursor より後の行を
// 書き手名と番号の順で返す。cursor に無い書き手は最初から読む。
func (b *Book) TailRowsAfter(cursor map[string]int64) ([]TailRow, error) {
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

func (t *tx) appendTailRows(rows []TailRow, writer string, after int64) ([]TailRow, error) {
	rs, err := t.conn.QueryContext(t.ctx,
		"SELECT id, at, kind, recipient, body FROM "+tablePrefix+writer+" WHERE id > ? ORDER BY id", after)
	if err != nil {
		return nil, err
	}
	defer rs.Close()

	var orderAt string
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
