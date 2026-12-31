package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cleanall/internal/clean"
	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
	"cleanall/internal/store"
)

func setup(t *testing.T) (*App, *Engine, chan any) {
	t.Setenv(osfs.SandboxVar, t.TempDir())
	e := NewEngine()
	i18n.Set("vi")
	ch := make(chan any, 1000)
	a := NewApp(e, Host{Emit: func(n string, d any) {
		if n == "scan:done" || n == "clean:done" {
			ch <- d
		}
	}, SetTheme: func(string) {}})
	a.task.Folder = "CleanAllTestService" // gói schedule chạy song song trong CleanAllTest
	return a, e, ch
}

func chrome(t *testing.T, e *Engine) string {
	p := filepath.Join(e.Env.Local, `Google\Chrome\User Data\Default\Cache\f`)
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, make([]byte, 5000), 0o644)
	return p
}

func wait[T any](t *testing.T, ch chan any) T {
	t.Helper()
	select {
	case v := <-ch:
		return v.(T)
	case <-time.After(20 * time.Second):
		t.Fatal("quá lâu")
		panic("")
	}
}

func TestScanCleanHistory(t *testing.T) {
	a, e, ch := setup(t)
	f := chrome(t, e)
	if err := a.StartScan(); err != nil {
		t.Fatal(err)
	}
	d := wait[ScanDone](t, ch)
	if a.StartClean("cu", []string{"chrome"}) == nil {
		t.Fatal("scanId cũ phải bị từ chối")
	}
	if err := a.StartClean(d.ScanID, []string{"chrome", "chrome", "la"}); err != nil {
		t.Fatal(err)
	}
	c := wait[CleanDone](t, ch)
	if c.Error != "" || c.Run.Bytes != 5000 || osfs.Exists(f) {
		t.Fatalf("%+v", c)
	}
	if a.StartClean(d.ScanID, []string{"chrome"}) == nil {
		t.Fatal("một lần quét chỉ dọn được một lần")
	}
	if h := a.GetHistory(); len(h) != 1 || h[0].Trigger != "manual" || !h[0].HasLog {
		t.Fatalf("%+v", h)
	}
}

func TestExcludeDuringResults(t *testing.T) {
	a, e, ch := setup(t)
	f := chrome(t, e)
	a.StartScan()
	d := wait[ScanDone](t, ch)
	if _, err := a.Exclude(filepath.Dir(f)); err != nil {
		t.Fatal(err)
	}
	if a.GetUnits("chrome").Total != 0 {
		t.Fatal("vẫn còn trong kết quả")
	}
	if a.StartClean(d.ScanID, []string{"chrome"}) == nil {
		t.Fatal("không còn gì để dọn")
	}
	if !osfs.Exists(f) {
		t.Fatal("đã xoá thứ bị loại trừ")
	}
}

func TestCorruptSettingsRefuseClean(t *testing.T) {
	a, e, ch := setup(t)
	f := chrome(t, e)
	os.MkdirAll(e.Store.Dir, 0o755)
	os.WriteFile(filepath.Join(e.Store.Dir, "settings.json"), []byte("{"), 0o644)
	a.StartScan()
	d := wait[ScanDone](t, ch)
	if a.StartClean(d.ScanID, []string{"chrome"}) == nil {
		t.Fatal("phải từ chối")
	}
	if _, _, err := e.Auto(context.Background(), rules.Weekly); err == nil {
		t.Fatal("lịch cũng phải từ chối")
	}
	if !osfs.Exists(f) {
		t.Fatal("đã xoá")
	}
}

