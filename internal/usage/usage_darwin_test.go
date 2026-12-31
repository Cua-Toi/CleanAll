package usage

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"cleanall/internal/osfs"
)

// Nơi đọc vào là macOS hỏi quyền thì phải hiện là không đọc được, và không được mở ra.
func TestPrivateIsListedButNotRead(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	for _, p := range []string{"Library/Caches/com.apple.Music/a", "Library/Caches/App/a", "Documents/a"} {
		os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755)
		os.WriteFile(filepath.Join(root, p), make([]byte, 9000), 0o644)
	}
	t.Setenv("HOME", root)
	os.Unsetenv(osfs.SandboxVar)
	env := osfs.NewEnv() // hồ sơ này không có TCC.db nên coi như chưa được cấp quyền
	tree, err := Walk(context.Background(), root, func(string) bool { return false }, env.Private(), &Progress{})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := tree.Page(root)
	if p.Denied != 2 || p.Files != 1 {
		t.Fatalf("%+v", p)
	}
}
