package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"time"

	"cleanall/internal/clean"
	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
)

const keepRuns = 200

type Run struct {
	ID        string           `json:"id"`
	Trigger   string           `json:"trigger"` // manual, deep, daily, weekly, monthly
	Started   time.Time        `json:"started"`
	Seconds   float64          `json:"seconds"`
	Bytes     int64            `json:"bytes"`
	Trashed   int64            `json:"trashed"` // đang nằm trong Thùng rác, chưa lấy lại được
	Count     int              `json:"count"`
	Skipped   int              `json:"skipped"`
	Drives    map[string]int64 `json:"drives,omitempty"` // đã lấy lại được bao nhiêu ở mỗi ổ
	Cancelled bool             `json:"cancelled"`
	Failed    bool             `json:"failed"` // lịch đến giờ nhưng không dọn được
	Note      string           `json:"note"`
	Items     []clean.Item     `json:"items"`
	HasLog    bool             `json:"hasLog"`
}

var runID = regexp.MustCompile(`^\d{8}-\d{6}(-\d+)?$`)

func (s *Store) historyFile() string { return filepath.Join(s.Dir, "history.jsonl") }

func (s *Store) LogPath(id string) (string, error) {
	if !runID.MatchString(id) {
		return "", i18n.E("mã lượt dọn không hợp lệ")
	}
	return filepath.Join(s.Dir, "logs", id+".log"), nil
}

// NewLog mở file log cho một lượt mới, giữ chỗ trên đĩa và trả về mã lượt chưa dùng.
func (s *Store) NewLog(now time.Time) (string, *Log, error) {
	if err := os.MkdirAll(filepath.Join(s.Dir, "logs"), 0o700); err != nil {
		return "", nil, err
	}
	base := now.Format("20060102-150405")
	for i := 1; i < 100; i++ {
		id := base
		if i > 1 {
			id = fmt.Sprintf("%s-%d", base, i)
		}
		p, _ := s.LogPath(id)
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", nil, err
		}
		l := &Log{f: f}
		if err := l.reserve(); err != nil {
			f.Close()
			os.Remove(p)
			return "", nil, err
		}
		if err := l.Printf("CleanAll bắt đầu lượt %s", id); err != nil {
			f.Close()
			return "", nil, err
		}
		return id, l, l.flush()
	}
	return "", nil, i18n.E("không tạo được file log")
}

// Log ghi thẳng ra đĩa vào chỗ đã giữ sẵn, để ổ đầy cũng không làm mất nhật ký.
type Log struct {
	mu   sync.Mutex
	f    *os.File
	buf  []byte
	size int64
	last time.Time
}

func (l *Log) reserve() (err error) {
	for _, n := range []int64{4 << 20, 512 << 10, 64 << 10} {
		if err = l.f.Truncate(n); err == nil {
			l.buf = []byte(bom)
			return nil
		}
	}
	return err
}

// Printf trả lỗi khi không ghi được xuống đĩa. Phần chưa ghi vẫn được giữ để thử lại.
func (l *Log) Printf(format string, a ...any) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.buf = fmt.Appendf(l.buf, now.Format("15:04:05")+"\t"+i18n.T(format)+eol, a...)
	if len(l.buf) < 32<<10 && now.Sub(l.last) < time.Second {
		return nil
	}
	l.last = now
	return l.flush()
}

// ResumeLog mở lại nhật ký của lượt bị ngắt, bỏ phần giữ chỗ chưa dùng ở cuối.
func (s *Store) ResumeLog(id string) (*Log, error) {
	p, err := s.LogPath(id)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(p, os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &Log{f: f, size: int64(len(bytes.TrimRight(b, "\x00")))}, nil
}

func (l *Log) flush() error {
	n, err := l.f.WriteAt(l.buf, l.size)
	l.size += int64(n)
	l.buf = append(l.buf[:0], l.buf[n:]...)
	return err
}

func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return errors.Join(l.flush(), l.f.Truncate(l.size), l.f.Sync(), l.f.Close())
}

