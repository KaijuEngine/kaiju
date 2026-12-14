/******************************************************************************/
/* material_instance_test.go                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"slices"
	"testing"
)

// TestMaterialCreateInstanceCacheHitAllocationFree guards that finding an
// existing instance allocates nothing: text and UI look one up for every
// glyph and box they build.
func TestMaterialCreateInstanceCacheHitAllocationFree(t *testing.T) {
	root := &Material{Id: "root", Instances: make(map[MaterialInstanceKey]*Material)}
	atlas := &Texture{Key: "atlas"}
	want := root.CreateInstance([]*Texture{atlas})
	var got *Material
	allocs := testing.AllocsPerRun(100, func() {
		got = root.CreateInstance([]*Texture{atlas})
	})
	if got != want {
		t.Fatal("asking again for the same texture returned a new instance")
	}
	if allocs != 0 {
		t.Errorf("%v allocations finding an existing instance, want 0", allocs)
	}
}

// TestMaterialCreateInstanceKeysEveryTexture guards that instances are told
// apart by every texture object, in order, also past the textures the key
// holds by pointer.
func TestMaterialCreateInstanceKeysEveryTexture(t *testing.T) {
	root := &Material{Id: "root", Instances: make(map[MaterialInstanceKey]*Material)}
	textures := make([]*Texture, materialKeyTextures+3)
	for i := range textures {
		textures[i] = &Texture{Key: "same"}
	}
	inst := root.CreateInstance(textures)
	if root.CreateInstance(slices.Clone(textures)) != inst {
		t.Error("the same texture objects got a new instance")
	}
	lastDiffers := slices.Clone(textures)
	lastDiffers[len(lastDiffers)-1] = &Texture{Key: "same"}
	swapped := slices.Clone(textures)
	swapped[0], swapped[1] = swapped[1], swapped[0]
	for name, other := range map[string][]*Texture{
		"a different last texture": lastDiffers,
		"swapped textures":         swapped,
		"one texture fewer":        textures[:len(textures)-1],
		"a nil texture more":       append(slices.Clone(textures[:2]), nil),
	} {
		if root.CreateInstance(other) == inst {
			t.Errorf("%s shared the instance", name)
		}
	}
	if root.CreateInstance(textures[:2]) == root.CreateInstance(append(slices.Clone(textures[:2]), nil)) {
		t.Error("a trailing nil texture shared the instance without it")
	}
}
