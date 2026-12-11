//go:build android

package logging

import (
	"kaijuengine.com/platform/dynlib"
	"os"
	"sync"
	"unsafe"
)

var androidWrite = sync.OnceValue(func() uintptr {
	lib, err := dynlib.Open("liblog.so")
	if err != nil {
		return 0
	}
	fn, _ := lib.Lookup("__android_log_write")
	return fn
})

func androidLog(priority uintptr, message string) {
	fn := androidWrite()
	if fn == 0 {
		os.Stderr.WriteString(message + "\n")
		return
	}
	tag := []byte("KaijuEngineLog\x00")
	data := append([]byte(message), 0)
	dynlib.Call3(fn, priority, uintptr(unsafe.Pointer(&tag[0])), uintptr(unsafe.Pointer(&data[0])))
}
func ExtPlatformLogVerbose(message string) { androidLog(2, message) }
func ExtPlatformLogInfo(message string)    { androidLog(4, message) }
func ExtPlatformLogWarn(message string)    { androidLog(5, message) }
func ExtPlatformLogError(message string)   { androidLog(6, message) }
