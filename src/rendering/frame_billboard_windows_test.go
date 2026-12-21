//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/dxil"
	"kaijuengine.com/rendering/internal/d3d12"
)

func TestDirectBillboardSpecialization(t *testing.T) {
	var cache billboardPrograms
	base := d3d12.Program{VS: dxil.LookupName("vfx.vert.spv"), PS: dxil.LookupName("vfx_additive.frag.spv"), Additive: true}
	v := vfxView{analytical: true, words: make([]uint32, vfxLayerWords)}
	h := (*vfxLayerHeader)(unsafe.Pointer(&v.words[0]))
	h.analytical = 1
	check := func(p d3d12.Program, want bool) {
		t.Helper()
		original := p
		cache.specialize(&p, &v)
		if bytes.Equal(original.VS, p.VS) == want || bytes.Equal(original.PS, p.PS) == want {
			t.Fatalf("shape %v expected specialization=%v for both stages", h.shape, want)
		}
	}
	for shape := range 4 {
		h.shape = float32(shape)
		check(base, true)
	}
	for _, shape := range []float32{-1, 1.5, 4, 16, 32, 1 << 14} {
		h.shape = shape
		check(base, false)
	}
	h.shape = 0
	custom := base
	custom.VS = bytes.Clone(base.VS)
	custom.VS[len(custom.VS)-1] ^= 1
	check(custom, false)
	custom = base
	custom.PS = bytes.Clone(base.PS)
	custom.PS[len(custom.PS)-1] ^= 1
	check(custom, false)
	custom = base
	custom.Additive = false
	check(custom, false)
	v.analytical = false
	check(base, false)
}
