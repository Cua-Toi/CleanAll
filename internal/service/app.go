package service

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"cleanall/internal/clean"
	"cleanall/internal/guard"
	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
	"cleanall/internal/scan"
	"cleanall/internal/schedule"
	"cleanall/internal/store"
)

// Đặt lúc đóng gói bằng -ldflags -X.
var (
	Version = "1.3.0"
	Home    = "" // địa chỉ dự án, ví dụ https://github.com/<tên>/<kho>; rỗng thì giao diện không hiện liên kết
)

// Host là phần phụ thuộc cửa sổ, tách ra để test không cần mở giao diện.
type Host struct {
	Emit       func(name string, data any)
	PickFolder func(title string) (string, error)
	SetTheme   func(theme string)
	Relabel    func() // đổi ngôn ngữ những gì nằm ngoài trang web, như thanh menu của macOS
	Quit       func()
}

type App struct {
	e    *Engine
	host Host
	task schedule.Manager

	cfg     sync.Mutex // mỗi lúc chỉ một lần đồng bộ lịch với Windows; luôn khoá trước mu
	mu      sync.Mutex
	job     string // "", scan, clean
	cancel  context.CancelFunc
	scanID  string
	scope   int    // tăng mỗi khi phạm vi quét đổi; kết quả của phạm vi cũ không dùng để xoá được nữa
	stamp   string // lịch sử lúc bắt đầu quét
	look    lens   // trang Xem ổ đĩa
	deep    sweep  // trang Quét sâu
	opts    scan.Options
	results map[string]scan.Result
}

func NewApp(e *Engine, h Host) *App {
	return &App{e: e, host: h, task: e.tasks(), results: map[string]scan.Result{}}
}

type RuleInfo struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	What    string        `json:"what"`
	Effect  string        `json:"effect"`
	Cadence rules.Cadence `json:"cadence"`
	Level   rules.Level   `json:"level"`
	Admin   bool          `json:"admin"`
	Dev     bool          `json:"dev"`
	AgeDays float64       `json:"ageDays"`
	Kind    string        `json:"kind"` // nhóm ở trang Quét sâu
}

type State struct {
	Version       string         `json:"version"`
	Home          string         `json:"home"`
	OS            string         `json:"os"`       // Windows, macOS
	Language      string         `json:"language"` // vi, en: ngôn ngữ đang dùng sau khi xét hệ điều hành
	Unit          int            `json:"unit"`     // 1 KB là bao nhiêu byte
	Disks         []osfs.Disk    `json:"disks"`
	Access        bool           `json:"access"` // macOS đã cấp Full Disk Access; Windows luôn đúng
	Settings      store.Settings `json:"settings"`
	SettingsError string         `json:"settingsError"`
	Rules         []RuleInfo     `json:"rules"`
	DeepRules     []RuleInfo     `json:"deepRules"`
	Elevated      bool           `json:"elevated"`
	Sandbox       bool           `json:"sandbox"`
	DataDir       string         `json:"dataDir"`
}

func (a *App) GetState() State {
	st, err := a.e.Store.Load()
	s := State{Version: Version, Settings: st, Elevated: osfs.Elevated(), Sandbox: a.e.Env.Sandbox, DataDir: a.e.Store.Dir,
		Home: Home, OS: osfs.Name, Language: i18n.Lang(), Unit: osfs.Unit, Access: osfs.FullAccess(a.e.Env), Disks: a.disks(st)}
	if err != nil {
		s.SettingsError = err.Error()
	}
	o := scan.Options{TempAge: time.Duration(st.TempAgeDays) * 24 * time.Hour}
	info := func(r rules.Rule) RuleInfo {
		return RuleInfo{r.ID, r.Title(), i18n.T(r.What), i18n.T(r.Effect), r.Cadence, r.Level, r.Admin, r.Dev, o.Age(r).Hours() / 24, r.Kind}
	}
	for _, r := range rules.Catalog() {
		s.Rules = append(s.Rules, info(r))
	}
	for _, r := range rules.Deep() {
		s.DeepRules = append(s.DeepRules, info(r))
	}
	return s
}

