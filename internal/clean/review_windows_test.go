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

	"cleanall/internal/guard"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
	"cleanall/internal/scan"
)

// onDrive thêm ổ D giả và trả về hàm tạo dự án JavaScript cũ trên đó.
func (w *world) onDrive() (string, func(rel string) string) {
	d := filepath.Join(w.env.SystemDrive, "Drives", "D")
	os.MkdirAll(d, 0o755)
	w.env = w.env.With(nil)
	w.o.Env, w.o.Guard = w.env, guard.New(w.env, nil)
	return d, func(rel string) string {
		dir := filepath.Join(d, rel)
		for _, f := range []string{"package.json", "package-lock.json", `src\a.js`, `node_modules\x\index.js`} {
			w.at(filepath.Join(dir, f), 60)
		}
		return dir
	}
}

// PIP_CACHE_DIR trỏ vào thư mục chung thì thư mục "wheels" ở đó là của người dùng.
func TestSharedPipFolder(t *testing.T) {
	w := newWorld(t)
	d, _ := w.onDrive()
	w.env.Vars["pip"] = d
	mine := []string{`wheels\noi-bo-1.0.whl`, `http\trang-web\index.html`, `http-v2\ghi-chu\a.txt`}
	for _, f := range mine {
		w.at(filepath.Join(d, f), 60)
	}
	cache := filepath.Join(d, `http-v2\a\b\c\abc`)
	w.at(cache, 60)
	w.clean(w.scan("pip"))
	w.has(cache, false)
	for _, f := range mine {
		w.has(filepath.Join(d, f), true)
	}
}

