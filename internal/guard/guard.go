// Package guard quyết định một đường dẫn có được phép xoá hay không. Mọi lần xoá đều phải đi qua Check.
package guard

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
)

var (
	ErrProtected = i18n.Msg("nằm trong vùng được bảo vệ")
	ErrExcluded  = i18n.Msg("nằm trong danh sách loại trừ")
	ErrLink      = i18n.Msg("có liên kết sang nơi khác")
	ErrOutside   = i18n.Msg("nằm ngoài phạm vi quy tắc")
	ErrDrive     = i18n.Msg("nằm trên ổ đã tắt hoặc không phải ổ cứng của máy")
	ErrGone      = i18n.Msg("không còn tồn tại")
)

type Guard struct {
	env        osfs.Env
	exclusions []string
	exact      []string // cấm xoá chính nó hoặc cha của nó
}

func New(env osfs.Env, exclusions []string) *Guard {
	g := &Guard{env: env}
	for _, x := range exclusions {
		g.exclusions = append(g.exclusions, x)
		// Người dùng có thể chọn qua một junction; so cả nơi thật.
		if real, err := osfs.Real(x); err == nil && !osfs.Same(real, x) {
			g.exclusions = append(g.exclusions, real)
		}
	}
	g.exact = append(places(env), env.Home, env.Local, env.DataDir(), filepath.Dir(env.Home))
	for _, v := range env.Vars { // nơi chứa cache thì giữ, chỉ thứ bên trong mới được xoá
		if filepath.IsAbs(v) {
			g.exact = append(g.exact, v)
		}
	}
	for i, x := range g.exact {
		if x == "" || x == "." {
			g.exact[i] = env.Home
		}
	}
	return g
}

func clean(p string) bool {
	return osfs.SafeName(p) && !strings.ContainsFunc(p, func(r rune) bool { return r < 32 })
}

func (g *Guard) protected(r rules.Rule, path string) bool {
	if path == filepath.Dir(path) || slices.ContainsFunc(g.env.Drives, func(d string) bool { return osfs.Same(path, d) }) {
		return true
	}
	for _, x := range g.exact {
		if osfs.Same(path, x) || osfs.Within(path, x) {
			return true
		}
	}
	if osfs.Within(g.env.DataDir(), path) || g.system(path) {
		return true
	}
	for _, x := range g.env.Personal {
		if osfs.Same(path, x) || osfs.Within(path, x) || (osfs.Within(x, path) && (secret(x) || !r.Project() && !r.Chosen())) {
			return true
		}
	}
	return false
}

// secret đúng với những nơi riêng tư mà không quy tắc nào được đụng tới: .ssh, .gnupg, và mọi thứ của Library trên macOS.
func secret(place string) bool {
	return strings.HasPrefix(filepath.Base(place), ".") || filepath.Base(filepath.Dir(place)) == "Library"
}

// Excluded đúng khi đường dẫn chạm danh sách loại trừ theo bất kỳ chiều nào.
func (g *Guard) Excluded(path string) bool {
	for _, x := range g.exclusions {
		if osfs.Same(path, x) || osfs.Within(x, path) || osfs.Within(path, x) {
			return true
		}
	}
	return false
}

// Away đúng khi ổ chứa path đang không cắm vào máy.
func (g *Guard) Away(path string) bool { return g.env.DriveOf(path) == "" }

// trash là tên tạm của thư mục đang xoá dở.
var trash = regexp.MustCompile(`^\.cleanall-\d+-\d+$`)

const TrashPrefix = ".cleanall-"

// CheckLeftover dành cho phần còn lại của một thư mục đã qua Check rồi bị ngắt giữa chừng.
func (g *Guard) CheckLeftover(r rules.Rule, root, path string) error {
	if !trash.MatchString(filepath.Base(path)) {
		return ErrOutside
	}
	return g.check(r, root, path)
}

// Check xác nhận path là một đơn vị xoá hợp lệ của quy tắc r, nằm trong root.
func (g *Guard) Check(r rules.Rule, root, path string) error {
	if r.Mode == rules.Cargo && !CargoUnit(path) || r.Mode == rules.NodeModules && !NodeUnit(path) {
		return ErrOutside
	}
	if r.Accept != nil {
		if rel, err := filepath.Rel(root, path); err != nil || !r.Accept(root, strings.ToLower(rel)) {
			return ErrOutside
		}
	}
	return g.check(r, root, path)
}

