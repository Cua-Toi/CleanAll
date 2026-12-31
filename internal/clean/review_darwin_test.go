package clean

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"cleanall/internal/osfs"
	"cleanall/internal/rules"
	"cleanall/internal/scan"
)

// spawn chạy một lệnh trong dir cho tới hết test.
func spawn(t *testing.T, dir, name string, args ...string) *exec.Cmd {
	t.Helper()
	p, err := exec.LookPath(name)
	if err != nil {
		t.Skip("máy này không có ", name)
	}
	c := exec.Command(p, args...)
	c.Dir = dir
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Process.Kill(); c.Wait() })
	return c
}

// seen chờ tới khi có tiến trình đang làm việc ở dir thoả ok.
func seen(t *testing.T, dir string, ok func(osfs.Proc) bool) osfs.Proc {
	t.Helper()
	for range 100 {
		ps, err := osfs.Processes()
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range ps {
			if p.Dir != "" && osfs.Same(p.Dir, dir) && ok(p) {
				return p
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("không thấy tiến trình ở ", dir)
	return osfs.Proc{}
}

func blocked(t *testing.T, id string, p osfs.Proc) bool {
	t.Helper()
	r, ok := rules.ByID(id)
	if !ok {
		t.Fatal(id)
	}
	return r.Blocked([]osfs.Proc{p}) != ""
}

// "node server.js" không nói nó ở đâu, nên phải biết nơi nó làm việc, kể cả tên có dấu và khoảng trắng.
func TestNodeKeepsItsProject(t *testing.T) {
	w := newWorld(t)
	usb := filepath.Join(w.env.SystemDrive, "Drives/USB")
	run, idle := filepath.Join(usb, "Dự án của tôi"), filepath.Join(usb, "Dự án của tôi 2")
	for _, d := range []string{run, idle} {
		w.put(d+"/package.json", false)
		w.put(d+"/yarn.lock", false)
		w.put(d+"/node_modules/x/i.js", false)
	}
	spawn(t, run, "node", "-e", "setTimeout(() => {}, 60000)")
	p := seen(t, run, func(p osfs.Proc) bool { return p.Name == "node" })
	if p.Blind || !filepath.IsAbs(p.Path) || blocked(t, "js-cache", p) {
		t.Fatalf("%+v", p)
	}
	w.o.Procs = []osfs.Proc{p}
	if it := w.run("node-modules"); it.Count != 1 {
		t.Fatalf("%+v", it)
	}
	w.has(run+"/node_modules", true)
	w.has(idle+"/node_modules", false)
}

// Đường dẫn trong tham số phải nguyên vẹn dù có dấu cách, và đã qua liên kết.
func TestNodeUses(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	work, other := filepath.Join(root, "nơi mở"), filepath.Join(root, "Dự án của tôi")
	os.MkdirAll(work, 0o755)
	os.MkdirAll(other, 0o755)
	const wait = "setTimeout(() => {}, 60000)"
	os.WriteFile(filepath.Join(work, "gần.js"), []byte(wait), 0o644)
	os.WriteFile(filepath.Join(other, "máy chủ.js"), []byte(wait), 0o644)
	os.Symlink(other, filepath.Join(root, "tắt"))
	spawn(t, work, "node", "gần.js", filepath.Join(root, "tắt", "máy chủ.js"), "--cờ", "bỏ đuôi")
	p := seen(t, work, func(p osfs.Proc) bool { return p.Name == "node" })
	want := []string{work, filepath.Join(work, "gần.js"), filepath.Join(other, "máy chủ.js"), filepath.Join(work, "bỏ đuôi")}
	for _, d := range want {
		if !slices.Contains(p.Uses, d) {
			t.Errorf("thiếu %s trong %q", d, p.Uses)
		}
	}
	for _, u := range p.Uses {
		if strings.HasPrefix(u, root) && !slices.Contains(want, u) {
			t.Errorf("thừa %s", u)
		}
	}
}

// npm đổi tên tiến trình thành "npm install"; đang cài thì không được dọn cache lẫn thư viện của ai.
func TestNpmInstallBlocks(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"x","version":"1.0.0","scripts":{"preinstall":"sleep 10"}}`), 0o644)
	spawn(t, dir, "npm", "install", "--offline", "--no-audit", "--no-fund", "--cache", filepath.Join(dir, "cache"))
	p := seen(t, dir, func(p osfs.Proc) bool { return p.Cmd == "npm install" })
	if p.Name != "node" || !blocked(t, "js-cache", p) || !blocked(t, "node-modules", p) {
		t.Fatalf("%+v", p)
	}
	// Máy chủ MCP mở bằng npx chạy cả ngày dưới tên "npm exec"; chặn vì nó thì chẳng bao giờ dọn được.
	for cmd, want := range map[string]bool{"npm exec may-chu-mcp@latest": false, "npm run dev": false, "npm ci": true, "npm exec install": false,
		"node /opt/homebrew/bin/npm install": true, "node /opt/homebrew/bin/npm exec may-chu-mcp": false, "node /du-an/npm/server.js": false} {
		if p.Cmd = cmd; blocked(t, "js-cache", p) != want {
			t.Errorf("%s: muốn chặn=%v", cmd, want)
		}
	}
}

// Lệnh node vừa thoát giữa lúc hỏi ps và hỏi lsof không phải là "máy chủ của tài khoản khác".
func TestShortLivedNodeIsNotBlind(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("máy này không có node")
	}
	blind := func() (n int) {
		ps, err := osfs.Processes()
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range ps {
			if p.Blind {
				n++
			}
		}
		return
	}
	if blind() > 0 {
		t.Skip("máy này đang có máy chủ node của tài khoản khác")
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan bool)
	for range 4 {
		go func() {
			for ctx.Err() == nil {
				exec.CommandContext(ctx, "node", "-e", "0").Run()
			}
			done <- true
		}()
	}
	bad := 0
	for range 20 {
		if blind() > 0 {
			bad++
		}
	}
	stop()
	for range 4 {
		<-done
	}
	if bad > 0 {
		t.Errorf("%d trên 20 lần bị coi là không biết", bad)
	}
}

// Tiến trình của root không đọc được chi tiết nhưng vẫn phải có mặt trong danh sách.
func TestRootProcessesAreListed(t *testing.T) {
	ps, err := osfs.Processes()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if p.Path == "/sbin/launchd" && p.Name == "launchd" {
			return
		}
	}
	t.Fatal("thiếu launchd")
}

// Không có danh sách file đang mở thì dừng cả lượt và không xoá gì.
func TestNoListStopsTheRun(t *testing.T) {
	w := newWorld(t)
	a := w.put(filepath.Join(w.env.Vars["temp"], "a", "x"), false)
	b := w.put("Library/Logs/App/x", false)
	defer func(old string) { lsof = old }(lsof)
	lsof = "/usr/bin/false"
	var rs []scan.Result
	for _, id := range []string{"user-temp", "app-logs"} {
		r, _ := rules.ByID(id)
		rs = append(rs, scan.One(context.Background(), w.o, r))
	}
	its, err := Run(context.Background(), w.o, rs, Hooks{
		Procs: func() ([]osfs.Proc, error) { return nil, nil }, Log: func(string, ...any) error { return nil },
		Journal: func(Leftover) error { return nil }, Progress: func(Progress) {}, Hard: func() bool { return false }})
	if !errors.Is(err, errNoList) || len(its) != 1 || its[0].Count != 0 {
		t.Fatalf("%+v %v", its, err)
	}
	w.has(a, true)
	w.has(b, true)
}

// Dự án vừa sửa, hoặc sửa lại sau lúc quét, thì giữ node_modules.
func TestTouchedProjectIsKept(t *testing.T) {
	w := newWorld(t)
	dir := filepath.Join(w.env.SystemDrive, "Drives/USB/web")
	w.put(dir+"/package.json", false)
	w.put(dir+"/yarn.lock", false)
	w.put(dir+"/node_modules/x/i.js", false)
	r, _ := rules.ByID("node-modules")
	res := scan.One(context.Background(), w.o, r)
	if res.Count != 1 {
		t.Fatalf("%+v", res)
	}
	w.put(dir+"/src/moi.js", true)
	if again := scan.One(context.Background(), w.o, r); again.Count != 0 || again.Fresh != 1 {
		t.Fatalf("%+v", again)
	}
	its, err := Run(context.Background(), w.o, []scan.Result{res}, Hooks{
		Procs: func() ([]osfs.Proc, error) { return nil, nil }, Log: func(string, ...any) error { return nil },
		Journal: func(Leftover) error { return nil }, Progress: func(Progress) {}, Hard: func() bool { return false }})
	if err != nil || its[0].Count != 0 || its[0].Reason != ReasonFresh {
		t.Fatalf("%+v %v", its, err)
	}
	w.has(dir+"/node_modules", true)
}

// exFAT không ghi lúc chuyển vào Thùng rác, nên không đề nghị gì ở đó. Dùng một ảnh đĩa nhỏ gắn ngay trong thư mục tạm.
func TestTrashOnExFAT(t *testing.T) {
	w := newWorld(t)
	usb, img := filepath.Join(w.env.SystemDrive, "Drives/USB"), filepath.Join(t.TempDir(), "usb.dmg")
	if out, err := exec.Command("/usr/bin/hdiutil", "create", "-quiet", "-size", "8m", "-fs", "ExFAT", "-volname", "THU", img).CombinedOutput(); err != nil {
		t.Skip("không tạo được ảnh đĩa: ", string(out))
	}
	if out, err := exec.Command("/usr/bin/hdiutil", "attach", "-quiet", "-nobrowse", "-mountpoint", usb, img).CombinedOutput(); err != nil {
		t.Skip("không gắn được ảnh đĩa: ", string(out))
	}
	defer func() {
		if out, err := exec.Command("/usr/bin/hdiutil", "detach", "-force", "-quiet", usb).CombinedOutput(); err != nil {
			t.Error("chưa tháo được ảnh đĩa: ", string(out))
		}
	}()
	trash := filepath.Join(usb, ".Trashes", w.env.Vars["uid"])
	os.MkdirAll(trash, 0o755)
	f, old := filepath.Join(usb, "phim"), time.Now().AddDate(-1, 0, 0)
	os.WriteFile(f, make([]byte, 5000), 0o644)
	os.Chtimes(f, old, old)
	if err := os.Rename(f, filepath.Join(trash, "phim")); err != nil {
		t.Fatal(err)
	}
	at, _ := osfs.ChangeTime(filepath.Join(trash, "phim"))
	t.Log("vừa chuyển vào mà ctime là ", at)
	if osfs.StampsMoves(trash) || !osfs.StampsMoves(w.env.Vars["temp"]) {
		t.Fatal("nhận sai loại ổ")
	}
	if it := w.run("recycle"); it.Count != 0 {
		t.Fatalf("%+v", it)
	}
	w.has(filepath.Join(trash, "phim"), true)
}
