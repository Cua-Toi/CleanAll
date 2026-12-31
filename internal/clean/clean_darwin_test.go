package clean

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"cleanall/internal/guard"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
	"cleanall/internal/scan"
)

type world struct {
	t   *testing.T
	env osfs.Env
	o   scan.Options
}

// Không ai đặt lùi được ctime, nên thế giới giả ở 100 ngày sau: mọi thứ vừa tạo đều đã cũ, thứ "mới" thì đặt mtime về tương lai.
func newWorld(t *testing.T, excl ...string) *world {
	env := osfs.SandboxEnv(t.TempDir())
	for _, d := range []string{"Drives/USB", "T"} {
		os.MkdirAll(filepath.Join(env.SystemDrive, d), 0o755)
	}
	env = env.With(nil)
	for i, e := range excl {
		excl[i] = filepath.Join(env.Home, e)
	}
	open.at = time.Time{}
	return &world{t, env, scan.Options{Env: env, Guard: guard.New(env, excl), TempAge: 72 * time.Hour, Now: time.Now().AddDate(0, 0, 100)}}
}

func (w *world) put(p string, fresh bool) string {
	w.t.Helper()
	if !filepath.IsAbs(p) {
		p = filepath.Join(w.env.Home, p)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, 5000), 0o644); err != nil {
		w.t.Fatal(err)
	}
	if fresh {
		os.Chtimes(p, w.o.Now, w.o.Now)
	}
	return p
}

func (w *world) run(id string) Item {
	w.t.Helper()
	r, ok := rules.ByID(id)
	if !ok {
		w.t.Fatal("không có", id)
	}
	open.at = time.Time{}
	its, err := Run(context.Background(), w.o, []scan.Result{scan.One(context.Background(), w.o, r)}, Hooks{
		Procs: func() ([]osfs.Proc, error) { return w.o.Procs, nil }, Log: func(string, ...any) error { return nil },
		Journal: func(Leftover) error { return nil }, Progress: func(Progress) {}, Hard: func() bool { return false }})
	if err != nil || len(its) != 1 {
		w.t.Fatal(its, err)
	}
	return its[0]
}

func (w *world) has(p string, want bool) {
	w.t.Helper()
	if osfs.Exists(p) != want {
		w.t.Errorf("%s: muốn tồn tại=%v", p, want)
	}
}

