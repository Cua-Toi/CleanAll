package service

import (
	"context"
	"slices"
	"strings"
	"time"

	"cleanall/internal/clean"
	"cleanall/internal/deep"
	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
	"cleanall/internal/scan"
)

// sweep là trang Quét sâu. Quét thì chỉ đọc và có việc riêng để huỷ; dọn thì dùng chung quyền dọn duy nhất với trang Dọn dẹp.
type sweep struct {
	cancel context.CancelFunc
	id     string
	items  []deep.Item
}

type DeepProgress struct {
	Files     int64 `json:"files"`
	Bytes     int64 `json:"bytes"`
	Comparing bool  `json:"comparing"`
	Read      int64 `json:"read"`
	Total     int64 `json:"total"`
}

type DeepDone struct {
	ID      string           `json:"id"`
	Items   []deep.Item      `json:"items"`
	Seconds float64          `json:"seconds"`
	Part    bool             `json:"part"` // người dùng dừng giữa chừng
	Files   int64            `json:"files"`
	Bytes   int64            `json:"bytes"`
	Room    map[string]int64 `json:"room"`
	Notes   []string         `json:"notes"`
}

// StartDeep trả về ngay; kết quả đi qua sự kiện deep:progress và deep:done.
func (a *App) StartDeep() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.deep.cancel != nil || a.job == "clean" {
		return ErrBusy
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.deep = sweep{cancel: cancel}
	go func() {
		start, p := time.Now(), &deep.Progress{}
		quit := make(chan struct{})
		go func() {
			tick := time.NewTicker(200 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-tick.C:
					a.host.Emit("deep:progress", DeepProgress{p.Files.Load(), p.Bytes.Load(), p.Comparing.Load(), p.Read.Load(), p.Total.Load()})
				case <-quit:
					return
				}
			}
		}()
		st, _ := a.e.Store.Load() // cài đặt hỏng thì vẫn cho xem, StartSweep sẽ từ chối
		rep := a.e.DeepAll(ctx, st, p)
		close(quit)
		cancel()
		id := start.Format("150405.000000000")
		a.mu.Lock()
		a.deep = sweep{id: id, items: rep.Items}
		a.mu.Unlock()
		a.host.Emit("deep:done", DeepDone{ID: id, Items: listed(rep.Items), Seconds: time.Since(start).Seconds(), Part: rep.Part, Files: p.Files.Load(), Bytes: p.Bytes.Load(), Room: room(a.e.Env.With(st.DrivesOff), rep.Items), Notes: append([]string{}, rep.Notes...)})
	}()
	return nil
}

func room(env osfs.Env, items []deep.Item) map[string]int64 {
	var ps []string
	for _, it := range items {
		if it.Kind != rules.KindBuild && it.Kind != rules.KindDev {
			ps = append(ps, it.Path)
		}
	}
	return clean.BinRoom(env, ps)
}

func listed(items []deep.Item) []deep.Item { return append([]deep.Item{}, items...) }

func (a *App) CancelDeep() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.deep.cancel != nil {
		a.deep.cancel()
	}
}

type SweepDone struct {
	CleanDone
	Items []deep.Item      `json:"items"` // những gì còn lại sau khi dọn
	Room  map[string]int64 `json:"room"`
}

