package bin

import (
	"bytes"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unicode/utf16"

	"cleanall/internal/osfs"
)

// Đụng tới Thùng rác thật nên chỉ chạy khi được yêu cầu: CLEANALL_REAL_BIN=<thư mục để tạo file thử>.
// Test chỉ tìm và gỡ đúng file nó vừa tạo.
func TestRealBin(t *testing.T) {
	for _, folder := range []bool{false, true} {
		t.Run(fmt.Sprint("thư mục=", folder), func(t *testing.T) { realBin(t, folder) })
	}
}

func realBin(t *testing.T, folder bool) {
	dir := os.Getenv("CLEANALL_REAL_BIN")
	if dir == "" {
		t.Skip("đặt CLEANALL_REAL_BIN để thử với Thùng rác thật")
	}
	name := fmt.Sprintf("cleanall-thử %d.bin", time.Now().UnixNano())
	p, body := filepath.Join(dir, name), []byte(name)
	in := ""
	if folder {
		in = filepath.Join("a b", "trong.bin")
		if err := os.MkdirAll(filepath.Join(p, "a b"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(p, in), body, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Trash(osfs.Env{}, p); err != nil {
		os.RemoveAll(p)
		t.Fatal(err)
	}
	if osfs.Exists(p) {
		t.Fatal("file vẫn còn chỗ cũ")
	}
	var found []string
	if runtime.GOOS == "darwin" {
		home, _ := os.UserHomeDir()
		if q := filepath.Join(home, ".Trash", name); osfs.Exists(q) {
			found = []string{q}
		}
	} else {
		u, _ := user.Current()
		var want []byte
		for _, c := range utf16.Encode([]rune(name)) {
			want = append(want, byte(c), byte(c>>8))
		}
		infos, _ := filepath.Glob(filepath.Join(filepath.VolumeName(p)+`\$Recycle.Bin`, u.Uid, "$I*.bin"))
		for _, i := range infos {
			if b, _ := os.ReadFile(i); bytes.Contains(b, want) {
				found = append(found, filepath.Join(filepath.Dir(i), "$R"+filepath.Base(i)[2:]), i)
			}
		}
	}
	if len(found) == 0 {
		t.Fatal("không thấy file trong Thùng rác")
	}
	if b, _ := os.ReadFile(filepath.Join(found[0], in)); !bytes.Equal(b, body) {
		t.Fatal("nội dung trong Thùng rác khác")
	}
	for _, f := range found {
		os.RemoveAll(f)
	}
}

func TestTrashFolder(t *testing.T) {
	env := osfs.SandboxEnv(t.TempDir())
	d := filepath.Join(env.Home, "Backup", "cu")
	os.MkdirAll(filepath.Join(d, "a"), 0o755)
	os.WriteFile(filepath.Join(d, "a", "x"), make([]byte, 1000), 0o644)
	env.Vars["binroom"] = "999"
	if err := Trash(env, d); err != ErrSmall || !osfs.Exists(d) {
		t.Fatal("thư mục lớn hơn chỗ trống phải ở lại:", err)
	}
	env.Vars["binroom"] = "1500"
	if err := Trash(env, d); err != nil || osfs.Exists(d) {
		t.Fatal(err)
	}
	if n, _ := Room(env, env.Home); n != 500 {
		t.Errorf("Thùng rác phải tính cả thứ trong thư mục, còn %d", n)
	}
}
