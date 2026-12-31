// Package usage đo xem từng thư mục trên một ổ chiếm bao nhiêu. Package này chỉ đọc và không có đường nào tới việc xoá.
package usage

import (
	"cmp"
	"container/heap"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"cleanall/internal/osfs"
)

const (
	workers  = 16
	bigFiles = 100
	perPage  = 200
)

type node struct {
	name   string
	bytes  int64
	files  int64
	kids   []*node
	denied bool // chính thư mục này không đọc được
	hidden int64
	part   bool // bị dừng trước khi đo hết
}

type Tree struct {
	Root string
	root *node
	big  fileHeap
	Part bool // bị dừng giữa chừng nên con số còn thiếu
}

type Entry struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	Files  int64  `json:"files"`
	Dir    bool   `json:"dir"`
	Denied bool   `json:"denied"`
	Part   bool   `json:"part"` // chưa đo hết
}

type Page struct {
	Path    string  `json:"path"`
	Part    bool    `json:"part"`
	Bytes   int64   `json:"bytes"`
	Files   int64   `json:"files"`
	Denied  int64   `json:"denied"` // số thư mục bên trong không đọc được
	Entries []Entry `json:"entries"`
	Total   int     `json:"total"`
}

type Progress struct{ Files, Bytes atomic.Int64 }

type fileHeap []Entry

func (h fileHeap) Len() int           { return len(h) }
func (h fileHeap) Less(i, j int) bool { return h[i].Bytes < h[j].Bytes }
func (h fileHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *fileHeap) Push(x any)        { *h = append(*h, x.(Entry)) }
func (h *fileHeap) Pop() any          { o := *h; x := o[len(o)-1]; *h = o[:len(o)-1]; return x }

// Walk đi hết một ổ. skip cho biết những thư mục coi như không có, private là những thư mục có thật nhưng không được đọc.
func Walk(ctx context.Context, root string, skip, private func(path string) bool, p *Progress) (*Tree, error) {
	top, err := os.Lstat(root)
	if err != nil {
		return nil, err
	}
	t := &Tree{Root: root, root: &node{name: root}}
	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		sem    = make(chan struct{}, workersFor(root))
		least  atomic.Int64 // file nhỏ nhất còn đáng giữ trong danh sách file lớn
		volume = osfs.Volume(top)
		visit  func(dir string, n *node)
	)
	visit = func(dir string, n *node) {
		if ctx.Err() != nil {
			n.part = true
			return
		}
		f, err := os.Open(dir)
		if err != nil {
			n.denied = true
			return
		}
		es, err := f.ReadDir(-1)
		f.Close()
		n.denied = err != nil
		var files, bytes int64
		for _, e := range es {
			fi, err := e.Info()
			if err != nil || osfs.IsReparse(fi) {
				continue
			}
			path := filepath.Join(dir, e.Name())
			if fi.IsDir() {
				if !skip(path) && (osfs.Volume(fi) == volume || filepath.Dir(path) == filepath.Clean(root)) {
					n.kids = append(n.kids, &node{name: e.Name(), denied: private(path)})
				}
				continue
			}
			size := osfs.OnDisk(path, fi)
			files++
			bytes += size
			if size > least.Load() {
				mu.Lock()
				heap.Push(&t.big, Entry{Path: path, Name: e.Name(), Bytes: size, Files: 1})
				if len(t.big) > bigFiles {
					heap.Pop(&t.big)
					least.Store(t.big[0].Bytes)
				}
				mu.Unlock()
			}
		}
		n.files, n.bytes = files, bytes
		p.Files.Add(files)
		p.Bytes.Add(bytes)
		n.kids = slices.Clip(n.kids) // ổ thật có hàng triệu thư mục, chỗ dư cộng lại rất nhiều
		for _, k := range n.kids {
			if k.denied {
				continue
			}
			sub := filepath.Join(dir, k.name)
			select {
			case sem <- struct{}{}:
				wg.Add(1)
				go func() { defer func() { <-sem; wg.Done() }(); visit(sub, k) }()
			default: // đủ người làm rồi thì tự đi tiếp, để không sinh ra hàng trăm nghìn goroutine
				visit(sub, k)
			}
		}
	}
	visit(root, t.root)
	wg.Wait()
	t.Part = ctx.Err() != nil
	sum(t.root)
	debug.FreeOSMemory() // trả lại phần chỉ cần trong lúc đo, vì cửa sổ có thể mở cả ngày
	slices.SortFunc(t.big, func(a, b Entry) int { return cmp.Compare(b.Bytes, a.Bytes) })
	return t, nil
}

func workersFor(root string) int {
	if osfs.Spinning(root) {
		return 1
	}
	return workers
}

func sum(n *node) {
	for _, k := range n.kids {
		sum(k)
		n.bytes += k.bytes
		n.files += k.files
		n.hidden += k.hidden
		n.part = n.part || k.part
	}
	if n.denied {
		n.hidden++
	}
}

// find đi từ gốc xuống path.
func (t *Tree) find(path string) *node {
	if osfs.Same(path, t.Root) {
		return t.root
	}
	rel, err := filepath.Rel(t.Root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return nil
	}
	n := t.root
	for _, part := range strings.Split(rel, osfs.Sep) {
		i := slices.IndexFunc(n.kids, func(k *node) bool { return k.name == part })
		if i < 0 {
			return nil
		}
		n = n.kids[i]
	}
	return n
}

// Page là con trực tiếp của một thư mục, lớn trước. File được đọc lại từ ổ vì cây chỉ giữ thư mục.
func (t *Tree) Page(path string) (Page, bool) {
	n := t.find(path)
	if n == nil {
		return Page{}, false
	}
	p := Page{Path: path, Bytes: n.bytes, Files: n.files, Denied: n.hidden, Part: n.part}
	for _, k := range n.kids {
		p.Entries = append(p.Entries, Entry{Path: filepath.Join(path, k.name), Name: k.name, Bytes: k.bytes, Files: k.files, Dir: true, Denied: k.denied, Part: k.part})
	}
	es, _ := os.ReadDir(path)
	for _, e := range es {
		fi, err := e.Info()
		if err != nil || !fi.Mode().IsRegular() && fi.Mode()&fs.ModeType != 0 {
			continue
		}
		q := filepath.Join(path, e.Name())
		p.Entries = append(p.Entries, Entry{Path: q, Name: e.Name(), Bytes: osfs.OnDisk(q, fi), Files: 1})
	}
	slices.SortStableFunc(p.Entries, func(a, b Entry) int { return cmp.Compare(b.Bytes, a.Bytes) })
	p.Total = len(p.Entries)
	p.Entries = p.Entries[:min(perPage, len(p.Entries))]
	return p, true
}

func (t *Tree) Big() []Entry { return t.big }

// Has đúng khi path nằm trong ổ đã xem.
func (t *Tree) Has(path string) bool { return osfs.Same(t.Root, path) || osfs.Within(t.Root, path) }
