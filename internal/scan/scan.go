// Package scan đo những gì các quy tắc tìm thấy. Package này chỉ đọc.
package scan

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"cleanall/internal/guard"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
)

// Unit là thứ nhỏ nhất được xoá: hoặc xoá trọn, hoặc giữ nguyên.
type Unit struct {
	Path   string    `json:"path"`
	Name   string    `json:"name"`  // tên dễ hiểu hơn tên file, nếu biết
	Label  string    `json:"label"` // đường dẫn gốc với mục Thùng rác, rỗng nếu trùng Path
	Bytes  int64     `json:"bytes"`
	Files  int       `json:"files"`
	Newest time.Time `json:"newest"`
	Dir    bool      `json:"dir"`
	Root   string    `json:"-"`
	Pair   string    `json:"-"` // file $I đi kèm $R
	Home   string    `json:"-"` // dự án chứa nó, với mục của trang Quét sâu
	Keep   string    `json:"-"` // bản giống hệt, hoặc bản mới hơn, phải còn trên máy
	Tool   string    `json:"-"` // mã của nó trong Docker hay Xcode
	Size   int64     `json:"-"` // cỡ ghi trên nhãn, khi file chiếm ít chỗ hơn thế
	Gone   *bool     `json:"-"` // được đặt thành true khi đã xoá, vì thứ của công cụ không có đường dẫn để xem lại
	Set    string    `json:"-"` // các file của cùng một bộ cài có chung giá trị này, phải đi cùng nhau
}

// Drive là ổ sẽ trống ra khi xoá đơn vị này, rỗng khi không ổ nào trống ra ngay.
func (u Unit) Drive(env osfs.Env) string {
	if u.Tool != "" && u.Tool != "log" {
		return u.Root
	}
	return env.DriveOf(u.Path)
}

type Result struct {
	RuleID      string           `json:"id"`
	Bytes       int64            `json:"bytes"`
	Count       int              `json:"count"`
	BlockedBy   string           `json:"blockedBy"`
	NeedsAdmin  bool             `json:"needsAdmin"`
	NeedsAccess bool             `json:"needsAccess"` // macOS chưa cho đọc vì thiếu Full Disk Access
	Partial     bool             `json:"partial"`     // có chỗ không đọc được
	Fresh       int              `json:"fresh"`       // số mục được giữ vì còn mới
	Kept        int              `json:"kept"`        // số mục được giữ vì người dùng loại trừ
	KeptBytes   int64            `json:"keptBytes"`
	Drives      map[string]int64 `json:"drives"` // dung lượng theo từng ổ
	Units       []Unit           `json:"-"`
}

// Tally tính lại các con số tổng từ danh sách đơn vị.
func (r *Result) Tally(env osfs.Env) {
	r.Count, r.Bytes, r.Drives = len(r.Units), 0, map[string]int64{}
	for _, u := range r.Units {
		r.Bytes += u.Bytes
		r.Drives[env.DriveOf(u.Path)] += u.Bytes
	}
}

type Options struct {
	Env      osfs.Env
	Guard    *guard.Guard
	TempAge  time.Duration
	Procs    []osfs.Proc
	Elevated bool
	SID      string // chủ của Thùng rác được phép đụng tới
	Now      time.Time
	Trash    bool // file rời đi vào Thùng rác thay vì xoá hẳn
	Hidden   bool // macOS chưa cấp Full Disk Access: không chạm vào vùng cá nhân và ổ ngoài, để không bật hộp xin quyền
	projects func() projects
}

// Age là ngưỡng tuổi thật của quy tắc sau khi áp cài đặt người dùng.
func (o Options) Age(r rules.Rule) time.Duration {
	if r.UserAge {
		return o.TempAge
	}
	return r.MinAge
}

// Run quét song song và gọi emit cho từng quy tắc khi xong. emit được gọi tuần tự.
func Run(ctx context.Context, o Options, rs []rules.Rule, emit func(Result)) error {
	o.projects = sync.OnceValue(func() projects { return findProjects(ctx, o) })
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, min(6, runtime.NumCPU()))
	for _, r := range rs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			res := One(ctx, o, r)
			if ctx.Err() != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			emit(res)
		}()
	}
	wg.Wait()
	return ctx.Err()
}

