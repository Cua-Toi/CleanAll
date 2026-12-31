package tools

import (
	"context"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"cleanall/internal/osfs"
	"cleanall/internal/tools/faketool"
)

var now = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

func days(n int) time.Time { return now.AddDate(0, 0, -n) }

func hex(c string) string { return strings.Repeat(c, 64) }

const mb = 1 << 20

func sample() *faketool.Docker {
	sha := func(c string) string { return "sha256:" + hex(c) }
	return &faketool.Docker{
		Containers: []*faketool.Container{
			{ID: hex("a"), Image: sha("1"), Name: "cu-db-1", Finished: days(40), Volumes: []string{"cu_data"}, Labels: map[string]string{"com.docker.compose.project": "cu"}},
			{ID: hex("b"), Image: sha("2"), Name: "vua-dung", Finished: days(3), Volumes: []string{"moi_data"}},
			{ID: hex("c"), Image: sha("3"), Name: "dang-chay", Finished: days(50), Running: true, Volumes: []string{"chay_data"}},
		},
		Images: []*faketool.Image{
			{ID: sha("1"), Tags: []string{"postgres:16"}, Size: 400 * mb, Share: 100 * mb, Created: days(200), Tagged: days(60)},
			{ID: sha("2"), Tags: []string{"redis:7"}, Size: 400 * mb, Created: days(200)},
			{ID: sha("3"), Tags: []string{"nginx:1"}, Size: 400 * mb, Created: days(200)},
			{ID: sha("4"), Tags: []string{"node:22", "node:lts"}, Size: 500 * mb, Created: days(200), Tagged: days(30)},
			{ID: sha("5"), Tags: []string{"vua-tai:1"}, Size: 500 * mb, Created: days(400), Tagged: days(2)}, // build từ lâu nhưng mới tải về
			{ID: sha("6"), Size: 90 * mb, Created: days(20), Comment: "buildkit.dockerfile.v0"},
			{ID: sha("7"), Size: 90 * mb, Created: days(20), Digests: []string{"mysql@sha256:" + hex("9")}},
			{ID: sha("8"), Size: 90 * mb, Created: days(20), Comment: "sua tay"}, // docker commit
			{ID: sha("e"), Tags: []string{"nen:1"}, Size: 90 * mb, Created: days(200)},
			{ID: sha("f"), Tags: []string{"con:1"}, Size: 95 * mb, Share: 95 * mb, Created: days(100), Parent: sha("e")},
		},
		Volumes: []*faketool.Volume{
			{Name: "cu_data", Size: 50 * mb, Created: days(90)}, {Name: "moi_data", Size: 50 * mb, Created: days(90)}, {Name: "chay_data", Size: 50 * mb, Created: days(90)},
			{Name: "mo-coi", Size: 60 * mb, Created: days(90)}, {Name: "vua-tao", Size: 60 * mb, Created: days(1)},
			{Name: "o-mang", Size: 60 * mb, Created: days(90), Options: map[string]string{"type": "nfs"}},
		},
		Cache: []map[string]any{
			{"Size": 30 * mb, "CreatedAt": "2026-01-02T00:00:00Z", "LastUsedAt": "2026-11-02T00:00:00Z"},
			{"Size": 11 * mb, "CreatedAt": "2026-01-02T00:00:00Z", "LastUsedAt": "2026-12-30T00:00:00Z"},
			{"Size": 13 * mb, "CreatedAt": "2026-01-02T00:00:00Z", "LastUsedAt": nil, "InUse": true},
		},
	}
}

func serve(t *testing.T, d *faketool.Docker) osfs.Env {
	s := httptest.NewServer(d)
	t.Cleanup(s.Close)
	t.Setenv(FakeDocker, s.Listener.Addr().String())
	return osfs.SandboxEnv(t.TempDir())
}

func byName(ts []Thing, name string) *Thing {
	i := slices.IndexFunc(ts, func(t Thing) bool { return t.Name == name })
	if i < 0 {
		return nil
	}
	return &ts[i]
}

func TestDockerFind(t *testing.T) {
	d := sample()
	ts, notes := findDocker(context.Background(), serve(t, d), now)
	if len(notes) > 0 || len(d.Calls) > 0 {
		t.Fatal("quét phải chỉ đọc và không có gì để báo", notes, d.Calls)
	}
	var names []string
	for _, x := range ts {
		names = append(names, x.Rule+" "+x.Name)
	}
	slices.Sort(names)
	want := []string{"d-dcache Build cache", "d-dcon cu-db-1", "d-dimg 666666666666", "d-dimg 888888888888", "d-dimg con:1", "d-dimg mysql@999999999999", "d-dimg node:22, node:lts", "d-dimg postgres:16", "d-dvol cu_data", "d-dvol mo-coi"}
	if !slices.Equal(names, want) {
		t.Fatalf("\n%q\n%q", names, want)
	}
	con := byName(ts, "cu-db-1")
	for _, n := range []string{"postgres:16", "cu_data"} {
		if x := byName(ts, n); !slices.Equal(x.Needs, []string{con.ID}) || x.Pick || !x.Newest.Equal(days(40)) {
			t.Errorf("%+v", x)
		}
	}
	if x := byName(ts, "postgres:16"); x.Bytes != 300*mb {
		t.Error("phần dùng chung với image khác không được tính", x.Bytes)
	}
	if x := byName(ts, "Build cache"); x.Bytes != 30*mb || !x.Pick {
		t.Errorf("%+v", x)
	}
	for _, x := range ts {
		if x.Pick != (x.Rule == "d-dcache" || x.Name == "666666666666") {
			t.Errorf("chọn nhanh sai: %+v", x)
		}
	}
}

