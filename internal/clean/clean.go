// Package clean là nơi duy nhất trong CleanAll được xoá dữ liệu của người dùng.
package clean

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"cleanall/internal/bin"
	"cleanall/internal/deep"
	"cleanall/internal/guard"
	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
	"cleanall/internal/scan"
	"cleanall/internal/tools"
)

type Item struct {
	RuleID  string           `json:"id"`
	Bytes   int64            `json:"bytes"`   // đã lấy lại được
	Trashed int64            `json:"trashed"` // đã vào Thùng rác, chưa lấy lại được
	Count   int              `json:"count"`
	Skipped int              `json:"skipped"`
	Reason  string           `json:"reason"`           // lý do bỏ qua phổ biến nhất
	Drives  map[string]int64 `json:"drives,omitempty"` // đã lấy lại được bao nhiêu ở mỗi ổ
}

type Progress struct {
	RuleID    string `json:"id"`
	Bytes     int64  `json:"bytes"`     // đã xoá
	Processed int64  `json:"processed"` // đã xét, kể cả bỏ qua
	Total     int64  `json:"total"`
}

// Leftover là thư mục đã đổi tên để xoá. Ghi lại trước khi đổi tên để lượt sau xoá nốt nếu bị ngắt.
type Leftover struct {
	Rule string `json:"rule"`
	Root string `json:"root"`
	Path string `json:"path"`
	Was  string `json:"was"` // tên trước khi đổi
	Run  string `json:"run"` // lượt dọn đã đổi tên nó
	Big  bool   `json:"-"`   // đáng để chờ ghi hẳn xuống đĩa trước khi đổi tên
}

// Hooks là những gì lượt dọn cần từ bên ngoài.
type Hooks struct {
	Procs    func() ([]osfs.Proc, error)
	Log      func(format string, a ...any) error // lỗi thì dừng: không xoá thứ không ghi lại được
	Journal  func(Leftover) error
	Progress func(Progress)
	Hard     func() bool // đúng khi ứng dụng phải thoát ngay, không chờ xong đơn vị hiện tại
}

const (
	ReasonBusy    = "đang được dùng"
	ReasonFresh   = "vừa được dùng lại"
	ReasonDenied  = osfs.Name + " không cho phép"
	ReasonPartial = "chưa xoá xong, lượt sau sẽ xoá nốt"
)

const procEvery = 1500 * time.Millisecond

var seq atomic.Int64