type scanner struct {
	ctx context.Context
	o   Options
	r   rules.Rule
	age time.Duration
	res Result

	links map[osfs.FileID]uint32
}

func One(ctx context.Context, o Options, r rules.Rule) Result {
	if o.projects == nil {
		o.projects = sync.OnceValue(func() projects { return findProjects(ctx, o) })
	}
	s := &scanner{ctx: ctx, o: o, r: r, age: o.Age(r), res: Result{RuleID: r.ID}}
	s.res.BlockedBy = r.Blocked(o.Procs)
	s.res.NeedsAdmin = r.Admin && !o.Elevated
	switch r.Mode {
	case rules.Children:
		for _, root := range s.roots() {
			s.children(root)
		}
	case rules.Dir:
		for _, d := range s.roots() {
			s.tree(filepath.Dir(d), d, "")
		}
	case rules.Files:
		for _, root := range s.roots() {
			s.files(root)
		}
	case rules.Recycle:
		for _, root := range s.roots() {
			s.recycle(root)
		}
	case rules.OldVersions:
		for _, root := range s.roots() {
			s.oldVersions(root)
		}
	case rules.Cargo:
		for _, t := range o.projects().cargo {
			s.cargoTarget(t, t, 0)
		}
	case rules.NodeModules:
		for _, d := range o.projects().node {
			s.nodeModules(d)
		}
	}
	if o.Hidden && r.Mode == rules.Recycle {
		s.res.NeedsAccess = true
	}
	sort.Slice(s.res.Units, func(i, j int) bool { return s.res.Units[i].Bytes > s.res.Units[j].Bytes })
	s.res.Tally(o.Env)
	return s.res
}

// roots phân giải mẫu thành thư mục có thật, không phải liên kết, bỏ trùng và bỏ gốc lồng nhau.
func (s *scanner) roots() []string {
	var all []string
	seen := map[string]bool{}
	for _, p := range s.r.Paths {
		for _, d := range s.o.Env.Find(p) {
			if !s.o.Env.On(d) || s.o.hidden(d) {
				continue
			}
			fi, err := os.Lstat(d)
			if err != nil || !fi.IsDir() || osfs.IsReparse(fi) {
				continue
			}
			if k := strings.ToLower(d); !seen[k] {
				seen[k] = true
				all = append(all, d)
			}
		}
	}
	var out []string
next:
	for _, d := range all {
		for up := filepath.Dir(d); up != filepath.Dir(up); up = filepath.Dir(up) {
			if seen[strings.ToLower(up)] {
				continue next
			}
		}
		out = append(out, d)
	}
	return out
}

func (s *scanner) read(dir string) []fs.DirEntry {
	es, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		s.res.Partial = true
	}
	return es
}

func (s *scanner) skip(name string) bool {
	return len(s.r.Skip) > 0 && matchAny(s.r.Skip, name)
}

func (s *scanner) children(root string) {
	for _, e := range s.read(root) {
		if s.ctx.Err() != nil {
			return
		}
		if s.skip(e.Name()) {
			continue
		}
		s.tree(root, filepath.Join(root, e.Name()), "")
	}
}

// tree xét path (file hoặc thư mục) như một đơn vị.
func (s *scanner) tree(root, path, label string) {
	u, ok, err := Look(s.ctx, s.r, path)
	if err != nil {
		return
	}
	if !ok { // không đọc hết thì không biết bên trong có gì mới, nên không đề nghị xoá
		s.res.Partial = true
		return
	}
	u.Root, u.Label = root, label
	s.add(u)
}

func (s *scanner) add(u Unit) {
	if s.age > 0 && s.o.Now.Sub(u.Newest) < s.age {
		s.res.Fresh++
		return
	}
	s.put(u)
}