func TestAuto(t *testing.T) {
	_, e, _ := setup(t)
	f := chrome(t, e)
	st := e.Store.Defaults()
	put(e, st)
	if r, _, err := e.Auto(context.Background(), rules.Weekly); err != nil || r.ID != "" || !osfs.Exists(f) {
		t.Fatalf("lịch đã tắt mà vẫn chạy: %+v %v", r, err)
	}
	enable(&st)
	st.Schedule.OnlyBelowGB = 1
	put(e, st)
	if r, _, err := e.Auto(context.Background(), rules.Weekly); err != nil || r.Note == "" || !osfs.Exists(f) {
		t.Fatalf("ổ còn nhiều chỗ thì chưa dọn: %+v %v", r, err)
	}
	st.Schedule.OnlyBelowGB = 0
	st.AutoOff = []string{"chrome"}
	put(e, st)
	e.Auto(context.Background(), rules.Weekly)
	if !osfs.Exists(f) {
		t.Fatal("mục đã tắt tự động vẫn bị dọn")
	}
	st.AutoOff, st.Unpicked = nil, []string{"chrome"}
	put(e, st)
	e.Auto(context.Background(), rules.Weekly)
	if !osfs.Exists(f) {
		t.Fatal("mục bỏ chọn ở trang Dọn dẹp vẫn bị lịch dọn")
	}
	st.Unpicked = nil
	put(e, st)
	e.Auto(context.Background(), rules.Daily)
	if !osfs.Exists(f) {
		t.Fatal("sai nhịp")
	}
	r, _, err := e.Auto(context.Background(), rules.Weekly)
	if err != nil || r.Bytes != 5000 || osfs.Exists(f) {
		t.Fatalf("%+v %v", r, err)
	}
	unlock, _ := e.lock()
	if _, err := e.lock(); err == nil {
		t.Fatal("khoá phải là duy nhất")
	}
	unlock()
	if u, err := e.lock(); err != nil {
		t.Fatal(err)
	} else {
		u()
	}
}

func TestAutoNeverReview(t *testing.T) {
	for _, c := range []rules.Cadence{rules.Daily, rules.Weekly, rules.Monthly} {
		for _, r := range AutoRules(c, nil, true) {
			if r.Level != rules.Safe {
				t.Error(r.ID)
			}
		}
		for _, r := range AutoRules(c, nil, false) {
			if r.Admin {
				t.Error(r.ID)
			}
		}
	}
}

func enable(st *store.Settings) {
	st.Schedule.Daily.Enabled, st.Schedule.Weekly.Enabled, st.Schedule.Monthly.Enabled = true, true, true
}

func put(e *Engine, st store.Settings) { e.Store.Update(func(s *store.Settings) { *s = st }) }

