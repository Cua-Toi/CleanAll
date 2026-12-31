package clean

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"cleanall/internal/guard"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
	"cleanall/internal/scan"

	"golang.org/x/sys/windows"
)

func hooks(procs func() ([]osfs.Proc, error)) Hooks {
	return Hooks{Procs: procs, Log: func(string, ...any) error { return nil }, Journal: func(Leftover) error { return nil },
		Progress: func(Progress) {}, Hard: func() bool { return false }}
}

type world struct {
	t   *testing.T
	env osfs.Env
	o   scan.Options
}

func newWorld(t *testing.T, excl ...string) *world {
	root := t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	env := osfs.SandboxEnv(root)
	for i, e := range excl {
		excl[i] = filepath.Join(env.Home, e)
	}
	return &world{t, env, scan.Options{Env: env, Guard: guard.New(env, excl), TempAge: 72 * time.Hour, Now: time.Now(), SID: "S-1-5-21-1"}}
}

func age(t *testing.T, p string, days float64) {
	t.Helper()
	pt, _ := windows.UTF16PtrFromString(p)
	h, err := windows.CreateFile(pt, windows.FILE_WRITE_ATTRIBUTES, 7, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	// FILE_BASIC_INFO: tạo, đọc, ghi, thay đổi, thuộc tính (0 = giữ nguyên)
	n := time.Now().Add(-time.Duration(days*24*float64(time.Hour))).UnixNano()/100 + 116444736000000000
	b := [5]int64{n, n, n, n, 0}
	if err := windows.SetFileInformationByHandle(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&b)), 40); err != nil {
		t.Fatal(err)
	}
}

// put tạo file và đặt tuổi cho file cùng mọi thư mục cha trong hồ sơ giả.
func (w *world) put(rel string, days float64) string {
	w.t.Helper()
	p := filepath.Join(w.env.Home, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.Repeat("x", 1000)), 0o644); err != nil {
		w.t.Fatal(err)
	}
	age(w.t, p, days)
	for d := filepath.Dir(p); osfs.Within(w.env.Home, d); d = filepath.Dir(d) {
		age(w.t, d, days)
	}
	return p
}

func (w *world) scan(id string) scan.Result {
	r, ok := rules.ByID(id)
	if !ok {
		w.t.Fatal("không có quy tắc", id)
	}
	return scan.One(context.Background(), w.o, r)
}

func (w *world) clean(res scan.Result) Item {
	its, err := Run(context.Background(), w.o, []scan.Result{res}, hooks(func() ([]osfs.Proc, error) { return w.o.Procs, nil }))
	if err != nil || len(its) != 1 {
		w.t.Fatalf("muốn 1 kết quả, có %d", len(its))
	}
	return its[0]
}

func (w *world) has(p string, want bool) {
	w.t.Helper()
	if osfs.Exists(p) != want {
		w.t.Errorf("%s: tồn tại=%v, muốn %v", p, !want, want)
	}
}

func junction(t *testing.T, link, target string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v %s", err, out)
	}
}

