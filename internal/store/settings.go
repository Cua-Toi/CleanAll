// Package store lưu cài đặt và lịch sử của CleanAll trong %LOCALAPPDATA%\CleanAll.
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
)

type Plan struct {
	Enabled bool   `json:"enabled"`
	Time    string `json:"time"`
	Weekday int    `json:"weekday,omitempty"` // 0 = Chủ nhật
	Day     int    `json:"day,omitempty"`     // 1-28
}

type Schedule struct {
	Daily       Plan `json:"daily"`
	Weekly      Plan `json:"weekly"`
	Monthly     Plan `json:"monthly"`
	OnlyBelowGB int  `json:"onlyBelowGB"` // 0 = luôn dọn
	Notify      bool `json:"notify"`
}

func (s Schedule) Plan(c rules.Cadence) Plan {
	switch c {
	case rules.Daily:
		return s.Daily
	case rules.Weekly:
		return s.Weekly
	}
	return s.Monthly
}

type Settings struct {
	Version     int      `json:"version"`
	TempAgeDays int      `json:"tempAgeDays"`
	Theme       string   `json:"theme"`
	Language    string   `json:"language"`  // system, vi, en
	DrivesOff   []string `json:"drivesOff"` // ổ người dùng không muốn CleanAll đụng tới
	Exclusions  []string `json:"exclusions"`
	AutoOff     []string `json:"autoOff"`
	Unpicked    []string `json:"unpicked"` // mục an toàn người dùng đã bỏ chọn, để lần mở sau không chọn lại
	AskSafe     bool     `json:"askSafe"`  // hỏi lại cả khi chỉ dọn mục an toàn
	KeepLost    bool     `json:"keepLost"` // vừa đặt lại từ file hỏng, người dùng chưa xem lại danh sách giữ lại
	Schedule    Schedule `json:"schedule"`
}

type Invalid struct{ Field, Msg string }

func (e Invalid) Error() string { return i18n.T(e.Msg) }

// ErrCorrupt nghĩa là không biết danh sách loại trừ của người dùng, nên mọi thao tác xoá phải dừng.
var ErrCorrupt = error(i18n.Msg("Không đọc được file cài đặt. Hãy đặt lại cài đặt rồi thử lại."))

type Store struct {
	Dir string
	env osfs.Env
	mu  sync.Mutex
}

func New(env osfs.Env) *Store { return &Store{Dir: env.DataDir(), env: env} }

func (s *Store) Defaults() Settings {
	st := Settings{Version: 1, TempAgeDays: 3, Theme: "system", AskSafe: true, Exclusions: []string{}, AutoOff: []string{}, Unpicked: []string{}, DrivesOff: []string{}, Language: "system",
		Schedule: Schedule{Daily: Plan{Time: "12:30"}, Weekly: Plan{Time: "12:45", Weekday: 1}, Monthly: Plan{Time: "13:00", Day: 1}, Notify: true}}
	return st
}

func (s *Store) file() string { return filepath.Join(s.Dir, "settings.json") }

func (s *Store) Load() (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

func (s *Store) load() (Settings, error) {
	st := s.Defaults()
	b, err := readFile(s.file())
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return s.Defaults(), ErrCorrupt
	}
	if err := json.Unmarshal(b, &st); err != nil {
		return s.Defaults(), ErrCorrupt
	}
	if st, err = normalize(st); err != nil {
		return s.Defaults(), ErrCorrupt
	}
	return st, nil
}

// Update đọc, sửa rồi ghi cài đặt trong một khoá liên tiến trình. Cửa sổ thường và cửa sổ quản trị có thể mở
// cùng lúc, nên không nơi nào được ghi đè cả file bằng bản chụp cũ của mình.
func (s *Store) Update(change func(*Settings)) (st Settings, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	err = osfs.WithMutex(s.env, "CleanAll-settings", func() error {
		cur, err := s.load()
		if err != nil {
			st = cur
			return err
		}
		next := cur
		change(&next)
		if next, err = normalize(next); err != nil {
			st = cur
			return err
		}
		st = next
		return s.write(next)
	})
	return
}

func (s *Store) write(st Settings) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(s.file(), b)
}

const badName = "settings-hong-"

// Broken trả đường dẫn file hỏng được cất gần nhất, rỗng nếu chưa có.
func (s *Store) Broken() string {
	m, _ := filepath.Glob(filepath.Join(s.Dir, badName+"*.json")) // Glob xếp theo tên, tức theo thời gian
	if len(m) == 0 {
		return ""
	}
	return m[len(m)-1]
}

var (
	oldKeep = regexp.MustCompile(`"(exclusions|drivesOff)"\s*:\s*\[((?:\s*"(?:[^"\\]|\\.)*"\s*,?)*)`)
	oldAge  = regexp.MustCompile(`"tempAgeDays"\s*:\s*(\d{1,2})\b`)
	oldPath = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
)

