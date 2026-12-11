//go:build !ios

package power

import (
	"kaijuengine.com/platform/dynlib"
	"runtime"
	"unsafe"
)

var ioKit = dynlib.Framework("IOKit")
var core = dynlib.Framework("CoreFoundation")

func Query() (Status, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer dynlib.Pool()()
	st := Status{Source: SourceUnknown, BatteryPercent: -1}
	info := dynlib.Call0(ioKit.MustLookup("IOPSCopyPowerSourcesInfo"))
	if info == 0 {
		return st, nil
	}
	release := core.MustLookup("CFRelease")
	defer dynlib.Call1(release, info)
	list := dynlib.Call1(ioKit.MustLookup("IOPSCopyPowerSourcesList"), info)
	if list == 0 {
		return st, nil
	}
	defer dynlib.Call1(release, list)
	n := dynlib.Call1(core.MustLookup("CFArrayGetCount"), list)
	for i := uintptr(0); i < n; i++ {
		source := dynlib.Call2(core.MustLookup("CFArrayGetValueAtIndex"), list, i)
		desc := dynlib.Call2(ioKit.MustLookup("IOPSGetPowerSourceDescription"), info, source)
		if desc == 0 {
			continue
		}
		get := func(k string) uintptr {
			return dynlib.Call2(core.MustLookup("CFDictionaryGetValue"), desc, dynlib.NSString(k))
		}
		state := get("Power Source State")
		if state != 0 && dynlib.Call1(core.MustLookup("CFGetTypeID"), state) == dynlib.Call0(core.MustLookup("CFStringGetTypeID")) {
			st.HasBattery = true
			if dynlib.GoString(state) == "Battery Power" {
				st.Source = SourceBattery
			} else if st.Source == SourceUnknown {
				st.Source = SourceAC
			}
		}
		number := func(k string) int {
			v := get(k)
			var out int32
			if v == 0 || dynlib.Call1(core.MustLookup("CFGetTypeID"), v) != dynlib.Call0(core.MustLookup("CFNumberGetTypeID")) || dynlib.Call3(core.MustLookup("CFNumberGetValue"), v, 9, uintptr(unsafe.Pointer(&out))) == 0 {
				return -1
			}
			return int(out)
		}
		if cur, maxValue := number("Current Capacity"), number("Max Capacity"); st.BatteryPercent < 0 && cur >= 0 && maxValue > 0 {
			st.BatteryPercent = cur * 100 / maxValue
		}
	}
	return st, nil
}
