package i18n

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"cleanall/internal/osfs"
)

// Mọi câu mà mã nguồn đưa qua bộ dịch, kể cả của hệ điều hành kia, phải có bản tiếng Anh với đúng những chỗ điền.
func TestEverythingIsTranslated(t *testing.T) {
	str := `("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')`
	calls := regexp.MustCompile(`(?:i18n\.(?:T|E|Msg)\(|(?:^|[^\\\w.])t\(|/\*t\*/ ?|\bInvalid\{"\w+", |(?:h\.Log|log\.Printf|\bl\.Printf|\blog)\((?:l, )?)` + str)
	fields := regexp.MustCompile(`\b(?:Name|What|Effect|Label):\s+` + str)
	deep := regexp.MustCompile(`(?m)(?:^\s*(?:built|loose|dev)\("\w+", (?:Kind\w+, |Tool, |Artifact, )?|const again = |Label: )(.*)$`)
	lits := regexp.MustCompile(str)
	consts := regexp.MustCompile(`Reason\w+\s+= ` + str + `(?:$|\s)`)
	keys := map[string]string{}
	add := func(file, lit string) {
		if lit[0] == '\'' {
			lit = `"` + strings.ReplaceAll(strings.ReplaceAll(lit[1:len(lit)-1], `\'`, `'`), `"`, `\"`) + `"`
		}
		k, err := strconv.Unquote(lit)
		if err != nil {
			t.Errorf("%s: %s: %v", file, lit, err)
		}
		if strings.ContainsFunc(k, func(r rune) bool { return r > 127 }) || strings.Contains(k, " ") {
			keys[k] = file
		}
	}
	for _, root := range []string{"../../internal", "../../frontend/src", "../../main.go", "../../gui.go", "../../gui_darwin.go"} {
		filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				t.Fatal(err)
			}
			ext := filepath.Ext(p)
			if e.IsDir() || strings.HasSuffix(p, "_test.go") || strings.Contains(p, ".test.") || strings.HasSuffix(p, "mock.ts") || ext != ".go" && ext != ".ts" && ext != ".svelte" {
				return nil
			}
			b, _ := os.ReadFile(p)
			for _, m := range calls.FindAllStringSubmatch(string(b), -1) {
				add(p, m[1])
			}
			if strings.Contains(filepath.ToSlash(p), "/rules/") {
				for _, m := range fields.FindAllStringSubmatch(string(b), -1) {
					add(p, m[1])
				}
			}
			if strings.HasSuffix(filepath.ToSlash(p), "rules/deep.go") { // tên, mô tả, hậu quả đứng liền nhau trong một dòng
				for _, line := range deep.FindAllStringSubmatch(string(b), -1) {
					for _, m := range lits.FindAllString(line[1], -1) {
						add(p, m)
					}
				}
			}
			if strings.Contains(filepath.ToSlash(p), "/clean/") {
				for _, m := range consts.FindAllStringSubmatch(string(b), -1) {
					add(p, m[1])
				}
			}
			return nil
		})
	}
	for _, os := range []string{"Windows", "macOS"} {
		keys[os+" không cho phép"] = "clean.go"
	}
	delete(keys, "Cache ")
	delete(keys, "Cache Remote Desktop") // đã có mẫu "Cache {app}"
	var en map[string]string
	if err := json.Unmarshal(enJSON, &en); err != nil {
		t.Fatal(err)
	}
	hole := regexp.MustCompile(`\{\w+\}|%[a-z]`)
	set := func(s string) []string {
		x := hole.FindAllString(s, -1)
		slices.Sort(x)
		return slices.Compact(x)
	}
	var missing []string
	for k, file := range keys {
		if e, ok := en[k]; !ok {
			missing = append(missing, k)
		} else if !slices.Equal(set(k), set(e)) {
			t.Errorf("%s: chỗ điền khác nhau: %q / %q", file, k, e)
		}
	}
	for k := range en {
		if keys[k] == "" {
			t.Errorf("bản dịch thừa: %q", k)
		}
	}
	slices.Sort(missing)
	if len(missing) > 0 {
		b, _ := json.MarshalIndent(missing, "", " ")
		t.Errorf("thiếu %d bản dịch:\n%s", len(missing), b)
	}
}

func TestT(t *testing.T) {
	defer inEnglish.Store(false)
	english()["{n} mục"] = "{n} {n:item|items}"
	defer delete(english(), "{n} mục")
	if T("{n} mục", "n", 3) != "3 mục" {
		t.Error("vi")
	}
	Set("en")
	if T("{n} mục", "n", 1) != "1 item" || T("{n} mục", "n", 3) != "3 items" || T("lạ") != "lạ" {
		t.Error("en", T("{n} mục", "n", 1), T("{n} mục", "n", 3))
	}
	Set("vi")
	if n := int64(osfs.Unit); Size(1500*n*n) != "1,5 GB" && Size(1536*n*n) != "1,5 GB" {
		t.Error(Size(1500 * n * n))
	}
}
