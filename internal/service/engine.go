// Package service nối bộ quét, bộ dọn, lịch và cài đặt lại với nhau cho giao diện và dòng lệnh.
package service

import (
	"context"
	"errors"
	"os"
	"os/user"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"cleanall/internal/clean"
	"cleanall/internal/deep"
	"cleanall/internal/guard"
	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
	"cleanall/internal/scan"
	"cleanall/internal/schedule"
	"cleanall/internal/store"
)

var ErrBusy error = i18n.Msg("CleanAll đang quét hoặc dọn ở nơi khác. Hãy đợi lượt đó xong.")

type Engine struct {
	Env   osfs.Env
	Store *store.Store

	hard atomic.Bool // ứng dụng phải thoát ngay
}

func NewEngine() *Engine {
	env := osfs.NewEnv()
	e := &Engine{Env: env, Store: store.New(env)}
	st, _ := e.Store.Load()
	i18n.Set(st.Language)
	return e
}

func (e *Engine) procs() ([]osfs.Proc, error) {
	if e.Env.Sandbox {
		return nil, nil
	}
	return osfs.Processes()
}

var sid = sync.OnceValue(func() string {
	if u, err := user.Current(); err == nil {
		return u.Uid
	}
	return ""
})

func (e *Engine) options(st store.Settings) scan.Options {
	// Lỗi đọc tiến trình được xử lý ở bước dọn, nơi nó chặn việc xoá.
	ps, _ := e.procs()
	env := e.Env.With(st.DrivesOff)
	return scan.Options{
		Env: env, Guard: guard.New(env, st.Exclusions), Hidden: !osfs.FullAccess(env), TempAge: time.Duration(st.TempAgeDays) * 24 * time.Hour,
		Procs: ps, Elevated: osfs.Elevated(), SID: sid(), Now: e.now(),
	}
}

// now cho phép bản thử nghiệm trên macOS giả vờ đã qua vài ngày, vì không ai đặt lùi được giờ thay đổi của file ở đó.
func (e *Engine) now() time.Time {
	if d, err := strconv.Atoi(os.Getenv("CLEANALL_SHIFT_DAYS")); err == nil && e.Env.Sandbox {
		return time.Now().AddDate(0, 0, d)
	}
	return time.Now()
}

// lock giữ quyền dọn duy nhất trên máy cho tới khi gọi hàm trả về.
func (e *Engine) lock() (func(), error) {
	unlock, err := osfs.TryLock(e.Env, "CleanAll-engine")
	if errors.Is(err, osfs.ErrLocked) {
		return nil, ErrBusy
	}
	return unlock, err
}

// Unfinished đúng khi lượt trước bị ngắt hoặc còn thư mục xoá dở.
func (e *Engine) Unfinished() bool {
	_, ok := e.Store.Interrupted()
	return ok || slices.ContainsFunc(e.Store.Leftovers(), func(l clean.Leftover) bool { return osfs.Exists(l.Path) })
}

// Recover khép lại lượt trước nếu nó bị ngắt: ghi vào lịch sử và xoá nốt thư mục dở. Không có gì dở thì không làm gì.
func (e *Engine) Recover() {
	if !e.Unfinished() {
		return
	}
	unlock, err := e.lock()
	if err != nil {
		return // lượt đó vẫn đang chạy
	}
	defer unlock()
	e.recover()
}

// recover cần đang giữ khoá dọn.
func (e *Engine) recover() {
	logs := map[string]*store.Log{}
	defer func() {
		for _, l := range logs {
			l.Close()
		}
	}()
	logOf := func(id string) *store.Log {
		if logs[id] == nil {
			if l, err := e.Store.ResumeLog(id); err == nil {
				logs[id] = l
			}
		}
		return logs[id]
	}
	if r, ok := e.Store.Interrupted(); ok {
		r.Cancelled, r.Note = true, i18n.T("Lượt này bị ngắt giữa chừng vì máy tắt hoặc ứng dụng bị đóng. Con số có thể thiếu vài giây cuối.")
		// Đã có trong lịch sử nghĩa là lượt đó xong rồi, chỉ chưa kịp gỡ dấu.
		known := slices.ContainsFunc(e.Store.History(), func(o store.Run) bool { return o.ID == r.ID })
		if known || e.Store.Append(r) == nil {
			e.Store.ClearRunning()
		}
	}
	ls := e.Store.Leftovers()
	if len(ls) == 0 {
		return
	}
	st, err := e.Store.Load()
	if err != nil {
		return // không biết người dùng loại trừ gì
	}
	e.Store.SetLeftovers(clean.Finish(guard.New(e.Env.With(st.DrivesOff), st.Exclusions), ls, e.hard.Load,
		func(l clean.Leftover, format string, a ...any) {
			if log := logOf(l.Run); log != nil {
				_ = log.Printf(format, a...)
			}
		}))
}

