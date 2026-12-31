package guard

import (
	"path/filepath"

	"cleanall/internal/osfs"
)

func places(env osfs.Env) []string {
	return []string{filepath.Dir(env.Local), env.Roaming, env.ProgramData, env.Windows,
		filepath.Join(env.Local, "Temp"), filepath.Join(env.Local, "Programs"), filepath.Join(env.Local, "Packages"), filepath.Join(env.Local, "Microsoft"),
		filepath.Join(env.SystemDrive, "Program Files"), filepath.Join(env.SystemDrive, "Program Files (x86)")}
}

// winOK là nơi duy nhất trong thư mục Windows được xoá.
var winOK = []string{"Temp", `SoftwareDistribution\Download`, `Logs\CBS`, "Minidump", "LiveKernelReports"}

func (g *Guard) system(path string) bool {
	for _, d := range []string{"Program Files", "Program Files (x86)"} {
		if osfs.Within(filepath.Join(g.env.SystemDrive, d), path) {
			return true
		}
	}
	// Hồ sơ của tài khoản khác, kể cả Public.
	if users := filepath.Dir(g.env.Home); users != filepath.Dir(users) && osfs.Within(users, path) && !osfs.Within(g.env.Home, path) {
		return true
	}
	if !osfs.Within(g.env.Windows, path) {
		return false
	}
	for _, p := range winOK {
		if osfs.Within(filepath.Join(g.env.Windows, p), path) {
			return false
		}
	}
	return true
}
