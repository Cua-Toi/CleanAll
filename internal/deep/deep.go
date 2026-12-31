// Package deep đi hết các ổ đĩa để tìm những thứ nằm ngoài các vị trí cache đã biết: bản build, bộ cài, file trùng, file để quên.
// Package này chỉ đọc.
package deep

import (
	"cmp"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"cleanall/internal/guard"
	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
	"cleanall/internal/scan"
	"cleanall/internal/tools"
)

const walkers = 16

// Item là một dòng ở trang Quét sâu. Có thể gồm nhiều đơn vị xoá, như các thư mục trung gian của một dự án Rust.
type Item struct {
	ID      string           `json:"id"` // quy tắc và đường dẫn của đơn vị đầu tiên
	Rule    string           `json:"rule"`
	Kind    string           `json:"kind"`
	Name    string           `json:"name"`
	Path    string           `json:"path"` // nơi mở ra khi bấm Mở vị trí
	Bytes   int64            `json:"bytes"`
	Files   int              `json:"files"`
	Count   int              `json:"count"` // số đơn vị
	Newest  time.Time        `json:"newest"`
	Dir     bool             `json:"dir"`
	Drives  map[string]int64 `json:"drives"`
	Newer   string           `json:"newer"`   // có bản này mới hơn nằm cạnh
	NewerAt string           `json:"-"`       // đường dẫn của bản mới hơn đó
	Where   string           `json:"where"`   // nơi zip đã được giải nén ra
	Group   string           `json:"group"`   // các file trùng nhau có chung mã này
	Keep    bool             `json:"keep"`    // bản nên giữ trong nhóm trùng
	Pick    bool             `json:"pick"`    // có lý do chắc chắn là thừa, nút chọn nhanh sẽ chọn
	Backup  bool             `json:"backup"`  // nằm trong thư mục sao lưu
	Locked  bool             `json:"locked"`  // nằm trong thư mục luôn giữ lại, chỉ hiện để biết bản nào được giữ
	Note    string           `json:"note"`    // vì sao có mặt, với thứ của công cụ
	Needs   []string         `json:"needs"`   // ID của các dòng phải xoá cùng
	Blocked string           `json:"blocked"` // ứng dụng đang mở
	Inside  string           `json:"inside"`  // ID của thư mục sao lưu chứa nó: không dọn cả hai
	Loose   bool             `json:"loose"`   // gom các file nhỏ nằm lẻ trong Path, chứ không phải cả thư mục đó
	Units   []scan.Unit      `json:"-"`
}

type Progress struct {
	Files, Bytes atomic.Int64
	Total, Read  atomic.Int64 // phần so nội dung
	Comparing    atomic.Bool
}

type Report struct {
	Items  []Item
	Part   bool // bị dừng giữa chừng
	Denied int64
	Notes  []string // phần chưa xem được và vì sao
}

// place là những gì đã biết về nơi đang đứng, truyền từ thư mục cha xuống.
type place struct {
	drive   string
	project string // thư mục dự án gần nhất
	app     bool   // trong một phần mềm đã cài
	tool    bool   // trong thư mục của công cụ, tên bắt đầu bằng dấu chấm
	tree    bool   // trong một git worktree
	cargo   bool   // trong target của Cargo
	inner   bool   // trong .vs, .turbo hay .terraform của một dự án
	owner   string // thư mục bắt đầu bằng dấu chấm chứa nơi này, trừ khi chính nó mang tên sao lưu
	part    string // bản sao lưu chứa nơi này, khi có phần phải giữ lại nên không liệt kê trọn được
	vault   bool   // trong một thư mục mang tên sao lưu
	whole   bool   // trong một thư mục đã được liệt kê trọn vẹn là một bản sao lưu
}

type finder struct {
	ctx   context.Context
	o     scan.Options
	p     *Progress
	users string
	plain []string // nơi chung như ổ đĩa, thư mục nhà, Tải xuống: không bao giờ tự nó là một dự án hay phần mềm

	mu     sync.Mutex
	builds map[string]*Item // theo quy tắc và dự án
	items  []Item
	zips   []scan.Unit
	pool   []scan.Unit // có thể trùng nhau
	big    []scan.Unit
	saves  []Item // file có dấu hiệu là bản sao lưu
	denied int64
	notes  []string
}

