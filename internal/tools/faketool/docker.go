// Package faketool là Docker giả cho test: đủ các đường mà CleanAll gọi, và từ chối giống Docker thật.
package faketool

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

type Container struct {
	ID, Image, Name string
	Running         bool
	Finished        time.Time
	Volumes         []string
	Labels          map[string]string
}

type Image struct {
	ID          string
	Tags        []string
	Size, Share int64
	Created     time.Time
	Tagged      time.Time
	Parent      string
	Digests     []string
	Comment     string // của bước cuối cùng khi tạo image
}

type Volume struct {
	Name    string
	Size    int64
	Created time.Time
	Options map[string]string
}

type Docker struct {
	mu         sync.Mutex
	Containers []*Container
	Images     []*Image
	Volumes    []*Volume
	Cache      []map[string]any
	Calls      []string // mọi lệnh không chỉ đọc
}

// Edit đổi trạng thái trong lúc máy chủ đang chạy.
func (d *Docker) Edit(f func()) { d.mu.Lock(); defer d.mu.Unlock(); f() }

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func (d *Docker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	reply := func(code int, v any) { w.WriteHeader(code); _ = json.NewEncoder(w).Encode(v) }
	fail := func(code int, msg string) { reply(code, map[string]string{"message": msg}) }
	path := strings.TrimPrefix(r.URL.Path, "/v1.44")
	if r.Method != "GET" {
		d.Calls = append(d.Calls, r.Method+" "+path+"?"+r.URL.RawQuery)
	}
	users := func(kind, v string) (out []map[string]string) {
		out = []map[string]string{}
		for _, c := range d.Containers {
			if kind == "ancestor" && c.Image == v || kind == "volume" && strings.Contains(" "+strings.Join(c.Volumes, " ")+" ", " "+v+" ") {
				out = append(out, map[string]string{"Id": c.ID})
			}
		}
		return
	}
	switch {
	case path == "/info":
		reply(200, map[string]string{"ID": "gia"})
	case path == "/system/df":
		cs, is, vs := []any{}, []any{}, []any{}
		for _, c := range d.Containers {
			ms := []any{}
			for _, v := range c.Volumes {
				ms = append(ms, map[string]string{"Type": "volume", "Name": v})
			}
			cs = append(cs, map[string]any{"Id": c.ID, "ImageID": c.Image, "Names": []string{"/" + c.Name}, "SizeRw": 4096, "Labels": c.Labels, "Created": c.Finished.Unix(), "State": "exited", "Mounts": ms})
		}
		for _, i := range d.Images {
			is = append(is, map[string]any{"Id": i.ID, "RepoTags": i.Tags, "Size": i.Size, "SharedSize": i.Share, "Created": i.Created.Unix(), "Containers": len(users("ancestor", i.ID))})
		}
		for _, v := range d.Volumes {
			vs = append(vs, map[string]any{"Name": v.Name, "Driver": "local", "CreatedAt": stamp(v.Created), "Options": v.Options, "UsageData": map[string]any{"Size": v.Size, "RefCount": len(users("volume", v.Name))}})
		}
		reply(200, map[string]any{"Containers": cs, "Images": is, "Volumes": vs, "BuildCache": d.Cache})
	case path == "/containers/json":
		var f map[string][]string
		_ = json.Unmarshal([]byte(r.URL.Query().Get("filters")), &f)
		for k, v := range f {
			reply(200, users(k, v[0]))
		}
	case path == "/images/json":
		is := []any{}
		for _, i := range d.Images {
			is = append(is, map[string]string{"Id": i.ID, "ParentId": i.Parent})
		}
		reply(200, is)
	case path == "/build/prune":
		d.Cache = nil
		reply(200, map[string]int64{"SpaceReclaimed": 77 << 20})
	case strings.HasPrefix(path, "/containers/"):
		id := strings.TrimSuffix(path[len("/containers/"):], "/json")
		for n, c := range d.Containers {
			if c.ID != id {
				continue
			}
			switch {
			case r.Method == "GET":
				reply(200, map[string]any{"Id": c.ID, "Created": stamp(c.Finished), "State": map[string]any{"Running": c.Running, "StartedAt": stamp(c.Finished), "FinishedAt": stamp(c.Finished)}})
			case c.Running:
				fail(409, "cannot remove a running container")
			default:
				d.Containers = append(d.Containers[:n:n], d.Containers[n+1:]...)
				w.WriteHeader(204)
			}
			return
		}
		fail(404, "No such container")
	case strings.HasPrefix(path, "/images/"):
		id, history := strings.CutSuffix(strings.TrimSuffix(path[len("/images/"):], "/json"), "/history")
		child := func(id string) bool {
			return slices.ContainsFunc(d.Images, func(x *Image) bool { return x.Parent == id })
		}
		for n, i := range d.Images {
			at := -1
			for k, t := range i.Tags {
				if t == id {
					at = k
				}
			}
			if i.ID != id && at < 0 {
				continue
			}
			switch {
			case history:
				reply(200, []any{map[string]string{"Comment": i.Comment}})
			case r.Method == "GET":
				tagged := "0001-01-01T00:00:00Z"
				if !i.Tagged.IsZero() {
					tagged = stamp(i.Tagged)
				}
				reply(200, map[string]any{"Id": i.ID, "RepoTags": i.Tags, "RepoDigests": i.Digests, "Created": stamp(i.Created), "Metadata": map[string]string{"LastTagTime": tagged}})
			case at >= 0 && (len(i.Tags) > 1 || child(i.ID)): // Docker thật cũng chỉ gỡ tên và trả 200
				i.Tags = append(i.Tags[:at:at], i.Tags[at+1:]...)
				reply(200, []any{})
			case child(i.ID) || len(users("ancestor", i.ID)) > 0 || at < 0 && len(i.Tags) > 1:
				fail(409, "conflict: image is being used")
			default:
				d.Images = append(d.Images[:n:n], d.Images[n+1:]...)
				reply(200, []any{})
			}
			return
		}
		fail(404, "No such image")
	case strings.HasPrefix(path, "/volumes/"):
		for n, v := range d.Volumes {
			if v.Name != path[len("/volumes/"):] {
				continue
			}
			switch {
			case r.Method == "GET":
				reply(200, map[string]string{"Name": v.Name, "CreatedAt": stamp(v.Created)})
			case len(users("volume", v.Name)) > 0:
				fail(409, "volume is in use")
			default:
				d.Volumes = append(d.Volumes[:n:n], d.Volumes[n+1:]...)
				w.WriteHeader(204)
			}
			return
		}
		fail(404, "no such volume")
	default:
		fail(404, "page not found")
	}
}
