package deep

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"cleanall/internal/guard"
	"cleanall/internal/osfs"
)

func (w *world) date(p string, days int) string {
	at := time.Now().AddDate(0, 0, days) // ngày tới, vì không ai đặt lùi được ctime trên macOS
	if err := os.Chtimes(w.at(p), at, at); err != nil {
		w.t.Fatal(err)
	}
	return p
}

func TestBackups(t *testing.T) {
	w := newWorld(t, "Documents/Backup/giu/quan-trong")
	w.o.Now = time.Now().AddDate(0, 0, 5) // bản mới tạo tuần này cũng phải thấy
	seed := 1000
	big := func(p string) string { seed++; w.put(p, noise(seed, 6*mb)); return p }
	yes := []string{
		big(".app-backups/app-home-20261227.tgz"),
		big("Documents/ke-toan.bak"),
		big("Documents/Sao lưu hợp đồng.zip"),
		big("D:/db/shop.sql.bak2"),
		big("D:/may/o-c.tibx"),
		big("D:/Backup/anh-cu.img"),
		big("D:/code/go/backups/2026/shop.sql.gz"),
		big(".tool/state.db.bak-20261214"),
		big("D:/may/cau-hinh.old"),
	}
	folders := []string{"D:/Backup/May cu", "D:/web/shop.old-20261109-052208", ".tool/profiles/desktop.bak-20261008", "D:/Backup/AppData", "D:/MyBackup/cu", "D:/SaoLuuAnh/2024", ".tool/backups/phien-1", ".app-backups/may"}
	for _, d := range folders {
		big(d + "/sau/du-lieu.bin")
	}
	w.put("D:/code/go/go.mod", nil)
	big("Documents/Backup/giu/khac.tar")
	for i := range 4 {
		w.put(fmt.Sprintf("D:/Backup anh/%d.jpg", i), noise(100+i, 2*mb))
		w.put(fmt.Sprintf("D:/Backup/le-%d.jpg", i), noise(200+i, 2*mb))
	}
	no := []string{
		big("D:/code/go/assets/backup-hero.mp4"),
		big("D:/feedbackup/x/y.bin"),
		big("D:/code/go/backup/engine.wav"), // mã nguồn của dự án
		big("D:/phan-mem/backup.dll"),
		big("D:/phan-mem/backup-tool.jar"),
		big("D:/OneDrive/Backup/x.zip"),
		big("D:/FileHistory/Backup/x.zip"),
		big(".gradle/backup/x.zip"),
		big(".tool/model.bin"),
		big("Documents/feedback-bakery.bin"),
		big("Documents/Backup/giu/quan-trong/x.zip"),
		big("D:/game/Backup/save.dat"),
		big("D:/EasyBackup Tool/data/engine.dat"),
	}
	w.put("D:/game/game.exe", noise(50, mb))
	w.touch("D:/game/a.dll", "D:/game/b.dll", "D:/EasyBackup Tool/main.exe")
	items := w.run()
	w.want(items, "d-backup", yes...)
	w.want(items, "", no...)
	for _, d := range folders {
		it := find(items, w.at(d))
		if it == nil || it.Rule != "d-backup" || !it.Dir || it.Bytes < 6*mb || it.Units[0].Size != it.Bytes {
			t.Errorf("%s: %+v", d, it)
		}
	}
	for _, it := range items {
		if it.Pick {
			t.Errorf("%s không được tự gợi ý", it.Path)
		}
	}
	if it := find(items, w.at("Documents/Backup/giu")); it != nil {
		t.Error("thư mục có phần phải giữ lại vẫn được liệt kê")
	}
	if it := find(items, w.at("Documents/Backup/giu/khac.tar")); it == nil || it.Note == "" {
		t.Error("một phần phải giữ lại không được làm ẩn phần còn lại")
	}
	if a, b := find(items, w.at(".tool/backups/phien-1")), find(items, w.at(".app-backups/may")); a == nil || a.Note == "" || b == nil || b.Note != "" {
		t.Errorf("ghi chú của thư mục trong công cụ sai: %+v %+v", a, b)
	}
	if a, b := find(items, w.at("D:/Backup anh")), find(items, w.at("D:/Backup/le-0.jpg")); a == nil || !a.Dir || a.Files != 4 || b == nil || b.Dir || b.Path != w.at("D:/Backup") || len(b.Units) != 4 {
		t.Errorf("file nhỏ trong thư mục sao lưu: %+v %+v", a, b)
	}
	if a, b := find(items, w.at(yes[0])), find(items, w.at(yes[7])); a == nil || b == nil || a.Note != "" || b.Note == "" {
		t.Errorf("ghi chú về thư mục của công cụ sai: %+v %+v", a, b)
	}
}

