package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"cleanall/internal/deep"
	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
	"cleanall/internal/scan"
	"cleanall/internal/service"
	"cleanall/internal/store"
)

//go:embed all:frontend/dist
var dist embed.FS

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	// Lịch đặt trong chế độ thử mang theo thư mục giả của nó.
	if len(args) == 4 && args[2] == "--thu" {
		os.Setenv(osfs.SandboxVar, args[3])
		args = args[:2]
	}
	e := service.NewEngine()
	if len(args) == 0 || args[0] == "-Embedding" { // Windows gọi như vậy khi người dùng bấm vào thông báo
		assets, err := fs.Sub(dist, "frontend/dist")
		if err != nil {
			return 1
		}
		return gui(e, assets)
	}
	switch {
	case args[0] == "--auto" && len(args) == 2:
		return auto(e, rules.Cadence(args[1]))
	case args[0] == "--version":
		fmt.Println("CleanAll", service.Version)
		return 0
	case args[0] == "--scan" && len(args) == 1:
		return scanOnly(e)
	case args[0] == "--deep" && len(args) == 1:
		return deepOnly(e)
	}
	fmt.Fprintln(os.Stderr, i18n.T("Cách dùng: CleanAll [--scan | --deep | --auto daily|weekly|monthly | --version]"))
	return 2
}

func auto(e *service.Engine, c rules.Cadence) int {
	if c != rules.Daily && c != rules.Weekly && c != rules.Monthly {
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Minute)
	defer cancel()
	r, st, err := e.Auto(ctx, c)
	switch {
	case errors.Is(err, service.ErrBusy):
		return 3
	case errors.Is(err, store.ErrCorrupt):
		notify(i18n.T("CleanAll chưa dọn theo lịch"), i18n.T("File cài đặt bị hỏng. Mở CleanAll để đặt lại."))
		return 4
	case err != nil:
		return 5
	}
	if st.Schedule.Notify && r.Bytes > 0 && !e.Env.Sandbox {
		var free []string
		for _, root := range slices.Sorted(maps.Keys(r.Drives)) {
			if d, err := osfs.DiskOf(root); err == nil && r.Drives[root] > 0 {
				free = append(free, i18n.T("{drive} còn trống {size}", "drive", d.Drive, "size", i18n.Size(int64(d.Free))))
			}
		}
		notify(i18n.T("Đã dọn {size}", "size", i18n.Size(r.Bytes)), strings.Join(free, ", "))
	}
	return 0
}

// deepOnly in kết quả quét sâu dạng JSON, không xoá gì.
func deepOnly(e *service.Engine) int {
	st, err := e.Store.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 4
	}
	rep := e.DeepAll(context.Background(), st, &deep.Progress{})
	for _, n := range rep.Notes {
		fmt.Fprintln(os.Stderr, n)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", " ")
	enc.SetEscapeHTML(false)
	enc.Encode(rep.Items)
	return 0
}

// scanOnly in kết quả quét dạng JSON, không xoá gì. Dùng để kiểm tra độc lập với giao diện.
func scanOnly(e *service.Engine) int {
	st, err := e.Store.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 4
	}
	type row struct {
		scan.Result
		Top []string `json:"top"`
	}
	var out []row
	e.ScanAll(context.Background(), st, func(r scan.Result) {
		w := row{Result: r}
		for _, u := range r.Units[:min(5, len(r.Units))] {
			w.Top = append(w.Top, i18n.Size(u.Bytes)+"  "+filepath.Clean(u.Path))
		}
		out = append(out, w)
	})
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", " ")
	enc.SetEscapeHTML(false)
	enc.Encode(out)
	return 0
}