// stores là kho của các công cụ. Bên trong toàn là thứ chúng tự quản lý.
var stores = map[string]bool{".git": true, ".hg": true, ".svn": true, ".cargo": true, ".rustup": true, ".vscode": true, ".vscode-server": true, ".cursor": true, ".cursor-server": true,
	".antigravity": true, ".windsurf": true, ".nuget": true, ".dotnet": true, ".gradle": true, ".m2": true, ".npm": true, ".pnpm-store": true, ".yarn": true, ".bun": true, ".deno": true,
	".ssh": true, ".gnupg": true, ".aws": true, ".azure": true, ".kube": true, ".docker": true, ".android": true, ".ollama": true, ".lmstudio": true, ".conda": true, ".pyenv": true, ".nvm": true,
	".trash": true, ".trashes": true, ".spotlight-v100": true, ".fseventsd": true, ".documentrevisions-v100": true, ".temporaryitems": true, ".venv": true, ".tox": true,
	"filehistory": true, "windowsimagebackup": true, "backups.backupdb": true} // bản sao lưu do hệ điều hành quản lý

var inners = map[string]bool{".vs": true, ".turbo": true, ".terraform": true}

// bundles là các thư mục mà hệ điều hành coi như một file.
var bundles = []string{".app", ".framework", ".bundle", ".plugin", ".photoslibrary", ".musiclibrary", ".tvlibrary", ".imovielibrary", ".theater", ".aplibrary", ".photolibrary", ".lrdata", ".lrlibrary", ".dvdmedia", ".vmwarevm", ".pvm", ".utm", ".download", ".fcpbundle", ".logicx", ".band", ".sparsebundle", ".xcodeproj", ".xcworkspace", ".xcarchive"}

var projectFiles = []string{".git", "package.json", "cargo.toml", "go.mod", "pyproject.toml", "requirements.txt", "pom.xml", "build.gradle", "build.gradle.kts", "pubspec.yaml", "composer.json", "cmakelists.txt", "gemfile", "manifest.json"}

var backups = []string{"backup", "sao lưu", "sao luu", "saoluu"}

// Run tìm trên mọi ổ đang bật. Bị dừng giữa chừng thì vẫn trả về những gì đã chắc chắn.
func Run(ctx context.Context, o scan.Options, p *Progress) Report {
	f := &finder{ctx: ctx, o: o, p: p, users: filepath.Dir(o.Env.Home), builds: map[string]*Item{}}
	f.plain = append(slices.Clone(o.Env.Drives), o.Env.Home, f.users)
	f.plain = append(f.plain, o.Env.Personal...)
	var wg sync.WaitGroup
	var things []tools.Thing
	var notes []string
	if o.Env.On(o.Env.Home) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			things, notes = tools.Find(ctx, o.Env, o.Now)
		}()
		f.android()
		f.phones()
	}
	for _, d := range o.Env.Drives {
		if !o.Env.On(d) || o.Veiled(d) {
			continue
		}
		start := filepath.Clean(d)
		if o.Env.Vars["library"] != "" && osfs.Same(d, o.Env.SystemDrive) {
			start = o.Env.Home // phần còn lại của ổ hệ thống trên macOS là của hệ điều hành
		}
		n := walkers
		if osfs.Spinning(d) {
			n = 1
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem := make(chan struct{}, n)
			var sub sync.WaitGroup
			f.visit(start, place{drive: start}, sem, &sub)
			sub.Wait()
		}()
	}
	wg.Wait()
	f.measure()
	f.settle()
	f.toolbox(things)
	f.unzip()
	f.twins()
	f.backups()
	f.old()
	for i := range f.items {
		it := &f.items[i]
		if r, ok := rules.ByID(it.Rule); ok {
			it.Kind = r.Kind
			if app := r.Blocked(o.Procs); it.Blocked == "" && app != "" {
				it.Blocked = i18n.T("{app} đang mở", "app", i18n.T(app))
			}
		}
		if it.ID == "" {
			it.ID = it.Rule + "|" + it.Path
			if it.Dir {
				it.ID = it.Rule + "|" + it.Units[0].Path
			}
		}
		it.Count, it.Drives = len(it.Units), map[string]int64{}
		for i, u := range it.Units {
			if u.Tool != "" {
				it.Units[i].Gone = new(bool)
			}
			if d := u.Drive(o.Env); d != "" {
				it.Drives[d] += u.Bytes
			}
		}
	}
	nest(f.items)
	slices.SortStableFunc(f.items, func(a, b Item) int { return cmp.Compare(b.Bytes, a.Bytes) })
	if f.items == nil {
		f.items = []Item{}
	}
	return Report{Items: f.items, Part: ctx.Err() != nil, Denied: f.denied, Notes: append(f.notes, notes...)}
}

