package vulkan

import (
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"kaijuengine.com/rendering/vulkan_const"
)

var debugID atomic.Uintptr
var callbacks sync.Map
var debugHandles sync.Map
var debugEntry = sync.OnceValue(func() uintptr { return syscall.NewCallback(debugCallback) })

func prepareDebug(info *DebugReportCallbackCreateInfo) (*nativeDebugInfo, uintptr, bool) {
	if info == nil || info.PfnCallback == nil {
		return nil, 0, false
	}
	token := debugID.Add(1)
	callbacks.Store(token, *info)
	return &nativeDebugInfo{info.SType, info.PNext, info.Flags, debugEntry(), token}, token, true
}

func finishDebug(token uintptr, res vulkan_const.Result, out *DebugReportCallback) {
	if res == vulkan_const.Success {
		debugHandles.Store(*out, token)
	} else {
		callbacks.Delete(token)
	}
}
func forgetDebug(h DebugReportCallback) {
	if token, ok := debugHandles.LoadAndDelete(h); ok {
		callbacks.Delete(token)
	}
}
func messageString(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}
func debugCallback(flags, kind, object, location, code uintptr, layer, msg *byte, token uintptr) uintptr {
	val, ok := callbacks.Load(token)
	if !ok {
		return 0
	}
	cb := val.(DebugReportCallbackCreateInfo)
	return uintptr(cb.PfnCallback(DebugReportFlags(flags), vulkan_const.DebugReportObjectType(kind), uint64(object), uint(location), int32(code), messageString(layer), messageString(msg), cb.PUserData))
}
