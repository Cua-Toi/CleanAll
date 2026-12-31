package tools

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
)

// api là bản cũ nhất mà Docker đời mới còn nhận, và là bản mà /system/df liệt kê từng thứ một.
const api = "/v1.44"

// FakeDocker là địa chỉ Docker giả cho chế độ thử. Chế độ thử không bao giờ nối tới Docker thật.
const FakeDocker = "CLEANALL_FAKE_DOCKER"

type engine struct {
	at string
	c  *http.Client
}

func connect(env osfs.Env, at string) engine {
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		if env.Sandbox {
			return (&net.Dialer{}).DialContext(ctx, "tcp", at)
		}
		return dialLocal(ctx, at)
	}
	return engine{at, &http.Client{Transport: &http.Transport{DialContext: dial, DisableKeepAlives: true}}}
}

// engines là các Docker có thể có trên chính máy này. DOCKER_HOST và context cố ý không được đọc, vì chúng có thể trỏ tới máy chủ của người khác.
func engines(env osfs.Env) []string {
	if env.Sandbox {
		if at := os.Getenv(FakeDocker); at != "" {
			return []string{at}
		}
		return nil
	}
	return sockets(env)
}

type status struct {
	code int
	msg  string
}

func (s status) Error() string { return "Docker: " + s.msg }

func (e engine) call(ctx context.Context, method, path string, q url.Values, into any) error {
	u := url.URL{Scheme: "http", Host: "docker", Path: path, RawQuery: q.Encode()}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), nil)
	if err != nil {
		return err
	}
	res, err := e.c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		var m struct{ Message string }
		b, _ := io.ReadAll(io.LimitReader(res.Body, 4<<10))
		_ = json.Unmarshal(b, &m)
		return status{res.StatusCode, cmp.Or(m.Message, res.Status)}
	}
	if into == nil {
		_, err = io.Copy(io.Discard, res.Body)
		return err
	}
	return json.NewDecoder(res.Body).Decode(into)
}

type stamp struct{ time.Time }

// UnmarshalJSON: Docker ghi ngày lúc thì dạng chữ, lúc thì số giây, và năm 1 nghĩa là chưa từng.
func (s *stamp) UnmarshalJSON(b []byte) error {
	var n int64
	if json.Unmarshal(b, &n) == nil {
		if n > 0 { // null và 0 cũng là chưa từng
			s.Time = time.Unix(n, 0)
		}
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, strings.Trim(string(bytes.TrimSpace(b)), `"`))
	if err == nil && t.Year() > 1970 {
		s.Time = t
	}
	return nil
}

type usage struct {
	Images []struct {
		ID         string `json:"Id"`
		RepoTags   []string
		Created    stamp
		Size       int64
		SharedSize int64
	}
	Containers []struct {
		ID, ImageID, State string
		Names              []string
		Labels             map[string]string
		SizeRw             int64
		Created            stamp
		Mounts             []struct{ Type, Name string }
	}
	Volumes []struct {
		Name, Driver string
		CreatedAt    stamp
		Labels       map[string]string
		Options      map[string]string
		UsageData    *struct{ Size, RefCount int64 }
	}
	BuildCache []struct {
		InUse, Shared bool
		Size          int64
		CreatedAt     stamp
		LastUsedAt    stamp
	}
}

type container struct {
	Created stamp
	State   struct {
		Status                string
		Running, Paused       bool
		Restarting            bool
		StartedAt, FinishedAt stamp
	}
}

func (c container) last() time.Time {
	return latest(c.Created.Time, c.State.StartedAt.Time, c.State.FinishedAt.Time)
}

func (c container) live() bool { return c.State.Running || c.State.Paused || c.State.Restarting }

type image struct {
	RepoTags    []string
	RepoDigests []string
	Created     stamp
	Metadata    struct{ LastTagTime stamp }
}

func (i image) last() time.Time { return latest(i.Created.Time, i.Metadata.LastTagTime.Time) }

