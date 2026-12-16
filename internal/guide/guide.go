// Package guide は binary に埋め込む使い方の文書 (cli.md の (L24)〜(L27))。
package guide

import _ "embed"

var (
	//go:embed index.md
	index string
	//go:embed logbook.md
	logbookGuide string
	//go:embed worklist.md
	worklistGuide string
)

// Topic は topic の文書を返す。"" は目次。無い topic は false。
func Topic(topic string) (string, bool) {
	switch topic {
	case "":
		return index, true
	case "logbook":
		return logbookGuide, true
	case "worklist":
		return worklistGuide, true
	}
	return "", false
}
