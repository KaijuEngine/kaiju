// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
	"testing"
)

func TestOpaqueDepthPrecision(t *testing.T) {
	for _, pair := range [][2]gpu_types.Format{
		{gpu_types.FormatX8D24UnormPack32, gpu_types.FormatD24UnormS8Uint},
		{gpu_types.FormatD16Unorm, gpu_types.FormatD16UnormS8Uint},
		{gpu_types.FormatD32Sfloat, gpu_types.FormatD32SfloatS8Uint},
	} {
		if opaqueStencilFormat(pair[0]) != pair[1] || opaqueStencilFormat(pair[1]) != pair[1] || !formatHasStencil(pair[1]) {
			t.Fatal("precision conversion", pair)
		}
	}
}

// Four quantized depths including the clear plane. Enumerate both triangle
// windings and all orders of sequences up to five fragments at a pixel.
func TestOpaqueDepthFirstWinner(t *testing.T) {
	base := vk.PipelineDepthStencilStateCreateInfo{DepthTestEnable: vc.True, DepthWriteEnable: vc.True, DepthCompareOp: vc.CompareOpLess}
	write, shade := opaqueDepthStates(base)
	if write.DepthWriteEnable != vc.True || write.DepthCompareOp != vc.CompareOpLess || shade.DepthWriteEnable != vc.False || shade.DepthCompareOp != vc.CompareOpEqual {
		t.Fatal("depth operations")
	}
	for _, s := range []vk.PipelineDepthStencilStateCreateInfo{write, shade} {
		if s.StencilTestEnable != vc.True || s.DepthTestEnable != vc.True || s.Front != s.Back || s.Front.FailOp != vc.StencilOpKeep || s.Front.DepthFailOp != vc.StencilOpKeep || s.Front.WriteMask != 1 || s.Front.CompareMask != 1 || s.Front.Reference != 1 {
			t.Fatal("stencil states", s)
		}
	}
	if write.Front.CompareOp != vc.CompareOpAlways || write.Front.PassOp != vc.StencilOpReplace || shade.Front.CompareOp != vc.CompareOpEqual || shade.Front.PassOp != vc.StencilOpZero {
		t.Fatal("stencil operations")
	}
	for n, limit := 0, 1; n <= 5; n, limit = n+1, limit*8 {
		for pattern := 0; pattern < limit; pattern++ {
			depth, expected := 3, -1
			for i := range n {
				z := pattern >> (i * 3) & 3
				if z < depth {
					expected, depth = i, z
				}
			}
			zbuf, stencil := 3, uint32(0xaa)
			selected := -1
			for pass, s := range []vk.PipelineDepthStencilStateCreateInfo{write, shade} {
				for i := range n {
					sample := pattern >> (i * 3)
					z := sample & 3
					face := s.Front
					if sample&4 != 0 {
						face = s.Back
					}
					if face.CompareOp == vc.CompareOpEqual && stencil&face.CompareMask != face.Reference&face.CompareMask {
						continue
					}
					if s.DepthCompareOp == vc.CompareOpEqual && z != zbuf || s.DepthCompareOp == vc.CompareOpLess && z >= zbuf {
						continue
					}
					if s.DepthWriteEnable == vc.True {
						zbuf = z
					}
					stencil &= ^face.WriteMask
					if face.PassOp == vc.StencilOpReplace {
						stencil |= face.Reference & face.WriteMask
					}
					if pass == 1 {
						if selected >= 0 {
							t.Fatal("shaded more than once")
						}
						selected = i
					}
				}
			}
			if zbuf != depth || expected != selected || stencil != 0xaa {
				t.Fatalf("count %d pattern %x: depth %d winner %d stencil %x", n, pattern, zbuf, selected, stencil)
			}
		}
	}
}