func findDocker(ctx context.Context, env osfs.Env, now time.Time) (out []Thing, notes []string) {
	seen := map[string]bool{}
	for _, at := range engines(env) {
		e := connect(env, at)
		var info struct{ ID string }
		quick, stop := context.WithTimeout(ctx, 10*time.Second)
		err := e.call(quick, "GET", api+"/info", nil, &info)
		stop()
		if err != nil {
			var s status
			if errors.As(err, &s) {
				notes = append(notes, i18n.T("Không xem được Docker: {why}", "why", s.msg))
				seen[at] = true
			}
			continue
		}
		if seen[info.ID] { // hai socket của cùng một Docker
			continue
		}
		seen[info.ID] = true
		long, stop := context.WithTimeout(ctx, 3*time.Minute)
		ts, err := e.find(long, now)
		stop()
		if err != nil && ctx.Err() == nil {
			notes = append(notes, i18n.T("Không xem được Docker: {why}", "why", err))
		}
		out = append(out, ts...)
	}
	slices.Sort(notes) // hai đường tới cùng một Docker thì cùng báo một lỗi
	notes = slices.Compact(notes)
	if len(seen) == 0 && ctx.Err() == nil {
		if n, ok := dockerData(env); ok && n > 0 {
			notes = append(notes, i18n.T("Docker đang tắt nên chưa xem được image, container và volume. Dữ liệu của nó đang chiếm {size}. Hãy mở Docker rồi quét lại.", "size", i18n.Size(n)))
		} else if ok {
			notes = append(notes, i18n.T("Docker đang tắt nên chưa xem được image, container và volume. Hãy mở Docker rồi quét lại."))
		}
	}
	return
}