// StartSweep xoá đúng những dòng đã chọn của lần quét sâu id. forever=false thì file rời đi vào Thùng rác.
func (a *App) StartSweep(id string, paths []string, forever bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	st, err := a.e.Store.Load()
	if err != nil {
		return i18n.E("File cài đặt bị hỏng nên CleanAll không biết bạn đã giữ lại những gì, và sẽ không xoá gì. Hãy đặt lại cài đặt trước.")
	}
	if id == "" || id != a.deep.id {
		return i18n.E("Kết quả quét đã cũ. Hãy quét lại rồi dọn.")
	}
	results, err := chosen(a.deep.items, paths)
	if err != nil {
		return err
	}
	ctx, err := a.begin("clean")
	if err != nil {
		return err
	}
	go func() {
		o := a.e.options(st)
		o.Trash = !forever
		run, err := a.e.Clean(ctx, "deep", o, results, func(p clean.Progress) { a.host.Emit("sweep:progress", p) })
		done := SweepDone{CleanDone: CleanDone{Run: run}}
		if err != nil {
			done.Error = err.Error()
		}
		done.Disks = a.disks(st)
		left := deep.Prune(o.Env, a.deep.items) // có thể phải đo lại, và trong lúc còn việc dọn thì không ai khác đổi danh sách
		a.mu.Lock()
		a.deep.items = left
		done.Items = listed(a.deep.items)
		done.Room = room(o.Env, done.Items)
		a.mu.Unlock()
		a.end()
		a.host.Emit("sweep:done", done)
	}()
	return nil
}

func last(r scan.Result) int {
	if r.RuleID == "d-zip" {
		return 1
	}
	return 0
}

// chosen gom các dòng đã chọn theo quy tắc. Nhóm trùng nào cũng phải còn ít nhất một bản không bị chọn và vẫn có trên máy.
func chosen(items []deep.Item, paths []string) (out []scan.Result, err error) {
	picked, going := map[string]bool{}, map[string]bool{}
	for _, p := range paths {
		picked[p] = true
	}
	for _, it := range items { // thư mục sao lưu đã đi trọn thì thứ bên trong không phải một mục riêng nữa
		within := picked[it.Inside]
		picked[it.ID] = picked[it.ID] && !within
		going[it.Path] = going[it.Path] || picked[it.ID] || within
	}
	keep := map[string]string{}
	for _, it := range items {
		if it.Group != "" && !going[it.Path] && osfs.Exists(it.Path) && (it.Keep || keep[it.Group] == "") {
			keep[it.Group] = it.Path
		}
	}
	for _, r := range rules.Deep() {
		res := scan.Result{RuleID: r.ID}
		for _, it := range items {
			if it.Rule != r.ID || !picked[it.ID] || it.Locked {
				continue
			}
			for _, u := range it.Units {
				if it.Group != "" {
					if u.Keep = keep[it.Group]; u.Keep == "" {
						return nil, i18n.E("Mỗi nhóm file trùng phải giữ lại ít nhất một bản.")
					}
				}
				if it.NewerAt != "" && !going[it.NewerAt] { // chọn cả bản mới lẫn bản cũ thì là chủ ý của người dùng
					u.Keep = it.NewerAt
				}
				if it.Rule == "d-avd" { // file .ini chỉ trỏ tới thư mục này
					u.Pair = strings.TrimSuffix(u.Path, ".avd") + ".ini"
				}
				res.Units = append(res.Units, u)
				res.Bytes += u.Bytes
			}
		}
		if len(res.Units) > 0 {
			res.Count = len(res.Units)
			out = append(out, res)
		}
	}
	// File nén đi sau cùng: phần đã giải nén ra mà cũng được chọn thì file nén trở thành bản duy nhất, và Verify sẽ giữ nó lại.
	slices.SortStableFunc(out, func(a, b scan.Result) int { return last(a) - last(b) })
	if len(out) == 0 {
		return nil, i18n.E("Chưa có mục nào để dọn.")
	}
	return out, nil
}

// RevealDeep mở vị trí của một dòng trong kết quả quét sâu.
func (a *App) RevealDeep(id string) error {
	a.mu.Lock()
	i := slices.IndexFunc(a.deep.items, func(it deep.Item) bool { return it.ID == id })
	path := ""
	if i >= 0 {
		path = a.deep.items[i].Path
	}
	a.mu.Unlock()
	if path == "" || !osfs.Exists(path) {
		return i18n.E("Mục này không còn trên máy.")
	}
	return reveal(path)
}

// OpenTrash mở Thùng rác để người dùng tự xem lại hoặc làm trống.
func (a *App) OpenTrash() error { return openTrash() }