// disks là mọi ổ cục bộ kể cả ổ đang tắt, ổ hệ thống đứng đầu.
func (a *App) disks(st store.Settings) []osfs.Disk {
	env, out := a.e.Env.With(st.DrivesOff), []osfs.Disk{}
	for i, r := range env.Drives {
		d, err := osfs.DiskOf(r)
		if err != nil { // ổ bị khoá BitLocker hoặc vừa rút ra
			continue
		}
		d.System, d.On = i == 0, !env.IsOff(r)
		out = append(out, d)
	}
	return out
}

func (a *App) begin(job string) (context.Context, error) {
	if a.job != "" {
		return nil, ErrBusy
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.job, a.cancel = job, cancel
	return ctx, nil
}

func (a *App) end() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
	}
	a.job, a.cancel = "", nil
}

type ScanDone struct {
	ScanID  string  `json:"scanId"`
	Seconds float64 `json:"seconds"`
	Error   string  `json:"error"`
	Stale   bool    `json:"stale"` // cài đặt đã đổi trong lúc quét, cần quét lại
	Stamp   string  `json:"stamp"` // lịch sử lúc bắt đầu quét, để biết sau đó có lượt dọn nào khác
}

// StartScan trả về ngay; kết quả đi qua sự kiện scan:item và scan:done.
func (a *App) StartScan() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	ctx, err := a.begin("scan")
	if err != nil {
		return err
	}
	a.scanID, a.results = "", map[string]scan.Result{}
	scope := a.scope
	go func() {
		start := time.Now()
		if a.e.Unfinished() {
			a.host.Emit("scan:resume", nil) // giao diện báo rõ là đang xoá nốt, vì bình thường quét không xoá gì
			a.e.Recover()
		}
		stamp := a.e.Store.Stamp()
		st, _ := a.e.Store.Load() // cài đặt hỏng thì vẫn cho xem, StartClean sẽ từ chối
		o := a.e.options(st)
		err := scan.Run(ctx, o, rules.Catalog(), func(r scan.Result) {
			a.mu.Lock()
			a.results[r.RuleID] = r
			a.mu.Unlock()
			a.host.Emit("scan:item", r)
		})
		done := ScanDone{Seconds: time.Since(start).Seconds(), Stamp: stamp}
		a.mu.Lock()
		if done.Stale = scope != a.scope; done.Stale {
			a.results = map[string]scan.Result{}
		} else if err == nil {
			done.ScanID = start.Format("150405.000000000")
			a.scanID, a.opts, a.stamp = done.ScanID, o, stamp
		} else {
			done.Error = i18n.T("Đã dừng quét.")
		}
		a.mu.Unlock()
		a.end()
		a.host.Emit("scan:done", done)
	}()
	return nil
}

func (a *App) CancelJob() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
	}
}

type UnitPage struct {
	Units []scan.Unit `json:"units"`
	Total int         `json:"total"`
}

const pageSize = 200

// GetUnits trả về các đơn vị lớn nhất của một mục.
func (a *App) GetUnits(ruleID string) UnitPage {
	a.mu.Lock()
	defer a.mu.Unlock()
	us := a.results[ruleID].Units
	p := UnitPage{Total: len(us), Units: []scan.Unit{}}
	p.Units = append(p.Units, us[:min(len(us), pageSize)]...)
	return p
}

type CleanDone struct {
	Run   store.Run   `json:"run"`
	Disks []osfs.Disk `json:"disks"`
	Error string      `json:"error"`
}

