package tools

import (
	"context"
	"net"
	"os"
	"path/filepath"

	"cleanall/internal/osfs"

	"github.com/Microsoft/go-winio"
)

func sockets(osfs.Env) []string {
	return []string{`\\.\pipe\dockerDesktopLinuxEngine`, `\\.\pipe\dockerDesktopWindowsEngine`, `\\.\pipe\docker_engine`}
}

func dialLocal(ctx context.Context, at string) (net.Conn, error) {
	return winio.DialPipeContext(ctx, at)
}

// dockerData là chỗ ổ ảo của Docker Desktop đang chiếm.
func dockerData(env osfs.Env) (n int64, ok bool) {
	for _, p := range []string{`wsl\disk\docker_data.vhdx`, `wsl\data\ext4.vhdx`} {
		if fi, err := os.Stat(filepath.Join(env.Local, "Docker", p)); err == nil && fi.Mode().IsRegular() {
			n, ok = n+fi.Size(), true
		}
	}
	return
}
