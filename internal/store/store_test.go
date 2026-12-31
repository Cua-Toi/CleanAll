package store

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"cleanall/internal/osfs"
)

func st(t *testing.T) *Store { return New(osfs.SandboxEnv(t.TempDir())) }

// tuy chọn dữ liệu thử theo hệ điều hành: đường dẫn đầy đủ trên Windows và macOS viết khác nhau.
func tuy(win, mac string) string {
	if runtime.GOOS == "windows" {
		return win
	}
	return mac
}

func TestSettings(t *testing.T) {
	s := st(t)
	d, err := s.Load()
	if err != nil || d.TempAgeDays != 3 || d.Schedule.Daily.Enabled {
		t.Fatalf("%+v %v", d, err)
	}
	d.Exclusions = []string{tuy(`"C:/Du an/"`, `"/Du an/"`), tuy(`c:\du AN`, `/du AN`), " "}
	d.AutoOff = []string{"pip", "khong-co"}
	d, err = s.save(d)
	if err != nil || len(d.Exclusions) != 1 || d.Exclusions[0] != tuy(`C:\Du an`, `/Du an`) || len(d.AutoOff) != 1 {
		t.Fatalf("%+v %v", d, err)
	}
	for _, bad := range []func(*Settings){
		func(s *Settings) { s.TempAgeDays = 0 }, func(s *Settings) { s.Exclusions = []string{`Temp\x`} },
		func(s *Settings) { s.Schedule.Daily.Time = "24:00" }, func(s *Settings) { s.Schedule.Monthly.Day = 31 },
		func(s *Settings) { s.Exclusions = []string{`\\may\chia-se`} },
	} {
		c := d
		bad(&c)
		var inv Invalid
		if _, err := s.save(c); !errors.As(err, &inv) {
			t.Errorf("phải từ chối %+v", c)
		}
	}
	got, _ := s.Load()
	if len(got.Exclusions) != 1 {
		t.Fatal("lưu lỗi làm mất cài đặt cũ")
	}
}

func TestCorruptSettings(t *testing.T) {
	s := st(t)
	os.MkdirAll(s.Dir, 0o755)
	for _, b := range []string{`{"exclusions": [`, `{"exclusions":["x"]}`, ``} {
		os.WriteFile(filepath.Join(s.Dir, "settings.json"), []byte(b), 0o644)
		if _, err := s.Load(); !errors.Is(err, ErrCorrupt) {
			t.Errorf("%q: %v", b, err)
		}
	}
	if _, err := s.Reset(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(); err != nil {
		t.Fatal(err)
	}
}

// Save ghi đè toàn bộ, chỉ dùng để dựng tình huống.
func (s *Store) save(st Settings) (Settings, error) {
	return s.Update(func(x *Settings) { *x = st })
}

func TestResetIsSafe(t *testing.T) {
	s := New(osfs.SandboxEnv(t.TempDir()))
	os.MkdirAll(s.Dir, 0o755)
	bad := `{"tempAgeDays": 5, "exclusions": [` + tuy(`"D:\\Du an", "D:\\[Sao luu] 2026", "E:\Anh cuoi", "E:\temp", "E:\\\\a\new"`,
		`"/Du an", "/[Sao luu] 2026", "/Volumes/E/Anh cuoi", "/Volumes/E/temp", "/Volumes/E//a/new/"`) + `], "theme": `
	os.WriteFile(s.file(), []byte(bad), 0o600)
	stop, done := make(chan bool), make(chan bool)
	go func() { // tiến trình khác không bao giờ được thấy "chưa giữ lại gì"
		defer close(done)
		o := New(s.env)
		for {
			select {
			case <-stop:
				return
			default:
				if st, err := o.Load(); err == nil && len(st.Exclusions) != 5 {
					t.Errorf("thấy danh sách thiếu: %+v", st.Exclusions)
					return
				}
			}
		}
	}()
	for range 2 {
		if st, err := s.Reset(); err != nil || len(st.Exclusions) != 5 || st.TempAgeDays != 5 || st.Exclusions[3] != tuy(`E:\temp`, `/Volumes/E/temp`) || st.Exclusions[4] != tuy(`E:\a\new`, `/Volumes/E/a/new`) {
			t.Errorf("%+v %v", st, err)
		}
	}
	close(stop)
	<-done
	if b, _ := os.ReadFile(s.Broken()); string(b) != bad {
		t.Fatalf("mất bản gốc: %q", b)
	}
}

func TestResetKeepsWhatProtectsTheUser(t *testing.T) {
	s := New(osfs.SandboxEnv(t.TempDir()))
	st := s.Defaults()
	st.Exclusions, st.TempAgeDays = []string{tuy(`C:\giữ này`, `/giữ này`), tuy(`D:\ảnh`, `/Volumes/D/ảnh`)}, 21
	s.save(st)
	b, _ := os.ReadFile(s.file())
	for _, cut := range []string{`"autoOff"`, `ảnh`} { // hỏng ở sau, rồi hỏng ngay giữa danh sách
		os.WriteFile(s.file(), b[:strings.Index(string(b), cut)], 0o600)
		if _, err := s.Load(); err == nil {
			t.Fatal("chưa hỏng")
		}
		got, err := s.Reset()
		if err != nil || got.Exclusions[0] != tuy(`C:\giữ này`, `/giữ này`) || got.TempAgeDays != 21 || !got.KeepLost || (cut == `"autoOff"`) != (len(got.Exclusions) == 2) {
			t.Fatalf("%s: %+v %v", cut, got, err)
		}
	}
}

func TestHistory(t *testing.T) {
	s := st(t)
	now := time.Now()
	id, l, err := s.NewLog(now)
	if err != nil {
		t.Fatal(err)
	}
	l.Printf("x")
	l.Close()
	id2, l2, _ := s.NewLog(now)
	l2.Close()
	if id == id2 {
		t.Fatal("trùng mã")
	}
	s.Append(Run{HasLog: true, ID: id})
	f, _ := os.OpenFile(s.historyFile(), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("{hỏng\n")
	f.Close()
	s.Append(Run{HasLog: true, ID: id2})
	h := s.History()
	if len(h) != 2 || h[0].ID != id2 || !h[1].HasLog {
		t.Fatalf("%+v", h)
	}
	for i := range keepRuns {
		s.Append(Run{HasLog: true, ID: now.Add(time.Duration(i+1) * time.Hour).Format("20060102-150405")})
	}
	if len(s.History()) != keepRuns {
		t.Fatal(len(s.History()))
	}
	if p, _ := s.LogPath(id); osfs.Exists(p) {
		t.Fatal("log cũ chưa được dọn")
	}
	for _, bad := range []string{`..\..\x`, "", "20260101-000000.log"} {
		if _, err := s.LogPath(bad); err == nil {
			t.Error(bad)
		}
	}
}
