package bin

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cleanall/internal/osfs"
)

// Đường dẫn bên trong quá dài thì Windows có thể đòi xoá hẳn, nên phải từ chối trước khi gọi tới Thùng rác.
func TestLongFolderNeverReachesBin(t *testing.T) {
	d := filepath.Join(t.TempDir(), "cu")
	deep := filepath.Join(d, strings.Repeat("a", 100), strings.Repeat("b", 100))
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := trash(d, len(deep)-len(d), true); !errors.Is(err, errBinPath) || !osfs.Exists(deep) {
		t.Fatal(err)
	}
}