func (e engine) find(ctx context.Context, now time.Time) (out []Thing, err error) {
	var u usage
	if err := e.call(ctx, "GET", api+"/system/df", nil, &u); err != nil {
		return nil, err
	}
	id := func(kind, x string) string { return e.at + "|" + x }
	type user struct {
		last time.Time
		ids  []string // container đã dừng lâu
		held bool     // có container đang chạy hoặc vừa dùng
	}
	images, volumes := map[string]*user{}, map[string]*user{}
	mark := func(m map[string]*user, k string, last time.Time, id string, held bool) {
		if m[k] == nil {
			m[k] = &user{}
		}
		m[k].last, m[k].held = latest(m[k].last, last), m[k].held || held
		if !held {
			m[k].ids = append(m[k].ids, id)
		}
	}
	for _, c := range u.Containers {
		var full container
		if err := e.call(ctx, "GET", api+"/containers/"+c.ID+"/json", nil, &full); err != nil {
			if gone(err) {
				continue
			}
			return nil, err
		}
		last := full.last()
		held := full.live() || !idle(last, now) || c.Labels["io.kubernetes.pod.name"] != ""
		mark(images, c.ImageID, last, id("c", c.ID), held)
		for _, m := range c.Mounts {
			if m.Type == "volume" {
				mark(volumes, m.Name, last, id("c", c.ID), held)
			}
		}
		if held {
			continue
		}
		name := c.ID[:min(12, len(c.ID))]
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		out = append(out, Thing{Rule: "d-dcon", ID: id("c", c.ID), Name: name, Bytes: c.SizeRw, Newest: last, Note: project(c.Labels)})
	}
	parents, err := e.parents(ctx)
	if err != nil {
		return nil, err
	}
	for _, i := range u.Images {
		who := images[i.ID]
		if who != nil && who.held || parents[i.ID] {
			continue
		}
		var full image
		if err := e.call(ctx, "GET", api+"/images/"+i.ID+"/json", nil, &full); err != nil {
			if gone(err) {
				continue
			}
			return nil, err
		}
		t := Thing{Rule: "d-dimg", ID: id("i", i.ID), Bytes: i.Size - max(0, i.SharedSize), Newest: full.last()}
		tags := slices.DeleteFunc(slices.Clone(i.RepoTags), func(s string) bool { return strings.Contains(s, "<none>") })
		if who != nil {
			t.Newest, t.Needs = latest(t.Newest, who.last), who.ids
			t.Note = i18n.T("Xoá kèm {n} container đã dừng", "n", len(who.ids))
		} else {
			t.Note = i18n.T("Không còn container nào. Docker không ghi lại những lần chạy bằng --rm")
			if full.Metadata.LastTagTime.IsZero() {
				t.Note = i18n.T("Không còn container nào. Ngày ghi ở đây là ngày phát hành, vì Docker không ghi ngày tải về")
			}
		}
		digests := slices.DeleteFunc(slices.Clone(full.RepoDigests), func(s string) bool { return strings.Contains(s, "<none>") })
		switch t.Name = strings.Join(tags, ", "); {
		case t.Name != "":
		case len(digests) > 0: // tải về theo mã băm
			name, sum, _ := strings.Cut(digests[0], "@sha256:")
			t.Name = name + "@" + sum[:min(12, len(sum))]
		default:
			t.Name = strings.TrimPrefix(i.ID, "sha256:")[:12]
			if who == nil && e.replaced(ctx, i.ID) {
				t.Pick, t.Note = true, i18n.T("Không còn tên, thường là bản build đã bị thay")
			} else if who == nil {
				t.Note = i18n.T("Không có tên. Có thể được tạo từ một container, nên hãy xem kỹ")
			}
		}
		if t.Bytes < i.Size/2 {
			t.Note += ". " + i18n.T("Phần dùng chung với image khác chưa tính vào đây")
		}
		if idle(t.Newest, now) && i.Size >= rules.DeepMin {
			out = append(out, t)
		}
	}
	for _, v := range u.Volumes {
		who := volumes[v.Name]
		// Volume có tuỳ chọn riêng thì dữ liệu nằm ở nơi khác, như thư mục của máy hay ổ mạng.
		if who != nil && who.held || v.Driver != "local" || len(v.Options) > 0 || v.UsageData == nil || v.UsageData.Size < rules.DeepMin || who == nil && v.UsageData.RefCount > 0 {
			continue
		}
		t := Thing{Rule: "d-dvol", ID: id("v", v.Name), Name: v.Name, Bytes: v.UsageData.Size, Newest: v.CreatedAt.Time}
		if who != nil {
			t.Newest, t.Needs = latest(t.Newest, who.last), who.ids
			t.Note = i18n.T("Xoá kèm {n} container đã dừng", "n", len(who.ids))
		} else {
			t.Note = i18n.T("Không container nào gắn. Ngày ghi ở đây là ngày tạo, vì Docker không ghi lần dùng cuối")
		}
		if p := project(v.Labels); p != "" {
			t.Note = p + ". " + t.Note
		}
		if idle(t.Newest, now) {
			out = append(out, t)
		}
	}
	cache := Thing{Rule: "d-dcache", ID: id("b", "cache"), Name: "Build cache", Pick: true}
	for _, b := range u.BuildCache {
		if last := latest(b.CreatedAt.Time, b.LastUsedAt.Time); !b.InUse && !b.Shared && idle(last, now) {
			cache.Bytes += b.Size
			cache.Newest = latest(cache.Newest, last)
		}
	}
	if cache.Bytes >= rules.DeepMin {
		out = append(out, cache)
	}
	return
}

// parents là các image còn image khác dựng trên nó. Docker nhận lệnh xoá chúng nhưng chỉ gỡ mất tên.
func (e engine) parents(ctx context.Context) (map[string]bool, error) {
	var is []struct {
		ParentID string `json:"ParentId"`
	}
	if err := e.call(ctx, "GET", api+"/images/json", url.Values{"all": {"1"}}, &is); err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, i := range is {
		if i.ParentID != "" {
			out[i.ParentID] = true
		}
	}
	return out, nil
}

// replaced đúng khi image là kết quả của một lần build. Image từ docker commit hay docker import có thể là bản duy nhất.
func (e engine) replaced(ctx context.Context, id string) bool {
	var h []struct{ Comment string }
	return e.call(ctx, "GET", api+"/images/"+id+"/history", nil, &h) == nil && len(h) > 0 && strings.HasPrefix(h[0].Comment, "buildkit")
}

func project(labels map[string]string) string {
	if p := labels["com.docker.compose.project"]; p != "" {
		return i18n.T("Dự án {name}", "name", p)
	}
	return ""
}

func gone(err error) bool {
	var s status
	return errors.As(err, &s) && s.code == http.StatusNotFound
}