func TestBackupSeries(t *testing.T) {
	w := newWorld(t)
	seed := 2000
	set := func(p string, days int) {
		seed++
		w.put(p, noise(seed, 6*mb))
		w.date(p, days)
	}
	set("D:/a/shop-20260101.sql.gz", 1) // cùng loại, bản 0301 mới nhất
	set("D:/a/shop-20260201.sql.gz", 2)
	set("D:/a/shop-20260301.sql.gz", 3)
	set("D:/Backup/kho-20260101-001.zip", 1) // hai phần của một bản
	set("D:/Backup/kho-20260101-002.zip", 2)
	for i := 1; i <= 3; i++ {
		set(fmt.Sprintf("D:/Backup/bo-20260101-000%d.zip", i), i)
		set(fmt.Sprintf("D:/Backup/bo6-20260101-00000%d.zip", i), i)
	}
	w.put("D:/Backup/cut-20260101.zip", noise(3000, 13*mb))
	w.date("D:/Backup/cut-20260101.zip", 1)
	set("D:/Backup/cut-20260201.zip", 2)
	set("D:/Backup/gio-2026-01-01_02-30.zip", 1)
	set("D:/Backup/gio-2026-01-02_02-31.zip", 2)
	set("D:/Backup/IMG_20260101.mov", 1) // không phải các bản của cùng một thứ
	set("D:/Backup/IMG_20260201.mov", 2)
	set("D:/Backup/x-20260301.zip", 1) // tên và ngày nói khác nhau
	set("D:/Backup/x-20260201.zip", 2)
	set("D:/Backup/may-inc-20260101.zip", 1) // bản nối tiếp cần đủ cả chuỗi
	set("D:/Backup/may-inc-20260201.zip", 2)
	set("D:/a/db.bak-20260101/f", 1)
	set("D:/a/db.bak-20260201/f", 2)
	w.put("D:/a/shop.sql", nil)
	// shop-*.sql.gz nằm ngoài thư mục sao lưu thì không có dấu hiệu gì, chuyển vào trong mới tính.
	if err := os.Rename(w.at("D:/a"), w.at("D:/kho-backup")); err != nil {
		t.Fatal(err)
	}
	items := w.run()
	newer := map[string]string{
		"D:/kho-backup/shop-20260101.sql.gz": "shop-20260301.sql.gz", "D:/kho-backup/shop-20260201.sql.gz": "shop-20260301.sql.gz", "D:/kho-backup/shop-20260301.sql.gz": "",
		"D:/Backup/kho-20260101-001.zip": "", "D:/Backup/IMG_20260101.mov": "", "D:/Backup/x-20260301.zip": "", "D:/Backup/x-20260201.zip": "", "D:/Backup/may-inc-20260101.zip": "",
		"D:/Backup/bo-20260101-0001.zip": "", "D:/Backup/bo6-20260101-000001.zip": "", "D:/Backup/cut-20260101.zip": "", "D:/Backup/gio-2026-01-01_02-30.zip": "gio-2026-01-02_02-31.zip",
		"D:/kho-backup/db.bak-20260101": "db.bak-20260201", "D:/kho-backup/db.bak-20260201": "",
	}
	for p, n := range newer {
		if it := find(items, w.at(p)); it == nil || it.Newer != n {
			t.Errorf("%s: muốn %q, có %+v", p, n, it)
		}
	}
	os.Remove(w.at("D:/kho-backup/shop-20260301.sql.gz"))
	items = Prune(w.env, items)
	if a, b := find(items, w.at("D:/kho-backup/shop-20260101.sql.gz")), find(items, w.at("D:/kho-backup/shop-20260201.sql.gz")); a.Newer != "shop-20260201.sql.gz" || b.Newer != "" {
		t.Errorf("bản mới nhất vừa đi: %+v %+v", a, b)
	}
}

