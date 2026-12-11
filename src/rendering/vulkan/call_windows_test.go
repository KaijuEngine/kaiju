package vulkan

import (
	"syscall"
	"testing"
	"unsafe"

	"kaijuengine.com/platform/dynlib"
	vk "kaijuengine.com/rendering/vulkan_const"
)

func TestExplicitResolver(t *testing.T) {
	old, base := resolve, globals.Load()
	defer func() { resolve = old; globals.Store(base) }()
	var names []string
	addr := syscall.NewCallback(func(i uintptr, name *byte) uintptr {
		names = append(names, messageString(name))
		return 1
	})
	setAddress(addr)
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 || names[0] != "vkCreateInstance" {
		t.Fatal(names)
	}
}

func TestDebugCallback(t *testing.T) {
	var msg string
	info, token, ok := prepareDebug(&DebugReportCallbackCreateInfo{PfnCallback: func(_ DebugReportFlags, _ vk.DebugReportObjectType, _ uint64, _ uint, _ int32, _, text string, _ unsafe.Pointer) Bool32 {
		msg = text
		return 0
	}})
	if !ok {
		t.Fatal("registration failed")
	}
	var h DebugReportCallback
	finishDebug(token, vk.Success, &h)
	defer forgetDebug(h)
	text := "validation"
	dynlib.Call8(info.Callback, 0, 0, 0, 0, 0, 0, uintptr(unsafe.Pointer(stringPtr(&text))), token)
	if msg != text {
		t.Fatal(msg)
	}
}

func mockDraw(t testing.TB) CommandBuffer {
	// A fixed native callback lets us measure the Go wrapper independently
	// of driver state and GPU timing.
	var table dispatch
	table[vkCmdDrawIndexed] = syscall.NewCallback(func(cb, count, instances, first, offset, base uintptr) uintptr { return 0 })
	cb := CommandBuffer(unsafe.Pointer(new(int)))
	bind(cb, &table, nil, nil)
	t.Cleanup(func() { bindings.Delete(cb) })
	return cb
}

func TestDrawAllocations(t *testing.T) {
	cb := mockDraw(t)
	if n := testing.AllocsPerRun(1000, func() { CmdDrawIndexed(cb, 3, 1, 0, -1, 0) }); n != 0 {
		t.Fatalf("got %g allocations per draw", n)
	}
}

func BenchmarkDrawIndexed(b *testing.B) {
	cb := mockDraw(b)
	b.ReportAllocs()
	for b.Loop() {
		CmdDrawIndexed(cb, 3, 1, 0, -1, 0)
	}
}
