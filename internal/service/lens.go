package service

import (
	"context"
	"slices"
	"time"

	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/usage"
)

// lens là trang Xem ổ đĩa. Nó chỉ đọc nên chạy song song với quét và dọn được, và có việc riêng để huỷ.
type lens struct {
	cancel context.CancelFunc
	tree   *usage.Tree
}

type UsageProgress struct {
	Files int64 `json:"files"`
	Bytes int64 `json:"bytes"`
}

type UsageDone struct {
	Root    string  `json:"root"`
	Seconds float64 `json:"seconds"`
	Part    bool    `json:"part"` // người dùng dừng giữa chừng: có số, nhưng còn thiếu
	Error   string  `json:"error"`
}

// StartUsage trả về ngay; kết quả đi qua sự kiện usage:progress và usage:done.
func (a *App) StartUsage(root string) error {
	env := a.e.Env.With(nil)
	if !slices.ContainsFunc(env.Drives, func(d string) bool { return osfs.Same(d, root) }) {
		return i18n.E("Ổ này không còn cắm vào máy.")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.look.cancel != nil {
		return ErrBusy
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.look = lens{cancel: cancel}
	go func() {
		start, p := time.Now(), &usage.Progress{}
		tick := time.NewTicker(200 * time.Millisecond)
		quit := make(chan struct{})
		go func() {
			for {
				select {
				case <-tick.C:
					a.host.Emit("usage:progress", UsageProgress{p.Files.Load(), p.Bytes.Load()})
				case <-quit:
					return
				}
			}
		}()
		tree, err := usage.Walk(ctx, root, env.Elsewhere(root), env.Private(), p)
		tick.Stop()
		close(quit)
		done := UsageDone{Root: root, Seconds: time.Since(start).Seconds()}
		if done.Part = err == nil && tree.Part; err != nil {
			done.Error = i18n.T("Không đọc được ổ này. Chi tiết: {why}", "why", err)
		}
		a.mu.Lock()
		a.look = lens{tree: tree}
		a.mu.Unlock()
		cancel()
		a.host.Emit("usage:done", done)
	}()
	return nil
}

func (a *App) CancelUsage() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.look.cancel != nil {
		a.look.cancel()
	}
}

func (a *App) treeNow() *usage.Tree {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.look.tree
}

func (a *App) GetUsage(path string) (usage.Page, error) {
	if t := a.treeNow(); t != nil {
		if p, ok := t.Page(path); ok {
			if p.Entries == nil {
				p.Entries = []usage.Entry{}
			}
			return p, nil
		}
	}
	return usage.Page{}, i18n.E("Thư mục này không còn trên máy. Hãy xem lại ổ.")
}

func (a *App) GetBigFiles() []usage.Entry {
	if t := a.treeNow(); t != nil {
		return append([]usage.Entry{}, t.Big()...)
	}
	return []usage.Entry{}
}

// RevealUsage mở vị trí của một mục trong ổ vừa xem. Xoá hay không là việc của người dùng, ở nơi có Thùng rác.
func (a *App) RevealUsage(path string) error {
	if t := a.treeNow(); t == nil || !t.Has(path) || !osfs.Exists(path) {
		return i18n.E("Mục này không còn trên máy.")
	}
	return reveal(path)
}