// Tên volume và mã băm theo đúng những gì Docker cho phép, để không thứ gì lạ lọt vào đường dẫn.
var (
	hash   = regexp.MustCompile(`^(?:sha256:)?[0-9a-f]{12,64}$`)
	volume = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
	tagged = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:/-]*$`)
)

func removeDocker(ctx context.Context, env osfs.Env, rule, id string, seen time.Time) (int64, error) {
	at, x, _ := strings.Cut(id, "|")
	if !slices.Contains(engines(env), at) {
		return 0, errID
	}
	ctx, stop := context.WithTimeout(ctx, 10*time.Minute)
	defer stop()
	freed, err := connect(env, at).remove(ctx, rule, x, seen)
	var s status
	switch {
	case gone(err):
		return 0, ErrGone
	case errors.As(err, &s) && s.code == http.StatusConflict:
		return 0, ErrUsed
	case err != nil && !errors.As(err, &s) && !errors.Is(err, ErrFresh) && !errors.Is(err, ErrUsed) && !errors.Is(err, errID):
		return 0, errDocker
	}
	return freed, err
}

func (e engine) remove(ctx context.Context, rule, id string, seen time.Time) (int64, error) {
	never := url.Values{"force": {"0"}, "v": {"0"}}
	users := func(kind, v string) error {
		var cs []struct{ ID string }
		f, _ := json.Marshal(map[string][]string{kind: {v}})
		if err := e.call(ctx, "GET", api+"/containers/json", url.Values{"all": {"1"}, "filters": {string(f)}}, &cs); err != nil {
			return err
		}
		if len(cs) > 0 {
			return ErrUsed
		}
		return nil
	}
	switch rule {
	case "d-dcon":
		if !hash.MatchString(id) {
			return 0, errID
		}
		var c container
		if err := e.call(ctx, "GET", api+"/containers/"+id+"/json", nil, &c); err != nil {
			return 0, err
		}
		if c.live() || c.last().After(seen) {
			return 0, ErrFresh
		}
		return -1, e.call(ctx, "DELETE", api+"/containers/"+id, never, nil)
	case "d-dimg":
		if !hash.MatchString(id) {
			return 0, errID
		}
		var i image
		if err := e.call(ctx, "GET", api+"/images/"+id+"/json", nil, &i); err != nil {
			return 0, err
		}
		if i.last().After(seen) {
			return 0, ErrFresh
		}
		if err := users("ancestor", id); err != nil { // hỏi trước, để không gỡ mất vài tên rồi mới bị từ chối
			return 0, err
		}
		if parents, err := e.parents(ctx); err != nil {
			return 0, err
		} else if parents[id] {
			return 0, ErrUsed
		}
		for _, tag := range i.RepoTags {
			if !tagged.MatchString(tag) {
				continue
			}
			if err := e.call(ctx, "DELETE", api+"/images/"+tag, url.Values{"force": {"0"}}, nil); err != nil && !gone(err) {
				return 0, err
			}
		}
		if err := e.call(ctx, "DELETE", api+"/images/"+id, url.Values{"force": {"0"}}, nil); err != nil && (!gone(err) || len(i.RepoTags) == 0) {
			return 0, err
		}
		return -1, nil
	case "d-dvol":
		if !volume.MatchString(id) {
			return 0, errID
		}
		var v struct{ CreatedAt stamp }
		if err := e.call(ctx, "GET", api+"/volumes/"+id, nil, &v); err != nil {
			return 0, err
		}
		if v.CreatedAt.After(seen) {
			return 0, ErrFresh
		}
		if err := users("volume", id); err != nil {
			return 0, err
		}
		return -1, e.call(ctx, "DELETE", api+"/volumes/"+id, url.Values{"force": {"0"}}, nil)
	case "d-dcache":
		f, _ := json.Marshal(map[string][]string{"until": {fmt.Sprintf("%dh", int(rules.DeepDev.Hours()))}})
		var r struct{ SpaceReclaimed int64 }
		err := e.call(ctx, "POST", api+"/build/prune", url.Values{"all": {"1"}, "filters": {string(f)}}, &r)
		return r.SpaceReclaimed, err
	}
	return 0, errID
}
