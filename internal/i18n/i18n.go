// Package i18n dịch câu chữ. Khoá là chính câu tiếng Việt, nên câu nào chưa có bản dịch thì vẫn hiện được.
package i18n

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"cleanall/internal/osfs"
)

//go:embed en.json
var enJSON []byte

var english = sync.OnceValue(func() map[string]string {
	m := map[string]string{}
	if err := json.Unmarshal(enJSON, &m); err != nil {
		panic(err)
	}
	return m
})

var inEnglish atomic.Bool

// Set chọn ngôn ngữ: vi, en, hoặc system để theo hệ điều hành.
func Set(setting string) {
	if setting != "vi" && setting != "en" {
		setting = "en"
		if l := system(); len(l) > 0 && strings.HasPrefix(strings.ToLower(l[0]), "vi") {
			setting = "vi"
		}
	}
	inEnglish.Store(setting == "en")
}

var system = sync.OnceValue(osfs.Languages)

func Lang() string {
	if inEnglish.Load() {
		return "en"
	}
	return "vi"
}

var plural = regexp.MustCompile(`\{(\w+):([^{}|]*)\|([^{}|]*)\}`)

// T dịch một câu rồi thay {tên} bằng giá trị. {n:item|items} chọn dạng số ít hay số nhiều theo giá trị n.
func T(key string, kv ...any) string {
	s := key
	if inEnglish.Load() {
		if e, ok := english()[key]; ok {
			s = e
			if osfs.Name == "macOS" {
				s = strings.ReplaceAll(s, "Recycle Bin", "Trash")
			}
		}
	}
	if len(kv) == 0 {
		return s
	}
	vals := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		vals[kv[i].(string)] = fmt.Sprint(kv[i+1])
	}
	s = plural.ReplaceAllStringFunc(s, func(m string) string {
		p := plural.FindStringSubmatch(m)
		if vals[p[1]] == "1" {
			return p[2]
		}
		return p[3]
	})
	var pairs []string
	for k, v := range vals {
		pairs = append(pairs, "{"+k+"}", v)
	}
	return strings.NewReplacer(pairs...).Replace(s)
}

// Msg là lỗi cố định, dịch lúc hiện ra.
type Msg string

func (m Msg) Error() string { return T(string(m)) }

// E tạo lỗi từ một câu có tham số.
func E(key string, kv ...any) error { return errors.New(T(key, kv...)) }

// Size viết dung lượng như trình quản lý file của hệ điều hành: Windows tính 1 KB = 1024 B, macOS tính 1000 B.
func Size(n int64) string {
	const u = float64(osfs.Unit)
	v, name := float64(n)/u, "KB"
	for _, next := range []string{"MB", "GB"} {
		if math.Round(v*10)/10 < u {
			break
		}
		v, name = v/u, next
	}
	s := fmt.Sprintf("%.1f ", v) + name
	if inEnglish.Load() {
		return s
	}
	return strings.Replace(s, ".", ",", 1)
}