// Run dọn các kết quả quét theo thứ tự. Lỗi trả về khác nil nghĩa là lượt dọn phải dừng sớm.
func Run(ctx context.Context, o scan.Options, results []scan.Result, h Hooks) (items []Item, fatal error) {
	var p Progress
	for _, r := range results {
		p.Total += r.Bytes
	}
	last := time.Time{}
	for _, res := range results {
		r, ok := rules.ByID(res.RuleID)
		if !ok || ctx.Err() != nil || fatal != nil {
			continue
		}
		it := Item{RuleID: r.ID, Drives: map[string]int64{}}
		reasons := map[string]int{}
		skip := func(n int, why, what string) {
			it.Skipped += n
			reasons[why] += n
			if err := h.Log("Giữ lại\t%s\t%s", why, what); err != nil {
				fatal = err
			}
		}
		p.RuleID = r.ID
		h.Progress(p)
		var checked time.Time
		sets := map[string]error{} // bộ cài nhiều file: nil là đủ chỗ trong Thùng rác, khác nil là đã phải bỏ cả bộ
		for i, u := range res.Units {
			if ctx.Err() != nil || fatal != nil {
				break
			}
			// Ứng dụng có thể mở lên giữa chừng, nên hỏi lại đều đặn trong lúc dọn.
			if time.Since(checked) > procEvery {
				why := ""
				if ps, err := h.Procs(); err != nil {
					why = i18n.T("không biết ứng dụng nào đang mở")
				} else if o.Procs = ps; r.Blocked(ps) != "" {
					why = i18n.T("{app} đang mở", "app", i18n.T(r.Blocked(ps)))
				} else if r.Admin && !o.Elevated {
					why = i18n.T("cần quyền quản trị")
				}
				if why != "" {
					skip(len(res.Units)-i, why, r.Title())
					for _, u := range res.Units[i:] {
						p.Processed += u.Bytes
					}
					break
				}
				checked = time.Now()
			}
			if _, seen := sets[u.Set]; u.Set != "" && !seen {
				sets[u.Set] = nil
				if sets[u.Set] = free(ctx, u, res.Units[i:], r.Shared()); sets[u.Set] == nil && o.Trash {
					sets[u.Set] = fits(o.Env, u, res.Units[i:])
				}
			}
			var files []removed
			err := sets[u.Set]
			if err == nil && r.Mode == rules.Tool {
				err = viaTool(ctx, o, r, &u)
			} else if err == nil {
				files, err = one(ctx, o, r, u, h)
			}
			if u.Set != "" && ctx.Err() == nil && osfs.Exists(u.Path) { // một phần đã mất từ trước thì các phần còn lại vẫn dọn được
				sets[u.Set] = err
			}
			if err != nil && ctx.Err() != nil && len(files) == 0 { // người dùng bấm dừng, không phải mục này có vấn đề
				break
			}
			if err != nil && (u.Tool != "" || !osfs.Exists(u.Path)) && (errors.Is(err, guard.ErrGone) || errors.Is(err, os.ErrNotExist)) {
				// Lịch hoặc chính ứng dụng đã dọn trước: không phải thứ CleanAll giữ lại.
				fatal = h.Log("Đã không còn\t%s", name(u))
			} else if err != nil {
				skip(1, explain(err), name(u))
				if errors.Is(err, errUnmark) || errors.Is(err, errNoList) { // hỏi tiếp cũng chỉ chờ rồi hỏng như vậy
					fatal = err
				}
			} else if o.Trash && r.Mode == rules.Loose {
				it.Count++
				it.Trashed += u.Bytes
				p.Bytes += u.Bytes
				fatal = h.Log("Đã chuyển vào Thùng rác\t%s\t%s", i18n.Size(u.Bytes), name(u))
			} else {
				it.Count++
				it.Bytes += u.Bytes
				if d := u.Drive(o.Env); d != "" {
					it.Drives[d] += u.Bytes
				}
				p.Bytes += u.Bytes
				fatal = h.Log("Đã xoá\t%s\t%s", i18n.Size(u.Bytes), name(u))
			}
			for _, f := range files { // kể cả khi mới xoá được một phần
				if fatal == nil {
					fatal = h.Log("  gồm\t%s\t%s", i18n.Size(f.size), f.rel)
				}
			}
			p.Processed += u.Bytes
			if now := time.Now(); now.Sub(last) > 80*time.Millisecond {
				last = now
				h.Progress(p)
			}
		}
		for why, n := range reasons {
			if n > reasons[it.Reason] {
				it.Reason = why
			}
		}
		items = append(items, it)
	}
	h.Progress(p)
	return items, fatal
}

// BinRoom là chỗ còn lại trong Thùng rác của từng ổ chứa paths. Ổ không có trong bảng thì không giới hạn.
func BinRoom(env osfs.Env, paths []string) map[string]int64 {
	out, asked := map[string]int64{}, map[string]bool{}
	for _, p := range paths {
		d := env.DriveOf(p)
		if asked[d] {
			continue
		}
		asked[d] = true
		if n, err := bin.Room(env, p); err != nil {
			out[d] = 0
		} else if n != bin.Unlimited {
			out[d] = n
		}
	}
	return out
}

// free hỏi cả bộ có file nào đang được dùng không, để bộ cài đang chạy không bị rút mất dữ liệu.
func free(ctx context.Context, u scan.Unit, rest []scan.Unit, shared bool) error {
	parent, err := osfs.Real(filepath.Dir(u.Path))
	if err != nil {
		return err
	}
	for _, x := range rest {
		if x.Set == u.Set && osfs.Exists(x.Path) {
			if err := probeFile(ctx, x.Path, parent, shared); err != nil {
				return err
			}
		}
	}
	return nil
}

// fits hỏi chỗ cho cả bộ trước khi chuyển file đầu tiên, để không có bộ cài nào bị xé đôi.
func fits(env osfs.Env, u scan.Unit, rest []scan.Unit) error {
	left, err := bin.Room(env, u.Path)
	for _, x := range rest {
		if x.Set == u.Set {
			left -= x.Bytes
		}
	}
	if err == nil && left < 0 {
		return bin.ErrSmall
	}
	return err
}

