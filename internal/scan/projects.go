package scan

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"cleanall/internal/guard"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
)

const (
	projectDepth   = 9
	projectWorkers = 12
)

// Skip cho biết không cần vào một thư mục vì đó là của hệ thống, của phần mềm hay của dịch vụ đám mây.
func Skip(parent, name string) bool { return skipName(parent, strings.ToLower(name)) }

// noDescend là những nơi không ai đặt dự án của mình, mà lại có rất nhiều file.
var noDescend = map[string]bool{
	"node_modules": true, "appdata": true, "$recycle.bin": true, "windows": true, "windows.old": true, "system volume information": true,
	"program files": true, "program files (x86)": true, "programdata": true, "recovery": true, "steamapps": true, "windowsapps": true,
	"inetpub": true, "wpsystem": true, "xboxgames": true, "epic games": true, "scoop": true, "site-packages": true, "venv": true, "__pycache__": true, "vendor": true,
}

// synced là thư mục đồng bộ lên mạng: xoá ở đây là xoá trên mọi máy của người dùng.
var synced = []string{"onedrive", "dropbox", "google drive", "googledrive", "my drive", "iclouddrive", "icloud drive", "nextcloud", "synologydrive", "drive của tôi", "shared drives", "box", "box sync", "pclouddrive", "pcloud drive", "megasync", "yandex.disk", "seafile", "creative cloud files"}

func skipDir(parent, name string) bool {
	n := strings.ToLower(name)
	return strings.HasPrefix(n, ".") || skipName(parent, n)
}

func skipName(parent, n string) bool {
	return noDescend[n] || n == "app" && strings.EqualFold(filepath.Base(parent), "resources") || // phần ruột của ứng dụng Electron đã cài
		Synced(n)
}

// Synced đúng với tên của thư mục đồng bộ đám mây.
func Synced(name string) bool {
	n := strings.ToLower(name)
	return slices.ContainsFunc(synced, func(s string) bool {
		return n == s || strings.HasPrefix(n, s+" - ") || strings.HasPrefix(n, s+" (") || strings.HasSuffix(n, " "+s)
	})
}

type projects struct {
	cargo []string // thư mục target
	node  []string // thư mục dự án có node_modules cài lại được
}

// Veiled là hidden cho package khác.
func (o Options) Veiled(path string) bool { return o.hidden(path) }

// hidden đúng khi chỉ cần đọc path là macOS sẽ bật hộp xin quyền.
func (o Options) hidden(path string) bool {
	if !o.Hidden {
		return false
	}
	d := o.Env.DriveOf(path)
	return d == "" || !osfs.Same(d, o.Env.SystemDrive) ||
		slices.ContainsFunc(o.Env.Personal, func(p string) bool { return osfs.Same(p, path) || osfs.Within(p, path) }) ||
		osfs.Same(path, filepath.Join(o.Env.Home, ".Trash"))
}

// findProjects đi một lượt qua mọi ổ đang bật để tìm dự án Rust và JavaScript.
func findProjects(ctx context.Context, o Options) (out projects) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	users := filepath.Dir(o.Env.Home)
	var visit func(dir string, depth int, sem chan struct{})
	visit = func(dir string, depth int, sem chan struct{}) {
		if ctx.Err() != nil {
			return
		}
		es, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		has := func(name string) bool {
			return slices.ContainsFunc(es, func(e fs.DirEntry) bool { return e.Name() == name })
		}
		if has("CACHEDIR.TAG") && has(".rustc_info.json") {
			mu.Lock()
			out.cargo = append(out.cargo, dir)
			mu.Unlock()
			return
		}
		if has("node_modules") && has("package.json") && slices.ContainsFunc(rules.LockFiles, has) {
			mu.Lock()
			out.node = append(out.node, dir)
			mu.Unlock()
		}
		if depth == projectDepth {
			return
		}
		for _, e := range es {
			// Thư mục bắt đầu bằng dấu chấm là của công cụ: .git, .cargo, .vscode, .rustup.
			if !e.IsDir() || skipDir(dir, e.Name()) {
				continue
			}
			p := filepath.Join(dir, e.Name())
			if osfs.Same(dir, users) && users != filepath.Dir(users) && !osfs.Same(p, o.Env.Home) || osfs.Same(p, o.Env.Vars["library"]) || o.hidden(p) || !o.Env.On(p) || slices.ContainsFunc(o.Env.Drives, func(d string) bool { return osfs.Same(d, p) }) {
				continue
			}
			select {
			case sem <- struct{}{}:
				wg.Add(1)
				go func() { defer func() { <-sem; wg.Done() }(); visit(p, depth+1, sem) }()
			default: // đủ người làm rồi thì tự đi tiếp, để không sinh ra hàng trăm nghìn goroutine
				visit(p, depth+1, sem)
			}
		}
	}
	for _, d := range o.Env.Drives {
		if o.Env.Vars["library"] != "" && osfs.Same(d, o.Env.SystemDrive) {
			d = o.Env.Home // trên macOS, phần còn lại của ổ hệ thống không phải chỗ để dự án
		}
		if o.Env.On(d) && !o.hidden(d) {
			wg.Add(1)
			n := projectWorkers
			if osfs.Spinning(d) {
				n = 1
			}
			go func() { defer wg.Done(); visit(d, 0, make(chan struct{}, n)) }()
		}
	}
	wg.Wait()
	slices.Sort(out.cargo)
	slices.Sort(out.node)
	return
}

