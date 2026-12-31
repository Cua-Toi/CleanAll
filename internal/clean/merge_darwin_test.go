package clean

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"cleanall/internal/guard"
	"cleanall/internal/osfs"
)

// Thư mục cha bị thay bằng liên kết trong lúc chờ lsof: file cùng tên ở nơi khác phải còn nguyên.
func TestSingleFileMovedAway(t *testing.T) {
	w := newWorld(t)
	mine, other := w.put("a/x.log", false), w.put("b/x.log", false)
	dir := filepath.Dir(mine)
	parent, _ := osfs.Real(dir)
	if err := os.Rename(dir, dir+"-cu"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(other), dir); err != nil {
		t.Fatal(err)
	}
	if err := removeFile(context.Background(), mine, parent, false); !errors.Is(err, guard.ErrLink) {
		t.Fatal(err)
	}
	w.has(other, true)
	os.Remove(dir)
	os.Rename(dir+"-cu", dir)
	if err := removeFile(context.Background(), mine, parent, false); err != nil {
		t.Fatal(err)
	}
	w.has(mine, false)
}