func (s *Store) read() []Run {
	b, err := os.ReadFile(s.historyFile())
	if err != nil {
		return nil
	}
	var out []Run
	for _, line := range bytes.Split(b, []byte("\n")) {
		var r Run
		if len(bytes.TrimSpace(line)) == 0 || json.Unmarshal(line, &r) != nil || !runID.MatchString(r.ID) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// History trả về lượt mới nhất trước.
func (s *Store) History() []Run {
	s.mu.Lock()
	defer s.mu.Unlock()
	rs := s.read()
	for i := range rs {
		p, _ := s.LogPath(rs[i].ID)
		_, err := os.Stat(p)
		rs[i].HasLog = err == nil
		if rs[i].Items == nil {
			rs[i].Items = []clean.Item{}
		}
	}
	slices.Reverse(rs)
	return rs
}

// Stamp đổi mỗi khi có thêm lượt dọn, kể cả do lịch hoặc cửa sổ khác.
func (s *Store) Stamp() string {
	fi, err := os.Stat(s.historyFile())
	if err != nil {
		return ""
	}
	return fmt.Sprint(fi.ModTime().UnixNano(), fi.Size())
}

// Append thêm một lượt và xoá dấu "đang chạy". Lịch và giao diện có thể ghi cùng lúc nên cần khoá liên tiến trình.
func (s *Store) Append(r Run) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return osfs.WithMutex(s.env, "CleanAll-history", func() error {
		rs := s.read()
		// Lượt không có nhật ký thì tự đặt mã theo giây, nên có thể trùng với lượt khác.
		for base, i := r.ID, 2; !r.HasLog && slices.ContainsFunc(rs, func(o Run) bool { return o.ID == r.ID }); i++ {
			r.ID = fmt.Sprintf("%s-%d", base, i)
		}
		rs = append(rs, r)
		for len(rs) > keepRuns {
			if p, err := s.LogPath(rs[0].ID); err == nil && rs[0].HasLog {
				os.Remove(p)
			}
			rs = rs[1:]
		}
		var buf bytes.Buffer
		for _, r := range rs {
			b, err := json.Marshal(r)
			if err != nil {
				return err
			}
			buf.Write(append(b, '\n'))
		}
		return writeAtomic(s.historyFile(), buf.Bytes())
	})
}

func (s *Store) runningFile() string { return filepath.Join(s.Dir, "dang-chay.json") }
func (s *Store) journalFile() string { return filepath.Join(s.Dir, "dang-do.jsonl") }

// SetRunning ghi lại lượt đang chạy, để lượt bị ngắt vẫn có trong lịch sử. Chỉ gọi khi giữ khoá dọn.
func (s *Store) SetRunning(r Run) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return writeAtomic(s.runningFile(), b)
}

func (s *Store) ClearRunning() { os.Remove(s.runningFile()) }

// Interrupted trả về lượt trước chưa kịp kết thúc, nếu có.
func (s *Store) Interrupted() (r Run, ok bool) {
	b, err := os.ReadFile(s.runningFile())
	return r, err == nil && json.Unmarshal(b, &r) == nil && runID.MatchString(r.ID)
}

// Journal ghi thêm một thư mục sắp bị xoá.
func (s *Store) Journal(l clean.Leftover) error {
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(s.journalFile(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	if l.Big { // mất điện mà mất dòng này thì cả thư mục lớn nằm lại mãi
		err = errors.Join(err, f.Sync())
	}
	return errors.Join(err, f.Close())
}

func (s *Store) Leftovers() (out []clean.Leftover) {
	b, err := os.ReadFile(s.journalFile())
	if err != nil {
		return nil
	}
	for _, line := range bytes.Split(b, []byte("\n")) {
		var l clean.Leftover
		if json.Unmarshal(line, &l) == nil && l.Path != "" {
			out = append(out, l)
		}
	}
	return
}

// SetLeftovers thay toàn bộ sổ. Rỗng thì xoá file.
func (s *Store) SetLeftovers(ls []clean.Leftover) {
	if len(ls) == 0 {
		os.Remove(s.journalFile())
		return
	}
	var buf bytes.Buffer
	for _, l := range ls {
		b, _ := json.Marshal(l)
		buf.Write(append(b, '\n'))
	}
	_ = writeAtomic(s.journalFile(), buf.Bytes())
}
