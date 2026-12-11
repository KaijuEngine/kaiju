//go:build !ios

package dynlib

import (
	"runtime"
	"sync"
	"unsafe"
)

// Framework opens a system framework for the lifetime of the process.
func Framework(name string) Library {
	lib, err := Open("/System/Library/Frameworks/" + name + ".framework/" + name)
	if err != nil {
		panic(err)
	}
	return lib
}
func (l Library) MustLookup(name string) uintptr {
	p, err := l.Lookup(name)
	if err != nil {
		panic(err)
	}
	return p
}

var objc = func() Library {
	l, err := Open("/usr/lib/libobjc.A.dylib")
	if err != nil {
		panic(err)
	}
	Framework("Foundation")
	return l
}()
var (
	msgSend      = objc.MustLookup("objc_msgSend")
	registerName = objc.MustLookup("sel_registerName")
	getClass     = objc.MustLookup("objc_getClass")
	selectors    sync.Map
)

func ObjCSymbol(name string) uintptr { return objc.MustLookup(name) }
func Selector(s string) uintptr {
	if v, ok := selectors.Load(s); ok {
		return v.(uintptr)
	}
	buf := append([]byte(s), 0)
	p := Call1(registerName, uintptr(unsafe.Pointer(&buf[0])))
	selectors.Store(s, p)
	return p
}
func Class(s string) uintptr {
	buf := append([]byte(s), 0)
	return Call1(getClass, uintptr(unsafe.Pointer(&buf[0])))
}
func Message(obj uintptr, sel string, args ...uintptr) uintptr {
	if obj == 0 {
		return 0
	}
	var a [4]uintptr
	if len(args) > len(a) {
		panic("too many Objective-C arguments")
	}
	copy(a[:], args)
	return Call6(msgSend, obj, Selector(sel), a[0], a[1], a[2], a[3])
}
func FloatMessage(obj uintptr, sel string, values [4]float64, args ...uintptr) DarwinCall {
	f := DarwinCall{Function: msgSend, Float: values}
	f.Integer[0] = obj
	f.Integer[1] = Selector(sel)
	copy(f.Integer[2:], args)
	f.Invoke()
	return f
}
func Rect(obj uintptr, sel string) [4]float64 {
	if obj == 0 {
		return [4]float64{}
	}
	if runtime.GOARCH == "amd64" {
		var out [4]float64
		Call3(ObjCSymbol("objc_msgSend_stret"), uintptr(unsafe.Pointer(&out)), obj, Selector(sel))
		return out
	}
	return FloatMessage(obj, sel, [4]float64{}).Returned
}
func NSString(text string) uintptr {
	buf := append([]byte(text), 0)
	return Call3(msgSend, Class("NSString"), Selector("stringWithUTF8String:"), uintptr(unsafe.Pointer(&buf[0])))
}
func GoString(obj uintptr) string { return String(unsafe.Pointer(Message(obj, "UTF8String"))) }
func Pool() func() {
	token := Call0(ObjCSymbol("objc_autoreleasePoolPush"))
	return func() { Call1(ObjCSymbol("objc_autoreleasePoolPop"), token) }
}
