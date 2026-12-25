// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// The reviewed rigid PBR vertex binary forwards location 14 to flat uint
// location 1. Its ordinary opaque fragment writes position.w from exactly
// flags | 0x40000000. Review both stages before changing these digests.
const (
	stockSelectionVertex   = "4536d3f4887be82f4925cbc03cb258fbbee45e942ea2df47d270723a19642f3d"
	stockSelectionFragment = "0612b1d61830dd5dcd340bac1a93dd1d1a340ae5c8cd57ff60b8214163235a1c"
	stockInstanceBytes     = 116
	stockFlagsOffset       = 96
)

type stockSelectionProof struct {
	pipeline gpu_types.Pipeline
	stride   uintptr
}

// Called once on the actual modules passed to Vulkan, after any replacement.
// Only the ordinary pipeline uses this instance rate and padded stride.
func proveStockSelection(s *Shader, vertex, fragment []byte, stride uintptr) stockSelectionProof {
	d, p := &s.data, s.pipelineInfo
	if !s.RenderId.graphicsPipeline.IsValid() || d.DrawInstanceData != "pbr" || d.modules != nil ||
		d.standaloneFragment || d.uniformMaps || d.Geometry != "" || d.Compute != "" ||
		d.TessellationControl != "" || d.TessellationEvaluation != "" ||
		p == nil || len(p.ColorBlendAttachments) != 3 || p.ColorBlend.LogicOpEnable ||
		p.Multisample.AlphaToOneEnable || p.ColorBlendAttachments[1].BlendEnable ||
		uint32(p.ColorBlendAttachments[1].ColorWriteMask)&uint32(vc.ColorComponentABit) == 0 ||
		s.DriverData.Stride != stockInstanceBytes || stride < stockInstanceBytes || stride%4 != 0 {
		return stockSelectionProof{}
	}
	v, f := d.SelectLayout("Vertex"), d.SelectLayout("Fragment")
	if v == nil || f == nil || v.SHA256 != stockSelectionVertex || f.SHA256 != stockSelectionFragment ||
		fmt.Sprintf("%x", sha256.Sum256(vertex)) != stockSelectionVertex ||
		fmt.Sprintf("%x", sha256.Sum256(fragment)) != stockSelectionFragment {
		return stockSelectionProof{}
	}
	found := false
	for _, a := range s.DriverData.AttributeDescriptions {
		if a.Location == 14 {
			if found || a.Binding != 1 || a.Format != vc.FormatR32Uint || a.Offset != stockFlagsOffset {
				return stockSelectionProof{}
			}
			found = true
		}
	}
	if !found {
		return stockSelectionProof{}
	}
	return stockSelectionProof{s.RenderId.graphicsPipeline, stride}
}

// Match the actual group stream after descriptor updates and before the
// ordinary opaque recorder. Reject alternate instance producers and indirect
// draws whose firstInstance and count cannot be proved from this CPU capture.
func (p stockSelectionProof) permits(s *Shader, groups []DrawInstanceGroup, view *RenderView, layers RenderLayerMask, frame int) bool {
	if !p.pipeline.IsValid() || p.pipeline != s.RenderId.graphicsPipeline ||
		frame < 0 || frame >= maxFramesInFlight || p.stride < stockInstanceBytes {
		return false
	}
	drew := false
	for i := range groups {
		g := &groups[i]
		if !g.MatchesLayer(layers) {
			continue
		}
		state := g.viewStates[view]
		if state == nil || g.destroyed || g.Mesh == nil || !g.IsReady() ||
			g.static != nil || state.static != nil || g.gpuSprites || g.spriteBatch ||
			g.spriteSurface != nil || g.shadowCaster || g.instanceSize != stockInstanceBytes ||
			state.geometry.debug || len(state.geometry.ranges) != 0 || len(state.geometry.indirect) != 0 ||
			!state.generatedSets || state.descriptorLayout != s.RenderId.descriptorSetLayout ||
			!state.descriptorSets[frame].IsValid() || len(state.boundBuffers) != 0 {
			return false
		}
		if state.visibleCount == 0 || state.geometry.culled {
			continue
		}
		if state.visibleCount > len(g.Instances) || !p.unselected(state, frame) {
			return false
		}
		drew = true
	}
	return drew
}

// The CPU owns these direct instance buffers. allocateInstanceStream maps
// coherent memory, and the current slot's fence has retired its GPU readers
// before upload. Check the same mapped records and stride used by the draw,
// never mutable game instances. No device write, readback or new wait.
func (p stockSelectionProof) unselected(state *DrawInstanceViewState, frame int) bool {
	b, n := &state.instanceBuffer, state.visibleCount
	base, capacity := state.rawData.byteMapping[frame], state.instanceCapacity.Capacity()
	if base == nil || b.bindingId != 1 || !b.buffers[frame].IsValid() || b.size != p.stride ||
		n <= 0 || n > capacity || uintptr(capacity) > (^uintptr(0)>>1)/p.stride {
		return false
	}
	if span := state.instanceStream; span.block != nil {
		// A shared slab must point at precisely this frame's subrange.
		data := span.block.mapped
		if span.block.buffer != b.buffers[frame] || span.size <= 0 || span.size > len(data) ||
			uint64(span.offset) > uint64(len(data)-span.size) ||
			uintptr(capacity)*p.stride > uintptr(span.size/maxFramesInFlight) ||
			base != unsafe.Pointer(&data[state.instanceOffset(frame)]) {
			return false
		}
	} else if !b.memories[frame].IsValid() {
		return false
	}
	c := &state.frameData
	if c.ready && (state.upload.needs(frame) || c.visibleCount != n || len(c.raw) != n*stockInstanceBytes) {
		return false
	}
	mapped := unsafe.Slice((*byte)(base), n*int(p.stride))
	for i := range n {
		// Reject all bits, including selection, group, transmission, and
		// any future flag for which no selection contract exists.
		if binary.LittleEndian.Uint32(mapped[i*int(p.stride)+stockFlagsOffset:]) != 0 ||
			c.ready && binary.LittleEndian.Uint32(c.raw[i*stockInstanceBytes+stockFlagsOffset:]) != 0 {
			return false
		}
	}
	return true
}
