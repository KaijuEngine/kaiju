//go:build !android

package windowing

import (
	"encoding/binary"
	"image"

	"golang.org/x/sys/unix"
)

// The compositor decides whether an activation token grants focus.
func (wl *waylandWindow) requestActivation() {
	if wl.top == 0 || wl.activation != 0 {
		return
	}
	wl.activation = wl.makeProxy(wl.globals["xdg_activation_v1"], 1, "xdg_activation_token_v1")
	if wl.activation == 0 {
		return
	}
	if wl.seat != 0 && wl.inputSerial != 0 {
		wlSend(wl.activation, 0, wl.inputSerial, wl.seat)
	}
	wlSend(wl.activation, 2, wl.surface)
	wlSend(wl.activation, 3)
}

// Older desktops use the app ID. Where xdg-toplevel-icon is available,
// supply a square ARGB8888 shared-memory buffer. The protocol allows
// destroying the icon after set_icon, then releasing the buffer.
func (wl *waylandWindow) setIcon(img image.Image) {
	manager := wl.globals["xdg_toplevel_icon_manager_v1"]
	if manager == 0 || wl.top == 0 || wl.globals["wl_shm"] == 0 || img.Bounds().Empty() {
		return
	}
	b := img.Bounds()
	edge := min(512, max(b.Dx(), b.Dy()))
	size := edge * edge * 4
	fd, err := unix.MemfdCreate("kaiju-icon", unix.MFD_CLOEXEC)
	if err != nil {
		return
	}
	defer unix.Close(fd)
	if unix.Ftruncate(fd, int64(size)) != nil {
		return
	}
	buf, err := unix.Mmap(fd, 0, size, unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return
	}
	defer unix.Munmap(buf)
	for y := range edge {
		for x := range edge {
			r, g, bv, a := img.At(b.Min.X+x*b.Dx()/edge, b.Min.Y+y*b.Dy()/edge).RGBA()
			binary.NativeEndian.PutUint32(buf[4*(y*edge+x):], (a>>8)<<24|(r>>8)<<16|(g>>8)<<8|bv>>8)
		}
	}
	pool := wl.makeProxy(wl.globals["wl_shm"], 0, "wl_shm_pool", uintptr(fd), uintptr(size))
	buffer := wl.makeProxy(pool, 0, "wl_buffer", 0, uintptr(edge), uintptr(edge), uintptr(edge*4), 0)
	wl.release(pool, 1)
	if buffer == 0 {
		return
	}
	defer wl.release(buffer, 0)
	icon := wl.makeProxy(manager, 1, "xdg_toplevel_icon_v1")
	if icon != 0 {
		wlSend(icon, 2, buffer, 1)
		wlSend(manager, 2, wl.top, icon)
		wl.release(icon, 0)
	}
}
