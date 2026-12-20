package ui

import (
	"kaijuengine.com/matrix"
	"testing"
	"unsafe"
)

func TestNESPaintStatePreservesUIStride(t *testing.T) {
	t.Logf("pooled UI stride: %d", unsafe.Sizeof(UI{}))
	// A handle belongs in the independently allocated panel payload, not UI.
	// The budget includes the cached host pointer and the entity owner, which
	// keep per-frame lookups off weak pointers and the named data map, and
	// the layout's cached pixel size, which keeps layout off world matrices.
	// Event handlers live in a table allocated on first use (see UI.Event).
	// The embedded engine.Entity holds a components pointer (8 bytes).
	limit := uintptr(912)
	// Transform matrices and layout vectors grow with matrix.Float.
	if unsafe.Sizeof(matrix.Float(0)) == 8 {
		limit = 1288
	}
	if unsafe.Sizeof(uintptr(0)) == 8 && unsafe.Sizeof(UI{}) > limit {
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
