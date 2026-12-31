package osfs

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestUsedPaths(t *testing.T) {
	dir, _ := Real(t.TempDir())
	f := filepath.Join(dir, "máy chủ.js")
	os.WriteFile(f, nil, 0o644)
	// Tên không có thật vẫn giữ nếu thư mục chứa nó có thật, vì "node src/a" chạy src/a.js.
	want := []string{dir, f, filepath.Join(dir, "máy chủ")}
	if got := usedPaths(dir, []string{"--import=" + f, "-e", "", "máy chủ", "không có/a"}); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if got := usedPaths("", []string{"máy chủ.js", f}); !slices.Equal(got, []string{f}) {
		t.Errorf("không có thư mục làm việc: %q", got)
	}
	if remote("/Users/a") || !remote("/Volumes/o-mang-khong-co/x") {
		t.Error("nhận sai ổ mạng")
	}
}

func BenchmarkProcesses(b *testing.B) {
	for b.Loop() {
		Processes()
	}
}
