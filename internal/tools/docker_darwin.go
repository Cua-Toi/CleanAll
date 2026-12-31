package tools

import (
	"context"
	"net"
	"os"
	"path/filepath"

	"cleanall/internal/osfs"
)

func sockets(env osfs.Env) []string {
	colima, _ := filepath.Glob(filepath.Join(env.Home, ".colima/*/docker.sock"))
	return append(colima, filepath.Join(env.Home, ".docker/run/docker.sock"), filepath.Join(env.Home, ".orbstack/run/docker.sock"), filepath.Join(env.Home, ".rd/docker.sock"), "/var/run/docker.sock")
}

func dialLocal(ctx context.Context, at string) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "unix", at)
}

// dockerData là chỗ ổ ảo của Docker Desktop thật sự chiếm. Chưa có quyền thì không đọc, vì macOS sẽ hỏi người dùng.
func dockerData(env osfs.Env) (int64, bool) {
	if osfs.FullAccess(env) {
		p := filepath.Join(env.Home, "Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw")
		if fi, err := os.Lstat(p); err == nil && fi.Mode().IsRegular() {
			return osfs.OnDisk(p, fi), true
		}
	}
	return 0, !env.Sandbox && osfs.Exists("/Applications/Docker.app")
}