// StartClean dọn đúng các mục của lần quét scanID.
func (a *App) StartClean(scanID string, ruleIDs []string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	// Đọc cài đặt khi đã giữ khoá, để SaveSettings không chen vào giữa lúc đọc và lúc bắt đầu dọn.
	st, err := a.e.Store.Load()
	if err != nil {
		return i18n.E("File cài đặt bị hỏng nên CleanAll không biết bạn đã giữ lại những gì, và sẽ không xoá gì. Hãy đặt lại cài đặt trước.")
	}
	if scanID == "" || scanID != a.scanID {
		return i18n.E("Kết quả quét đã cũ. Hãy quét lại rồi dọn.")
	}
	// Lịch hoặc một cửa sổ khác có thể vừa dọn hay vừa đổi cài đặt.
	if a.e.Store.Stamp() != a.stamp || a.opts.TempAge != time.Duration(st.TempAgeDays)*24*time.Hour || !slices.Equal(a.opts.Env.Off, st.DrivesOff) {
		a.scanID = ""
		return i18n.E("Vừa có một lượt dọn khác hoặc cài đặt vừa đổi, nên CleanAll chưa xoá gì và đang quét lại.")
	}
	var results []scan.Result
	for _, r := range rules.Catalog() { // theo thứ tự danh mục, bỏ mã lạ và mã trùng
		for _, id := range ruleIDs {
			if res, ok := a.results[id]; ok && id == r.ID && res.Count > 0 {
				results = append(results, res)
				break
			}
		}
	}
	if len(results) == 0 {
		return i18n.E("Chưa có mục nào để dọn.")
	}
	ctx, err := a.begin("clean")
	if err != nil {
		return err
	}
	a.scanID = "" // mỗi lần quét chỉ dùng để dọn một lần
	o := a.opts
	go func() {
		run, err := a.e.Clean(ctx, "manual", o, results, func(p clean.Progress) { a.host.Emit("clean:progress", p) })
		done := CleanDone{Run: run}
		if err != nil {
			done.Error = err.Error()
		}
		done.Disks = a.disks(st)
		a.end()
		a.host.Emit("clean:done", done)
	}()
	return nil
}

// changeScope giữ quyền dọn trong lúc đổi những gì được phép xoá, để không lượt dọn nào chạy với danh sách cũ.
func (a *App) changeScope(save func() error) error {
	unlock, err := a.e.lock()
	if err != nil {
		return i18n.E("CleanAll đang dọn nên chưa đổi được mục này. Hãy đợi dọn xong hoặc bấm Dừng.")
	}
	defer unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.job == "clean" {
		return i18n.E("CleanAll đang dọn nên chưa đổi được mục này. Hãy đợi dọn xong hoặc bấm Dừng.")
	}
	return save()
}

// Patch là một thay đổi cài đặt. Trường nil thì giữ nguyên, để cửa sổ đang giữ bản cũ không ghi đè thứ nó không sửa.
type Patch struct {
	TempAgeDays *int      `json:"tempAgeDays"`
	Theme       *string   `json:"theme"`
	AskSafe     *bool     `json:"askSafe"`
	KeepLost    *bool     `json:"keepLost"`
	Language    *string   `json:"language"`
	Unpicked    *[]string `json:"unpicked"`
}

// SaveSettings đổi vài cài đặt. Đổi tuổi file tạm thì kết quả quét cũ hết hiệu lực.
func (a *App) SaveSettings(p Patch) (store.Settings, error) {
	change := func(s *store.Settings) {
		if p.TempAgeDays != nil {
			s.TempAgeDays = *p.TempAgeDays
		}
		if p.Theme != nil {
			s.Theme = *p.Theme
		}
		if p.AskSafe != nil {
			s.AskSafe = *p.AskSafe
		}
		if p.KeepLost != nil {
			s.KeepLost = *p.KeepLost
		}
		if p.Unpicked != nil {
			s.Unpicked = *p.Unpicked
		}
		if p.Language != nil {
			s.Language = *p.Language
		}
	}
	if p.TempAgeDays != nil {
		return a.update(true, change)
	}
	out, err := a.update(false, change)
	if err == nil {
		a.host.SetTheme(out.Theme)
		i18n.Set(out.Language)
		if p.Language != nil && a.host.Relabel != nil {
			a.host.Relabel()
		}
	}
	return out, err
}

