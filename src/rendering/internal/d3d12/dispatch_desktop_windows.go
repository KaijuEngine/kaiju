//go:build amd64

package d3d12

// Group desktop dispatch and display lifecycle hooks so platform builds can
// replace this file without changing the shared command recording code.
const cpuHeapSlot = 9

func method(obj uintptr, slot int) uintptr { return desktopMethod(obj, slot) }

func (d *Device) initialize(hwnd uintptr, width, height int, warp bool) error {
	return d.initializeDesktop(hwnd, width, height, warp)
}

func (d *Device) createSignature(desc rootDescription) (uintptr, error) {
	return d.createDesktopSignature(desc)
}

func (d *Device) detachDisplay() {}

func (d *Device) releaseDisplay() {}

func (d *Device) executeGeometry(g *GeometryDraw) error { return d.executeIndirectGeometry(g) }
