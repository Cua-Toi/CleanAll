package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"cleanall/internal/osfs"
)

const (
	oldID  = "11111111-2222-4333-8444-555555555555"
	newID  = "21111111-2222-4333-8444-555555555555"
	emptID = "31111111-2222-4333-8444-555555555555"
	run26  = "41111111-2222-4333-8444-555555555555"
	run17  = "51111111-2222-4333-8444-555555555555"
)

// Dạng JSON lấy từ một máy Mac thật, đã thay mã và ngày.
func fakeXcode(t *testing.T) (calls *[]string, dir string, state map[string]string) {
	dir = t.TempDir()
	for _, id := range []string{oldID, newID, emptID} {
		p := filepath.Join(dir, id, "device.plist")
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, nil, 0o644)
		os.Chtimes(p, days(40), days(40))
	}
	os.Chtimes(filepath.Join(dir, newID, "device.plist"), days(2), days(2)) // simctl nói lần cuối là 40 ngày trước, nhưng máy vừa được dùng
	calls, state = &[]string{}, map[string]string{"cu": "Shutdown"}
	was, wasRun := simctl, run
	t.Cleanup(func() { simctl, run = was, wasRun })
	simctl = func(osfs.Env) string { return "simctl" }
	run = func(_ context.Context, _ string, _ time.Duration, args ...string) ([]byte, error) {
		line := strings.Join(args, " ")
		dev := func(id, name, state, booted string) string {
			return `{"lastBootedAt":` + booted + `,"dataPath":"` + filepath.ToSlash(filepath.Join(dir, id, "data")) + `","dataPathSize":6194999296,"logPath":"` + filepath.ToSlash(filepath.Join(dir, "khong-co")) + `","udid":"` + id + `","isAvailable":true,"logPathSize":884736,"state":"` + state + `","name":"` + name + `"}`
		}
		switch line {
		case "list -j devices":
			return []byte(`{"devices":{"com.apple.CoreSimulator.SimRuntime.iOS-26-5":[` + dev(newID, "moi", "Shutdown", `"2026-11-21T07:36:46Z"`) + `],
				"com.apple.CoreSimulator.SimRuntime.iOS-17-0":[` + dev(oldID, "cu", state["cu"], `"2026-11-21T07:36:46Z"`) + `,` + dev(emptID, "chua-bat", "Shutdown", "null") + `]}}`), nil
		case "runtime list -j":
			one := func(id, v, used string) string {
				return `"` + id + `":{"build":"23F77","deletable":true,"identifier":"` + id + `","kind":"Patchable Cryptex Disk Image","lastUsedAt":"` + used + `","platformIdentifier":"com.apple.platform.iphonesimulator","runtimeIdentifier":"com.apple.CoreSimulator.SimRuntime.iOS-` + strings.ReplaceAll(v, ".", "-") + `","sizeBytes":8494282293,"state":"Ready","version":"` + v + `"}`
			}
			return []byte("{" + one(run26, "26.5", "2026-11-01T11:45:11Z") + "," + one(run17, "17.0", "2026-11-01T11:45:11Z") + "}"), nil
		}
		*calls = append(*calls, line)
		return nil, nil
	}
	return
}

func TestSims(t *testing.T) {
	calls, dir, state := fakeXcode(t)
	env := osfs.SandboxEnv(t.TempDir())
	ts, notes := findSims(context.Background(), env, now)
	if len(ts) != 2 || len(notes) > 0 || len(*calls) > 0 {
		t.Fatalf("%+v %v %v", ts, notes, *calls)
	}
	d, r := byName(ts, "cu"), byName(ts, "iOS 17.0")
	if d == nil || d.ID != oldID || d.Pick || d.Note != "iOS 17.0" || osfs.Fold(d.Path) != osfs.Fold(filepath.Join(dir, oldID)) || d.Bytes != 6194999296+884736 {
		t.Errorf("%+v", d)
	}
	if r == nil || r.ID != run17 || !r.Pick {
		t.Errorf("%+v", r)
	}
	ctx := context.Background()
	state["cu"] = "Booted"
	for _, x := range ts {
		if _, err := Remove(ctx, env, x.Rule, x.ID, x.Newest); err != ErrFresh {
			t.Error("máy đang bật", x.Name, err)
		}
	}
	state["cu"] = "Shutdown"
	for _, id := range []string{"all", "unavailable", "--help", oldID + " x"} {
		if _, err := Remove(ctx, env, "d-simdev", id, now); err != errID {
			t.Error(id, err)
		}
	}
	if _, err := Remove(ctx, env, "d-simdev", "61111111-2222-4333-8444-555555555555", now); err != ErrGone {
		t.Error(err)
	}
	if len(*calls) > 0 {
		t.Error(*calls)
	}
	for _, x := range ts {
		if _, err := Remove(ctx, env, x.Rule, x.ID, x.Newest); err != nil {
			t.Error(err)
		}
	}
	slices.Sort(*calls)
	if !slices.Equal(*calls, []string{"delete " + oldID, "runtime delete " + run17}) {
		t.Error(*calls)
	}
	run = func(context.Context, string, time.Duration, ...string) ([]byte, error) {
		return nil, errors.New("exit status 1")
	}
	if _, notes := findSims(ctx, env, now); len(notes) != 1 {
		t.Error(notes)
	}
}