func (g *Guard) check(r rules.Rule, root, path string) error {
	if !clean(path) || !clean(root) {
		return ErrOutside
	}
	if !osfs.Within(root, path) {
		return ErrOutside
	}
	if !g.env.On(path) {
		return ErrDrive
	}
	if g.protected(r, path) {
		return ErrProtected
	}
	if g.Excluded(path) {
		return ErrExcluded
	}
	// Không thành phần nào từ gốc xuống tới đơn vị được là junction hay symlink.
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return ErrOutside
	}
	cur := root
	for _, part := range append([]string{""}, strings.Split(rel, osfs.Sep)...) {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				return ErrGone
			}
			return err
		}
		if osfs.IsReparse(fi) {
			return ErrLink
		}
	}
	// Cha của gốc có thể là junction (ví dụ AppData đã chuyển ổ). Nơi thật cũng phải qua cùng lớp bảo vệ.
	real, err := osfs.Real(path)
	if err != nil {
		return err
	}
	if !osfs.Same(real, path) {
		if !g.env.On(real) {
			return ErrDrive
		}
		if g.protected(r, real) {
			return ErrProtected
		}
		if g.Excluded(real) {
			return ErrExcluded
		}
	}
	return nil
}

// CargoUnit đúng khi path là một thư mục trung gian của Cargo.
func CargoUnit(path string) bool {
	if !slices.Contains(rules.CargoParts, filepath.Base(path)) {
		return false
	}
	profile := filepath.Dir(path)
	// .fingerprint có thể là phần vừa được xoá trước đó, nên chấp nhận dấu của target ở cha hoặc ông.
	for _, d := range []string{filepath.Dir(profile), filepath.Dir(filepath.Dir(profile))} {
		if osfs.Exists(filepath.Join(d, "CACHEDIR.TAG")) && osfs.Exists(filepath.Join(d, ".rustc_info.json")) {
			return true
		}
	}
	return false
}

// CargoProfile đúng khi dir là thư mục debug, release… của một target. Cargo 1.100 bỏ .fingerprint và deps,
// xếp mọi thứ vào build\<gói>\<mã băm>, nên từ đó chỉ còn file khoá là dấu chung.
func CargoProfile(dir string) bool {
	return slices.ContainsFunc([]string{".fingerprint", ".cargo-lock", ".cargo-build-lock"}, func(n string) bool { return osfs.Exists(filepath.Join(dir, n)) })
}

// NodeUnit đúng khi path là node_modules của một dự án có đủ package.json và file khoá để cài lại y hệt.
// Dự án con trong một workspace thì file khoá nằm ở gốc của workspace.
func NodeUnit(path string) bool {
	dir := filepath.Dir(path)
	if filepath.Base(path) != "node_modules" || !osfs.Exists(filepath.Join(dir, "package.json")) {
		return false
	}
	if slices.ContainsFunc(rules.LockFiles, func(n string) bool { return osfs.Exists(filepath.Join(dir, n)) }) {
		return true
	}
	for up, n := filepath.Dir(dir), 0; n < 5 && up != filepath.Dir(up); up, n = filepath.Dir(up), n+1 {
		for _, n := range rules.LockFiles {
			if b, err := os.ReadFile(filepath.Join(up, n)); err == nil {
				rel, _ := filepath.Rel(up, dir)
				return names(b, filepath.ToSlash(rel))
			}
		}
	}
	return false
}

// names đúng khi file khoá ở gốc workspace có ghi dự án con này. Chỉ nằm bên dưới thôi thì có thể là một dự án rời không ai khoá.
func names(lock []byte, rel string) bool {
	return slices.ContainsFunc([]string{`"` + rel + `": {`, "\n  " + rel + ":", "\n  '" + rel + "':", "@workspace:" + rel + `"`, "@workspace:" + rel + ","}, func(s string) bool { return bytes.Contains(lock, []byte(s)) })
}