// put nhận một đơn vị đã đạt điều kiện tuổi.
func (s *scanner) put(u Unit) {
	switch err := s.o.Guard.Check(s.r, u.Root, u.Path); {
	case err == guard.ErrExcluded:
		s.res.Kept++
		s.res.KeptBytes += u.Bytes
	case err == nil:
		if s.r.Linked || s.r.Project() {
			if s.links == nil {
				s.links = map[osfs.FileID]uint32{}
			}
			u.Bytes = Freed(s.ctx, u.Path, s.links)
		}
		u.Name = friendly(s.r.ID, u)
		s.res.Units = append(s.res.Units, u)
	}
}

var acfName = regexp.MustCompile(`"name"\s+"([^"]+)"`)

// friendly: thư mục của Steam chỉ có mã game, còn bộ cài nào cũng tên installer.exe.
func friendly(rule string, u Unit) string {
	switch rule {
	case "steam-shader":
		b, _ := os.ReadFile(filepath.Join(filepath.Dir(u.Root), "appmanifest_"+filepath.Base(u.Path)+".acf"))
		if m := acfName.FindSubmatch(b); m != nil {
			return string(m[1])
		}
	case "installers":
		if rel, err := filepath.Rel(filepath.Dir(u.Root), u.Path); err == nil {
			return rel
		}
	}
	return ""
}

// Look đo một đơn vị theo cách của quy tắc. Lúc quét và lúc sắp xoá phải nhìn bằng cùng một mắt.
func Look(ctx context.Context, r rules.Rule, path string) (Unit, bool, error) {
	u, ok, err := Measure(ctx, path)
	if err != nil || r.Mode != rules.Children && r.Mode != rules.NodeModules {
		return u, ok, err
	}
	t, err := osfs.ChangeTime(path)
	if err != nil {
		return u, false, nil
	}
	if t.After(u.Newest) {
		u.Newest = t
	}
	return u, ok, nil
}

// Measure đo một cây. ok=false khi có phần không đọc được. Liên kết bên trong không được đi theo.
func Measure(ctx context.Context, path string) (u Unit, ok bool, err error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return u, false, err
	}
	u = Unit{Path: path, Newest: osfs.Newest(fi), Dir: fi.IsDir()}
	if osfs.IsReparse(fi) || osfs.IsSpecial(fi) {
		return u, false, nil
	}
	if !fi.IsDir() {
		u.Bytes, u.Files = fi.Size(), 1
		return u, true, nil
	}
	ok = true
	vol := osfs.Volume(fi)
	err = filepath.WalkDir(path, func(p string, e fs.DirEntry, werr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if werr != nil {
			ok = false
			if e != nil && e.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		fi, err := e.Info()
		if err != nil {
			ok = false
			return nil
		}
		if t := osfs.Newest(fi); t.After(u.Newest) {
			u.Newest = t
		}
		if p != path && osfs.OddName(e.Name()) {
			ok = false // tên như "nul" hay "x." thì các hàm xoá thường hiểu sang file khác
		}
		if osfs.IsSpecial(fi) {
			ok = false // ví dụ socket của ứng dụng đang chạy, không có cách nào biết còn ai dùng
		}
		if osfs.IsReparse(fi) {
			if e.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if osfs.Volume(fi) != vol {
			ok = false // có ổ khác gắn vào bên trong
			return fs.SkipDir
		}
		if !fi.IsDir() {
			u.Bytes += fi.Size()
			u.Files++
		}
		return nil
	})
	return u, ok, err
}

func (s *scanner) files(root string) {
	_ = filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if s.ctx.Err() != nil {
			return s.ctx.Err()
		}
		if err != nil {
			s.res.Partial = true
			if e != nil && e.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		fi, err := e.Info()
		if err != nil {
			return nil
		}
		if osfs.IsReparse(fi) {
			if e.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if fi.IsDir() || !matchAny(s.r.Glob, e.Name()) {
			return nil
		}
		if s.r.Accept != nil {
			if rel, err := filepath.Rel(root, p); err != nil || !s.r.Accept(root, strings.ToLower(rel)) {
				return nil
			}
		}
		s.add(Unit{Path: p, Root: root, Bytes: fi.Size(), Files: 1, Newest: osfs.Newest(fi)})
		return nil
	})
}

func matchAny(globs []string, name string) bool {
	if len(globs) == 0 {
		return true
	}
	for _, g := range globs {
		if ok, _ := filepath.Match(strings.ToLower(g), strings.ToLower(name)); ok {
			return true
		}
	}
	return false
}

func (s *scanner) oldVersions(root string) {
	type ver struct {
		path string
		n    []int
	}
	var vs []ver
	for _, e := range s.read(root) {
		if m := s.r.Version.FindStringSubmatch(e.Name()); m != nil && e.IsDir() {
			vs = append(vs, ver{filepath.Join(root, e.Name()), ParseVersion(m[1])})
		}
	}
	if len(vs) < 2 {
		return
	}
	sort.Slice(vs, func(i, j int) bool { return CompareVersion(vs[i].n, vs[j].n) > 0 })
	// Bản mới nhất vừa về thì ứng dụng có thể chưa chuyển sang; chờ thêm.
	if fi, err := os.Stat(vs[0].path); err != nil || s.o.Now.Sub(osfs.Newest(fi)) < s.age {
		s.res.Fresh += len(vs) - 1
		return
	}
	// Bản cập nhật hỏng để lại thư mục mới nhất rỗng hoặc thiếu file; khi đó bản cũ là bản duy nhất chạy được.
	var biggest int64
	for _, v := range vs[1:] {
		biggest = max(biggest, mainExe(v.path))
	}
	if m := mainExe(vs[0].path); m == 0 || m < biggest/2 {
		s.res.Partial = true
		return
	}
next:
	for _, v := range vs[1:] {
		for _, p := range s.o.Procs {
			if osfs.Within(v.path, p.Path) {
				continue next
			}
		}
		// Tuổi của chính bản cũ không quan trọng: ứng dụng vẫn ghi log vào đó trước khi chuyển.
		u, ok, err := Measure(s.ctx, v.path)
		if err != nil || !ok {
			s.res.Partial = true
			continue
		}
		u.Root = root
		s.put(u)
	}
}

// mainExe là cỡ file .exe lớn nhất nằm ngay trong thư mục phiên bản, 0 nếu không có.
func mainExe(dir string) (n int64) {
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		if fi, err := e.Info(); err == nil && fi.Mode().IsRegular() && strings.EqualFold(filepath.Ext(e.Name()), ".exe") {
			n = max(n, fi.Size())
		}
	}
	return
}

