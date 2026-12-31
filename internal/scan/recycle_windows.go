package scan

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"

	"cleanall/internal/osfs"
)

// recycle đọc file $I (siêu dữ liệu) để biết lúc xoá và đường dẫn gốc của từng mục $R.
func (s *scanner) recycle(root string) {
	// Quyền quản trị đọc được Thùng rác của mọi tài khoản, nên phải tự giới hạn ở của người đang dùng.
	if s.o.SID == "" {
		return
	}
	dir := filepath.Join(root, s.o.SID)
	if fi, err := os.Lstat(dir); err != nil || osfs.IsReparse(fi) {
		return
	}
	for _, e := range s.read(dir) {
		if !strings.HasPrefix(e.Name(), "$I") || e.IsDir() {
			continue
		}
		meta := filepath.Join(dir, e.Name())
		when, orig, ok := parseRecycle(meta)
		if !ok {
			continue
		}
		if s.o.Now.Sub(when) < s.age {
			s.res.Fresh++
			continue
		}
		u, full, err := Measure(s.ctx, filepath.Join(dir, "$R"+e.Name()[2:]))
		if err != nil || !full {
			continue
		}
		u.Root, u.Label, u.Pair, u.Newest = root, orig, meta, when
		s.put(u)
	}
}

func parseRecycle(path string) (when time.Time, orig string, ok bool) {
	b, err := os.ReadFile(path)
	if err != nil || len(b) < 28 {
		return
	}
	ft := int64(binary.LittleEndian.Uint64(b[16:]))
	when = time.Unix(0, (ft-116444736000000000)*100)
	switch binary.LittleEndian.Uint64(b) {
	case 1:
		b = b[24:]
	case 2:
		b = b[28:]
	default:
		return
	}
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		c := binary.LittleEndian.Uint16(b[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return when, string(utf16.Decode(u)), true
}