// Reset chép file hỏng sang tên khác rồi ghi mặc định. File không hỏng thì không đổi gì. Những gì bảo vệ dữ liệu của người dùng thì cố đọc lại từ file hỏng.
func (s *Store) Reset() (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.Defaults()
	err := osfs.WithMutex(s.env, "CleanAll-settings", func() error {
		if cur, err := s.load(); err == nil { // bấm đúp, hoặc cửa sổ kia đã đặt lại rồi
			st = cur
			return nil
		}
		b, err := readFile(s.file())
		if err != nil {
			return err
		}
		for _, m := range oldKeep.FindAllSubmatch(b, -1) {
			for _, q := range oldPath.FindAll(m[2], -1) {
				var p string
				odd := func(r rune) bool { return r < ' ' } // người dùng tự gõ "D:\temp" thì \t bị hiểu là phím Tab
				if (json.Unmarshal(q, &p) != nil || strings.ContainsFunc(p, odd)) && json.Unmarshal(bytes.ReplaceAll(q, []byte(`\`), []byte(`\\`)), &p) != nil {
					continue
				}
				if string(m[1]) == "drivesOff" {
					st.DrivesOff = append(st.DrivesOff, p)
				} else if ok, err := paths("exclusions", append(slices.Clone(st.Exclusions), p)); err == nil {
					st.Exclusions = ok
				}
			}
		}
		if m := oldAge.FindSubmatch(b); m != nil {
			if n, _ := strconv.Atoi(string(m[1])); n >= 1 && n <= 30 {
				st.TempAgeDays = n
			}
		}
		// Chép ra chứ không đổi tên: settings.json không lúc nào được biến mất, vì thiếu file nghĩa là "chưa giữ lại gì".
		if err := writeAtomic(filepath.Join(s.Dir, badName+time.Now().Format("20060102-150405.000000000")+".json"), b); err != nil {
			return err
		}
		st.KeepLost = true
		return s.write(st)
	})
	return st, err
}

// retry thử lại vài lần, vì tiến trình khác có thể đang mở đúng file đó trong chốc lát.
func retry(f func() error) (err error) {
	for range 25 {
		if err = f(); err == nil || errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	return
}

func readFile(p string) (b []byte, err error) {
	err = retry(func() (err error) { b, err = os.ReadFile(p); return })
	return
}

func writeAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "ghi-*.tmp")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = retry(func() error { return os.Rename(f.Name(), path) })
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

var timeRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func normalize(s Settings) (Settings, error) {
	s.Version = 1
	if s.TempAgeDays < 1 || s.TempAgeDays > 30 {
		return s, Invalid{"tempAgeDays", "Số ngày giữ file tạm phải từ 1 đến 30."}
	}
	if s.Theme != "light" && s.Theme != "dark" {
		s.Theme = "system"
	}
	var err error
	if s.Exclusions, err = paths("exclusions", s.Exclusions); err != nil {
		return s, err
	}
	if s.Language != "vi" && s.Language != "en" {
		s.Language = "system"
	}
	drives := []string{}
	for _, d := range s.DrivesOff {
		if filepath.IsAbs(d) && !slices.ContainsFunc(drives, func(o string) bool { return osfs.Same(o, d) }) {
			drives = append(drives, d)
		}
	}
	s.DrivesOff = drives
	s.AutoOff, s.Unpicked = known(s.AutoOff), known(s.Unpicked)
	for _, p := range []*Plan{&s.Schedule.Daily, &s.Schedule.Weekly, &s.Schedule.Monthly} {
		if !timeRe.MatchString(p.Time) {
			return s, Invalid{"time", "Giờ chạy phải có dạng 00:00 đến 23:59."}
		}
	}
	if d := s.Schedule.Weekly.Weekday; d < 0 || d > 6 {
		return s, Invalid{"weekday", "Hãy chọn một ngày trong tuần."}
	}
	if d := s.Schedule.Monthly.Day; d < 1 || d > 28 {
		return s, Invalid{"day", "Ngày trong tháng phải từ 1 đến 28 để tháng nào cũng có."}
	}
	if g := s.Schedule.OnlyBelowGB; g < 0 || g > 10000 {
		return s, Invalid{"onlyBelowGB", "Ngưỡng dung lượng trống phải từ 0 đến 10000 GB."}
	}
	return s, nil
}

// known bỏ những mã không còn trong danh mục.
func known(ids []string) []string {
	out := []string{}
	for _, id := range ids {
		if _, ok := rules.ByID(id); ok && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func paths(field string, in []string) ([]string, error) {
	out := []string{}
next:
	for _, p := range in {
		p = strings.Trim(strings.TrimSpace(p), `"`)
		if p == "" {
			continue
		}
		p, ok := osfs.CleanPath(p)
		if !ok {
			return nil, Invalid{field, i18n.T("Đây không phải đường dẫn đầy đủ tới một thư mục trên máy: {path}", "path", p)}
		}
		for _, o := range out {
			if osfs.Same(o, p) {
				continue next
			}
		}
		out = append(out, p)
	}
	return out, nil
}
