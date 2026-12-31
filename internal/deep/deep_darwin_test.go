package deep

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"cleanall/internal/guard"
	"cleanall/internal/osfs"
	"cleanall/internal/scan"
)

// Hồ sơ giả có gốc riêng nên không lộ ra: trên máy thật ổ hệ thống là "/", và lớp bảo vệ từ chối gốc đó.
func TestSystemDriveIsSlash(t *testing.T) {
	root, _ := osfs.Real(t.TempDir())
	env := osfs.SandboxEnv(root)
	env.SystemDrive, env.Drives = osfs.Sep, []string{osfs.Sep}
	dir := filepath.Join(env.Home, "code", "app")
	for name, size := range map[string]int{"Cargo.toml": 1, "target/CACHEDIR.TAG": 1, "target/.rustc_info.json": 1, "target/debug/.cargo-lock": 1, "target/debug/deps/a": 2 << 20} {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, make([]byte, size), 0o644)
	}
	rep := Run(context.Background(), scan.Options{Env: env, Guard: guard.New(env, nil), Now: time.Now()}, &Progress{})
	if len(rep.Items) != 1 || rep.Items[0].Rule != "d-rust" {
		t.Fatalf("%+v", rep.Items)
	}
}

// Ổ của máy ảo Android là file thưa: 8 GB ghi trên nhãn có thể chỉ chiếm 2 GB.
func TestSparseAVD(t *testing.T) {
	w := newWorld(t)
	p := w.avd("thua", "android-30/x/y")
	w.sparse(".android/avd/thua.avd/data.img", 900*mb)
	if it := find(w.run(), p); it == nil || it.Bytes < 2*mb || it.Bytes > 10*mb {
		t.Fatalf("%+v", it)
	}
}
