package guard

import (
	"path/filepath"
	"strings"

	"cleanall/internal/osfs"
)

func places(env osfs.Env) []string { return []string{filepath.Join(env.Home, "Library", "Developer")} }

// system: trên macOS chỉ được đụng tới ba nơi, còn lại đều là của hệ thống hoặc của người khác:
// thư mục nhà, thư mục tạm riêng của tài khoản và các ổ gắn thêm.
func (g *Guard) system(path string) bool {
	mine := osfs.Within(g.env.Home, path) || g.env.Vars["temp"] != "" && osfs.Within(g.env.Vars["temp"], path) ||
		!osfs.Same(g.env.DriveOf(path), g.env.SystemDrive)
	if !mine {
		return true
	}
	for _, base := range []string{g.env.Vars["temp"], g.env.Vars["caches"], g.env.Vars["logs"], g.env.Local} {
		if base == "" || !osfs.Within(base, path) {
			continue
		}
		rel, err := filepath.Rel(base, path)
		if err != nil || strings.HasPrefix(strings.ToLower(rel), "com.apple.") {
			return true
		}
	}
	return false
}
