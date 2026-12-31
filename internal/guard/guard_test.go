package guard

import (
	"strings"
	"testing"

	"cleanall/internal/osfs"
	"cleanall/internal/rules"
)

func TestCatalog(t *testing.T) {
	seen := map[string]bool{}
	known := map[string]bool{"home": true, "local": true, "roaming": true, "programdata": true, "windows": true, "drives": true,
		"temp": true, "outtemp": true, "gocache": true, "npm": true, "pip": true, "cargo": true, "gradle": true, "library": true, "caches": true, "logs": true}
	for _, r := range rules.Catalog() {
		if seen[r.ID] || r.ID == "" || r.Name == "" || r.What == "" || r.Effect == "" || r.Cadence == "" || r.Level == "" || r.Mode == "" {
			t.Errorf("quy tắc thiếu thông tin hoặc trùng: %+v", r)
		}
		seen[r.ID] = true
		for _, p := range r.Paths {
			name, rest, ok := strings.Cut(strings.TrimPrefix(p, "{"), "}")
			if !ok || rest != "" && !strings.HasPrefix(rest, osfs.Sep) || !known[name] || rest == "" && r.Mode == rules.Dir {
				t.Errorf("%s: mẫu không hợp lệ %s", r.ID, p)
			}
		}
		if (r.Project() || r.Mode == rules.OldVersions || r.Mode == rules.Recycle) && r.Level != rules.Review {
			t.Errorf("%s phải là review", r.ID)
		}
	}
}
