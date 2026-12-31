package tools

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
)

// FakeSimctl là file thay cho simctl trong chế độ thử.
const FakeSimctl = "CLEANALL_FAKE_SIMCTL"

// simctl tìm đúng công cụ trong Xcode đang dùng. Không gọi xcrun: máy chưa có Xcode thì nó bật hộp thoại đòi cài.
var simctl = func(env osfs.Env) string {
	if env.Vars["library"] == "" {
		return ""
	}
	if env.Sandbox {
		return os.Getenv(FakeSimctl)
	}
	out, err := exec.Command("/usr/bin/xcode-select", "-p").Output()
	p := filepath.Join(strings.TrimSpace(string(out)), "usr/bin/simctl")
	if err != nil || !filepath.IsAbs(p) || !osfs.Exists(p) {
		return ""
	}
	return p
}

var run = func(ctx context.Context, exe string, wait time.Duration, args ...string) ([]byte, error) {
	ctx, stop := context.WithTimeout(ctx, wait)
	defer stop()
	c := exec.CommandContext(ctx, exe, args...)
	c.Env = append(os.Environ(), "DEVELOPER_DIR="+strings.TrimSuffix(exe, "/usr/bin/simctl"))
	return c.Output()
}

type device struct {
	UDID, Name, State         string
	IsAvailable               bool
	DataPath, LogPath         string
	DataPathSize, LogPathSize int64
	LastBootedAt              stamp
	runtime                   string
}

// last: lastBootedAt có thể đứng yên dù máy ảo vẫn được dùng, nên xét thêm những gì simulator ghi lại mỗi lần tắt mở.
func (d device) last() time.Time {
	t := d.LastBootedAt.Time
	for _, p := range []string{filepath.Join(filepath.Dir(d.DataPath), "device.plist"), d.LogPath} {
		if fi, err := os.Lstat(p); err == nil && d.DataPath != "" && p != "" {
			t = latest(t, fi.ModTime())
		}
	}
	return t
}

type runtimeImage struct {
	Identifier, Version, State, Build, RuntimeIdentifier, PlatformIdentifier string
	Deletable                                                                bool
	SizeBytes                                                                int64
	LastUsedAt                                                               stamp
}

func (r runtimeImage) name() string {
	for k, v := range map[string]string{"iphone": "iOS", "watch": "watchOS", "appletv": "tvOS", "xr": "visionOS"} {
		if strings.Contains(r.PlatformIdentifier, k) {
			return v + " " + r.Version
		}
	}
	return "Simulator " + r.Version
}

func sims(ctx context.Context, exe string) (ds []device, rs []runtimeImage, err error) {
	b, err := run(ctx, exe, 40*time.Second, "list", "-j", "devices")
	if err != nil {
		return nil, nil, err
	}
	var list struct{ Devices map[string][]device }
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, nil, err
	}
	for r, xs := range list.Devices {
		for _, d := range xs {
			d.runtime = r
			ds = append(ds, d)
		}
	}
	if b, err = run(ctx, exe, 40*time.Second, "runtime", "list", "-j"); err != nil { // Xcode 13 trở về trước chưa có lệnh này
		return ds, nil, nil
	}
	var images map[string]runtimeImage
	if err := json.Unmarshal(b, &images); err != nil {
		return ds, nil, nil
	}
	for _, r := range images {
		rs = append(rs, r)
	}
	return
}

// lastRun là lần cuối một runtime được dùng, tính cả mọi máy ảo của nó. live đúng khi có máy đang bật.
func (r runtimeImage) lastRun(ds []device) (t time.Time, live bool) {
	t = r.LastUsedAt.Time
	for _, d := range ds {
		if d.runtime != r.RuntimeIdentifier {
			continue
		}
		if d.State != "Shutdown" {
			return t, true
		}
		if !d.LastBootedAt.IsZero() {
			t = latest(t, d.last())
		}
	}
	return
}

func findSims(ctx context.Context, env osfs.Env, now time.Time) (out []Thing, notes []string) {
	exe := simctl(env)
	if exe == "" {
		return
	}
	ds, rs, err := sims(ctx, exe)
	if err != nil {
		if ctx.Err() == nil {
			notes = append(notes, i18n.T("Không xem được simulator của Xcode. Hãy mở Xcode một lần rồi quét lại."))
		}
		return
	}
	for _, d := range ds {
		// Máy có sẵn của Xcode mà chưa từng bật thì gần như không chiếm chỗ.
		if last := d.last(); d.State == "Shutdown" && !d.LastBootedAt.IsZero() && idle(last, now) {
			t := Thing{Rule: "d-simdev", ID: d.UDID, Name: d.Name, Path: filepath.Dir(d.DataPath), Bytes: d.DataPathSize + d.LogPathSize, Newest: last, Note: osOf(d.runtime)}
			if !d.IsAvailable {
				t.Note = i18n.T("Xcode không còn bản hệ điều hành để chạy máy này")
			}
			if t.Bytes >= rules.DeepMin {
				out = append(out, t)
			}
		}
	}
	for _, r := range rs {
		if last, live := r.lastRun(ds); r.Deletable && !live && idle(last, now) && r.SizeBytes > 0 && !strings.HasPrefix(r.State, "Delet") {
			out = append(out, Thing{Rule: "d-simrun", ID: r.Identifier, Name: r.name(), Bytes: r.SizeBytes, Newest: last, Pick: true})
		}
	}
	return
}

// osOf: com.apple.CoreSimulator.SimRuntime.iOS-26-5 là iOS 26.5.
func osOf(runtime string) string {
	name, v, _ := strings.Cut(runtime[strings.LastIndex(runtime, ".")+1:], "-")
	return strings.TrimSpace(name + " " + strings.ReplaceAll(v, "-", "."))
}

var uuid = regexp.MustCompile(`^[0-9A-Fa-f]{8}(?:-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}$`)

func removeSim(ctx context.Context, env osfs.Env, rule, id string, seen time.Time) error {
	exe := simctl(env)
	if exe == "" {
		return ErrGone
	}
	if !uuid.MatchString(id) {
		return errID
	}
	ds, rs, err := sims(ctx, exe)
	if err != nil {
		return errXcode
	}
	del := func(wait time.Duration, args ...string) error {
		if _, err := run(ctx, exe, wait, args...); err != nil {
			return errXcode
		}
		return nil
	}
	if rule == "d-simdev" {
		for _, d := range ds {
			if d.UDID == id {
				if d.State != "Shutdown" || d.last().After(seen) {
					return ErrFresh
				}
				return del(5*time.Minute, "delete", id)
			}
		}
		return ErrGone
	}
	for _, r := range rs {
		if r.Identifier == id {
			if last, live := r.lastRun(ds); live || last.After(seen) {
				return ErrFresh
			}
			return del(10*time.Minute, "runtime", "delete", id)
		}
	}
	return ErrGone
}
