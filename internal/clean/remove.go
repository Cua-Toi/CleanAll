package clean

import (
	"os"
	"path/filepath"

	"cleanall/internal/guard"
	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
)

var (
	errBusy   error = i18n.Msg(ReasonBusy)
	errShared error = i18n.Msg("còn liên kết tới nơi khác")
	errNoList error = i18n.Msg("không biết file nào đang được dùng")
	errUnmark error = i18n.Msg("hệ điều hành không gỡ được dấu xoá thử")
)

// removeTree xoá thư mục đã đổi tên. os.Root giữ mọi thao tác bên trong nó, kể cả khi có liên kết chen vào giữa chừng.
// parent là nơi thật của thư mục cha lúc nó qua lớp bảo vệ; giờ mà khác đi thì dừng.
func removeTree(dir, parent string, stop func() bool) (out []removed, err error) {
	if now, err := osfs.Real(filepath.Dir(dir)); err != nil || !osfs.Same(now, parent) {
		return nil, guard.ErrLink
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, classify(err)
	}
	// Chính thư mục này có thể vừa bị tráo bằng junction; hỏi lại xem thứ đang mở có đúng là nó không.
	if !sameDir(root, dir, filepath.Join(parent, filepath.Base(dir))) {
		root.Close()
		return nil, guard.ErrLink
	}
	done := removeIn(root, "", stop, &out)
	root.Close()
	if !done || os.Remove(dir) != nil {
		return out, errPartial
	}
	return out, nil
}

func removeIn(r *os.Root, rel string, stop func() bool, out *[]removed) bool {
	d, err := r.Open(".")
	if err != nil {
		return false
	}
	es, err := d.ReadDir(-1)
	d.Close()
	ok := err == nil
	for _, e := range es {
		if stop() {
			return false
		}
		fi, err := r.Lstat(e.Name())
		if err != nil {
			ok = false
			continue
		}
		if fi.IsDir() && !osfs.IsReparse(fi) {
			sub, err := r.OpenRoot(e.Name())
			if err != nil {
				ok = false
				continue
			}
			clean := removeIn(sub, filepath.Join(rel, e.Name()), stop, out)
			sub.Close()
			ok = ok && clean && r.Remove(e.Name()) == nil
			continue
		}
		if r.Remove(e.Name()) != nil {
			ok = false
			continue
		}
		*out = append(*out, removed{filepath.Join(rel, e.Name()), fi.Size()})
	}
	return ok
}