func (f *finder) isPlain(dir string) bool {
	return slices.ContainsFunc(f.plain, func(p string) bool { return osfs.Same(p, dir) })
}

func (f *finder) visit(dir string, at place, sem chan struct{}, wg *sync.WaitGroup) {
	if f.ctx.Err() != nil {
		return
	}
	es, err := os.ReadDir(dir)
	if err != nil {
		f.mu.Lock()
		f.denied++
		f.mu.Unlock()
		return
	}
	has := map[string]bool{}
	exe, setup, dll, unins, data := 0, 0, 0, false, false
	for _, e := range es {
		n := strings.ToLower(e.Name())
		has[n] = true
		switch filepath.Ext(n) {
		case ".exe":
			exe++
			if setupName.MatchString(n) {
				setup++
			}
			unins = unins || strings.HasPrefix(n, "unins")
		case ".dll":
			dll++
		}
		data = data || e.IsDir() && strings.HasSuffix(n, "_data") // game Unity
	}
	if !f.isPlain(dir) {
		at.app = at.app || unins || has["local state"] || has[".build.info"] || has["preferences"] && has["history"] || exe > 0 && (data || has["engine"]) ||
			!isDownloads(dir) && (dll > 1 && (exe > setup || exe > 0 && dll > exe) || dll == 1 && exe > setup && exe <= 3)
		if slices.ContainsFunc(projectFiles, func(n string) bool { return has[n] }) || slices.ContainsFunc(es, func(e fs.DirEntry) bool {
			x := strings.ToLower(filepath.Ext(e.Name()))
			return x == ".sln" || x == ".csproj" || x == ".uproject" || x == ".xcodeproj"
		}) {
			at.project = dir
		}
		if has[".git"] {
			fi, err := os.Lstat(filepath.Join(dir, ".git"))
			at.tree = err == nil && fi.Mode().IsRegular()
		}
	}
	if !at.cargo && has["cachedir.tag"] && has[".rustc_info.json"] {
		at.cargo = true
		project := filepath.Dir(dir)
		if f.isPlain(project) { // target dùng chung đặt ngay gốc ổ: chương trình nào chạy từ ổ đó cũng không phải là của nó
			project = dir
		}
		for _, p := range cargoParts(dir) {
			f.build("d-rust", project, dir, p, at)
		}
	}
	if at.vault && !at.whole && exe > setup && !ownVault.MatchString(filepath.Base(dir)) { // có thể là một phần mềm sao lưu
		at.vault = false
	}
	if f.flat(dir, es, at) {
		at.whole = true
		f.build("d-backup", dir, dir, dir, at)
	}
	files := f.sift(dir, es, at)
	f.p.Files.Add(files)
	for _, e := range es {
		if !e.IsDir() {
			continue
		}
		name := strings.ToLower(e.Name())
		p := filepath.Join(dir, e.Name())
		fi, err := e.Info()
		if err != nil || osfs.IsReparse(fi) || osfs.OddName(e.Name()) || at.cargo && slices.Contains(rules.CargoParts, e.Name()) {
			continue
		}
		if !f.o.Env.On(p) || f.o.Veiled(p) || slices.ContainsFunc(f.o.Env.Drives, func(d string) bool { return osfs.Same(d, p) }) ||
			osfs.Same(dir, f.users) && f.users != filepath.Dir(f.users) && !osfs.Same(p, f.o.Env.Home) || osfs.Same(p, f.o.Env.Vars["library"]) {
			continue
		}
		if r, project := artifact(p); r != "" {
			if (!at.tool || at.tree || at.inner) && !f.isPlain(project) {
				f.build(r, project, p, p, at)
			}
			continue
		}
		next := at
		if strings.HasPrefix(name, ".") {
			next.tool, next.inner = true, inners[name] && (!at.tool || at.tree)
		}
		next.vault = at.vault || isVault(e.Name())
		source := origin(name)
		if strings.HasPrefix(name, ".") && next.owner == "" && (!next.vault || !at.vault && has[source]) { // .app-backups cạnh .app là do công cụ đó tạo ra
			next.owner = e.Name()
		}
		if f.snapshot(dir, name, p, at, has[source] && !strings.HasSuffix(name, "s")) {
			if next.vault = true; f.allowed("d-backup", []scan.Unit{{Path: p, Root: at.drive}}) { // có phần phải giữ lại thì xét từng thứ bên trong
				next.whole = true
				f.build("d-backup", p, p, p, at)
			} else {
				next.part = e.Name()
			}
		}
		if stores[name] || strings.HasPrefix(name, "$") || strings.HasPrefix(name, ".cleanall-") || scan.Skip(dir, name) || slices.Contains(bundles, filepath.Ext(name)) ||
			name == "mod" && strings.EqualFold(filepath.Base(dir), "pkg") { // kho thư viện của Go
			continue
		}
		select {
		case sem <- struct{}{}:
			wg.Add(1)
			go func() { defer func() { <-sem; wg.Done() }(); f.visit(p, next, sem, wg) }()
		default: // đủ người làm rồi thì tự đi tiếp, để không sinh ra hàng trăm nghìn goroutine
			f.visit(p, next, sem, wg)
		}
	}
}