func TestInsideBackup(t *testing.T) {
	w := newWorld(t)
	b := noise(70, 6*mb)
	w.put("D:/Backup/May cu/tai/AppSetup.exe", noise(71, 6*mb))
	w.put("D:/Backup/May cu/phim.raw", b)
	w.put("Pictures/phim.raw", b)
	w.put("D:/Backup/May cu/db.bak", noise(72, 6*mb))
	items := w.run()
	out := find(items, w.at("D:/Backup/May cu"))
	if out == nil {
		t.Fatal("thiếu thư mục sao lưu")
	}
	for _, p := range []string{"D:/Backup/May cu/tai/AppSetup.exe", "D:/Backup/May cu/phim.raw"} {
		if it := find(items, w.at(p)); it == nil || it.Inside != out.ID {
			t.Errorf("%s: %+v", p, it)
		}
	}
	w.want(items, "", "D:/Backup/May cu/db.bak") // đã nằm trong dòng của cả thư mục
	if it := find(items, w.at("Pictures/phim.raw")); it == nil || it.Inside != "" || it.Pick {
		t.Errorf("%+v", it)
	}
	os.Remove(w.at("D:/Backup/May cu/tai/AppSetup.exe"))
	was := out.Bytes
	if it := find(Prune(w.env, items), w.at("D:/Backup/May cu")); it == nil || it.Bytes != was-6*mb || it.Units[0].Size != it.Bytes {
		t.Errorf("chưa đo lại: %+v", it)
	}
}

func TestPhoneBackup(t *testing.T) {
	w := newWorld(t)
	dir := filepath.Join(w.env.Local, "MobileSync", "Backup")
	if w.env.Roaming != "" {
		dir = filepath.Join(w.env.Roaming, "Apple Computer", "MobileSync", "Backup")
	}
	p := filepath.Join(dir, "00008110-0011")
	os.MkdirAll(filepath.Join(p, "ab"), 0o755)
	os.WriteFile(filepath.Join(p, "ab", "ab01"), noise(80, 6*mb), 0o644)
	os.WriteFile(filepath.Join(p, "Info.plist"), []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>Applications</key><dict><key>x</key><string>y</string></dict><key>Device Name</key><string>iPhone của Mai &amp; Lan</string></dict></plist>`), 0o644)
	os.MkdirAll(filepath.Join(dir, "khac"), 0o755)
	it := find(w.run(), p)
	if it == nil || it.Name != "iPhone của Mai & Lan" || it.Note == "" || it.Units[0].Root == "" {
		t.Fatalf("%+v", it)
	}
	w.o.Guard = guard.New(w.env, []string{dir})
	if it := find(w.run(), p); it != nil || !osfs.Exists(p) {
		t.Error("nơi luôn giữ lại vẫn được liệt kê")
	}
}

func TestSnapshotBesideOriginal(t *testing.T) {
	w := newWorld(t)
	seed := 4000
	set := func(p string, days int) {
		seed++
		w.put(p, noise(seed, 6*mb))
		w.date(p, days)
	}
	set(".app/x", 1)
	set(".app-backup/plugins/a", 1) // bản chụp của .app: một dòng
	set(".app-backup/cache/b", 1)
	set(".memo/x", 1)
	set(".memo-backups/20261218-truoc/a", 1) // nơi chứa nhiều bản
	set(".memo-backups/20261219-truoc/a", 2)
	set(".tool/backup-vibe-20261214-190902/vibe-dir/a", 1)
	set("D:/Backup/2026-01-01/a", 1)
	set("D:/Backup/2026-01-02/a", 2)
	set("D:/Backup/Ảnh 2026-01-01/a", 1)
	set("D:/Backup/Ảnh 2026-01-02/a", 2)
	items := w.run()
	for p, newer := range map[string]string{
		".app-backup": "", ".memo-backups/20261218-truoc": "20261219-truoc", ".memo-backups/20261219-truoc": "", ".tool/backup-vibe-20261214-190902": "",
		"D:/Backup/2026-01-01": "2026-01-02", "D:/Backup/Ảnh 2026-01-01": "",
	} {
		if it := find(items, w.at(p)); it == nil || !it.Dir || it.Newer != newer || (it.Note != "") != (p[0] == '.' && p != ".app-backup") {
			t.Errorf("%s: %+v", p, it)
		}
	}
	w.want(items, "", ".app-backup/plugins", ".tool/backup-vibe-20261214-190902/vibe-dir")
}
