// Package tools hỏi Docker và Xcode xem chúng đang giữ những gì. Dữ liệu của chúng chỉ xoá được qua chính chúng.
// Find chỉ đọc. Remove chỉ được gọi từ clean.
package tools

import (
	"context"
	"errors"
	"time"

	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
)

// Thing là một thứ không dùng đã lâu.
type Thing struct {
	Rule   string
	ID     string // mã để xoá, đủ để tìm lại nó
	Name   string
	Path   string // thư mục của nó nếu mở ra xem được
	Note   string
	Bytes  int64
	Newest time.Time // lần dùng cuối, theo những gì công cụ ghi lại
	Pick   bool
	Needs  []string // các ID phải xoá cùng
}

var (
	ErrFresh  error = i18n.Msg("vừa được dùng lại")
	ErrUsed   error = i18n.Msg("còn thứ khác đang dùng")
	ErrGone         = errors.New("không còn")
	errDocker error = i18n.Msg("không nối được với Docker")
	errXcode  error = i18n.Msg("Xcode không xoá được")
	errID           = errors.New("mã không hợp lệ")
)

// Find hỏi mọi công cụ có trên máy. notes là những gì người dùng cần biết về phần chưa xem được.
func Find(ctx context.Context, env osfs.Env, now time.Time) (out []Thing, notes []string) {
	type part struct {
		things []Thing
		notes  []string
	}
	d := make(chan part, 1)
	go func() { t, n := findDocker(ctx, env, now); d <- part{t, n} }()
	out, notes = findSims(ctx, env, now)
	p := <-d
	return append(p.things, out...), append(p.notes, notes...)
}

// Remove hỏi lại trạng thái của một thứ rồi mới xoá nó. seen là lần dùng cuối mà người dùng đã thấy.
// freed âm nghĩa là công cụ không cho biết đã lấy lại bao nhiêu.
func Remove(ctx context.Context, env osfs.Env, rule, id string, seen time.Time) (freed int64, err error) {
	switch rule {
	case "d-dcon", "d-dimg", "d-dvol", "d-dcache":
		return removeDocker(ctx, env, rule, id, seen)
	case "d-simdev", "d-simrun":
		return -1, removeSim(ctx, env, rule, id, seen)
	}
	return 0, errID
}

func latest(ts ...time.Time) (t time.Time) {
	for _, x := range ts {
		if x.After(t) {
			t = x
		}
	}
	return
}

func idle(t, now time.Time) bool { return !t.IsZero() && now.Sub(t) >= rules.DeepDev }