// EditFolder thêm hoặc bỏ đúng một thư mục trong danh sách luôn giữ lại.
func (a *App) EditFolder(path string, add bool) (store.Settings, error) {
	return a.update(true, func(s *store.Settings) {
		s.Exclusions = slices.DeleteFunc(slices.Clone(s.Exclusions), func(x string) bool { return osfs.Same(x, path) })
		if add {
			s.Exclusions = append(s.Exclusions, path)
		}
	})
}

// SetDrive cho hoặc không cho CleanAll đụng tới một ổ.
func (a *App) SetDrive(root string, on bool) (store.Settings, error) {
	id := a.e.Env.With(nil).ID(root)
	return a.update(true, func(s *store.Settings) {
		s.DrivesOff = slices.DeleteFunc(slices.Clone(s.DrivesOff), func(x string) bool { return osfs.Same(x, root) || osfs.Same(x, id) })
		if !on {
			s.DrivesOff = append(s.DrivesOff, id)
		}
	})
}

// update ghi cài đặt. scope=true khi thay đổi làm khác những gì được phép xoá: kết quả cũ hết hiệu lực, lượt đang quét bị dừng.
func (a *App) update(scope bool, change func(*store.Settings)) (out store.Settings, err error) {
	if !scope {
		return a.e.Store.Update(change)
	}
	err = a.changeScope(func() (err error) {
		if out, err = a.e.Store.Update(change); err != nil {
			return err
		}
		a.scope++
		a.scanID = ""
		if a.job == "scan" {
			a.cancel()
		}
		return nil
	})
	return
}

func (a *App) ResetSettings() (store.Settings, error) {
	s, err := a.reset()
	if err == nil {
		a.host.SetTheme(s.Theme) // sau khi nhả khoá, vì lệnh này chờ luồng giao diện
	}
	return s, err
}

func (a *App) reset() (store.Settings, error) {
	a.cfg.Lock()
	defer a.cfg.Unlock()
	a.mu.Lock()
	a.scope++
	a.scanID = ""
	a.mu.Unlock()
	s, err := a.e.Store.Reset()
	// Đặt lại không được làm chữ trên màn hình đổi sang tiếng khác.
	if lang := i18n.Lang(); err == nil {
		if i18n.Set(s.Language); i18n.Lang() != lang {
			i18n.Set(lang)
			s, err = a.e.Store.Update(func(s *store.Settings) { s.Language = lang })
		}
	}
	if err == nil {
		err = a.task.Apply(s.Schedule)
	}
	return s, err
}

// Exclude thêm một đường dẫn vào danh sách loại trừ và bỏ nó khỏi kết quả hiện tại.
func (a *App) Exclude(path string) (st store.Settings, err error) {
	if err = a.changeScope(func() (err error) {
		st, err = a.e.Store.Update(func(s *store.Settings) { s.Exclusions = append(s.Exclusions, path) })
		return
	}); err != nil {
		return st, err
	}
	g := guard.New(a.e.Env.With(st.DrivesOff), st.Exclusions)
	var changed []scan.Result
	a.mu.Lock()
	for id, r := range a.results {
		kept := make([]scan.Unit, 0, len(r.Units))
		for _, u := range r.Units {
			if g.Excluded(u.Path) {
				r.Kept++
				r.KeptBytes += u.Bytes
				continue
			}
			kept = append(kept, u)
		}
		if len(kept) != len(r.Units) {
			r.Units = kept
			r.Tally(a.opts.Env)
			a.results[id] = r
			changed = append(changed, r)
		}
	}
	a.mu.Unlock()
	for _, r := range changed {
		a.host.Emit("scan:item", r)
	}
	return st, nil
}

type ScheduleInfo struct {
	Settings store.Settings   `json:"settings"`
	States   []schedule.State `json:"states"`
}