func name(u scan.Unit) string {
	if u.Path == "" {
		return u.Label
	}
	if u.Label != "" {
		return u.Path + "\t(" + u.Label + ")"
	}
	return u.Path
}

var (
	errFresh   error = i18n.Msg(ReasonFresh)
	errPartial error = i18n.Msg(ReasonPartial)
)

func explain(err error) string {
	switch {
	case errors.Is(err, errFresh), errors.Is(err, errPartial):
		return err.Error()
	case errors.Is(err, guard.ErrProtected), errors.Is(err, guard.ErrExcluded), errors.Is(err, guard.ErrLink),
		errors.Is(err, guard.ErrOutside), errors.Is(err, guard.ErrGone), errors.Is(err, guard.ErrDrive):
		return err.Error()
	case errors.Is(err, errBusy):
		return i18n.T(ReasonBusy)
	case unsupported(err):
		return i18n.T("ổ đĩa này không cho kiểm tra trước khi xoá")
	case errors.Is(err, os.ErrPermission):
		return i18n.T(ReasonDenied)
	case errors.Is(err, os.ErrNotExist): // có file bên trong vừa biến mất
		return i18n.T(ReasonFresh)
	}
	return err.Error()
}

type removed struct {
	rel  string
	size int64
}

// viaTool nhờ chính Docker hay Xcode xoá, sau khi hỏi lại xem thứ đó có vừa được dùng không.
func viaTool(ctx context.Context, o scan.Options, r rules.Rule, u *scan.Unit) (err error) {
	defer func() {
		if u.Gone != nil && (err == nil || errors.Is(err, guard.ErrGone)) {
			*u.Gone = true
		}
	}()
	if u.Tool == "log" {
		return empty(o, r, u)
	}
	if u.Path != "" && o.Guard.Excluded(u.Path) {
		return guard.ErrExcluded
	}
	freed, err := tools.Remove(ctx, o.Env, r.ID, u.Tool, u.Newest)
	if errors.Is(err, tools.ErrGone) {
		return guard.ErrGone
	}
	if err == nil && freed >= 0 {
		u.Bytes = freed
	}
	return err
}

