package guard

import (
	"testing"

	"cleanall/internal/osfs"
	"cleanall/internal/rules"
)

func TestProtected(t *testing.T) {
	env := osfs.Env{Home: `C:\Users\a`, Local: `C:\Users\a\AppData\Local`, Roaming: `C:\Users\a\AppData\Roaming`,
		ProgramData: `C:\ProgramData`, Windows: `C:\Windows`, SystemDrive: `C:\`, Drives: []string{`C:\`, `D:\`},
		Personal: []string{`C:\Users\a\Desktop`, `C:\Users\a\Documents`, `D:\Tai lieu`}}
	g := New(env, nil)
	r := rules.Rule{Mode: rules.Children}
	for _, p := range []string{`C:\`, `D:\`, `C:\Users`, `C:\Users\a`, `c:\users\A\appdata`, `C:\Users\a\AppData\Local`, `C:\Users\a\AppData\Local\Temp`,
		`C:\Windows`, `C:\Windows\WinSxS\x`, `C:\Windows\System32`, `C:\Windows\Prefetch\x`, `C:\Windows\Temp`, `C:\Program Files\X`,
		`C:\Users\a\Desktop\x`, `D:\Tai lieu\x`, `C:\Users\a\AppData\Local\CleanAll\settings.json`} {
		if !g.protected(r, p) {
			t.Errorf("phải bảo vệ %s", p)
		}
	}
	for _, p := range []string{`C:\Windows\Temp\x`, `C:\Users\a\AppData\Local\Temp\x`, `C:\Users\a\Desktopx\y`} {
		if g.protected(r, p) {
			t.Errorf("chặn nhầm %s", p)
		}
	}
	for _, p := range []string{`..\x`, `C:x`, `C:\a\..\b`, `C:\a\`, `\\server\share\x`, `C:\a:b`, `C:\a*`, "C:\\a\nb", `\\?\C:\a`} {
		if clean(p) {
			t.Errorf("phải từ chối %q", p)
		}
	}
}