// Hai cửa sổ cùng mở: cửa sổ giữ bản cũ đổi giao diện không được làm mất thứ cửa sổ kia vừa giữ lại.
func TestStaleWindowLosesNothing(t *testing.T) {
	a, e, _ := setup(t)
	b := NewApp(e, a.host)
	b.task.Folder = a.task.Folder
	a.GetState()
	if _, err := b.Exclude(`C:\giu`); err != nil {
		t.Fatal(err)
	}
	sc := e.Store.Defaults().Schedule
	sc.Weekly.Time = "21:00"
	b.SaveSchedule(sc, nil)
	dark, five := "dark", 5
	a.SaveSettings(Patch{Theme: &dark})
	a.SaveSettings(Patch{TempAgeDays: &five})
	a.EditFolder(`D:\a`, true)
	st, err := a.EditFolder(`d:\A\`, true)
	if err != nil || len(st.Exclusions) != 2 || st.Schedule.Weekly.Time != "21:00" || st.TempAgeDays != 5 || st.Theme != "dark" {
		t.Fatalf("%+v %v", st, err)
	}
	if st, _ = a.EditFolder(`D:\a`, false); len(st.Exclusions) != 1 || st.Exclusions[0] != `C:\giu` {
		t.Fatalf("%+v", st)
	}
}

// Lịch dọn trong lúc cửa sổ đang mở: kết quả quét cũ không dùng được nữa.
func TestRunElsewhereInvalidatesScan(t *testing.T) {
	a, e, ch := setup(t)
	f := chrome(t, e)
	e.Store.Update(enable)
	a.StartScan()
	d := wait[ScanDone](t, ch)
	e.Auto(context.Background(), rules.Daily)
	if d.Stamp == a.Stamp() || a.StartClean(d.ScanID, []string{"chrome"}) == nil || !osfs.Exists(f) {
		t.Fatal("vẫn dùng kết quả cũ")
	}
}

// Đổi phạm vi giữa lúc quét hoặc sau khi quét đều làm kết quả cũ vô hiệu.
func TestScopeChangeInvalidatesScan(t *testing.T) {
	a, e, ch := setup(t)
	f := chrome(t, e)
	a.StartScan()
	d := wait[ScanDone](t, ch)
	month, dark := 30, "dark"
	if _, err := a.SaveSettings(Patch{TempAgeDays: &month}); err != nil {
		t.Fatal(err)
	}
	if a.StartClean(d.ScanID, []string{"chrome"}) == nil {
		t.Fatal("kết quả của ngưỡng cũ vẫn dùng được")
	}
	a.StartScan()
	d = wait[ScanDone](t, ch)
	a.SaveSettings(Patch{Theme: &dark})
	if err := a.StartClean(d.ScanID, []string{"chrome"}); err != nil {
		t.Fatal("đổi màu không được làm mất kết quả:", err)
	}
	wait[CleanDone](t, ch)
	if osfs.Exists(f) {
		t.Fatal("chưa dọn")
	}
	a.mu.Lock() // giả lập đang quét
	a.scope++
	a.mu.Unlock()
	unlock, _ := e.lock()
	if _, err := a.EditFolder(`C:\giu`, true); err == nil {
		t.Fatal("đang dọn mà vẫn đổi được danh sách loại trừ")
	}
	unlock()
}

func TestInterruptedRunIsRecorded(t *testing.T) {
	_, e, _ := setup(t)
	id, log, err := e.Store.NewLog(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// Không đóng đúng cách, như khi tiến trình bị giết: file còn nguyên phần giữ chỗ.
	log.Printf("dòng cuối")
	os.MkdirAll(filepath.Join(e.Env.Local, `Temp\.cleanall-1-1\a`), 0o755)
	os.WriteFile(filepath.Join(e.Env.Local, `Temp\.cleanall-1-1\a\b.txt`), []byte("x"), 0o644)
	e.Store.Journal(clean.Leftover{Rule: "user-temp", Root: filepath.Join(e.Env.Local, "Temp"), Path: filepath.Join(e.Env.Local, `Temp\.cleanall-1-1`), Was: `C:\cu`, Run: id})
	e.Store.SetRunning(store.Run{ID: id, Trigger: "manual", Started: time.Now(), Bytes: 7})
	e.Recover()
	h := e.Store.History()
	if len(h) != 1 || !h[0].Cancelled || h[0].Bytes != 7 || h[0].Note == "" || !h[0].HasLog {
		t.Fatalf("%+v", h)
	}
	p, _ := e.Store.LogPath(id)
	if b, _ := os.ReadFile(p); len(b) > 2000 || !strings.Contains(string(b), "Đã xoá nốt\tC:\\cu") || !strings.Contains(string(b), `a\b.txt`) {
		t.Fatalf("%d %.300q", len(b), b)
	}
	if osfs.Exists(filepath.Join(e.Env.Local, `Temp\.cleanall-1-1`)) || e.Unfinished() {
		t.Fatal("chưa xoá nốt")
	}
	e.Store.SetRunning(store.Run{ID: id, Trigger: "manual", Started: time.Now()}) // chết đúng giữa lúc ghi lịch sử và gỡ dấu
	e.Recover()
	if len(e.Store.History()) != 1 || e.Unfinished() {
		t.Fatal("ghi hai lần")
	}
}

func TestAutoFailureIsRecorded(t *testing.T) {
	_, e, _ := setup(t)
	unlock, _ := e.lock()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for range 3 { // cùng một giây
		e.Auto(ctx, rules.Daily)
	}
	unlock()
	h := e.Store.History()
	if len(h) != 3 || !h[0].Failed || h[0].Note == "" || h[0].ID == h[1].ID || h[1].ID == h[2].ID {
		t.Fatalf("%+v", h)
	}
}

// Ba lịch chạy bù cùng lúc: lượt sau chờ lượt trước.
func TestAutoWaitsForTheOther(t *testing.T) {
	_, e, _ := setup(t)
	f := chrome(t, e)
	e.Store.Update(enable)
	unlock, _ := e.lock()
	go func() { time.Sleep(300 * time.Millisecond); unlock() }()
	if _, _, err := e.Auto(context.Background(), rules.Weekly); err != nil || osfs.Exists(f) {
		t.Fatal(err)
	}
}

// Windows từ chối lịch thì chỉ lịch được trả về cũ; mục vừa giữ lại không được mất.
func TestFailedScheduleKeepsExclusions(t *testing.T) {
	a, e, _ := setup(t)
	a.task.Folder = `khong*hop|le`
	done := make(chan error)
	sc := e.Store.Defaults().Schedule
	sc.Daily.Enabled = true
	go func() { _, err := a.SaveSchedule(sc, nil); done <- err }()
	if _, err := a.Exclude(`C:\giu`); err != nil {
		t.Fatal(err)
	}
	if <-done == nil {
		t.Fatal("lịch sai mà vẫn được nhận")
	}
	st, _ := e.Store.Load()
	if len(st.Exclusions) != 1 || st.Schedule.Daily.Enabled {
		t.Fatalf("%+v", st)
	}
}

// Hai ổ giả: tắt một ổ thì không quét, không dọn và không tính vào kết quả của ổ đó.
func TestDrives(t *testing.T) {
	box := t.TempDir()
	for _, d := range []string{"D", "E"} {
		os.MkdirAll(filepath.Join(box, "Drives", d, `Steam\steamapps\shadercache\42`), 0o755)
	}
	t.Setenv(osfs.SandboxVar, box)
	e := NewEngine()
	a := NewApp(e, Host{Emit: func(string, any) {}, SetTheme: func(string) {}})
	if ds := a.GetState().Disks; len(ds) != 3 || !ds[0].System || !ds[1].On || ds[1].Drive != "D" {
		t.Fatalf("%+v", ds)
	}
	d := a.GetState().Disks[1].Root
	st, err := a.SetDrive(d, false)
	if err != nil || len(st.DrivesOff) != 1 || a.GetState().Disks[1].On {
		t.Fatal(st, err)
	}
	env := e.options(st).Env
	if env.On(filepath.Join(d, "x")) || !env.On(filepath.Join(filepath.Dir(filepath.Clean(d)), "E", "x")) || !env.On(env.Home) {
		t.Fatal("tắt nhầm ổ")
	}
	if st, _ = a.SetDrive(strings.ToLower(d), true); len(st.DrivesOff) != 0 {
		t.Fatal("bật lại ổ không được", st.DrivesOff)
	}
}

func TestUsage(t *testing.T) {
	a, e, _ := setup(t)
	done := make(chan UsageDone, 1)
	a.host.Emit = func(n string, d any) {
		if n == "usage:done" {
			done <- d.(UsageDone)
		}
	}
	big := filepath.Join(e.Env.Home, "Videos", "phim.mkv")
	os.MkdirAll(filepath.Dir(big), 0o755)
	os.WriteFile(big, make([]byte, 90000), 0o644)
	os.WriteFile(filepath.Join(e.Env.Home, "nho.txt"), make([]byte, 10), 0o644)
	if a.StartUsage(`Z:\`) == nil {
		t.Fatal("ổ lạ phải bị từ chối")
	}
	root := a.GetState().Disks[0].Root
	if err := a.StartUsage(root); err != nil {
		t.Fatal(err)
	}
	if d := <-done; d.Error != "" {
		t.Fatal(d)
	}
	p, err := a.GetUsage(e.Env.Home)
	if err != nil || p.Bytes < 90010 || p.Entries[0].Name != "Videos" || !p.Entries[0].Dir {
		t.Fatalf("%+v %v", p, err)
	}
	if b := a.GetBigFiles(); b[0].Path != big {
		t.Fatalf("%+v", b[0])
	}
	if _, err := a.GetUsage(filepath.Join(root, "..")); err == nil {
		t.Fatal("ra khỏi ổ được")
	}
	if a.RevealUsage(`C:\Windows`) == nil {
		t.Fatal("mở được chỗ ngoài ổ đã xem")
	}
}

func TestLanguage(t *testing.T) {
	a, _, _ := setup(t)
	defer i18n.Set("vi")
	en := "en"
	if _, err := a.SaveSettings(Patch{Language: &en}); err != nil {
		t.Fatal(err)
	}
	if s := a.GetState(); s.Language != "en" || s.Rules[0].Name == "File tạm cũ" {
		t.Fatal(s.Language, s.Rules[0].Name)
	}
}

// File cài đặt hỏng rồi đặt lại: chữ trên màn hình không được nhảy sang tiếng của hệ điều hành.
func TestResetKeepsLanguage(t *testing.T) {
	a, e, _ := setup(t)
	defer i18n.Set(i18n.Lang())
	for _, lang := range []string{"vi", "en"} {
		os.WriteFile(filepath.Join(e.Store.Dir, "settings.json"), []byte(`{"version":1,"thi`), 0o600)
		i18n.Set(lang)
		if _, err := a.ResetSettings(); err != nil || i18n.Lang() != lang {
			t.Fatal(lang, i18n.Lang(), err)
		}
		st, _ := e.Store.Load()
		if i18n.Set(st.Language); i18n.Lang() != lang {
			t.Errorf("mở lại thì thành %s, phải là %s", i18n.Lang(), lang)
		}
	}
}
