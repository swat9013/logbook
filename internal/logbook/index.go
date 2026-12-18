package logbook

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

// Entry は登録の索引の項 (L31)。label は logbook の file に置かず、項にだけ持つ。
type Entry struct {
	Path           string  `json:"path"`
	Label          *string `json:"label"`
	CreatedAt      string  `json:"created_at"`
	Registration   string  `json:"registration,omitempty"`
	RegisteredFile string  `json:"registered_file,omitempty"`
}

// IndexFileID identifies a file on this machine even when its name changes.
func IndexFileID(file os.FileInfo) string {
	stat := file.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%d:%d", stat.Dev, stat.Ino)
}

// newIndexEntry gives each new registration an identity independent of its displayed timestamp.
func newIndexEntry(path string, label *string) Entry {
	return Entry{Path: path, Label: label, CreatedAt: now(), Registration: rand.Text()}
}

// IndexDir は登録の索引の置き場 (L10)。
func IndexDir() (string, error) {
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "logbook", "index"), nil
}

func entryPath(abs string) (string, error) {
	dir, err := IndexDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(abs))
	return filepath.Join(dir, hex.EncodeToString(sum[:])+".json"), nil
}

func readEntry(abs string) (*Entry, error) {
	p, err := entryPath(abs)
	if err != nil {
		return nil, err
	}
	raw, err := readIndexFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var e Entry
	if err := json.Unmarshal(raw, &e); err != nil {
		return nil, err
	}
	return &e, nil
}

// writeEntry は項を一時の file に書いてから名前を付ける (L31)。
func writeEntry(e Entry) error {
	p, err := entryPath(e.Path)
	if err != nil {
		return fail("not_logbook", "索引の置き場を決められない: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fail("not_logbook", "索引の置き場を作れない (%s: %v)", filepath.Dir(p), err)
	}
	raw, _ := json.Marshal(e)
	tmp := fmt.Sprintf("%s.%d.tmp", p, os.Getpid())
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return fail("not_logbook", "索引の項を書けない (%s: %v)", p, err)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return fail("not_logbook", "索引の項を書けない (%s: %v)", p, err)
	}
	return nil
}

// LabelOf は索引の項の label。項が無ければ nil。
func LabelOf(abs string) *string {
	e, err := readEntry(abs)
	if err != nil || e == nil {
		return nil
	}
	return e.Label
}

// Register は create で作っていない logbook を索引に載せる。label を省くと、項の label を保つ。
func Register(path string, label *string) (*Entry, error) {
	abs, err := AbsPath(path)
	if err != nil {
		return nil, fail("not_logbook", "path を解けない (%s: %v)", path, err)
	}
	file, err := os.Stat(abs)
	if err != nil {
		return nil, fail("not_logbook", "logbook の file が無い: %s", abs)
	}
	b, err := Open(abs)
	if err != nil {
		return nil, err
	}
	defer b.Close()
	current, err := os.Stat(b.Path)
	if err != nil || !os.SameFile(file, current) {
		return nil, fail("not_logbook", "登録中に logbook の file が変わった: %s", b.Path)
	}
	e := newIndexEntry(b.Path, label)
	e.RegisteredFile = IndexFileID(file)
	if old, err := readEntry(b.Path); err == nil && old != nil {
		e.CreatedAt = old.CreatedAt
		if label == nil {
			e.Label = old.Label
		}
	}
	return &e, writeEntry(e)
}

// Listed は索引を読んだ 1 冊。
type Listed struct {
	Path      string  `json:"path"`
	Label     *string `json:"label"`
	CreatedAt string  `json:"created_at"`
	Closed    bool    `json:"closed"`
}

// ReadIndexEntries は索引の項を読む。DB を開かず、索引も変更しない。
// 読めない項は飛ばし、項の path と理由を warn に渡す。
func ReadIndexEntries(warn func(path string, err error)) ([]Entry, error) {
	files, err := readIndexEntries(warn)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(files))
	for _, file := range files {
		entries = append(entries, file.entry)
	}
	return entries, nil
}

type indexEntryFile struct {
	entry Entry
	path  string
}

func readIndexEntries(warn func(path string, err error)) ([]indexEntryFile, error) {
	dir, err := IndexDir()
	if err != nil {
		return nil, fail("not_logbook", "索引の置き場を決められない: %v", err)
	}
	names, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fail("not_logbook", "索引を読めない (%s: %v)", dir, err)
	}
	var entries []indexEntryFile
	for _, n := range names {
		if n.IsDir() || !strings.HasSuffix(n.Name(), ".json") {
			continue
		}
		p := filepath.Join(dir, n.Name())
		raw, err := readIndexFile(p)
		if err != nil {
			warn(p, err)
			continue
		}
		var e Entry
		if err := json.Unmarshal(raw, &e); err != nil {
			warn(p, err)
			continue
		}
		if e.Path == "" {
			warn(p, errors.New("索引の項に DB の path が無い"))
			continue
		}
		entries = append(entries, indexEntryFile{entry: e, path: p})
	}
	return entries, nil
}

// Open with O_NONBLOCK so replacement with a FIFO cannot stall the reader.
func readIndexFile(path string) ([]byte, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("索引の項は通常ファイルである必要がある")
	}
	return io.ReadAll(file)
}

// Index は索引の logbook を返す (L19)。file が無い logbook の項を消し、閉じた logbook は all が無ければ出さない。
// 読めない項は飛ばし、理由を warn に渡す。
func Index(all bool, warn func(string)) ([]Listed, error) {
	entries, err := readIndexEntries(func(path string, err error) {
		warn(fmt.Sprintf("索引の項を読めない (%s: %v)", path, err))
	})
	if err != nil {
		return nil, err
	}
	out := []Listed{}
	for _, file := range entries {
		e := file.entry
		if _, err := os.Stat(e.Path); errors.Is(err, os.ErrNotExist) {
			_ = os.Remove(file.path)
			continue
		}
		b, err := Open(e.Path)
		if err != nil {
			warn(fmt.Sprintf("索引の logbook を読めない: %v", err))
			continue
		}
		closed, err := b.IsClosed()
		b.Close()
		if err != nil {
			warn(fmt.Sprintf("索引の logbook を読めない: %v", err))
			continue
		}
		if closed && !all {
			continue
		}
		out = append(out, Listed{Path: e.Path, Label: e.Label, CreatedAt: e.CreatedAt, Closed: closed})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt < out[j].CreatedAt
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}
