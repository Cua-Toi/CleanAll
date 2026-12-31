package main

import (
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/service"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const csp = "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'"

func gui(e *service.Engine, assets fs.FS) int {
	var win *application.WebviewWindow
	var app *application.App

	svc := service.NewApp(e, service.Host{
		Emit: func(n string, d any) { app.Event.Emit(n, d) },
		PickFolder: func(title string) (string, error) {
			return app.Dialog.OpenFile().CanChooseFiles(false).CanChooseDirectories(true).SetTitle(title).AttachToWindow(win).PromptForSingleSelection()
		},
		SetTheme: func(theme string) { application.InvokeSync(func() { paint(win, theme) }) },
		Relabel:  func() { application.InvokeSync(func() { menus(app) }) },
		Quit:     func() { app.Quit() },
	})

	// Cổng gỡ lỗi cho kiểm thử tự động, chỉ mở được khi đang làm việc trên thư mục giả.
	var browserArgs []string
	if port := os.Getenv("CLEANALL_DEBUG_PORT"); port != "" && e.Env.Sandbox {
		browserArgs = append(browserArgs, "--remote-debugging-port="+port)
	}

	st, _ := e.Store.Load()
	title, id := "CleanAll", "vn.cleanall.app"
	if osfs.Elevated() {
		id += ".admin" // để bản quyền quản trị mở được khi bản thường chưa kịp đóng
	}
	if e.Env.Sandbox {
		title, id = i18n.T("CleanAll (chế độ thử)"), id+e.Env.Tag()
	}
	bg := application.NewRGB(0xe8, 0xec, 0xf2)
	if isDark(st.Theme) {
		bg = application.NewRGB(0x18, 0x20, 0x34)
	}
	opts := application.WebviewWindowOptions{
		Name: "main", Title: title, URL: "/", Width: 1220, Height: 800, MinWidth: 860, MinHeight: 600,
		BackgroundColour: bg, DefaultContextMenuDisabled: true,
	}
	dress(&opts, st.Theme)

	app = application.New(application.Options{
		Name:        "CleanAll",
		Description: i18n.T("Dọn file thừa an toàn, theo ngày, tuần và tháng"),
		LogLevel:    slog.LevelError,
		Services:    []application.Service{application.NewService(svc)},
		Assets: application.AssetOptions{
			Handler:        application.BundledAssetFileServer(assets),
			DisableLogging: true,
			Middleware: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Security-Policy", csp)
					next.ServeHTTP(w, r)
				})
			},
		},
		OnShutdown: svc.Shutdown,
		SingleInstance: &application.SingleInstanceOptions{UniqueID: id, OnSecondInstanceLaunch: func(application.SecondInstanceData) {
			if win != nil {
				win.Restore()
				win.Focus()
			}
		}},
		Mac:     application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Windows: application.WindowsOptions{WebviewUserDataPath: filepath.Join(e.Store.Dir, "webview"), AdditionalBrowserArgs: browserArgs},
	})
	menus(app)
	win = app.Window.NewWithOptions(opts)
	if !e.Env.Sandbox {
		go svc.RepairSchedule()
	}
	if err := app.Run(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		os.WriteFile(filepath.Join(e.Store.Dir, "loi-khoi-dong.txt"), []byte(err.Error()), 0o600)
		return 1
	}
	return 0
}