// Clean dọn kết quả quét, ghi log từng đường dẫn và thêm một dòng lịch sử.
func (e *Engine) Clean(ctx context.Context, trigger string, o scan.Options, results []scan.Result, progress func(clean.Progress)) (store.Run, error) {
	unlock, err := e.lock()
	if err != nil {
		return store.Run{}, err
	}
	defer unlock()
	st, err := e.Store.Load() // đã giữ khoá nên từ đây danh sách giữ lại không đổi được nữa
	if err != nil {
		return store.Run{}, err
	}
	o.Guard = guard.New(o.Env, st.Exclusions)
	return e.clean(ctx, trigger, o, results, progress)
}

func (e *Engine) clean(ctx context.Context, trigger string, o scan.Options, results []scan.Result, progress func(clean.Progress)) (store.Run, error) {
	e.recover()
	start := time.Now()
	id, log, err := e.Store.NewLog(start)
	if err != nil {
		return store.Run{}, i18n.E("Không ghi được nhật ký nên CleanAll chưa xoá gì. Nếu ổ đã đầy hẳn, hãy xoá tay một file nhỏ rồi thử lại. Chi tiết: {why}", "why", err)
	}
	run := store.Run{ID: id, Trigger: trigger, Started: start, HasLog: true, Items: []clean.Item{}}
	if err := e.Store.SetRunning(run); err != nil {
		log.Close()
		return store.Run{}, i18n.E("Không ghi được lịch sử nên CleanAll chưa xoá gì. Chi tiết: {why}", "why", err)
	}
	last := time.Now()
	items, fatal := clean.Run(ctx, o, results, clean.Hooks{
		Procs: e.procs, Log: log.Printf, Journal: func(l clean.Leftover) error { l.Run = id; return e.Store.Journal(l) }, Hard: e.hard.Load,
		Progress: func(p clean.Progress) {
			if time.Since(last) > 2*time.Second {
				last = time.Now()
				now := run
				now.Bytes, now.Seconds = p.Bytes, time.Since(start).Seconds()
				_ = e.Store.SetRunning(now)
			}
			progress(p)
		},
	})
	if items != nil {
		run.Items = items
	}
	if err := log.Close(); fatal == nil {
		fatal = err
	}
	if fatal != nil {
		run.Note = i18n.T("Lượt dọn dừng sớm: {why}", "why", fatal)
	}
	if !e.hard.Load() { // bị thoát ép thì để nguyên sổ cho lần mở sau
		var left []clean.Leftover
		for _, l := range e.Store.Leftovers() {
			if !osfs.Gone(l.Path) || o.Guard.Away(l.Path) {
				left = append(left, l)
			}
		}
		e.Store.SetLeftovers(left)
	}
	run.Drives = map[string]int64{}
	for _, it := range run.Items {
		for d, n := range it.Drives {
			run.Drives[d] += n
		}
		run.Bytes += it.Bytes
		run.Trashed += it.Trashed
		run.Count += it.Count
		run.Skipped += it.Skipped
	}
	run.Cancelled = ctx.Err() != nil || fatal != nil
	run.Seconds = time.Since(start).Seconds()
	if err := e.Store.Append(run); err != nil {
		run.Note = i18n.T("Đã dọn xong nhưng không ghi được lịch sử: {why}", "why", err)
	} else {
		e.Store.ClearRunning()
	}
	return run, nil
}

// AutoRules là những gì lịch được phép dọn: đúng nhịp, an toàn, người dùng không tắt.
func AutoRules(c rules.Cadence, off []string, elevated bool) (out []rules.Rule) {
next:
	for _, r := range rules.Catalog() {
		if r.Cadence != c || r.Level != rules.Safe || (r.Admin && !elevated) {
			continue
		}
		for _, id := range off {
			if id == r.ID {
				continue next
			}
		}
		out = append(out, r)
	}
	return
}

func roomyDrives(env osfs.Env, gb int) (out []string) {
	for _, r := range env.Drives {
		if d, err := osfs.DiskOf(r); err == nil && !env.IsOff(r) && d.Free >= uint64(gb)*osfs.Unit*osfs.Unit*osfs.Unit {
			out = append(out, r)
		}
	}
	return
}

// tasks là lịch của hồ sơ đang dùng. Lịch bật khi thử có tên riêng và không bao giờ được đụng vào máy thật.
func (e *Engine) tasks() schedule.Manager {
	exe, _ := os.Executable()
	m := schedule.Manager{Folder: "CleanAll", Exe: exe, TmpDir: e.Store.Dir}
	if e.Env.Sandbox {
		m.Folder, m.Shift = "CleanAllTest", os.Getenv("CLEANALL_SHIFT_DAYS")
		m.Extra = schedule.Trial(strings.TrimRight(e.Env.SystemDrive, osfs.Sep)) // đã là đường dẫn đầy đủ, vì lịch chạy từ thư mục khác
	}
	return m
}