// nodeModules đề nghị node_modules của một dự án khi cả dự án lẫn thư viện đều đã lâu không ai đụng tới.
func (s *scanner) nodeModules(project string) {
	dir := filepath.Join(project, "node_modules")
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() || osfs.IsReparse(fi) || !guard.NodeUnit(dir) {
		return
	}
	if Running(project, s.o.Procs, s.o.Env.Home) || Touched(s.ctx, project, s.o.Now.Add(-s.age), true) {
		s.res.Fresh++
		return
	}
	s.tree(project, dir, "")
}

// workspace đúng khi dir là gốc khai báo nhiều dự án con. Chỉ có package.json thì chưa đủ: nhiều người lỡ có một cái ở thư mục cá nhân.
func workspace(dir string) bool {
	if osfs.Exists(filepath.Join(dir, "pnpm-workspace.yaml")) || osfs.Exists(filepath.Join(dir, "lerna.json")) {
		return true
	}
	b, _ := os.ReadFile(filepath.Join(dir, "package.json"))
	return bytes.Contains(b, []byte(`"workspaces"`))
}

// Running đúng khi máy chủ hay công cụ của chính dự án đang chạy. Nhìn cả thư mục làm việc, vì "node server.js" không nói nó ở đâu.
func Running(project string, ps []osfs.Proc, home string) bool {
	at := []string{project}
	if real, err := osfs.Real(project); err == nil && !osfs.Same(real, project) {
		at = append(at, real)
	}
	in := func(p string) bool {
		return p != "" && slices.ContainsFunc(at, func(x string) bool { return osfs.Same(x, p) || osfs.Within(x, p) })
	}
	for _, p := range ps {
		if in(p.Path) || in(p.Dir) || slices.ContainsFunc(p.Uses, in) {
			return true
		}
		// Chạy từ gốc của một kho nhiều dự án thì có thể đang dùng cả thư viện của dự án con. Thư mục cá nhân không tính, vì rất nhiều công cụ chạy từ đó.
		if slices.ContainsFunc(append([]string{p.Dir}, p.Uses...), func(d string) bool {
			return d != "" && !osfs.Same(d, home) && slices.ContainsFunc(at, func(x string) bool { return osfs.Within(d, x) }) && workspace(d)
		}) {
			return true
		}
		cmd := osfs.Fold(filepath.FromSlash(p.Cmd))
		if strings.Contains(cmd, osfs.Fold(project)+osfs.Sep) {
			return true
		}
		for _, a := range strings.Fields(cmd) {
			if a = strings.Trim(a, `"'`); p.Dir != "" && filepath.IsLocal(a) && in(filepath.Join(p.Dir, a)) || strings.HasPrefix(a, "..") && in(filepath.Join(p.Dir, a)) {
				return true
			}
		}
	}
	return false
}

// Touched đúng khi trong dự án, trừ node_modules, có gì mới hơn mốc since. Không đọc được cũng coi là có.
// Lúc sắp xoá thì chỉ xét file: xoá node_modules của dự án con vừa làm mới ngày của các thư mục cha.
func Touched(ctx context.Context, project string, since time.Time, dirs bool) bool {
	return filepath.WalkDir(project, func(p string, e fs.DirEntry, err error) error {
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			return err
		}
		if e.IsDir() && e.Name() == "node_modules" {
			return fs.SkipDir
		}
		fi, err := e.Info()
		if err == nil && (dirs || !e.IsDir()) && osfs.Newest(fi).After(since) {
			err = errTouched
		}
		return err
	}) != nil
}

var errTouched = errors.New("dự án vừa có thay đổi")
