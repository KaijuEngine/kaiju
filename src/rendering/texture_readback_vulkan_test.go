// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestTextureReadSubmission(t *testing.T) {
	rejected := errors.New("queue submit failed")
	for _, tc := range []struct {
		name   string
		layout gpu_types.ImageLayout
		access gpu_types.AccessFlags
		err    error
		want   string
	}{
		{"sampled", gpu_types.ImageLayoutShaderReadOnlyOptimal, gpu_types.AccessShaderReadBit, nil, "begin copy restore submit"},
		{"color", gpu_types.ImageLayoutColorAttachmentOptimal, gpu_types.AccessColorAttachmentWriteBit, nil, "begin copy restore submit"},
		{"rejected", gpu_types.ImageLayoutShaderReadOnlyOptimal, gpu_types.AccessShaderReadBit, rejected, "begin copy restore submit"},
		{"already readable", gpu_types.ImageLayoutTransferSrcOptimal, gpu_types.AccessTransferReadBit, nil, "copy submit"},
		{"already readable rejected", gpu_types.ImageLayoutTransferSrcOptimal, gpu_types.AccessTransferReadBit, rejected, "copy submit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner := TextureId{Layout: tc.layout, Access: tc.access, MipLevels: 7, LayerCount: 1}
			var events string
			err := submitTextureRead(owner, func(s *TextureId, layout gpu_types.ImageLayout, access gpu_types.AccessFlags) {
				if s == &owner || s.MipLevels != 7 || s.LayerCount != 1 {
					t.Fatal("transition must preserve the full image and its owner")
				}
				if events == "" {
					if s.Layout != tc.layout || s.Access != tc.access || layout != gpu_types.ImageLayoutTransferSrcOptimal || access != gpu_types.AccessTransferReadBit {
						t.Fatal("incorrect source transition")
					}
					events += "begin "
				} else {
					if s.Layout != gpu_types.ImageLayoutTransferSrcOptimal || s.Access != gpu_types.AccessTransferReadBit || layout != tc.layout || access != tc.access {
						t.Fatal("incorrect layout or access restoration")
					}
					events += "restore "
				}
				s.Layout, s.Access = layout, access
			}, func(src, dst vk.PipelineStageFlags, b *vk.MemoryBarrier) {
				if src != vk.PipelineStageFlags(vc.PipelineStageTransferBit) || dst != vk.PipelineStageFlags(vc.PipelineStageHostBit) ||
					b.SType != vc.StructureTypeMemoryBarrier || b.SrcAccessMask != vk.AccessFlags(vc.AccessTransferWriteBit) ||
					b.DstAccessMask != vk.AccessFlags(vc.AccessHostReadBit) {
					t.Fatal("missing device-to-host memory dependency")
				}
				events += "copy "
			}, func() error {
				events += "submit"
				return tc.err
			})
			if !errors.Is(err, tc.err) || events != tc.want || owner.Layout != tc.layout || owner.Access != tc.access {
				t.Fatalf("events %q, error %v, layout %v, access %v", events, err, owner.Layout, owner.Access)
			}
		})
	}
}

func TestTextureReadRejectsUninitializedImage(t *testing.T) {
	var g GPUDevice
	for _, layout := range []gpu_types.ImageLayout{gpu_types.ImageLayoutUndefined, gpu_types.ImageLayoutPreinitialized} {
		id := TextureId{Layout: layout}
		if data, err := g.readTextureBytes(&id, matrix.Vec4i{0, 0, 1, 1}, 4); err == nil || data != nil || id.Layout != layout {
			t.Fatalf("invalid initial layout returned %v, %v", data, err)
		}
	}
}
