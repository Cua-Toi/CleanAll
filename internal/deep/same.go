package deep

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"sync"

	"cleanall/internal/osfs"
	"cleanall/internal/scan"
)

const (
	sample  = 64 << 10
	readers = 4
)

var errChanged = errors.New("file vừa thay đổi")

// digest băm nội dung file. whole=false thì chỉ băm ba mẫu ở đầu, giữa và cuối, đủ để loại phần lớn file khác nhau.
func digest(ctx context.Context, u scan.Unit, whole bool, read func(int64)) (sum [32]byte, err error) {
	f, err := os.Open(u.Path)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	h := sha256.New()
	if !whole {
		buf := make([]byte, sample)
		for _, at := range []int64{0, u.Bytes/2 - sample/2, u.Bytes - sample} {
			n, err := f.ReadAt(buf, max(0, at))
			if err != nil && err != io.EOF {
				return sum, err
			}
			h.Write(buf[:n])
			read(int64(n))
		}
		return [32]byte(h.Sum(nil)), nil
	}
	buf := make([]byte, 1<<20)
	var got int64
	for {
		if ctx.Err() != nil {
			return sum, ctx.Err()
		}
		n, err := f.Read(buf)
		h.Write(buf[:n])
		got += int64(n)
		read(int64(n))
		if err == io.EOF {
			break
		}
		if err != nil {
			return sum, err
		}
	}
	if got != u.Bytes {
		return sum, errChanged
	}
	return [32]byte(h.Sum(nil)), nil
}

type twins struct {
	id    string
	units []scan.Unit
}

// findTwins trả về các nhóm file giống hệt nhau. Mỗi ổ có số luồng đọc riêng vì ổ cơ chỉ đọc nhanh khi đọc từng file một.
func findTwins(ctx context.Context, env osfs.Env, us []scan.Unit, p *Progress) (out []twins) {
	bySize := map[int64][]scan.Unit{}
	for _, u := range us {
		bySize[u.Bytes] = append(bySize[u.Bytes], u)
	}
	var todo []scan.Unit
	for _, g := range bySize {
		if len(g) < 2 {
			continue
		}
		for _, u := range g { // hai tên của cùng một file thì xoá một tên không lấy lại được gì
			if _, n, err := osfs.Links(u.Path); err == nil && n == 1 {
				todo = append(todo, u)
			}
		}
	}
	type key struct {
		size int64
		sum  [32]byte
	}
	pass := func(us []scan.Unit, whole bool, cost func(int64) int64) map[key][]scan.Unit {
		var total int64
		for _, u := range us {
			total += cost(u.Bytes)
		}
		p.Total.Store(total)
		p.Read.Store(0)
		var mu sync.Mutex
		var wg sync.WaitGroup
		groups := map[key][]scan.Unit{}
		lanes := map[string]chan scan.Unit{}
		for _, u := range us {
			d := env.DriveOf(u.Path)
			if lanes[d] == nil {
				lane := make(chan scan.Unit, len(us)) // luồng đọc không được đụng tới map lanes, vì ổ kế tiếp còn đang được thêm vào
				lanes[d] = lane
				n := readers
				if osfs.Spinning(d) {
					n = 1
				}
				for range n {
					wg.Add(1)
					go func() {
						defer wg.Done()
						for u := range lane {
							if ctx.Err() != nil {
								continue
							}
							if sum, err := digest(ctx, u, whole, func(n int64) { p.Read.Add(n) }); err == nil {
								mu.Lock()
								groups[key{u.Bytes, sum}] = append(groups[key{u.Bytes, sum}], u)
								mu.Unlock()
							}
						}
					}()
				}
			}
		}
		for _, u := range us {
			lanes[env.DriveOf(u.Path)] <- u
		}
		for _, l := range lanes {
			close(l)
		}
		wg.Wait()
		return groups
	}
	var again []scan.Unit
	for _, g := range pass(todo, false, func(n int64) int64 { return min(n, sample) * 3 }) {
		if len(g) > 1 {
			again = append(again, g...)
		}
	}
	// Nhóm lớn đi trước và đi liền nhau: dừng giữa chừng thì phần đáng giá nhất đã so xong.
	slices.SortFunc(again, func(a, b scan.Unit) int {
		return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), strings.Compare(a.Path, b.Path))
	})
	for k, g := range pass(again, true, func(n int64) int64 { return n }) {
		if len(g) > 1 {
			slices.SortFunc(g, func(a, b scan.Unit) int { return strings.Compare(a.Path, b.Path) })
			out = append(out, twins{hex.EncodeToString(k.sum[:8]), g})
		}
	}
	slices.SortFunc(out, func(a, b twins) int {
		return cmp.Or(cmp.Compare(b.units[0].Bytes, a.units[0].Bytes), strings.Compare(a.id, b.id))
	})
	return
}

// openFile chỉ mở file thật. Bản được giữ có thể vừa bị thay bằng một liên kết trỏ về chính file sắp xoá.
func openFile(path string) (*os.File, os.FileInfo) {
	at, err := os.Lstat(path)
	if err != nil || !at.Mode().IsRegular() || osfs.IsReparse(at) {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil
	}
	if fi, err := f.Stat(); err == nil && os.SameFile(at, fi) {
		return f, fi
	}
	f.Close()
	return nil, nil
}

// identical so từng byte. Đây là lần kiểm tra cuối trước khi xoá một bản trùng.
func identical(ctx context.Context, a, b string) bool {
	if _, n, err := osfs.Links(a); err != nil || n != 1 {
		return false
	}
	fa, ia := openFile(a)
	if fa == nil {
		return false
	}
	defer fa.Close()
	fb, ib := openFile(b)
	if fb == nil {
		return false
	}
	defer fb.Close()
	if os.SameFile(ia, ib) {
		return false
	}
	x, y := make([]byte, 1<<20), make([]byte, 1<<20)
	for ctx.Err() == nil {
		n, ea := io.ReadFull(fa, x)
		m, eb := io.ReadFull(fb, y)
		if n != m || !bytes.Equal(x[:n], y[:m]) {
			return false
		}
		if ea == io.EOF || ea == io.ErrUnexpectedEOF {
			return eb == ea
		}
		if ea != nil || eb != nil {
			return false
		}
	}
	return false
}
