//go:build !ios

package localization

import (
	"kaijuengine.com/platform/dynlib"
	"runtime"
)

func currentLocalization() string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer dynlib.Pool()()
	locale := dynlib.Class("NSLocale")
	languages := dynlib.Message(locale, "preferredLanguages")
	if dynlib.Message(languages, "count") > 0 {
		if name := dynlib.GoString(dynlib.Message(languages, "objectAtIndex:", 0)); name != "" {
			return name
		}
	}
	return dynlib.GoString(dynlib.Message(dynlib.Message(locale, "currentLocale"), "localeIdentifier"))
}
