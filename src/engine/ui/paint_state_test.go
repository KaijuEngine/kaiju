package ui

import (
	"testing"
	"unsafe"
)

func TestNESPaintStatePreservesUIStride(t *testing.T) {
	t.Logf("pooled UI stride: %d", unsafe.Sizeof(UI{}))
	// A handle belongs in the independently allocated panel payload, not UI.
	if unsafe.Sizeof(uintptr(0)) == 8 && unsafe.Sizeof(UI{}) > 1736 {
		t.Fatal("paint enlarged pooled UI")
	}
}

func TestNESPaintHandleReuse(t *testing.T) {
	var man Manager
	a := man.paint.allocate()
	man.paint.release(a)
	b := man.paint.allocate()
	if a == b || man.paint.get(a) != nil || man.paint.get(b) == nil {
		t.Fatal("stale paint handle survived reuse")
	}

}