func TestRunningProjects(t *testing.T) {
	w := newWorld(t)
	d, proj := w.onDrive()
	at := map[string]osfs.Proc{
		"tuong-doi": {Name: "node.exe", Cmd: "node server.js", Dir: filepath.Join(d, "tuong-doi")},
		"gach-xuoi": {Name: "node.exe", Cmd: "node " + strings.ReplaceAll(filepath.Join(d, "gach-xuoi", "server.js"), `\`, "/"), Dir: `C:\`},
		"tu-ngoai":  {Name: "node.exe", Cmd: "node tu-ngoai/server.js", Dir: d},
		"nguoc-len": {Name: "node.exe", Cmd: `node ..\nguoc-len\server.js`, Dir: filepath.Join(d, "khac")},
	}
	var dirs []string
	for n, p := range at {
		dirs = append(dirs, proj(n))
		w.o.Procs = append(w.o.Procs, p)
	}
	idle := proj("bo-khong")
	res := w.scan("node-modules")
	if res.Count != 1 || res.Fresh != len(at) {
		t.Fatalf("%+v", res)
	}
	w.o.Procs = append(w.o.Procs, osfs.Proc{Name: "node.exe", Blind: true})
	if it := w.clean(res); it.Count != 0 || !strings.Contains(it.Reason, "Node.js") {
		t.Fatalf("%+v", it)
	}
	w.has(filepath.Join(idle, "node_modules"), true)
	for _, x := range dirs {
		w.has(filepath.Join(x, "node_modules"), true)
	}
}

// Quét xong người dùng mới quay lại làm dự án, hoặc bật máy chủ của nó.
func TestProjectPickedUpAfterScan(t *testing.T) {
	w := newWorld(t)
	_, proj := w.onDrive()
	edited, served, old := proj("vua-sua"), proj("vua-chay"), proj("cu")
	res := w.scan("node-modules")
	if res.Count != 3 {
		t.Fatalf("%+v", res)
	}
	os.WriteFile(filepath.Join(edited, "src", "moi.js"), nil, 0o644)
	w.o.Procs = []osfs.Proc{{Name: "node.exe", Cmd: "node .", Dir: served}}
	w.clean(res)
	w.has(filepath.Join(edited, "node_modules"), true)
	w.has(filepath.Join(served, "node_modules"), true)
	w.has(filepath.Join(old, "node_modules"), false)
}

// Kho nhiều dự án: xoá node_modules của dự án con không được làm dự án cha trông như vừa có người sửa.
func TestWorkspace(t *testing.T) {
	w := newWorld(t)
	_, proj := w.onDrive()
	root := proj("kho")
	child := proj(`kho\packages\a`)
	res := w.scan("node-modules")
	slices.SortFunc(res.Units, func(a, b scan.Unit) int { return len(b.Path) - len(a.Path) })
	if it := w.clean(res); it.Count != 2 {
		t.Fatalf("%+v", it)
	}
	w.has(filepath.Join(root, "node_modules"), false)
	w.has(filepath.Join(child, "node_modules"), false)
	w.has(filepath.Join(child, "src", "a.js"), true)
}

func TestPlacesProjectsAreNotLookedFor(t *testing.T) {
	w := newWorld(t)
	d, proj := w.onDrive()
	proj(`Apps\Foo\resources\app`)
	proj(`inetpub\wwwroot\api`)
	proj(`OneDrive - Cong ty\web`)
	proj(`Dropbox\web`)
	other := filepath.Join(filepath.Dir(w.env.Home), "nguoikhac", "Documents", "web")
	for _, f := range []string{"package.json", "yarn.lock", `node_modules\x\a.js`} {
		w.at(filepath.Join(other, f), 60)
	}
	if res := w.scan("node-modules"); res.Count != 0 {
		t.Fatalf("%+v", res)
	}
	r, _ := rules.ByID("node-modules")
	if err := w.o.Guard.Check(r, other, filepath.Join(other, "node_modules")); err != guard.ErrProtected {
		t.Fatal(err)
	}
	_ = d
}

// Thư mục Temp bị tráo thành junction đúng lúc sắp đổi tên.
func TestParentSwappedAtTheLastMoment(t *testing.T) {
	w := newWorld(t)
	a := w.put(temp+`app\a.txt`, 10)
	victim := w.put(`Documents\app\a.txt`, 10)
	res := w.scan("user-temp")
	tmp := filepath.Join(w.env.Local, "Temp")
	h := hooks(func() ([]osfs.Proc, error) { return nil, nil })
	h.Journal = func(Leftover) error {
		if err := os.Rename(tmp, tmp+"-that"); err != nil {
			t.Fatal(err)
		}
		junction(t, tmp, filepath.Join(w.env.Home, "Documents"))
		return nil
	}
	Run(context.Background(), w.o, []scan.Result{res}, h)
	w.has(victim, true)
	w.has(filepath.Join(tmp+"-that", "app", filepath.Base(a)), true)
}

func TestMovedTempIsNeverAutomatic(t *testing.T) {
	r, ok := rules.ByID("moved-temp")
	if !ok || r.Level != rules.Review {
		t.Fatal(r)
	}
	w := newWorld(t)
	d, _ := w.onDrive()
	w.env.Vars["outtemp"] = filepath.Join(d, "Temp")
	w.at(filepath.Join(d, "Temp", "cu", "a"), 10)
	if res := w.scan("moved-temp"); res.Count != 1 {
		t.Fatalf("%+v", res)
	}
	if res := w.scan("user-temp"); res.Count != 0 {
		t.Fatalf("%+v", res)
	}
}

// Windows phải thật sự cho biết "node -e ..." đang làm việc ở đâu.
func TestWorkingDirectoryOfNode(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("không có node")
	}
	dir := t.TempDir()
	cmd := exec.Command(node, "-e", "setTimeout(()=>{},20000)")
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	time.Sleep(300 * time.Millisecond)
	ps, err := osfs.Processes()
	if err != nil || !scan.Running(dir, ps, os.Getenv("USERPROFILE")) {
		t.Fatal("không thấy node đang chạy trong", dir, err)
	}
	if scan.Running(dir+"-khac", ps, os.Getenv("USERPROFILE")) {
		t.Fatal("nhận nhầm")
	}
}

func TestSteamGameName(t *testing.T) {
	w := newWorld(t)
	d, _ := w.onDrive()
	lib := filepath.Join(d, `SteamLibrary\steamapps`)
	w.at(filepath.Join(lib, `shadercache\570\a.foz`), 60)
	w.at(filepath.Join(lib, "appmanifest_570.acf"), 60)
	os.WriteFile(filepath.Join(lib, "appmanifest_570.acf"), []byte("\"AppState\"\n{\n\t\"appid\"\t\t\"570\"\n\t\"name\"\t\t\"Dota 2\"\n}"), 0o644)
	if res := w.scan("steam-shader"); res.Count != 1 || res.Units[0].Name != "Dota 2" {
		t.Fatalf("%+v", res.Units)
	}
}

// Đứng trong junction, hoặc đường dẫn có dấu cách: vẫn phải nhận ra máy chủ đang chạy.
func TestNodeThroughJunctionAndSpaces(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("không có node")
	}
	base := t.TempDir()
	real, _ := osfs.Real(base)
	proj := filepath.Join(real, "code", "web app")
	os.MkdirAll(filepath.Join(proj, "src"), 0o755)
	os.WriteFile(filepath.Join(proj, "src", "a.js"), []byte("setTimeout(()=>{},20000)"), 0o644)
	os.WriteFile(filepath.Join(real, "code", "package.json"), []byte(`{"workspaces":["*"]}`), 0o644)
	os.WriteFile(filepath.Join(real, "code", "serve.js"), []byte("setTimeout(()=>{},20000)"), 0o644)
	link := filepath.Join(real, "dev")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, filepath.Join(real, "code")).CombinedOutput(); err != nil {
		t.Fatal(string(out), err)
	}
	free := ""
	for _, l := range "ZYXWVUTSR" {
		if free = string(l) + ":"; !osfs.Exists(free + `\`) {
			break
		}
	}
	if out, err := exec.Command("subst", free, filepath.Join(real, "code")).CombinedOutput(); err != nil {
		t.Fatal(string(out), err)
	}
	defer exec.Command("subst", free, "/d").Run()
	for name, c := range map[string][2]string{
		"subst":                 {free + `\web app`, `src\a.js`},
		"junction":              {filepath.Join(link, "web app"), `src\a.js`},
		"dấu cách":              {real, `code\web app\src\a.js`},
		"cả hai":                {real, `dev/web app/src/a.js`},
		"gốc kho":               {link, `serve.js`},
		"bỏ đuôi":               {real, `code\web app\src\a`},
		"bỏ đuôi, junction":     {real, `dev\web app\src\a`},
		"bỏ đuôi, đường dẫn đủ": {real, link + `\web app\src\a`},
		"từ gốc ổ":              {real, proj[2:] + `\src\a.js`},
	} {
		cmd := exec.Command(node, c[1])
		cmd.Dir = c[0]
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
		ps, _ := osfs.Processes()
		seen := scan.Running(proj, ps, os.Getenv("USERPROFILE"))
		cmd.Process.Kill()
		cmd.Wait()
		if !seen {
			t.Errorf("%s: không thấy", name)
		}
	}
}

// Tiến trình vừa thoát không được bị coi là của tài khoản khác.
func TestShortLivedNodeIsNotBlind(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("không có node")
	}
	stop := time.Now().Add(3 * time.Second)
	done := make(chan struct{})
	for range 3 {
		go func() {
			for time.Now().Before(stop) {
				exec.Command(node, "-e", "0").Run()
			}
			done <- struct{}{}
		}()
	}
	blind, n := 0, 0
	for ; time.Now().Before(stop); n++ {
		ps, _ := osfs.Processes()
		if slices.ContainsFunc(ps, func(p osfs.Proc) bool { return p.Blind }) {
			blind++
		}
	}
	for range 3 {
		<-done
	}
	if blind > 0 {
		t.Errorf("mù %d trên %d lượt", blind, n)
	}
}

func TestSyncedFolders(t *testing.T) {
	w := newWorld(t)
	_, proj := w.onDrive()
	for _, n := range []string{"Dropbox (Cong ty)", "Cong ty Dropbox", "My Drive (a@b.c)", "Drive của tôi", "Box", "pCloudDrive"} {
		proj(n + `\web`)
	}
	if res := w.scan("node-modules"); res.Count != 0 {
		t.Fatalf("%+v", res.Units)
	}
}

// Thư mục cha bị tráo đúng trước lúc xoá một file lẻ.
func TestSingleFileMovedAway(t *testing.T) {
	w := newWorld(t)
	p := w.put("a\\x.log", 10)
	if err := removeFile(context.Background(), p, filepath.Join(w.env.Home, "b"), false); !errors.Is(err, guard.ErrLink) {
		t.Fatal(err)
	}
	w.has(p, true)
	parent, _ := osfs.Real(filepath.Dir(p))
	if err := removeFile(context.Background(), p, parent, false); err != nil {
		t.Fatal(err)
	}
	w.has(p, false)
}
