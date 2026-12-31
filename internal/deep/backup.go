package deep

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
	"cleanall/internal/scan"
)

const sayBackup = `backups?|bak|bkp|sao[ _-]?l[uư]\x{31B}?u`

var (
	// vaultName: thư mục để chứa các bản sao lưu, như Backup, .app-backups, "Sao lưu 2025".
	vaultName = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:` + sayBackup + `)(?:[^\pL]|$)`)
	joined    = regexp.MustCompile(`(?:^|[^\pL]|\p{Ll})(?:Backups?|SaoLuu)(?:\p{Lu}|[^\pL]|$)`) // MyBackup, BackupAnh, nhưng không phải feedback
	// copyDir: bản thân thư mục là một bản chụp, như db.bak, web.old-20260101, backup-2026-01-01.
	copyDir = regexp.MustCompile(`(?i)^.+(?:[._ -]bak|\.old|\.orig)$|^(?:.*[._ -])?(?:bak|old|orig|bkp|backups?)[._ -]?\d[\d._T-]{3,}$`)
	// saveName: file nói rõ trong tên rằng nó là bản sao lưu.
	saveName = regexp.MustCompile(`(?i)backup|(?:^|[^\pL])(?:` + sayBackup + `)(?:[^\pL]|$)|\.(?:old|orig)(?:[._-]?\d[\d._T-]*)?$`)
	saveTail = regexp.MustCompile(`(?i)\.(?:bak|bkp|old|orig)\d*(?:[._-]?\d[\d._T-]*)?$`)
	// ownVault: thư mục chỉ mang đúng tên sao lưu thì là của người dùng, dù bên trong có vài chương trình.
	ownVault = regexp.MustCompile(`(?i)^[^\pL]*(?:` + sayBackup + `)[^\pL]*$`)
	date     = regexp.MustCompile(`(?:19|20)\d\d[-._]?(?:0[1-9]|1[0-2])[-._]?(?:0[1-9]|[12]\d|3[01])|(?:0[1-9]|[12]\d|3[01])[-._](?:0[1-9]|1[0-2])[-._](?:19|20)\d\d`)
	// Bốn chữ số trần như 0001 có thể là số thứ tự của một phần, nên không phải giờ.
	stamp    = regexp.MustCompile(`(?:` + date.String() + `)(?:[-_. ]?[0-2]\d[0-5]\d[0-5]\d|[-_. ]?[0-2]\d[-_.h:][0-5]\d(?:[-_.m:][0-5]\d)?|t[0-2]\d[-_.:]?[0-5]\d(?:[-_.:]?[0-5]\d)?)?`)
	dayEnd   = regexp.MustCompile(stamp.String() + `$`)
	copyOf   = regexp.MustCompile(`(?i)^(.+)[._ -](?:backups?|bak|bkp)$`)
	gaps     = regexp.MustCompile(`[-_. ]+`)
	partial  = regexp.MustCompile(`(?:^|[^\pL])(?:incr?|incremental|diff|differential)(?:[^\pL]|$)`) // chỉ có nghĩa khi còn đủ các bản trước
	digits   = regexp.MustCompile(`\d+`)
	innerExe = regexp.MustCompile(`(?i)\.(?:exe|dll|pyd|so|dylib|node|sys|ocx|jar|asar|pak|wasm|app|ps1|sh|bat|cmd|py|js)(?:\.|$)`)

	// Đuôi mà chỉ phần mềm sao lưu dùng.
	saveExts = []string{".bkf", ".tib", ".tibx", ".vbk", ".vib", ".vrb", ".mrimg", ".mrbak", ".gho", ".ghs", ".v2i", ".wbk", ".fbk"}
	// Trong một dự án thì chỉ những thứ này mới chắc là dữ liệu chứ không phải mã nguồn.
	dumps = []string{".tar", ".bz2", ".lz4", ".sql", ".dump", ".rdb", ".db", ".sqlite", ".sqlite3", ".mdb", ".accdb", ".bson"}
	// Bản sao lưu do hệ điều hành tự quản lý.
	managed = []string{"filehistory", "windowsimagebackup", "backups.backupdb", "system volume information"}
)

func isVault(name string) bool { return vaultName.MatchString(name) || joined.MatchString(name) }

// isBackup xét một file. at.vault đúng khi file nằm trong thư mục mang tên sao lưu.
func isBackup(name, ext string, at place) bool {
	switch {
	case slices.Contains(saveExts, ext):
		return true
	case innerExe.MatchString(name): // app.exe.old là việc của ứng dụng đó
		return false
	case at.project != "": // backup-hero.mp4 là tài nguyên của dự án
		return (at.vault || saveName.MatchString(name)) && (slices.Contains(archives, ext) || slices.Contains(dumps, ext)) || saveTail.MatchString(name)
	}
	return at.vault || saveName.MatchString(name)
}

// origin là tên của thứ được sao lưu: .app cho .app-backups. Không phải tên sao lưu thì trả về "".
func origin(name string) string {
	if m := copyOf.FindStringSubmatch(name); m != nil {
		return m[1]
	}
	return ""
}

// beside đúng khi bản gốc nằm ngay cạnh, như app-backup cạnh app: đó là một bản chụp chứ không phải nơi chứa nhiều bản.
// snapshot đúng khi cả thư mục p là một bản sao lưu: tên nói vậy, hoặc nó nằm ngay trong một thư mục chứa bản sao lưu.
// Trong dự án, thư mục backup có thể là mã nguồn.
func (f *finder) snapshot(dir, name, p string, at place, beside bool) bool {
	if at.whole || at.app || at.cargo || at.inner || f.isPlain(p) || slices.Contains(managed, name) || slices.Contains(bundles, filepath.Ext(name)) ||
		strings.HasPrefix(name, "$") || strings.HasPrefix(name, ".cleanall-") || strings.HasPrefix(name, ".trash") || scan.Synced(name) {
		return false
	}
	if (beside || copyDir.MatchString(name) || isVault(name) && dayEnd.MatchString(name)) && !stores[name] && !scan.Skip(dir, name) {
		return true
	}
	return at.vault && at.project == ""
}

// small đúng ở nơi mà các file nhỏ nằm lẻ cũng là bản sao lưu.
func (at place) small() bool {
	return at.vault && !at.whole && !at.app && !at.cargo && at.project == ""
}

// flat đúng khi dir là một thư mục sao lưu chỉ gồm các file nhỏ, như một thư mục ảnh: cả thư mục là một dòng.
func (f *finder) flat(dir string, es []fs.DirEntry, at place) bool {
	if !at.small() || len(es) == 0 || f.isPlain(dir) || !f.allowed("d-backup", []scan.Unit{{Path: dir, Root: at.drive}}) {
		return false
	}
	return !slices.ContainsFunc(es, func(e fs.DirEntry) bool {
		fi, err := e.Info()
		return err != nil || !fi.Mode().IsRegular() || fi.Size() >= rules.DeepSave || osfs.Remote(fi) || innerExe.MatchString(e.Name())
	})
}

func ownerNote(at place) string {
	if at.part != "" {
		return i18n.T("Chỉ là một phần của bản sao lưu {name}, vì trong đó có thứ bạn chọn luôn giữ lại. Dọn riêng phần này có thể làm bản đó không khôi phục được.", "name", at.part)
	}
	if at.owner == "" {
		return ""
	}
	return i18n.T("Nằm trong {dir}, thường là thư mục riêng của một công cụ. Công cụ đó có thể cần bản này để khôi phục.", "dir", at.owner)
}

// backups thêm các file sao lưu mà chưa nhóm nào nhận.
func (f *finder) backups() {
	taken := map[string]bool{}
	for _, it := range f.items {
		for _, u := range it.Units {
			taken[u.Path] = true
		}
	}
	mine := map[string]bool{}
	for _, it := range f.saves {
		it.Units = slices.DeleteFunc(it.Units, func(u scan.Unit) bool { return taken[u.Path] || !f.allowed(it.Rule, []scan.Unit{u}) })
		it.Bytes, it.Files = 0, len(it.Units)
		for i := range it.Units {
			u := &it.Units[i]
			if fi, err := os.Lstat(u.Path); err == nil { // file thưa chỉ trả lại phần nó thật sự chiếm
				u.Size, u.Bytes = u.Bytes, min(u.Bytes, osfs.OnDisk(u.Path, fi))
			}
			if it.Bytes += u.Bytes; u.Newest.After(it.Newest) {
				it.Newest = u.Newest
			}
		}
		if it.Bytes < rules.DeepSave {
			continue
		}
		for _, u := range it.Units {
			mine[u.Path] = true
		}
		f.items = append(f.items, it)
	}
	f.big = slices.DeleteFunc(f.big, func(u scan.Unit) bool { return mine[u.Path] })
	series(f.items)
}

// series nối các bản cùng loại nằm cạnh nhau với bản mới nhất. Chỉ những tên khác nhau đúng phần ngày giờ mới là cùng loại:
// "phần 1" và "phần 2" của một bản chia nhỏ thì bản nào cũng cần. Ngày trong tên và ngày sửa nói khác nhau thì không kết luận gì.
func series(items []Item) {
	runs := map[string][]*Item{}
	for i := range items {
		it := &items[i]
		if it.Rule != "d-backup" {
			continue
		}
		it.Newer, it.NewerAt = "", ""
		name := strings.ToLower(it.Name)
		ext := filepath.Ext(name)
		// Thư mục chỉ mang ngày giờ, hoặc do công cụ đặt trong .app-backups của nó.
		up := filepath.Base(filepath.Dir(it.Path))
		daily := it.Dir && isVault(up) && date.MatchString(name) && (strings.HasPrefix(up, ".") || strings.Trim(stamp.ReplaceAllString(name, ""), "-_. ") == "")
		if len(it.Units) != 1 || slices.Contains(saveExts, ext) || partial.MatchString(name) ||
			!daily && !isVault(it.Name) && !copyDir.MatchString(name) && (it.Dir || !slices.Contains(archives, ext) && !slices.Contains(dumps, ext)) {
			continue
		}
		k := filepath.Join(osfs.Fold(filepath.Dir(it.Path)), gaps.ReplaceAllString(stamp.ReplaceAllString(name, "-"), "-"))
		runs[k] = append(runs[k], it)
	}
	for _, run := range runs {
		if len(run) < 2 {
			continue
		}
		slices.SortStableFunc(run, func(a, b *Item) int { return a.Newest.Compare(b.Newest) })
		old, last := run[:len(run)-1], run[len(run)-1]
		if !old[len(old)-1].Newest.Before(last.Newest) || slices.ContainsFunc(old, func(x *Item) bool { return after(x.Name, last.Name) }) {
			continue
		}
		for _, x := range old {
			// Cùng ngày thì có thể là các phần của một bản. Bản mới nhẹ hơn hẳn thì có thể là lần sao lưu bị hỏng giữa chừng.
			if date.FindString(x.Name) == date.FindString(last.Name) || last.Bytes < x.Bytes/2 {
				continue
			}
			x.Newer, x.NewerAt = last.Name, last.Path
		}
	}
}

// after đúng khi số trong tên a lớn hơn trong tên b, tính từ trái sang.
func after(a, b string) bool {
	x, y := digits.FindAllString(a, -1), digits.FindAllString(b, -1)
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		p, q := strings.TrimLeft(x[i], "0"), strings.TrimLeft(y[i], "0")
		if p != q {
			return len(p) > len(q) || len(p) == len(q) && p > q
		}
	}
	return false
}

// nest ghi lại mục nào nằm trong một thư mục sao lưu cũng có trong danh sách.
func nest(items []Item) {
	at := map[string]string{}
	for i := range items {
		if items[i].Inside = ""; items[i].Rule == "d-backup" && items[i].Dir {
			at[osfs.Fold(items[i].Path)] = items[i].ID
		}
	}
	if len(at) == 0 {
		return
	}
	for i := range items {
		it := &items[i]
		if it.Path == "" || len(it.Units) == 0 || it.Units[0].Tool != "" {
			continue
		}
		for d := filepath.Dir(it.Units[0].Path); d != filepath.Dir(d) && it.Inside == ""; d = filepath.Dir(d) {
			it.Inside = at[osfs.Fold(d)]
		}
	}
}

// remeasure đo lại một thư mục sao lưu sau khi thứ bên trong nó vừa được dọn, để lần dọn sau không tưởng là người dùng vừa sửa nó.
// gone là số file vừa đi. Có file mới hơn, hoặc còn nhiều file hơn mức phải còn, thì người dùng đã thêm gì đó: giữ số đo cũ để bước dọn từ chối.
func remeasure(it *Item, gone int) bool {
	r, _ := rules.ByID(it.Rule)
	m, ok, err := scan.Look(context.Background(), r, it.Units[0].Path)
	if err != nil || !ok || m.Bytes < rules.DeepSave {
		return false
	}
	u := it.Units[0]
	if m.Files > u.Files-gone || lastFile(u.Path, u.Newest).After(u.Newest) {
		return true
	}
	u.Size, u.Bytes, u.Files, u.Newest = m.Bytes, min(m.Bytes, scan.Freed(context.Background(), u.Path, map[osfs.FileID]uint32{})), m.Files, m.Newest
	it.Units = []scan.Unit{u}
	return true
}

// phones tìm bản sao lưu iPhone và iPad. Chúng nằm trong AppData hoặc Library, nơi Quét sâu không đi qua.
func (f *finder) phones() {
	for _, d := range []string{
		filepath.Join(f.o.Env.Local, "MobileSync", "Backup"), // macOS
		filepath.Join(f.o.Env.Roaming, "Apple Computer", "MobileSync", "Backup"),
		filepath.Join(f.o.Env.Roaming, "Apple", "MobileSync", "Backup"),
	} {
		if !filepath.IsAbs(d) || !f.o.Env.On(d) || f.o.Veiled(d) {
			continue
		}
		es, err := os.ReadDir(d)
		if errors.Is(err, fs.ErrPermission) {
			f.mu.Lock()
			f.notes = append(f.notes, i18n.T("{os} chưa cho CleanAll đọc nơi chứa bản sao lưu iPhone và iPad, nên chưa biết ở đó có gì.", "os", osfs.Name))
			f.mu.Unlock()
		}
		for _, e := range es {
			if p := filepath.Join(d, e.Name()); e.IsDir() && osfs.Exists(filepath.Join(p, "Info.plist")) {
				f.build("d-backup", p, p, p, place{drive: f.o.Env.Home})
			}
		}
	}
}

// lastFile là ngày của file mới nhất bên trong. Ngày của thư mục đổi cả khi chỉ có thứ bị xoá khỏi đó, nên không nói lên tuổi của bản sao lưu.
func lastFile(dir string, or time.Time) (t time.Time) {
	_ = filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		if fi, err := e.Info(); err == nil && osfs.Newest(fi).After(t) {
			t = osfs.Newest(fi)
		}
		return nil
	})
	if t.IsZero() {
		return or
	}
	return
}

// device đọc tên iPhone hay iPad từ Info.plist của bản sao lưu.
func device(dir string) string {
	fi, err := os.Open(filepath.Join(dir, "Info.plist"))
	if err != nil {
		return ""
	}
	defer fi.Close()
	x, key := xml.NewDecoder(io.LimitReader(fi, 4<<20)), ""
	for {
		t, err := x.Token()
		if err != nil {
			return ""
		}
		s, ok := t.(xml.StartElement)
		if !ok || s.Name.Local != "key" && s.Name.Local != "string" {
			continue
		}
		v := ""
		if x.DecodeElement(&v, &s) != nil {
			return ""
		}
		if s.Name.Local == "string" && key == "Device Name" {
			return v
		}
		if key = ""; s.Name.Local == "key" {
			key = v
		}
	}
}
