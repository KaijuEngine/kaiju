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

func TestResourceLayout(t *testing.T) {
	if unsafe.Sizeof(resourceDesc{}) != 56 || unsafe.Offsetof(resourceDesc{}.format) != 32 ||
		unsafe.Sizeof(heapProperties{}) != 20 || unsafe.Sizeof(copyLocation{}) != 48 ||
		unsafe.Offsetof(copyLocation{}.rowPitch) != 40 {
		t.Fatal("resource structures do not match the Windows x64 ABI")
	}
	for width, want := range map[int]int{1: 256, 63: 256, 64: 256, 65: 512} {
		if got := int(footprint(0, RGBA8UNorm, width, 1).rowPitch); got != want {
			t.Errorf("pitch(%d) = %d, want %d", width, got, want)
		}
	}
}

func TestInvalidUpload(t *testing.T) {
	var d Device // Reject malformed data before a driver call.
	if _, err := d.NewTexture(make([]byte, 15), 2, 2, false); err == nil {
		t.Fatal("accepted truncated RGBA8 texture")
	}
	if _, err := d.NewMesh(make([]Vertex, 3), []uint32{0, 1, 3}); err == nil {
		t.Fatal("accepted invalid mesh index")
	}
	if _, err := d.NewTexture(make([]byte, 4), 1, 1, false); err == nil {
		t.Fatal("accepted upload without a live device")
	}
}

// warpWindow uses DXGI with a hidden built-in Win32 window. No
// engine bootstrap, Vulkan loader, discrete GPU, or shader compiler required.
func warpWindow(t testing.TB, width, height int) (*Device, uintptr) {
	t.Helper()
	if os.Getenv("KAIJU_TEST_D3D12") != "1" {
		t.Skip("set KAIJU_TEST_D3D12=1 to test D3D12 on WARP")
	}
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	user32 := windows.NewLazySystemDLL("user32.dll")
	class, err := windows.UTF16PtrFromString("STATIC")
	if err != nil {
		t.Fatal(err)
	}
	const popup = 0x80000000
	hwnd, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, popup, 0, 0, uintptr(width), uintptr(height), 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatal("CreateWindowExW:", err)
	}
	t.Cleanup(func() { user32.NewProc("DestroyWindow").Call(hwnd) })
	d, err := New(hwnd, width, height, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d, hwnd
}

func TestWARPResources(t *testing.T) {
	const width, height = 79, 67
	d, hwnd := warpWindow(t, width, height)
	user32 := windows.NewLazySystemDLL("user32.dll")
	if _, _, _, err := d.ScreenshotRGBA(); err == nil {
		t.Fatal("expected no capture before the first frame")
	}

	// A full-screen triangle samples a different texel in each quadrant.
	white := [4]float32{1, 1, 1, 1}
	vertices := []Vertex{
		{Position: [3]float32{-1, -1, 0.25}, UV: [2]float32{0, 0}, Color: white},
		{Position: [3]float32{3, -1, 0.25}, UV: [2]float32{2, 0}, Color: white},
		{Position: [3]float32{-1, 3, 0.25}, UV: [2]float32{0, 2}, Color: white},
	}
	front, err := d.NewMesh(vertices, []uint32{0, 1, 2})
	if err != nil {
		t.Fatal(err)
	}
	defer front.Close()
	for i := range vertices {
		vertices[i].Position[2] = 0.75
	}
	back, err := d.NewMesh(vertices, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer back.Close()
	pattern := []byte{255, 0, 0, 255, 0, 255, 0, 255, 0, 0, 255, 255, 255, 255, 0, 255}
	point, err := d.NewTexture(pattern, 2, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	defer point.Close()
	linear, err := d.NewTexture([]byte{255, 0, 255, 255}, 1, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	defer linear.Close()

	identity := [16]float32{0: 1, 5: 1, 10: 1, 15: 1}
	uv := [4]float32{0, 0, 1, 1}
	for i, size := range [][2]int{{width, height}, {width, height}, {129, 91}} {
		w, h := size[0], size[1]
		if i == 2 {
			const noMoveOrderActivate = 0x2 | 0x4 | 0x10
			if ok, _, err := user32.NewProc("SetWindowPos").Call(hwnd, 0, 0, 0, uintptr(w), uintptr(h), noMoveOrderActivate); ok == 0 {
				t.Fatal("SetWindowPos:", err)
			}
		}
		if err := d.Begin(w, h, [4]float32{0, 0, 0, 1}); err != nil {
			t.Fatal(err)
		}
		if i != 1 {
			if err := d.Draw(front, point, identity, white, uv); err != nil {
				t.Fatal(err)
			}
		}
		// The far texture must be rejected behind the indexed mesh, yet
		// visible when the mesh is absent after a depth clear.
		if err := d.Draw(back, linear, identity, white, uv); err != nil {
			t.Fatal(err)
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		data, cw, ch, err := d.ScreenshotRGBA()
		if err != nil {
			t.Fatal(err)
		}
		if cw != w || ch != h || len(data) != 4*w*h {
			t.Fatalf("frame %d: got %dx%d (%d bytes), want %dx%d RGBA", i, cw, ch, len(data), w, h)
		}
		for q := 0; q < 4; q++ {
			x, y := (1+2*(q%2))*w/4, (1+2*(q/2))*h/4
			got := [4]byte(data[4*(y*w+x):])
			want := [4]byte(pattern[q*4:])
			if i == 1 {
				want = [4]byte{255, 0, 255, 255}
			}
			if got != want {
				t.Errorf("frame %d at %d,%d: got %v, want %v", i, x, y, got, want)
			}
		}
	}
	// Explicit release followed by the deferred calls verifies that teardown
	// is safe even after cache eviction.
	front.Close()
	point.Close()
	if front.buffer != 0 || point.image != 0 {
		t.Fatal("stale handles after resource release")
	}
}