const temp = `AppData\Local\Temp\`

func TestTempAge(t *testing.T) {
	w := newWorld(t)
	old := w.put(temp+`old\a.txt`, 10)
	oldFile := w.put(temp+`old.log`, 10)
	w.put(temp+`mixed\a.txt`, 10)
	fresh := w.put(temp+`mixed\deep\new.db`, 0.1)
	claude := w.put(temp+`claude\x\backup.db`, 100)
	// Giải nén: giờ sửa cũ, giờ tạo mới.
	unz := filepath.Join(w.env.Local, "Temp", "unzipped.txt")
	os.WriteFile(unz, []byte("x"), 0o644)
	os.Chtimes(unz, time.Now().AddDate(-1, 0, 0), time.Now().AddDate(-1, 0, 0))
	res := w.scan("user-temp")
	if res.Count != 2 || res.Bytes != 2000 || res.Fresh != 2 {
		t.Fatalf("%+v", res)
	}
	it := w.clean(res)
	if it.Count != 2 || it.Bytes != 2000 {
		t.Fatalf("%+v", it)
	}
	w.has(filepath.Dir(old), false)
	w.has(oldFile, false)
	w.has(fresh, true)
	w.has(claude, true)
	w.has(unz, true)
}

func TestJunctionInsideUnitIsNotFollowed(t *testing.T) {
	w := newWorld(t)
	victim := w.put(`Documents\quan-trong.txt`, 100)
	w.put(temp+`old\a.txt`, 10)
	link := filepath.Join(w.env.Local, "Temp", "old", "link")
	junction(t, link, filepath.Dir(victim))
	age(t, filepath.Join(w.env.Local, "Temp", "old"), 10)
	res := w.scan("user-temp")
	w.o.TempAge = 0
	res = w.scan("user-temp")
	if res.Count != 1 || res.Bytes != 1000 {
		t.Fatalf("junction bị tính vào: %+v", res)
	}
	w.clean(res)
	w.has(victim, true)
	w.has(filepath.Join(w.env.Local, "Temp", "old"), false)
}

func TestSwappedForJunctionAfterScan(t *testing.T) {
	w := newWorld(t)
	victim := w.put(`Documents\quan-trong.txt`, 100)
	a := w.put(temp+`old\a.txt`, 10)
	res := w.scan("user-temp")
	os.RemoveAll(filepath.Dir(a))
	junction(t, filepath.Dir(a), filepath.Dir(victim))
	it := w.clean(res)
	if it.Count != 0 || it.Skipped != 1 || it.Reason != guard.ErrLink.Error() {
		t.Fatalf("%+v", it)
	}
	w.has(victim, true)
}

func TestParentSwappedForJunction(t *testing.T) {
	w := newWorld(t)
	w.put(`AppData\Local\D3DSCache\a\f.bin`, 30)
	victim := w.put(`Documents\a\f.bin`, 30)
	res := w.scan("shader")
	if res.Count != 1 {
		t.Fatalf("%+v", res)
	}
	os.RemoveAll(filepath.Join(w.env.Local, `D3DSCache\a`))
	junction(t, filepath.Join(w.env.Local, `D3DSCache\a`), filepath.Dir(victim))
	if it := w.clean(res); it.Count != 0 {
		t.Fatalf("%+v", it)
	}
	w.has(victim, true)
}

func TestOpenFileKeepsWholeFolder(t *testing.T) {
	w := newWorld(t)
	a, b := w.put(temp+`busy\a.txt`, 10), w.put(temp+`busy\sub\b.txt`, 10)
	res := w.scan("user-temp")
	p, _ := windows.UTF16PtrFromString(b)
	// Mở với đủ FILE_SHARE_DELETE như Chromium, trường hợp dễ xoá dở nhất.
	h, err := windows.CreateFile(p, windows.GENERIC_READ, 7, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	it := w.clean(res)
	windows.CloseHandle(h)
	if it.Count != 0 || it.Skipped != 1 {
		t.Fatalf("%+v", it)
	}
	w.has(a, true)
	w.has(b, true)
}

func copyFile(t *testing.T, from, to string) {
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.MkdirAll(filepath.Dir(to), 0o755), os.WriteFile(to, b, 0o755)); err != nil {
		t.Fatal(err)
	}
}

// Windows cho đổi tên thư mục chứa exe đang chạy hay DLL đang nạp, nên phải tự nhận ra chúng.
func TestRunningProgramKeepsItsFolder(t *testing.T) {
	w := newWorld(t)
	sys := filepath.Join(os.Getenv("SystemRoot"), "System32")
	for _, ro := range []bool{false, true} {
		data := w.put(temp+`_MEI1\data\model.bin`, 10)
		exe := filepath.Join(w.env.Local, "Temp", "_MEI1", "app.exe")
		copyFile(t, filepath.Join(sys, "ping.exe"), exe)
		dllData := w.put(temp+`_MEI2\base.zip`, 10)
		dll := filepath.Join(w.env.Local, "Temp", "_MEI2", "x.dll")
		copyFile(t, filepath.Join(sys, "version.dll"), dll)
		if ro {
			os.Chmod(exe, 0o400)
			os.Chmod(dll, 0o400)
		}
		cmd := exec.Command(exe, "-n", "30", "127.0.0.1")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		h, err := windows.LoadLibrary(dll)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{exe, dll, filepath.Dir(exe), filepath.Dir(dll)} {
			age(t, p, 10)
		}
		res := w.scan("user-temp")
		it := w.clean(res)
		windows.FreeLibrary(h)
		cmd.Process.Kill()
		cmd.Wait()
		if res.Count != 2 || it.Count != 0 || it.Reason != ReasonBusy {
			t.Fatalf("chỉ đọc=%v: %+v %+v", ro, res, it)
		}
		w.has(data, true)
		w.has(dllData, true)
		fi, _ := os.Stat(dll)
		if (fi.Mode().Perm()&0o200 == 0) != ro {
			t.Error("thuộc tính chỉ đọc bị đổi")
		}
		if ro {
			w.clean(w.scan("user-temp"))
			w.has(data, false)
			w.has(dllData, false)
		}
		os.Chmod(exe, 0o600)
		os.Chmod(dll, 0o600)
	}
}

// File ánh xạ bộ nhớ không còn handle nào, nhưng dữ liệu cạnh nó vẫn đang được dùng.
func TestMappedFileKeepsItsFolder(t *testing.T) {
	w := newWorld(t)
	db, side := w.put(temp+`ung-dung\kho.db`, 10), w.put(temp+`ung-dung\chi-muc.bin`, 10)
	single := w.put(temp+`le.db`, 10)
	os.Chmod(db, 0o400)
	var undo []func()
	for _, p := range []string{db, single} {
		n, _ := windows.UTF16PtrFromString(p)
		f, err := windows.CreateFile(n, windows.GENERIC_READ, 7, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		m, err := windows.CreateFileMapping(f, nil, windows.PAGE_READONLY, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		v, err := windows.MapViewOfFile(m, windows.FILE_MAP_READ, 0, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		windows.CloseHandle(m)
		windows.CloseHandle(f)
		undo = append(undo, func() { windows.UnmapViewOfFile(v) })
	}
	age(t, db, 10)
	age(t, filepath.Dir(db), 10)
	res := w.scan("user-temp")
	it := w.clean(res)
	for _, f := range undo {
		f()
	}
	if res.Count != 2 || it.Count != 0 || it.Reason != ReasonBusy {
		t.Fatalf("%+v %+v", res, it)
	}
	w.has(db, true)
	w.has(side, true)
	w.has(single, true)
	if fi, _ := os.Stat(db); fi.Mode().Perm()&0o200 != 0 {
		t.Error("thuộc tính chỉ đọc bị đổi")
	}
	if it := w.clean(w.scan("user-temp")); it.Count != 2 {
		t.Fatalf("hết dùng rồi thì phải dọn được: %+v", it)
	}
}

// Còn hardlink khác thì Windows cho xoá cả tên của một file đang được nạp.
func TestHardlinkedProgramKeepsItsFolder(t *testing.T) {
	w := newWorld(t)
	js := w.put(temp+`goi\index.js`, 10)
	dll := filepath.Join(filepath.Dir(js), "x.node")
	copyFile(t, filepath.Join(os.Getenv("SystemRoot"), "System32", "version.dll"), dll)
	if err := os.Link(dll, filepath.Join(w.env.Home, "goc.node")); err != nil {
		t.Fatal(err)
	}
	h, err := windows.LoadLibrary(dll)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.FreeLibrary(h)
	age(t, dll, 10)
	age(t, filepath.Dir(dll), 10)
	res := w.scan("user-temp")
	if it := w.clean(res); res.Count != 1 || it.Count != 0 || it.Skipped != 1 {
		t.Fatalf("%+v %+v", res, it)
	}
	w.has(js, true)
	w.has(dll, true)
}

func TestLiveSocketKeepsItsFolder(t *testing.T) {
	w := newWorld(t)
	f := w.put(temp+`agent\khoa.txt`, 10)
	t.Chdir(filepath.Dir(f)) // đường dẫn socket dài nhất 108 ký tự
	l, err := net.Listen("unix", "s")
	if err != nil {
		t.Skip(err)
	}
	defer l.Close()
	t.Chdir(w.env.Home)
	age(t, filepath.Dir(f), 10)
	res := w.scan("user-temp")
	if res.Count != 0 {
		t.Fatalf("%+v", res)
	}
	w.has(f, true)
}

func TestReservedNameIsKept(t *testing.T) {
	w := newWorld(t)
	f := w.put(temp+`la\a.txt`, 10)
	odd := `\\?\` + filepath.Join(filepath.Dir(f), "nul")
	if err := os.WriteFile(odd, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(odd)
	w.clean(w.scan("user-temp"))
	w.has(f, true)
}

// Thứ đã được dọn từ trước không tính là CleanAll giữ lại.
func TestAlreadyGoneIsNotKept(t *testing.T) {
	w := newWorld(t)
	f := w.put(temp+`a\f`, 10)
	res := w.scan("user-temp")
	os.RemoveAll(filepath.Dir(f))
	if it := w.clean(res); it.Count != 0 || it.Skipped != 0 {
		t.Fatalf("%+v", it)
	}
}

func TestRunningOldVersionIsKept(t *testing.T) {
	w := newWorld(t)
	z := `AppData\Local\Programs\Zalo\`
	old := w.put(z+`Zalo-1.0.1\Zalo.exe`, 30)
	w.put(z+`Zalo-1.0.2\Zalo.exe`, 20)
	res := w.scan("old-versions")
	w.o.Procs = []osfs.Proc{{Name: "zalo.exe", Path: old}} // mở sau khi quét
	if it := w.clean(res); res.Count != 1 || it.Count != 0 {
		t.Fatalf("%+v", it)
	}
	w.has(old, true)
}

func TestTrashSwappedForJunction(t *testing.T) {
	w := newWorld(t)
	victim := w.put(`Documents\quan-trong.txt`, 10)
	link := filepath.Join(w.env.Home, ".cleanall-1-1")
	junction(t, link, filepath.Dir(victim))
	removeTree(link, filepath.Dir(link), func() bool { return false })
	w.has(victim, true)
}

func TestTouchedAfterScan(t *testing.T) {
	w := newWorld(t)
	a := w.put(temp+`old\a.txt`, 10)
	res := w.scan("user-temp")
	os.WriteFile(filepath.Join(filepath.Dir(a), "new.txt"), []byte("mới"), 0o644)
	if it := w.clean(res); it.Count != 0 || it.Reason != ReasonFresh {
		t.Fatalf("%+v", it)
	}
	w.has(a, true)
}

func TestReadOnly(t *testing.T) {
	w := newWorld(t)
	a, b := w.put(temp+`ro\a.txt`, 10), w.put(temp+`ro.txt`, 10)
	os.Chmod(a, 0o400)
	os.Chmod(b, 0o400)
	age(t, a, 10)
	age(t, filepath.Dir(a), 10)
	age(t, b, 10)
	if it := w.clean(w.scan("user-temp")); it.Count != 2 {
		t.Fatalf("%+v", it)
	}
	w.has(a, false)
	w.has(b, false)
}

func TestExclusions(t *testing.T) {
	w := newWorld(t, temp+`keep`, temp+`outer\inner`)
	k, o := w.put(temp+`keep\a.txt`, 10), w.put(temp+`outer\inner\a.txt`, 10)
	d := w.put(temp+`keep2\a.txt`, 10)
	res := w.scan("user-temp")
	if res.Count != 1 {
		t.Fatalf("%+v", res)
	}
	w.clean(res)
	w.has(k, true)
	w.has(o, true)
	w.has(d, false)
}

func TestRunningAppBlocks(t *testing.T) {
	w := newWorld(t)
	c := w.put(`AppData\Local\Google\Chrome\User Data\Default\Cache\f`, 10)
	keep := w.put(`AppData\Local\Google\Chrome\User Data\Default\Cookies`, 10)
	res := w.scan("chrome")
	if res.Count != 1 {
		t.Fatalf("%+v", res)
	}
	// Chromium khác trùng tên exe thì không chặn.
	w.o.Procs = []osfs.Proc{{Name: "chrome.exe", Path: `C:\Users\x\.gologin\browser\chrome.exe`}}
	if b := w.scan("chrome").BlockedBy; b != "" {
		t.Fatal(b)
	}
	w.o.Procs = []osfs.Proc{{Name: "chrome.exe", Path: `C:\Program Files\Google\Chrome\Application\chrome.exe`}}
	if it := w.clean(res); it.Count != 0 || it.Reason != "Chrome đang mở" {
		t.Fatalf("%+v", it)
	}
	w.has(c, true)
	w.o.Procs = nil
	w.clean(res)
	w.has(c, false)
	w.has(keep, true)
}

func TestCargo(t *testing.T) {
	w := newWorld(t)
	base := `Desktop\du-an\target\`
	mk := func(b, prof string, days float64) {
		w.put(b+`CACHEDIR.TAG`, 1)
		w.put(b+`.rustc_info.json`, 1)
		for _, p := range []string{`.fingerprint\x`, `build\x`, `incremental\x`, `deps\lib.rlib`} {
			w.put(b+prof+`\`+p, days)
		}
	}
	mk(base, "debug", 20)
	exe := w.put(base+`debug\deps\app.exe`, 20)
	final := filepath.Join(w.env.Home, base+`debug\app.exe`)
	if err := os.Link(exe, final); err != nil {
		t.Fatal(err)
	}
	mk(base, "release", 1)
	hot := filepath.Join(w.env.Home, base+`release\deps\lib.rlib`)
	data := w.put(base+`testdata\mau.bin`, 100)
	fake := w.put(`Desktop\khac\target\debug\deps\x`, 100)
	w.put(`Desktop\khac\target\debug\.fingerprint\x`, 100)
	res := w.scan("cargo-target")
	// 4 phần của debug; app.exe dùng chung hardlink nên không được tính.
	if res.Count != 4 || res.Bytes != 4000 {
		t.Fatalf("count=%d bytes=%d", res.Count, res.Bytes)
	}
	if it := w.clean(res); it.Count != 4 {
		t.Fatalf("%+v", it)
	}
	w.has(final, true)
	w.has(hot, true)
	w.has(data, true)
	w.has(fake, true)
	w.has(filepath.Dir(exe), false)
}

func TestOldVersions(t *testing.T) {
	w := newWorld(t)
	z := `AppData\Local\Programs\Zalo\`
	a, b, c := w.put(z+`Zalo-26.9.10\Zalo.exe`, 30), w.put(z+`Zalo-26.12.10\Zalo.exe`, 20), w.put(z+`Zalo-26.12.20\Zalo.exe`, 10)
	res := w.put(z+`resources\x`, 90)
	w.o.Procs = []osfs.Proc{{Name: "zalo.exe", Path: b}}
	w.clean(w.scan("old-versions"))
	w.has(a, false)
	w.has(b, true)
	w.has(c, true)
	w.has(res, true)
	w.put(z+`Zalo-26.13.1\Zalo.exe`, 0.1)
	w.o.Procs = nil
	if r := w.scan("old-versions"); r.Count != 0 {
		t.Fatalf("bản mới vừa về mà đã xoá bản cũ: %+v", r)
	}
}

func TestCancel(t *testing.T) {
	w := newWorld(t)
	a := w.put(temp+`old\a`, 10)
	res := w.scan("user-temp")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	Run(ctx, w.o, []scan.Result{res}, hooks(func() ([]osfs.Proc, error) { return nil, nil }))
	w.has(a, true)
	w.clean(res)
	w.has(a, false)
}

// Bị ngắt giữa chừng: phần dở được ghi sổ, lượt sau xoá nốt, kể cả trong target của Cargo.
func TestInterruptedThenFinished(t *testing.T) {
	w := newWorld(t)
	base := `Desktop\du-an\target\`
	w.put(base+`CACHEDIR.TAG`, 20)
	w.put(base+`.rustc_info.json`, 20)
	w.put(base+`debug\.fingerprint\x`, 20)
	for i := range 5 {
		w.put(base+fmt.Sprintf(`debug\deps\sub\%d.rlib`, i), 20)
	}
	var book []Leftover
	n := 0
	h := hooks(func() ([]osfs.Proc, error) { return nil, nil })
	h.Journal = func(l Leftover) error { book = append(book, l); return nil }
	h.Hard = func() bool { n++; return n > 6 }
	its, _ := Run(context.Background(), w.o, []scan.Result{w.scan("cargo-target")}, h)
	if its[0].Skipped == 0 || its[0].Reason != ReasonPartial {
		t.Fatalf("%+v", its)
	}
	h.Hard = func() bool { return false }
	victim := w.put(`Documents\.cleanall-1-1\x`, 10)
	book = append(book, Leftover{Rule: "user-temp", Root: filepath.Join(w.env.Home, "Documents"), Path: filepath.Dir(victim)},
		Leftover{Rule: "cargo-target", Root: w.env.Home, Path: filepath.Join(w.env.Home, "Desktop")})
	logged := 0
	Finish(w.o.Guard, book, h.Hard, func(l Leftover, f string, a ...any) { logged++ })
	if logged < 2 || book[0].Was == "" {
		t.Errorf("phần xoá nốt phải được ghi lại: %d %+v", logged, book[0])
	}
	es, _ := os.ReadDir(filepath.Join(w.env.Home, base+"debug"))
	for _, e := range es {
		if strings.HasPrefix(e.Name(), ".cleanall-") {
			t.Error("còn sót", e.Name())
		}
	}
	w.has(victim, true)
}

// Chuyển (không phải chép) một thư mục cũ vào Temp thì nó là đồ mới của Temp.
func TestMovedIntoTemp(t *testing.T) {
	w := newWorld(t)
	w.put(temp+`x`, 0)
	src := w.put(`Desktop\bao-cao\a.docx`, 100)
	file := w.put(`Desktop\b.docx`, 100)
	dir := filepath.Join(w.env.Local, "Temp")
	if err := errors.Join(os.Rename(filepath.Dir(src), filepath.Join(dir, "bao-cao")), os.Rename(file, filepath.Join(dir, "b.docx"))); err != nil {
		t.Fatal(err)
	}
	if res := w.scan("user-temp"); res.Count != 0 || res.Fresh != 3 {
		t.Fatalf("%+v", res)
	}
}

func TestOpenSingleFileIsKept(t *testing.T) {
	w := newWorld(t)
	a := w.put(temp+`session.db`, 10)
	res := w.scan("user-temp")
	p, _ := windows.UTF16PtrFromString(a)
	h, err := windows.CreateFile(p, windows.GENERIC_READ, 7, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	it := w.clean(res)
	windows.CloseHandle(h)
	if it.Count != 0 || it.Reason != ReasonBusy {
		t.Fatalf("%+v", it)
	}
	w.has(a, true)
	w.clean(w.scan("user-temp"))
	w.has(a, false)
}

func TestInstallersOnlyKnownPlaces(t *testing.T) {
	w := newWorld(t)
	l := `AppData\Local\`
	app, data := w.put(l+`acme-updater\bin\acme-updater.exe`, 90), w.put(l+`acme-updater\data\backup.zip`, 90)
	lone := w.put(l+`acme-updater\pending\x.exe`, 90) // không có update-info.json
	a, b := w.put(l+`t3-updater\installer.exe`, 90), w.put(l+`t3-updater\pending\T3 Setup.exe`, 90)
	w.put(l+`t3-updater\pending\update-info.json`, 90)
	if it := w.clean(w.scan("installers")); it.Count != 2 {
		t.Fatalf("%+v", it)
	}
	for _, p := range []string{app, data, lone} {
		w.has(p, true)
	}
	w.has(a, false)
	w.has(b, false)
}

func TestJsCacheIsAtomic(t *testing.T) {
	w := newWorld(t)
	l := `AppData\Local\`
	dlx := w.put(l+`pnpm-cache\dlx\abc\node_modules\x\index.js`, 90)
	c := w.put(l+`npm-cache\_cacache\content-v2\a`, 90)
	idx := w.put(l+`npm-cache\_cacache\index-v5\a`, 0.1)
	y := w.put(l+`Yarn\Cache\v6\npm-left-pad-1\node_modules\x`, 0.1)
	res := w.scan("js-cache")
	if res.Count != 2 {
		t.Fatalf("%+v", res)
	}
	for cmd, blocked := range map[string]bool{
		`"C:\node.exe" "C:\x\npm-cli.js" install react`: true, `node C:\x\pnpm.cjs i`: true, `node C:\yarn\bin\yarn.js`: true,
		`node C:\x\npm-cli.js --silent ci`: true, `node C:\x\npm-cli.js run dev`: false, `node C:\x\npm-cli.js --prefix web install`: true, `node C:\x\pnpm.cjs --filter web add y`: true,
		`node C:\x\npx-cli.js -y create-vite`: true, `node C:\x\npx-cli.js -y @x/mcp-server`: false, `node server.js`: false, `npm install react`: true, `npm`: true, `node /opt/homebrew/bin/npm ci`: true, `npm exec @playwright/mcp@latest`: false, `npm run dev`: false, `node C:\repo\yarn-app\index.js`: false,
	} {
		r, _ := rules.ByID("js-cache")
		if got := r.Blocked([]osfs.Proc{{Name: "node.exe", Cmd: cmd}}) != ""; got != blocked {
			t.Errorf("%s: chặn=%v", cmd, got)
		}
	}
	w.clean(res)
	w.has(dlx, true)
	w.has(c, false)
	w.has(idx, false)
	w.has(y, false)
}

func TestAppOpensMidway(t *testing.T) {
	w := newWorld(t)
	for i := range 4 {
		w.put(fmt.Sprintf(`AppData\Local\go-build\0%d\abcdef01-d`, i), 10)
	}
	calls := 0
	res := w.scan("go-build")
	its, _ := Run(context.Background(), w.o, []scan.Result{res}, func() Hooks {
		h := hooks(func() ([]osfs.Proc, error) {
			if calls++; calls > 1 {
				return []osfs.Proc{{Name: "go.exe"}}, nil
			}
			return nil, nil
		})
		h.Log = func(string, ...any) error { time.Sleep(procEvery / 2); return nil }
		return h
	}())
	if its[0].Count == 0 || its[0].Skipped == 0 || its[0].Count+its[0].Skipped != 4 || its[0].Reason != "Go đang mở" {
		t.Fatalf("%+v", its)
	}
	// Không đọc được danh sách tiến trình thì coi như có thể đang mở.
	its, _ = Run(context.Background(), w.o, []scan.Result{w.scan("go-build")}, hooks(func() ([]osfs.Proc, error) { return nil, errors.New("x") }))
	if its[0].Count != 0 {
		t.Fatalf("%+v", its)
	}
}

func TestLogFailureStops(t *testing.T) {
	w := newWorld(t)
	for i := range 5 {
		w.put(temp+fmt.Sprintf(`old%d\a`, i), 10)
	}
	h := hooks(func() ([]osfs.Proc, error) { return nil, nil })
	h.Log = func(string, ...any) error { return errors.New("hết chỗ") }
	its, err := Run(context.Background(), w.o, []scan.Result{w.scan("user-temp")}, h)
	if err == nil || its[0].Count != 1 {
		t.Fatalf("%+v %v", its, err)
	}
}

func TestTrailingDotNeverMatches(t *testing.T) {
	w := newWorld(t)
	keep := w.put(temp+`claude\backup.db`, 100)
	dir := filepath.Join(w.env.Local, "Temp", "claude.")
	if err := os.MkdirAll(`\\?\`+dir, 0o755); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { os.Remove(`\\?\` + dir) })
	w.o.TempAge = 0
	w.clean2(w.scan("user-temp"))
	w.has(keep, true)
}

func (w *world) clean2(res scan.Result) {
	Run(context.Background(), w.o, []scan.Result{res}, hooks(func() ([]osfs.Proc, error) { return nil, nil }))
}

func TestExclusionThroughJunction(t *testing.T) {
	w := newWorld(t)
	a := w.put(temp+`giu\a.txt`, 10)
	link := filepath.Join(w.env.Home, "Desktop", "loi-tat")
	os.MkdirAll(filepath.Dir(link), 0o755)
	junction(t, link, filepath.Dir(a))
	w.o.Guard = guard.New(w.env, []string{link})
	if res := w.scan("user-temp"); res.Count != 0 || res.Kept != 1 {
		t.Fatalf("%+v", res)
	}
}

// AppData đã chuyển ổ bằng junction mà lại trỏ vào thư mục cá nhân thì không được xoá.
func TestRootBehindJunctionIsStillProtected(t *testing.T) {
	w := newWorld(t)
	victim := w.put(`Documents\Zalo\Cache\f`, 30)
	link := filepath.Join(w.env.Roaming, "ZaloData")
	os.MkdirAll(filepath.Dir(link), 0o755)
	junction(t, link, filepath.Join(w.env.Home, `Documents\Zalo`))
	if r := w.scan("zalo"); r.Count != 0 {
		t.Fatalf("%+v", r)
	}
	w.has(victim, true)
}

func TestRecycleOnlyMine(t *testing.T) {
	w := newWorld(t)
	mk := func(sid string) string {
		dir := filepath.Join(w.env.SystemDrive, "$Recycle.Bin", sid)
		os.MkdirAll(dir, 0o755)
		b := make([]byte, 28)
		b[0] = 2
		binary.LittleEndian.PutUint64(b[16:], uint64(time.Now().AddDate(0, -3, 0).UnixNano()/100+116444736000000000))
		os.WriteFile(filepath.Join(dir, "$IAB.txt"), append(b, 'C', 0, 0, 0), 0o644)
		p := filepath.Join(dir, "$RAB.txt")
		os.WriteFile(p, []byte("x"), 0o644)
		return p
	}
	mine, other := mk("S-1-5-21-1"), mk("S-1-5-21-2")
	w.clean(w.scan("recycle"))
	w.has(mine, false)
	w.has(filepath.Join(filepath.Dir(mine), "$IAB.txt"), false)
	w.has(other, true)
}

func TestBrokenUpdateKeepsOldVersion(t *testing.T) {
	w := newWorld(t)
	old := w.put(`AppData\Local\Discord\app-1.0.9100\Discord.exe`, 30)
	w.put(`AppData\Local\Discord\app-1.0.9200\log.txt`, 10)
	if r := w.scan("old-versions"); r.Count != 0 {
		t.Fatalf("%+v", r)
	}
	w.has(old, true)
}

func TestScanNeverWrites(t *testing.T) {
	w := newWorld(t)
	p := w.put(temp+`old\a`, 10)
	for _, r := range rules.Catalog() {
		scan.One(context.Background(), w.o, r)
	}
	w.has(p, true)
}

// Chỉ package clean được gọi hàm xoá, trừ store (chỉ dọn log của chính CleanAll).
func TestOnlyCleanDeletes(t *testing.T) {
	filepath.WalkDir("..", func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		if s := filepath.ToSlash(p); strings.HasPrefix(s, "../clean/") || strings.HasPrefix(s, "../store/") || !strings.Contains(s, "/") || s == "../schedule/schedule_darwin.go" {
			return nil
		}
		b, _ := os.ReadFile(p)
		if strings.Contains(string(b), `"cleanall/internal/bin"`) {
			t.Errorf("%s dùng Thùng rác mà không qua clean", p)
		}
		if strings.HasPrefix(filepath.ToSlash(p), "../bin/") { // chỉ chuyển vào Thùng rác, và chỉ clean được gọi
			return nil
		}
		for _, bad := range []string{"os.Remove", "os.RemoveAll", "windows.DeleteFile", "os.Rename", "syscall.Unlink", "tools.Remove(", ".Truncate("} {
			if strings.Contains(string(b), bad) {
				t.Errorf("%s gọi %s", p, bad)
			}
		}
		return nil
	})
}

func (w *world) at(path string, days float64) string {
	w.t.Helper()
	rel, err := filepath.Rel(w.env.Home, path)
	if err != nil {
		w.t.Fatal(err)
	}
	p := w.put(rel, days)
	for d := filepath.Dir(p); osfs.Within(w.env.SystemDrive, d); d = filepath.Dir(d) {
		age(w.t, d, days)
	}
	return p
}

func TestNodeModules(t *testing.T) {
	w := newWorld(t)
	proj := func(dir string, days float64, lock string) string {
		w.at(filepath.Join(dir, "package.json"), days)
		if lock != "" {
			w.at(filepath.Join(dir, lock), days)
		}
		w.at(filepath.Join(dir, `src\a.js`), days)
		w.at(filepath.Join(dir, `node_modules\x\package.json`), days)
		w.at(filepath.Join(dir, `node_modules\x\node_modules\y\i.js`), days)
		return filepath.Join(dir, "node_modules")
	}
	d := filepath.Join(w.env.SystemDrive, "Drives", "D")
	os.MkdirAll(d, 0o755)
	w.env = w.env.With(nil)
	w.o.Env, w.o.Guard = w.env, guard.New(w.env, nil)
	old := proj(filepath.Join(d, "du-an-cu"), 60, "package-lock.json")
	home := proj(filepath.Join(w.env.Home, "Documents", "web"), 60, "pnpm-lock.yaml")
	noLock := proj(filepath.Join(d, "khong-khoa"), 60, "")
	busy := proj(filepath.Join(d, "dang-lam"), 60, "yarn.lock")
	w.at(filepath.Join(d, "dang-lam", "src", "moi.js"), 1)
	served := proj(filepath.Join(d, "may-chu"), 60, "package-lock.json")
	w.o.Procs = []osfs.Proc{{Name: "node.exe", Cmd: `node ` + filepath.Join(d, "may-chu") + `\server.js`}}

	res := w.scan("node-modules")
	if res.Count != 2 || res.Fresh != 2 {
		t.Fatalf("%+v", res)
	}
	if len(res.Drives) != 2 || res.Drives[d+`\`] == 0 {
		t.Fatalf("%+v", res.Drives)
	}
	w.clean(res)
	w.has(old, false)
	w.has(home, false)
	w.has(noLock, true)
	w.has(busy, true)
	w.has(served, true)
	w.has(filepath.Join(d, `du-an-cu\src\a.js`), true)

	// Tắt ổ sau khi quét thì lớp bảo vệ cũng phải chặn.
	w.at(filepath.Join(old, "x", "a.js"), 60)
	w.at(filepath.Join(d, "du-an-cu", "package.json"), 60)
	res = w.scan("node-modules")
	if res.Count != 1 {
		t.Fatalf("%+v", res)
	}
	off := w.env.With([]string{d + `\`})
	w.o.Guard = guard.New(off, nil)
	if it := w.clean(res); it.Count != 0 || it.Skipped != 1 {
		t.Fatalf("%+v", it)
	}
	w.o.Env = off
	if res = w.scan("node-modules"); res.Count != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestMovedCaches(t *testing.T) {
	w := newWorld(t)
	d := filepath.Join(w.env.Home, "kho")
	w.env.Vars["gocache"], w.env.Vars["npm"], w.env.Vars["pip"], w.env.Vars["temp"] = d, d, d, filepath.Join(d, "tmp")
	w.o.Env, w.o.Guard = w.env, guard.New(w.env, nil)
	mine := w.put(`kho\ab\ghi-chu.txt`, 60) // GOCACHE trỏ nhầm vào thư mục có đồ của người dùng
	w.put(`kho\ab\0123456789abcdef-a`, 60)
	other := w.put(`kho\bao-cao.docx`, 60)
	w.put(`kho\_cacache\x`, 60)
	w.put(`kho\http-v2\a\x`, 60)
	w.put(`kho\tmp\cu\x`, 60)
	for id, n := range map[string]int{"go-build": 1, "js-cache": 1, "pip": 1, "user-temp": 1} {
		res := w.scan(id)
		if res.Count != n {
			t.Errorf("%s: %+v", id, res)
		}
		w.clean(res)
	}
	w.has(mine, true)
	w.has(other, true)
	w.has(filepath.Join(d, "_cacache"), false)
	w.has(filepath.Join(d, "tmp"), true)
}

// Bản sao lưu kiểu rsync được phép có hardlink. Chương trình đang chạy qua tên ở ngoài thì phải biết trước khi xoá file đầu tiên.
func TestProgramRunningThroughOutsideLink(t *testing.T) {
	root := t.TempDir()
	dir, out := filepath.Join(root, "ngay2"), filepath.Join(root, "goc.dll")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	copyFile(t, filepath.Join(os.Getenv("SystemRoot"), "System32", "version.dll"), out)
	in := filepath.Join(dir, "p.dll")
	if err := os.Link(out, in); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := probe(ctx, dir, true); err != nil {
		t.Fatal("không ai dùng thì phải dọn được:", err)
	}
	h, err := windows.LoadLibrary(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := probe(ctx, dir, true); !errors.Is(err, errBusy) {
		t.Error("cả thư mục:", err)
	}
	if err := probeFile(ctx, in, "", true); !errors.Is(err, errBusy) {
		t.Error("một file:", err)
	}
	windows.FreeLibrary(h)
	if err := probe(ctx, dir, true); err != nil {
		t.Error(err)
	}
}
