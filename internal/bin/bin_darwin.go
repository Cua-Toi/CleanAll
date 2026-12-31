package bin

import (
	"runtime"

	"cleanall/internal/i18n"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func room(string) (int64, error) { return Unlimited, nil }

// trash dùng đúng lời gọi của Finder nên người dùng bấm "Put Back" được.
func trash(path string, _ int, dir bool) error {
	if _, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	str := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), path)
	url := objc.ID(objc.GetClass("NSURL")).Send(objc.RegisterName("fileURLWithPath:isDirectory:"), str, dir)
	fm := objc.ID(objc.GetClass("NSFileManager")).Send(objc.RegisterName("defaultManager"))
	var fail objc.ID
	if url == 0 || !objc.Send[bool](fm, objc.RegisterName("trashItemAtURL:resultingItemURL:error:"), url, uintptr(0), &fail) {
		why := ""
		if fail != 0 {
			why = objc.Send[string](fail.Send(objc.RegisterName("localizedDescription")), objc.RegisterName("UTF8String"))
		}
		return i18n.E("macOS không chuyển được file vào Thùng rác: {why}", "why", why)
	}
	return nil
}