func (f *finder) build(rule, project, path, unit string, at place) {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := rule + "|" + osfs.Fold(project)
	if f.builds[k] == nil {
		f.builds[k] = &Item{Rule: rule, Name: filepath.Base(project), Path: path, Dir: true}
		if rule == "d-backup" {
			f.builds[k].Note = ownerNote(at)
		}
	}
	f.builds[k].Units = append(f.builds[k].Units, scan.Unit{Path: unit, Root: at.drive, Home: project, Dir: true})
}

// sift xét các file nằm ngay trong dir.
func (f *finder) sift(dir string, es []fs.DirEntry, at place) (n int64) {
	type setup struct {
		item Item
		rel  release
	}
	names := map[string]bool{}
	for _, e := range es {
		names[strings.ToLower(e.Name())] = true
	}
	database, output := hasDatabase(names) || strings.EqualFold(filepath.Base(dir), "onlinelog"), inOutput(at.project, dir)
	var setups, packs []setup
	var bins []scan.Unit
	var zips, pool, big []scan.Unit
	var items, saves []Item
	var crumbs []scan.Unit
	for _, e := range es {
		if e.IsDir() {
			continue
		}
		n++
		fi, err := e.Info()
		if err != nil || !fi.Mode().IsRegular() || osfs.IsReparse(fi) || osfs.IsSpecial(fi) || osfs.OddName(e.Name()) {
			continue
		}
		f.p.Bytes.Add(fi.Size())
		if at.small() && fi.Size() < rules.DeepSave && !osfs.Remote(fi) && !innerExe.MatchString(e.Name()) {
			crumbs = append(crumbs, scan.Unit{Path: filepath.Join(dir, e.Name()), Bytes: fi.Size(), Files: 1, Newest: osfs.Newest(fi), Root: at.drive})
		}
		if fi.Size() < rules.DeepMin || at.app || osfs.Remote(fi) {
			continue
		}
		name := strings.ToLower(e.Name())
		if strings.HasSuffix(name, ".sys") { // bộ nhớ ảo và file ngủ đông của Windows
			continue
		}
		ext := filepath.Ext(name)
		u := scan.Unit{Path: filepath.Join(dir, e.Name()), Bytes: fi.Size(), Files: 1, Newest: osfs.Newest(fi), Root: at.drive, Home: at.project}
		age := f.o.Now.Sub(u.Newest)
		save := u.Bytes >= rules.DeepSave && !at.whole && !at.cargo && isBackup(name, ext, at)
		one := func(rule string) Item {
			return Item{Rule: rule, Name: e.Name(), Path: u.Path, Bytes: u.Bytes, Files: 1, Newest: u.Newest, Units: []scan.Unit{u}}
		}
		if logName.MatchString(name) {
			dump := ext == ".dmp" || ext == ".mdmp"
			if u.Bytes >= rules.DeepLog && age > rules.DeepRest && !database && !journal.MatchString(name) && (!dump || isDump(u.Path)) {
				items = append(items, one("d-log"))
			}
			continue
		}
		if save && !slices.Contains(partials, ext) { // nhóm nào khác nhận file này thì nó ở lại nhóm đó
			it := one("d-backup")
			it.Note = ownerNote(at)
			saves = append(saves, it)
		}
		if at.tool {
			continue
		}
		switch {
		case slices.Contains(partials, ext):
			if age > rules.DeepRest {
				items = append(items, one("d-part"))
			}
			continue
		case isPackage(u.Path, ext) || ext == ".exe" && isSetup(u.Path):
			r := release{}
			if output || ext != ".iso" && ext != ".dmg" { // ảnh đĩa có thể là dữ liệu của người dùng
				r, _ = releaseOf(name, ext == ".exe" || ext == ".msi")
			}
			setups = append(setups, setup{one("d-setup"), r})
			continue
		case slices.Contains(archives, ext) && at.project != "":
			if r, ok := releaseOf(name, false); ok && output {
				packs = append(packs, setup{one("d-old"), r})
			}
			continue
		}
		if at.cargo {
			continue
		}
		if ext == ".bin" && parts.MatchString(name) {
			bins = append(bins, u)
			continue
		}
		if ext == ".zip" {
			zips = append(zips, u)
			continue
		}
		if at.project == "" && !slices.Contains(pieces, ext) {
			pool = append(pool, u)
		}
		big = append(big, u)
	}
	// Bộ cài lớn của Inno Setup chia dữ liệu ra App-1.bin, App-2.bin. Chỉ xoá file .exe thì phần nặng nhất còn nằm lại.
next:
	for _, b := range bins {
		stem := strings.ToLower(parts.FindStringSubmatch(filepath.Base(b.Path))[1])
		for i := range setups {
			it := &setups[i].item
			if strings.ToLower(strings.TrimSuffix(it.Name, filepath.Ext(it.Name))) == stem {
				it.Units = slices.Insert(it.Units, len(it.Units)-1, b) // file .exe đi sau cùng, dừng giữa chừng thì lần sau vẫn nhận ra phần còn lại
				it.Bytes += b.Bytes
				it.Files++
				if b.Newest.After(it.Newest) {
					it.Newest = b.Newest
				}
				continue next
			}
		}
		if at.project == "" {
			pool = append(pool, b)
		}
		big = append(big, b)
	}
	for _, list := range [][]setup{setups, packs} {
		best := map[string]setup{}
		for _, s := range list {
			if b, ok := best[s.rel.key]; s.rel.key != "" && (!ok || scan.CompareVersion(s.rel.n, b.rel.n) > 0) {
				best[s.rel.key] = s
			}
		}
		for _, s := range list {
			if b := best[s.rel.key]; s.rel.key != "" && scan.CompareVersion(b.rel.n, s.rel.n) > 0 {
				s.item.Newer, s.item.NewerAt = b.rel.raw, b.item.Path
				s.item.Pick = s.item.Rule == "d-setup" || len(s.rel.n) > 2 // 2.1 và 2.4 có thể là phiên bản của thứ khác, nên chỉ liệt kê
			} else if s.item.Rule == "d-old" { // bản mới nhất thì không phải bản cũ
				continue
			} else if s.item.Bytes < rules.DeepSet {
				continue
			}
			items = append(items, s.item)
		}
	}
	for _, it := range items {
		if len(it.Units) > 1 {
			for i := range it.Units {
				it.Units[i].Set = it.Path
			}
		}
	}
	if len(crumbs) > 0 {
		saves = append(saves, Item{ID: "d-backup|" + filepath.Join(dir, "*"), Rule: "d-backup", Name: i18n.T("Các file nhỏ trong {dir}", "dir", filepath.Base(dir)), Path: dir, Loose: true, Note: ownerNote(at), Units: crumbs})
	}
	items = slices.DeleteFunc(items, func(it Item) bool { return !f.allowed(it.Rule, it.Units) })
	f.mu.Lock()
	defer f.mu.Unlock()
	f.items = append(f.items, items...)
	f.saves = append(f.saves, saves...)
	f.zips = append(f.zips, zips...)
	f.pool = append(f.pool, pool...)
	f.big = append(f.big, big...)
	return
}