func (a *App) GetSchedule() ScheduleInfo {
	st, _ := a.e.Store.Load()
	return ScheduleInfo{st, a.task.States(st.Schedule, time.Now())}
}

// SaveSchedule ghi lịch và đồng bộ với Windows. Windows từ chối thì khôi phục cấu hình cũ.
func (a *App) SaveSchedule(s store.Schedule, autoOff []string) (ScheduleInfo, error) {
	a.cfg.Lock()
	defer a.cfg.Unlock()
	old, err := a.e.Store.Load()
	if err != nil {
		return ScheduleInfo{}, err
	}
	next, err := a.e.Store.Update(func(st *store.Settings) { st.Schedule, st.AutoOff = s, autoOff })
	if err != nil {
		return ScheduleInfo{}, err
	}
	if err = a.task.Apply(next.Schedule); err != nil {
		a.e.Store.Update(func(st *store.Settings) { st.Schedule, st.AutoOff = old.Schedule, old.AutoOff })
		a.task.Apply(old.Schedule)
		return ScheduleInfo{}, err
	}
	return a.GetSchedule(), nil
}

// RepairSchedule đăng ký lại lịch khi exe đã chuyển chỗ hoặc tác vụ bị xoá. Gọi lúc mở ứng dụng.
func (a *App) RepairSchedule() {
	st, err := a.e.Store.Load()
	if err != nil {
		return
	}
	for _, s := range a.task.States(st.Schedule, time.Now()) {
		if st.Schedule.Plan(s.Cadence).Enabled && (!s.Registered || s.Stale) {
			a.task.Apply(st.Schedule)
			return
		}
	}
}

func (a *App) GetHistory() []store.Run {
	h := a.e.Store.History()
	if h == nil {
		h = []store.Run{}
	}
	return h
}

// Stamp để giao diện biết có lượt dọn nào vừa chạy ngoài cửa sổ này.
func (a *App) Stamp() string { return a.e.Store.Stamp() }

// OpenBroken mở file cài đặt hỏng đã cất, để người dùng tự xem lại danh sách giữ lại.
func (a *App) OpenBroken() error {
	p := a.e.Store.Broken()
	if p == "" {
		return i18n.E("File cài đặt cũ không còn.")
	}
	return openText(p)
}

func (a *App) OpenLog(runID string) error {
	p, err := a.e.Store.LogPath(runID)
	if err != nil {
		return err
	}
	if !osfs.Exists(p) {
		return i18n.E("Nhật ký của lượt này không còn.")
	}
	return openText(p)
}

// Reveal mở Explorer tại một đường dẫn có trong kết quả quét.
func (a *App) Reveal(ruleID, path string) error {
	a.mu.Lock()
	found := false
	for _, u := range a.results[ruleID].Units {
		found = found || u.Path == path
	}
	a.mu.Unlock()
	if !found || !osfs.Exists(path) {
		return i18n.E("Mục này không còn trên máy.")
	}
	return reveal(path)
}

func (a *App) PickFolder(title string) (string, error) { return a.host.PickFolder(title) }

// OpenHome mở trang dự án trong trình duyệt để người dùng tự xem bản mới. CleanAll không tự kết nối mạng.
func (a *App) OpenHome() error {
	if !strings.HasPrefix(Home, "https://") {
		return nil
	}
	return openLink(Home + "/releases")
}

// Shutdown dừng việc đang chạy và đợi ghi xong nhật ký trước khi ứng dụng thoát.
// Sau 3 giây mà thư mục hiện tại chưa xoá xong thì bỏ dở; sổ dọn dở giúp lần mở sau xoá nốt.
func (a *App) Shutdown() {
	a.CancelJob()
	a.CancelUsage()
	a.CancelDeep()
	for i := range 100 {
		if i == 30 {
			a.e.hard.Store(true)
		}
		a.mu.Lock()
		idle := a.job == ""
		a.mu.Unlock()
		if idle {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
