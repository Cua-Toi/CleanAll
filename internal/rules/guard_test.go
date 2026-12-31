package rules

import (
	"testing"

	"cleanall/internal/osfs"
)

func TestGuardNot(t *testing.T) {
	g := Guard{In: "/Xcode.app/", Not: ".app/Contents/Developer/Library/Frameworks/Python", Label: "Xcode"}
	for path, want := range map[string]bool{
		"/Applications/Xcode.app/Contents/MacOS/Xcode":                                                                                            true,
		"/Applications/Xcode.app/Contents/Applications/Instruments.app/Contents/MacOS/Instruments":                                                true,
		"/Applications/Xcode.app/Contents/Developer/usr/bin/lldb":                                                                                 true,
		"/Applications/Xcode.app/Contents/Developer/Library/Frameworks/Python3.framework/Versions/3.9/Resources/Python.app/Contents/MacOS/Python": false,
	} {
		if g.Match(osfs.Proc{Path: path}) != want {
			t.Errorf("%s: phải là %v", path, want)
		}
	}
}