func (f *finder) allowed(rule string, us []scan.Unit) bool {
	r, _ := rules.ByID(rule)
	return !slices.ContainsFunc(us, func(u scan.Unit) bool { return f.o.Guard.Check(r, u.Root, u.Path) != nil })
}

// measure đo các bản build. Phần nào không đọc hết hoặc không được phép thì bỏ riêng phần đó.
func (f *finder) measure() {
	lanes := map[string]chan struct{}{}
	var wg sync.WaitGroup
	for _, it := range f.builds {
		d := it.Units[0].Root
		lane := lanes[d]
		if lane == nil {
			n := walkers / 2
			if osfs.Spinning(d) {
				n = 1
			}
			lane = make(chan struct{}, n)
			lanes[d] = lane
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			lane <- struct{}{}
			defer func() { <-lane }()
			f.weigh(it)
		}()
	}
	wg.Wait()
}

func (f *finder) weigh(it *Item) {
	links := map[osfs.FileID]uint32{}
	r, _ := rules.ByID(it.Rule)
	var us []scan.Unit
	for _, u := range it.Units {
		m, ok, err := scan.Look(f.ctx, r, u.Path)
		if err == nil && !ok && it.Rule == "d-backup" && m.Bytes >= rules.DeepSave {
			f.mu.Lock()
			f.notes = append(f.notes, i18n.T("Bản sao lưu {path} có phần không đọc được nên không được liệt kê.", "path", u.Path))
			f.mu.Unlock()
		}
		if err != nil || !ok || f.o.Guard.Check(r, u.Root, u.Path) != nil {
			continue
		}
		m.Root, m.Home = u.Root, u.Home
		freed := scan.Freed(f.ctx, u.Path, links)
		if r.Mode == rules.Loose { // giữ cỡ ghi trong tên file để hỏi lại lúc dọn
			m.Size, freed = m.Bytes, min(m.Bytes, freed)
		}
		m.Bytes = freed
		us = append(us, m)
		it.Bytes += m.Bytes
		it.Files += m.Files
		if m.Newest.After(it.Newest) {
			it.Newest = m.Newest
		}
	}
	if it.Units = us; it.Bytes < rules.DeepMin || it.Rule == "d-backup" && it.Bytes < rules.DeepSave {
		return
	}
	if it.Rule == "d-backup" {
		it.Newest = lastFile(it.Path, it.Newest)
		if name := device(it.Path); name != "" {
			it.Name, it.Note = name, i18n.T("Bản sao lưu iPhone hoặc iPad do Finder, iTunes hay ứng dụng Apple Devices tạo ra.")
		}
	}
	if scan.Running(us[0].Home, f.o.Procs, f.o.Env.Home) {
		it.Blocked = i18n.T("Dự án đang chạy")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.items = append(f.items, *it)
}

func (f *finder) unzip() {
	f.p.Comparing.Store(true)
	ready := map[string]bool{}
	for _, u := range f.zips {
		if u.Home != "" || f.ctx.Err() != nil {
			continue
		}
		files, ats := unpacked(u.Path)
		ready[u.Path] = len(ats) > 0
		for _, e := range files {
			f.p.Total.Add(int64(e.UncompressedSize64) * int64(len(ats)))
		}
	}
	for _, u := range f.zips {
		if ready[u.Path] {
			if at, ok := extracted(f.ctx, u.Path, func(n int64) { f.p.Read.Add(n) }); ok && f.allowed("d-zip", []scan.Unit{u}) {
				f.items = append(f.items, Item{Rule: "d-zip", Name: filepath.Base(u.Path), Path: u.Path, Bytes: u.Bytes, Files: 1, Newest: u.Newest, Where: at, Pick: true, Units: []scan.Unit{u}})
				continue
			}
		}
		if u.Home == "" {
			f.pool = append(f.pool, u)
		}
		f.big = append(f.big, u)
	}
}

func (f *finder) twins() {
	r, _ := rules.ByID("d-dup")
	taken := map[string]bool{}
	for _, g := range findTwins(f.ctx, f.o.Env, f.pool, f.p) {
		var its []Item
		free := 0
		for _, u := range g.units {
			err := f.o.Guard.Check(r, u.Root, u.Path)
			if err != nil && err != guard.ErrExcluded {
				continue
			}
			it := Item{Rule: r.ID, Name: filepath.Base(u.Path), Path: u.Path, Bytes: u.Bytes, Files: 1, Newest: u.Newest, Group: g.id, Locked: err != nil, Backup: inBackup(u.Path), Units: []scan.Unit{u}}
			if !it.Locked {
				free++
			}
			its = append(its, it)
		}
		if len(its) < 2 || free == 0 {
			continue
		}
		choose(f.o.Env, its)
		for _, it := range its {
			taken[it.Path] = true
		}
		f.items = append(f.items, its...)
	}
	f.big = slices.DeleteFunc(f.big, func(u scan.Unit) bool { return taken[u.Path] })
}

// choose đề nghị một bản nên giữ. Chỉ gợi ý xoá bản mang tên bản sao hoặc nằm ở Tải xuống: ở nơi khác, có thể một phần mềm
// đang cần đúng file đó. Có bản nằm trong thư mục sao lưu thì không gợi ý xoá bản nào.
func choose(env osfs.Env, its []Item) {
	best := 0
	for i := range its {
		if better(env, its[i], its[best]) {
			best = i
		}
	}
	saved := slices.ContainsFunc(its, func(i Item) bool { return i.Backup })
	for i := range its {
		its[i].Keep = i == best
		its[i].Pick = i != best && !its[i].Locked && !saved && spare(env, its[i], its[best])
	}
}

// Prune bỏ những gì không còn trên máy và chọn lại bản nên giữ cho các nhóm trùng.
func Prune(env osfs.Env, items []Item) (out []Item) {
	groups := map[string][]int{}
	opened := map[string]int{} // thư mục sao lưu vừa mất bao nhiêu file bên trong
	for _, it := range items {
		for _, u := range it.Units {
			if it.Inside != "" && !osfs.Exists(u.Path) {
				opened[it.Inside] += u.Files
			}
		}
	}
	for _, it := range items {
		if n := opened[it.ID]; n > 0 && len(it.Units) == 1 && osfs.Exists(it.Units[0].Path) && !remeasure(&it, n) {
			continue
		}
		var us []scan.Unit
		it.Bytes, it.Files, it.Drives = 0, 0, map[string]int64{}
		for _, u := range it.Units {
			if u.Gone != nil && !*u.Gone || u.Gone == nil && osfs.Exists(u.Path) {
				us = append(us, u)
				it.Bytes += u.Bytes
				it.Files += u.Files
				if d := u.Drive(env); d != "" {
					it.Drives[d] += u.Bytes
				}
			}
		}
		if it.Units, it.Count = us, len(us); len(us) == 0 {
			continue
		}
		if it.NewerAt != "" && !osfs.Exists(it.NewerAt) { // bản mới hơn vừa đi thì bản này không còn thừa nữa
			if it.Rule == "d-old" {
				continue
			}
			it.Newer, it.NewerAt, it.Pick = "", "", false
		}
		if it.Group != "" {
			groups[it.Group] = append(groups[it.Group], len(out))
		}
		out = append(out, it)
	}
	alone := map[string]bool{}
	for id, at := range groups {
		var g []Item
		for _, i := range at {
			g = append(g, out[i])
		}
		choose(env, g)
		for n, i := range at {
			out[i] = g[n]
		}
		alone[id] = len(at) < 2 || !slices.ContainsFunc(g, func(i Item) bool { return !i.Locked })
	}
	out = slices.DeleteFunc(out, func(i Item) bool { return alone[i.Group] })
	nest(out)
	series(out)
	for i := range out { // thứ phải đi cùng mà đã đi rồi thì không cần nữa
		left := slices.DeleteFunc(slices.Clone(out[i].Needs), func(n string) bool { return !slices.ContainsFunc(out, func(x Item) bool { return x.ID == n }) })
		if len(left) < len(out[i].Needs) {
			out[i].Needs, out[i].Note = left, ""
			if out[i].Rule == "d-dimg" && len(left) == 0 {
				out[i].Note = i18n.T("Không còn container nào. Docker không ghi lại những lần chạy bằng --rm")
			}
		}
	}
	return out
}

func inBackup(path string) bool {
	d := strings.ToLower(filepath.Dir(path))
	return slices.ContainsFunc(backups, func(b string) bool { return strings.Contains(d, b) })
}

// better chọn bản nên giữ: bản ở thư mục được giữ lại, rồi bản không mang tên bản sao, không nằm ở Tải xuống, rồi bản cũ hơn.
func better(env osfs.Env, a, b Item) bool {
	score := func(i Item) (n int) {
		if i.Locked {
			n += 100
		}
		if copied(i.Name) {
			n -= 20
		}
		for _, p := range env.Personal {
			if x := strings.ToLower(filepath.Base(p)); (x == "downloads" || x == "desktop") && osfs.Within(p, i.Path) {
				n -= 10
			}
		}
		if strings.Contains(strings.ToLower(i.Path), osfs.Sep+"downloads"+osfs.Sep) {
			n -= 10
		}
		return
	}
	if x, y := score(a), score(b); x != y {
		return x > y
	}
	if !a.Newest.Equal(b.Newest) {
		return a.Newest.Before(b.Newest)
	}
	return cmp.Or(cmp.Compare(len(a.Path), len(b.Path)), strings.Compare(a.Path, b.Path)) < 0
}

// spare: bản ở Tải xuống, hoặc bản mang tên bản sao nằm ngay cạnh bản gốc. Ở thư mục khác thì có thể người dùng cố ý xếp nó vào đó.
func spare(env osfs.Env, i, keep Item) bool {
	return copied(i.Name) && osfs.Same(filepath.Dir(i.Path), filepath.Dir(keep.Path)) || strings.Contains(strings.ToLower(i.Path), osfs.Sep+"downloads"+osfs.Sep) || slices.ContainsFunc(env.Personal, func(p string) bool {
		return strings.EqualFold(filepath.Base(p), "downloads") && osfs.Within(p, i.Path)
	})
}

var copyName = regexp.MustCompile(`(?i)(?: \(\d{1,2}\)| - (?:copy|bản sao)(?: \(\d+\))?| (?:copy|bản sao)(?: \d+)?)$|^(?:copy of|bản sao của) `)

func copied(name string) bool {
	return copyName.MatchString(strings.TrimSuffix(name, filepath.Ext(name)))
}

func isDownloads(dir string) bool {
	return slices.Contains([]string{"downloads", "download", "tải xuống", "tai xuong", "tải về", "tai ve"}, strings.ToLower(filepath.Base(dir)))
}

func (f *finder) old() {
	r, _ := rules.ByID("d-big")
	for _, u := range f.big {
		if u.Bytes < rules.DeepBig || f.o.Now.Sub(u.Newest) < r.MinAge || !f.allowed(r.ID, []scan.Unit{u}) {
			continue
		}
		if fi, err := os.Lstat(u.Path); err == nil { // file thưa chỉ trả lại phần nó thật sự chiếm
			u.Size, u.Bytes = u.Bytes, min(u.Bytes, osfs.OnDisk(u.Path, fi))
		}
		if u.Bytes < rules.DeepBig {
			continue
		}
		f.items = append(f.items, Item{Rule: r.ID, Name: filepath.Base(u.Path), Path: u.Path, Bytes: u.Bytes, Files: 1, Newest: u.Newest, Units: []scan.Unit{u}})
	}
}

// ErrDifferent: thứ sắp xoá không còn đúng như lúc quét.
var ErrDifferent error = i18n.Msg("không còn giống lúc quét")

// Verify nhận dạng lại một đơn vị ngay trước khi xoá.
func Verify(ctx context.Context, env osfs.Env, r rules.Rule, u scan.Unit) error {
	ok := true
	switch {
	case r.ID == "d-rust":
		ok = guard.CargoUnit(u.Path)
	case r.Mode == rules.Artifact:
		id, _ := artifact(u.Path)
		ok = id == r.ID && (id != "d-sysimg" || imageFree(env, u.Path))
	case r.ID == "d-dup":
		ok = u.Keep != "" && identical(ctx, u.Path, u.Keep)
	case r.ID == "d-old", r.ID == "d-setup" && u.Keep != "": // được gợi ý vì có bản mới hơn, nên bản đó phải còn
		fi, err := os.Lstat(u.Keep)
		ok = err == nil && fi.Mode().IsRegular() && fi.Size() > 0
	case r.ID == "d-backup" && u.Keep != "":
		ok = osfs.Exists(u.Keep)
	case r.ID == "d-zip":
		_, ok = extracted(ctx, u.Path, func(int64) {})
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !ok {
		return ErrDifferent
	}
	return nil
}