func (e *Engine) due(c rules.Cadence, st store.Settings, h []store.Run) bool {
	var last time.Time
	if i := slices.IndexFunc(h, func(r store.Run) bool { return r.Trigger == string(c) }); i >= 0 {
		last = h[i].Started
	}
	return e.tasks().Due(c, st.Schedule.Plan(c), last, time.Now())
}

const lockWait = 30 * time.Minute

// Auto chạy một nhịp theo lịch.
func (e *Engine) Auto(ctx context.Context, c rules.Cadence) (store.Run, store.Settings, error) {
	run, st, err := e.auto(ctx, c)
	if err != nil { // lịch chạy ngầm, nên lịch sử là nơi duy nhất người dùng biết nó đã không chạy
		now := time.Now()
		why := err.Error()
		if errors.Is(err, store.ErrCorrupt) {
			why = i18n.T("File cài đặt bị hỏng.")
		}
		_ = e.Store.Append(store.Run{ID: now.Format("20060102-150405"), Trigger: string(c), Started: now, Failed: true,
			Note: i18n.T("Lịch không dọn được. {why}", "why", why), Items: []clean.Item{}})
	}
	return run, st, err
}

func (e *Engine) auto(ctx context.Context, c rules.Cadence) (store.Run, store.Settings, error) {
	// Giữ khoá từ trước khi đọc cài đặt, để danh sách loại trừ không đổi giữa lúc quét và lúc xoá.
	// Máy vừa bật lại có thể chạy bù cả ba lịch cùng lúc, nên lượt đến sau phải chờ chứ không bỏ.
	unlock, err := e.lock()
	for wait := time.Now().Add(lockWait); err != nil; unlock, err = e.lock() {
		select {
		case <-ctx.Done():
			return store.Run{}, store.Settings{}, err
		case <-time.After(time.Second):
		}
		if time.Now().After(wait) {
			return store.Run{}, store.Settings{}, err
		}
	}
	defer unlock()
	st, err := e.Store.Load()
	if err != nil {
		return store.Run{}, st, err
	}
	if !st.Schedule.Plan(c).Enabled { // tác vụ còn sót lại trong Windows sau khi người dùng đã tắt lịch
		return store.Run{}, st, nil
	}
	if !e.due(c, st, e.Store.History()) {
		return store.Run{}, st, nil
	}
	o := e.options(st)
	if g := st.Schedule.OnlyBelowGB; g > 0 {
		// Ổ nào còn rộng thì lần này coi như tắt.
		roomy := roomyDrives(o.Env, g)
		if len(roomy) > 0 {
			o.Env.Off = append(slices.Clone(o.Env.Off), roomy...)
			o.Guard = guard.New(o.Env, st.Exclusions)
		}
		if !slices.ContainsFunc(o.Env.Drives, func(d string) bool { return !o.Env.IsOff(d) }) {
			id, log, err := e.Store.NewLog(time.Now())
			if err != nil {
				return store.Run{}, st, err
			}
			for _, r := range roomy {
				if d, err := osfs.DiskOf(r); err == nil {
					log.Printf("Ổ %s còn trống %s, trên ngưỡng %d GB nên chưa cần dọn.", d.Drive, i18n.Size(int64(d.Free)), g)
				}
			}
			log.Close()
			run := store.Run{ID: id, Trigger: string(c), Started: time.Now(), HasLog: true, Note: i18n.T("Các ổ còn đủ chỗ nên chưa cần dọn."), Items: []clean.Item{}}
			return run, st, e.Store.Append(run)
		}
	}
	var results []scan.Result
	if err := scan.Run(ctx, o, AutoRules(c, slices.Concat(st.AutoOff, st.Unpicked), o.Elevated), func(r scan.Result) {
		if r.Count > 0 {
			results = append(results, r)
		}
	}); err != nil {
		return store.Run{}, st, err
	}
	run, err := e.clean(ctx, string(c), o, results, func(clean.Progress) {})
	return run, st, err
}

// ScanAll quét toàn bộ danh mục, chỉ đọc.
func (e *Engine) ScanAll(ctx context.Context, st store.Settings, emit func(scan.Result)) error {
	return scan.Run(ctx, e.options(st), rules.Catalog(), emit)
}

// DeepAll quét sâu mọi ổ đang bật, chỉ đọc.
func (e *Engine) DeepAll(ctx context.Context, st store.Settings, p *deep.Progress) deep.Report {
	return deep.Run(ctx, e.options(st), p)
}