func TestTemp(t *testing.T) {
	w := newWorld(t)
	tmp := w.env.Vars["temp"]
	old := w.put(filepath.Join(tmp, "cũ", "a"), false)
	w.put(filepath.Join(tmp, "lan", "a"), false)
	mixed := w.put(filepath.Join(tmp, "lan", "moi"), true)
	apple := w.put(filepath.Join(tmp, "com.apple.x", "a"), false)
	opened := w.put(filepath.Join(tmp, "đang mở", "a"), false)
	f, _ := os.Open(opened)
	defer f.Close()
	mapped := w.put(filepath.Join(tmp, "anh-xa"), false)
	m, _ := os.Open(mapped)
	b, err := syscall.Mmap(int(m.Fd()), 0, 5000, syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Munmap(b)
	m.Close()
	out := w.put("Documents/quan-trong", false)
	link := filepath.Join(tmp, "lien-ket")
	os.Symlink(filepath.Dir(out), link)
	inner := filepath.Join(tmp, "co-lien-ket")
	os.Mkdir(inner, 0o755)
	os.Symlink(filepath.Dir(out), filepath.Join(inner, "x"))
	sock := filepath.Join(tmp, "s")
	os.Mkdir(sock, 0o755)
	os.Chdir(sock) // tên socket dài quá 104 byte thì macOS từ chối
	l, err := net.Listen("unix", "k")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	os.Chdir(t.TempDir())

	it := w.run("user-temp")
	w.has(old, false)
	w.has(inner, false)
	// lsof liệt kê cả file chỉ còn được ánh xạ, không còn handle nào.
	for _, p := range []string{mixed, apple, opened, mapped, out, link, filepath.Join(sock, "k")} {
		w.has(p, true)
	}
	if it.Reason != ReasonBusy {
		t.Errorf("%+v", it)
	}
}

func TestCachesAndGuards(t *testing.T) {
	w := newWorld(t, "Library/Caches/Google/Chrome/Profile 1")
	c := w.put("Library/Caches/Google/Chrome/Default/Cache/x", true)
	kept := w.put("Library/Caches/Google/Chrome/Profile 1/Cache/x", true)
	pass := w.put("Library/Application Support/Google/Chrome/Default/Login Data", false)
	gpu := w.put("Library/Application Support/Google/Chrome/Default/GPUCache/x", false)
	w.o.Procs = []osfs.Proc{{Name: "google chrome helper", Path: "/Applications/Google Chrome.app/Contents/Frameworks/x"}}
	if it := w.run("chrome"); it.Count != 0 || it.Reason != "Chrome đang mở" {
		t.Fatalf("%+v", it)
	}
	w.o.Procs = nil
	w.run("chrome")
	w.has(c, false)
	w.has(gpu, false)
	w.has(kept, true)
	w.has(pass, true)
	apple := w.put("Library/Logs/com.apple.x/a", false)
	log := w.put("Library/Logs/App/a", false)
	w.run("app-logs")
	w.has(apple, true)
	w.has(log, false)
}

func TestTrash(t *testing.T) {
	w := newWorld(t)
	a := w.put(".Trash/bao cao.docx", false)
	usb := w.put(filepath.Join(w.env.SystemDrive, "Drives/USB/.Trashes", w.env.Vars["uid"], "x"), false)
	other := w.put(filepath.Join(w.env.SystemDrive, "Drives/USB/.Trashes/99999/x"), false)
	now := w.o.Now
	w.o.Now = time.Now().AddDate(0, 0, 20)
	if it := w.run("recycle"); it.Count != 0 {
		t.Fatalf("chưa đủ 30 ngày: %+v", it)
	}
	w.o.Now = now
	w.run("recycle")
	w.has(a, false)
	w.has(usb, false)
	w.has(other, true)
}

func TestNodeModulesAndDrives(t *testing.T) {
	w := newWorld(t)
	usb := filepath.Join(w.env.SystemDrive, "Drives/USB")
	for _, d := range []string{usb + "/web", w.env.Home + "/Documents/web", usb + "/khong-khoa"} {
		w.put(d+"/package.json", false)
		w.put(d+"/node_modules/x/i.js", false)
		if filepath.Base(d) == "web" {
			w.put(d+"/yarn.lock", false)
		}
	}
	w.o.Env = w.env.With([]string{usb + "/"})
	if it := w.run("node-modules"); it.Count != 1 {
		t.Fatalf("%+v", it)
	}
	w.has(usb+"/web/node_modules", true)
	w.o.Env = w.env
	w.run("node-modules")
	w.has(usb+"/web/node_modules", false)
	w.has(usb+"/web/package.json", true)
	w.has(usb+"/khong-khoa/node_modules", true)
}

// Thư mục đang là nơi làm việc của một chương trình cũng là đang dùng.
func TestWorkingDirectory(t *testing.T) {
	w := newWorld(t)
	p := w.put(filepath.Join(w.env.Vars["temp"], "lam", "a"), false)
	cmd := exec.Command("/bin/sleep", "30")
	cmd.Dir = filepath.Dir(p)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	w.run("user-temp")
	w.has(p, true)
}

func TestProcesses(t *testing.T) {
	ps, err := osfs.Processes()
	if err != nil || len(ps) < 20 {
		t.Fatal(len(ps), err)
	}
}

func TestDrivesAreLocal(t *testing.T) {
	os.Unsetenv(osfs.SandboxVar)
	env := osfs.NewEnv()
	if len(env.Drives) == 0 || env.Drives[0] != "/" || env.Vars["temp"] == "" || env.On("/Volumes/khong-co/x") || !env.On(env.Home) {
		t.Fatalf("%+v", env)
	}
}