// empty làm rỗng một file nhật ký mà chương trình khác luôn mở để ghi thêm. Xoá nó thì chỗ trống chưa được trả lại.
func empty(o scan.Options, r rules.Rule, u *scan.Unit) error {
	if err := o.Guard.Check(r, u.Root, u.Path); err != nil {
		return err
	}
	at, err := os.Lstat(u.Path)
	if err != nil {
		return err
	}
	if _, n, err := osfs.Links(u.Path); err != nil || n != 1 || !at.Mode().IsRegular() || osfs.IsReparse(at) {
		return guard.ErrLink
	}
	f, err := os.OpenFile(u.Path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !os.SameFile(at, fi) {
		return guard.ErrLink
	}
	u.Bytes = osfs.OnDisk(u.Path, at)
	return f.Truncate(0)
}

// one kiểm tra lại toàn bộ điều kiện rồi mới xoá đúng một đơn vị. Trả về các file đã xoá bên trong thư mục.
func one(ctx context.Context, o scan.Options, r rules.Rule, u scan.Unit, h Hooks) ([]removed, error) {
	parent, err := osfs.Real(filepath.Dir(u.Path))
	if err != nil {
		return nil, err
	}
	if err := o.Guard.Check(r, u.Root, u.Path); err != nil {
		return nil, err
	}
	// Từ lúc quét tới giờ người dùng có thể đã quay lại làm dự án, hoặc vừa bật máy chủ của nó.
	if project := filepath.Dir(u.Path); r.Mode == rules.NodeModules {
		if scan.Running(project, o.Procs, o.Env.Home) {
			return nil, errBusy
		}
		if scan.Touched(ctx, project, o.Now.Add(-o.Age(r)), false) {
			return nil, errFresh
		}
	}
	if r.Mode == rules.Artifact && scan.Running(u.Home, o.Procs, o.Env.Home) {
		return nil, errBusy
	}
	now, ok, err := scan.Look(ctx, r, u.Path)
	if err != nil {
		return nil, err
	}
	if !ok || now.Dir != u.Dir {
		return nil, guard.ErrLink
	}
	// Có thứ gì mới hơn lúc quét thì người dùng chưa từng thấy nó: không xoá.
	if r.Mode != rules.Recycle && r.Mode != rules.Dir && now.Newest.After(u.Newest) {
		return nil, errFresh
	}
	if r.Mode == rules.Loose && now.Bytes != max(u.Size, u.Bytes) {
		return nil, errFresh
	}
	if r.Kind != "" {
		if err := deep.Verify(ctx, o.Env, r, u); err != nil {
			return nil, err
		}
		// So nội dung một file lớn mất cả phút, nên hỏi lại lớp bảo vệ sát lúc xoá.
		if err := o.Guard.Check(r, u.Root, u.Path); err != nil {
			return nil, err
		}
	}
	shared := r.Shared()
	if r.Mode == rules.Loose && o.Trash && !u.Dir {
		if err := probeFile(ctx, u.Path, parent, shared); err != nil {
			return nil, err
		}
		return nil, bin.Trash(o.Env, u.Path)
	}
	if !u.Dir {
		if err := removeFile(ctx, u.Path, parent, shared); err != nil {
			return nil, err
		}
		if u.Pair != "" {
			_ = removeFile(ctx, u.Pair, parent, true)
		}
		return nil, nil
	}
	for _, p := range o.Procs {
		if osfs.Within(u.Path, p.Path) {
			return nil, errBusy
		}
	}
	if err := probe(ctx, u.Path, shared); err != nil {
		return nil, err
	}
	if r.Mode == rules.Loose && o.Trash {
		if err := o.Guard.Check(r, u.Root, u.Path); err != nil {
			return nil, err
		}
		return nil, bin.Trash(o.Env, u.Path)
	}
	trash := filepath.Join(filepath.Dir(u.Path), fmt.Sprintf("%s%d-%d", guard.TrashPrefix, os.Getpid(), seq.Add(1)))
	if err := h.Journal(Leftover{Rule: r.ID, Root: u.Root, Path: trash, Was: u.Path, Big: u.Bytes > 50<<20}); err != nil {
		return nil, i18n.E("không ghi được sổ dọn dở: {why}", "why", err)
	}
	// Các bước trên có thể mất vài giây, đủ để một thư mục cha bị tráo thành liên kết. Hỏi lại sát lúc đổi tên.
	if err := o.Guard.Check(r, u.Root, u.Path); err != nil {
		return nil, err
	}
	if err := os.Rename(u.Path, trash); err != nil {
		return nil, classify(err)
	}
	if u.Pair != "" {
		_ = removeFile(ctx, u.Pair, parent, true)
	}
	files, err := removeTree(trash, parent, h.Hard)
	if errors.Is(err, guard.ErrLink) { // vẫn bị tráo đúng khoảnh khắc đó: thứ vừa đổi tên không phải của mình, trả lại tên cũ
		_ = os.Rename(trash, u.Path)
	}
	return files, err
}

// Finish xoá nốt các thư mục bị ngắt giữa chừng và trả về những gì vẫn còn. log ghi vào nhật ký của lượt cũ.
func Finish(g *guard.Guard, ls []Leftover, hard func() bool, log func(l Leftover, format string, a ...any)) (left []Leftover) {
	for _, l := range ls {
		r, ok := rules.ByID(l.Rule)
		if ok && g.Away(l.Path) { // cắm lại ổ thì xoá nốt
			left = append(left, l)
			continue
		}
		if !ok || osfs.Gone(l.Path) {
			continue
		}
		if err := g.CheckLeftover(r, l.Root, l.Path); err != nil {
			if !errors.Is(err, guard.ErrOutside) { // dòng không hợp lệ thì bỏ hẳn
				left = append(left, l)
			}
			continue
		}
		parent, err := osfs.Real(filepath.Dir(l.Path))
		if err != nil {
			left = append(left, l)
			continue
		}
		files, err := removeTree(l.Path, parent, hard)
		if err != nil {
			left = append(left, l)
			log(l, "Xoá nốt được một phần\t%s", l.Was)
		} else {
			log(l, "Đã xoá nốt\t%s", l.Was)
		}
		for _, f := range files {
			log(l, "  gồm\t%s\t%s", i18n.Size(f.size), f.rel)
		}
	}
	return
}
