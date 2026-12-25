// Copyright (c) 2015-present Brent Farris. MIT License.

package spirv

import (
	"encoding/binary"
	"slices"
	"testing"
)

func TestOpaqueAlphaOne(t *testing.T) {
	b := reuseModule(t, "pbr_opaque.frag")
	if !OpaqueAlphaOne(b) {
		t.Fatal("literal opaque alpha after the light loop was not recognized")
	}
	if OpaqueAlphaOne(b[:len(b)-4]) || OpaqueAlphaOne(reuseModule(t, "pbr.vert")) ||
		OpaqueAlphaOne(reuseModule(t, "combine.frag")) {
		t.Fatal("accepted an incomplete or unrelated shader")
	}
	m, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	tail := len(b) - 12*4
	w := binary.LittleEndian.Uint32(b[tail+6*4:])
	constant := m.defs[w]
	for name, change := range map[string]func([]byte){
		"almost one":             func(b []byte) { binary.LittleEndian.PutUint32(b[(constant.offset+3)*4:], 0x3f7fffff) },
		"zero":                   func(b []byte) { binary.LittleEndian.PutUint32(b[(constant.offset+3)*4:], 0) },
		"dynamic alpha":          func(b []byte) { copy(b[tail+6*4:tail+7*4], b[tail+3*4:]) },
		"different value stored": func(b []byte) { binary.LittleEndian.PutUint32(b[tail+9*4:], w) },
		"discard":                func(b []byte) { binary.LittleEndian.PutUint32(b[tail+10*4:], 1<<16|252) },
	} {
		t.Run(name, func(t *testing.T) {
			data := slices.Clone(b)
			change(data)
			if OpaqueAlphaOne(data) {
				t.Fatal("accepted changed shader")
			}
		})
	}
}
