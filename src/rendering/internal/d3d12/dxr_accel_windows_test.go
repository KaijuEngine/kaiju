//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"os"
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestDXRLayout(t *testing.T) {
	if unsafe.Sizeof(dxrTriangles{}) != 56 || unsafe.Offsetof(dxrTriangles{}.indices) != 32 ||
		unsafe.Sizeof(dxrInputs{}) != 24 || unsafe.Sizeof(dxrPrebuild{}) != 24 ||
		unsafe.Sizeof(dxrBuild{}) != 48 || unsafe.Offsetof(dxrBuild{}.scratch) != 40 ||
		unsafe.Sizeof(dxrPostbuild{}) != 16 {
		t.Fatal("DXR structures do not match the Windows x64 ABI")
	}
	var d Device
	var a Acceleration
	if d.DXRSupported() || d.EnableDXR() == nil || d.BuildBLAS(&a, nil, false, false, nil) == nil || d.BuildTLAS(&a, nil) == nil {
		t.Fatal("accepted DXR work on an uninitialized device")
	}
	a.Close()
	d.FreeRayScratch()
}

// Run explicitly on the default hardware adapter. WARP test hosts need not
// expose DXR. The window remains hidden throughout the test.
func dxrDeviceForTest(t testing.TB) *Device {
	t.Helper()
	if os.Getenv("KAIJU_TEST_DXR") != "1" {
		t.Skip("set KAIJU_TEST_DXR=1 to test D3D12 ray tracing on hardware")
	}
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	user32 := windows.NewLazySystemDLL("user32.dll")
	class, err := windows.UTF16PtrFromString("STATIC")
	if err != nil {
		t.Fatal(err)
	}
	hwnd, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0x80000000, 0, 0, 64, 64, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatal("CreateWindowExW:", err)
	}
	t.Cleanup(func() { user32.NewProc("DestroyWindow").Call(hwnd) })
	d, err := New(hwnd, 64, 64, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	if err := d.EnableDXR(); err != nil {
		t.Fatal(d.AdapterName(), err)
	}
	return d
}

func TestDXRBuildAndRefit(t *testing.T) {
	d := dxrDeviceForTest(t)
	const side = 128
	vertices := make([]Vertex, (side+1)*(side+1))
	indices := make([]uint32, 0, side*side*6)
	for i := range vertices {
		x, y := i%(side+1), i/(side+1)
		vertices[i].Position = [3]float32{float32(x), float32(y), 0}
		vertices[i].JointWeights[0] = 1
		if x < side && y < side {
			j := uint32(i)
			indices = append(indices, j, j+1, j+side+1, j+1, j+side+2, j+side+1)
		}
	}
	mesh, err := d.NewMesh(vertices, indices)
	if err != nil {
		t.Fatal(err)
	}
	defer mesh.Close()
	readback, err := d.buffer(24, heapReadback, resourceCopyDest)
	if err != nil {
		t.Fatal(err)
	}
	defer d.retire(readback)
	var top, fixed, skinned Acceleration
	defer top.Close()
	defer fixed.Close()
	defer skinned.Close()
	type instance struct {
		transform [12]float32
		id, flags uint32
		address   uintptr
	}
	var scene [2]instance
	for i := range scene {
		scene[i].transform = [12]float32{0: 1, 5: 1, 10: 1}
		scene[i].id = uint32(i) | 0xff000000
	}
	var oldTop, oldSkin uintptr
	for frame := range 4 {
		if err := d.Begin(64, 64, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		if frame == 0 {
			if err := d.BuildBLAS(&fixed, mesh, false, false, nil); err != nil {
				t.Fatal(err)
			}
		} else if frame == 2 {
			before := fixed.Bytes()
			copied, err := d.CompactBLAS(&fixed)
			if err != nil || fixed.PendingCompaction() || copied != (fixed.Bytes() < before) {
				t.Fatalf("compaction %d -> %d, copied=%t, pending=%t, err=%v", before, fixed.Bytes(), copied, fixed.PendingCompaction(), err)
			}
			t.Logf("static BLAS %d -> %d bytes", before, fixed.Bytes())
		}
		joint := [16]float32{0: 1, 5: 1, 10: 1, 12: float32(frame), 15: 1}
		palette := unsafe.Slice((*byte)(unsafe.Pointer(&joint)), unsafe.Sizeof(joint))
		if frame == 0 {
			palette = palette[:0]
		}
		if err := d.BuildBLAS(&skinned, mesh, true, true, palette); err != nil {
			t.Fatal(err)
		}
		if frame == 0 || frame == 3 {
			src := d.dxr.positions.resource
			d.transition(src, computeRead, resourceCopySource)
			scalarCall(d.list, 15, readback, uintptr(frame/3*12), src, 0, 12)
			d.transition(src, resourceCopySource, computeRead)
		}
		scene[0].address, scene[1].address = fixed.Address(), skinned.Address()
		scene[1].transform[7] = float32(frame)
		if err := d.BuildTLAS(&top, unsafe.Slice((*byte)(unsafe.Pointer(&scene)), unsafe.Sizeof(scene))); err != nil {
			t.Fatal(err)
		}
		if frame > 0 && (oldTop != top.Address() || oldSkin != skinned.Address()) {
			t.Fatal("compatible refit changed GPU address")
		}
		oldTop, oldSkin = top.Address(), skinned.Address()
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
	}
	top.Close()
	fixed.Close()
	skinned.Close()
	d.FreeRayScratch()
	if d.ScratchBytes() != 0 {
		t.Fatal("ray scratch retained")
	}
	if err := d.WaitIdle(); err != nil {
		t.Fatal(err)
	}
	data, err := mapBuffer(readback, 24, true)
	if err != nil {
		t.Fatal(err)
	}
	got := *(*[6]float32)(unsafe.Pointer(unsafe.SliceData(data)))
	scalarCall(readback, 9, 0, 0)
	if got != [6]float32{0, 0, 0, 3, 0, 0} {
		t.Fatalf("unexpected skin positions %v", got)
	}
}
