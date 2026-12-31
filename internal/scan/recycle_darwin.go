package scan

import (
	"path/filepath"
	"strings"

	"cleanall/internal/osfs"
)

// recycle: Finder không ghi lúc xoá vào đâu đọc được, nhưng chuyển vào Thùng rác là đổi tên, và đổi tên làm mới ctime.
func (s *scanner) recycle(root string) {
	if !osfs.StampsMoves(root) {
		return // ổ FAT, exFAT không ghi lại lúc một file được chuyển vào Thùng rác, nên không biết nó nằm đó bao lâu
	}
	for _, e := range s.read(root) {
		if strings.HasPrefix(e.Name(), ".DS_Store") || strings.HasPrefix(e.Name(), ".cleanall-") {
			continue
		}
		p := filepath.Join(root, e.Name())
		when, err := osfs.ChangeTime(p)
		if err != nil {
			continue
		}
		if s.o.Now.Sub(when) < s.age {
			s.res.Fresh++
			continue
		}
		u, full, err := Measure(s.ctx, p)
		if err != nil || !full {
			continue
		}
		u.Root, u.Newest = root, when
		s.put(u)
	}
}