func TestDockerRemove(t *testing.T) {
	d := sample()
	env := serve(t, d)
	ts, _ := findDocker(context.Background(), env, now)
	del := func(name string) error {
		x := byName(ts, name)
		_, err := Remove(context.Background(), env, x.Rule, x.ID, x.Newest)
		return err
	}
	for _, n := range []string{"postgres:16", "cu_data"} { // container chưa đi thì không ép
		if err := del(n); err != ErrUsed {
			t.Error(n, err)
		}
	}
	if len(d.Calls) > 0 {
		t.Error("bị từ chối mà vẫn đã gọi xoá", d.Calls)
	}
	for _, n := range []string{"cu-db-1", "postgres:16", "cu_data", "node:22, node:lts", "666666666666", "mo-coi"} {
		if err := del(n); err != nil {
			t.Error(n, err)
		}
		if err := del(n); err != ErrGone {
			t.Error(n, "xoá lần hai", err)
		}
	}
	x := byName(ts, "Build cache")
	if n, err := Remove(context.Background(), env, x.Rule, x.ID, x.Newest); n != 77*mb || err != nil {
		t.Error(n, err)
	}
	if len(d.Containers) != 2 || len(d.Images) != 7 || len(d.Volumes) != 4 {
		t.Error("xoá nhầm", len(d.Containers), len(d.Images), len(d.Volumes))
	}
	for _, c := range d.Calls {
		if strings.Contains(c, "force=1") || strings.Contains(c, "v=1") || strings.Contains(c, "prune") && !strings.Contains(c, "240h") {
			t.Error(c)
		}
	}
}

// Giữa lúc quét và lúc xoá, người dùng quay lại dùng chúng.
func TestDockerUsedAgain(t *testing.T) {
	d := sample()
	env := serve(t, d)
	ts, _ := findDocker(context.Background(), env, now)
	d.Edit(func() {
		d.Containers[0].Running = true
		d.Images[3].Tagged = now
		d.Volumes[3].Created = now
		d.Containers = append(d.Containers, &faketool.Container{ID: hex("d"), Image: d.Images[5].ID, Finished: now})
	})
	for name, want := range map[string]error{"cu-db-1": ErrFresh, "node:22, node:lts": ErrFresh, "mo-coi": ErrFresh, "666666666666": ErrUsed} {
		x := byName(ts, name)
		if _, err := Remove(context.Background(), env, x.Rule, x.ID, x.Newest); err != want {
			t.Error(name, err)
		}
	}
	if len(d.Calls) > 0 {
		t.Error(d.Calls)
	}
}

// Docker trả 200 rồi chỉ gỡ mất tên, nếu còn image khác dựng trên nó.
func TestDockerParentKeepsItsName(t *testing.T) {
	d := sample()
	env := serve(t, d)
	i := d.Images[8]
	if _, err := Remove(context.Background(), env, "d-dimg", engines(env)[0]+"|"+i.ID, now); err != ErrUsed || len(i.Tags) != 1 || len(d.Calls) > 0 {
		t.Error(err, i.Tags, d.Calls)
	}
}

func TestDockerIDs(t *testing.T) {
	d := sample()
	env := serve(t, d)
	at := engines(env)[0]
	for rule, id := range map[string]string{"d-dcon": at + "|../images/x", "d-dimg": at + "|node:22", "d-dvol": at + "|a/../../x", "d-dcache": "may-khac:2375|cache", "d-node": at + "|x"} {
		if _, err := Remove(context.Background(), env, rule, id, now); err != errID {
			t.Error(rule, err)
		}
	}
	t.Setenv(FakeDocker, "")
	t.Setenv("DOCKER_HOST", "tcp://may-khac:2375")
	if len(engines(env)) > 0 {
		t.Error("chế độ thử không được tự tìm Docker")
	}
	env.Sandbox = false
	for _, s := range engines(env) {
		if strings.Contains(s, "may-khac") {
			t.Error("không được nối tới Docker ở máy khác")
		}
	}
}

func TestDockerBroken(t *testing.T) {
	env := serve(t, sample())
	t.Setenv(FakeDocker, "127.0.0.1:1")
	if ts, _ := findDocker(context.Background(), env, now); ts != nil {
		t.Error(ts)
	}
	if _, err := Remove(context.Background(), env, "d-dvol", "127.0.0.1:1|x", now); err != errDocker {
		t.Error(err)
	}
}