func ParseVersion(s string) (out []int) {
	for _, p := range strings.Split(s, ".") {
		n, _ := strconv.Atoi(p)
		out = append(out, n)
	}
	return
}

func CompareVersion(a, b []int) int {
	for i := 0; i < max(len(a), len(b)); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x - y
		}
	}
	return 0
}

func (s *scanner) cargoTarget(target, dir string, depth int) {
	if depth > 3 {
		return
	}
	if depth > 0 && guard.CargoProfile(dir) {
		var parts []Unit
		var newest time.Time
		for _, n := range rules.CargoParts {
			u, ok, err := Measure(s.ctx, filepath.Join(dir, n))
			if err != nil {
				continue
			}
			if !ok {
				s.res.Partial = true
				return
			}
			if u.Newest.After(newest) {
				newest = u.Newest
			}
			u.Root = target
			parts = append(parts, u)
		}
		if s.o.Now.Sub(newest) < s.age {
			s.res.Fresh++
			return
		}
		for _, u := range parts {
			s.put(u)
		}
		return
	}
	for _, e := range s.read(dir) {
		if e.IsDir() {
			s.cargoTarget(target, filepath.Join(dir, e.Name()), depth+1)
		}
	}
}

// Freed tính dung lượng thật sự lấy lại: file hardlink chỉ được tính khi mọi liên kết đều nằm trong phần sẽ xoá.
func Freed(ctx context.Context, root string, links map[osfs.FileID]uint32) (n int64) {
	_ = filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || e.IsDir() {
			return nil
		}
		fi, err := e.Info()
		if err != nil {
			return nil
		}
		size := min(fi.Size(), osfs.OnDisk(p, fi)) // ổ của máy ảo là file thưa
		id, c, err := osfs.Links(p)
		if err != nil || c <= 1 {
			n += size
			return nil
		}
		links[id]++
		if links[id] == c {
			n += size
		}
		return nil
	})
	return
}
