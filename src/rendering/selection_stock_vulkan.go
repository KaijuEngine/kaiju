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
	stockSelectionVertex   = "676b5911de18142c5cf32b096fe430a3092462ec79da989a5d18175730bf135f"
	stockSelectionFragment = "8243c7cf3c09542c42ff25a9c2f0ff551c23138ba3d9f613cfa0a5fcdddd85bd"
	// The prior cascaded receiver predates distant probe reconstruction.
	cascadeSelectionFragment = "508f87fd8fe96fe0d58da5d1910b4c1123792f7c251dd0360d4ad5340edd87be"
	// The first single-grid receiver has the same flat flags and bitcast.
	gridSelectionFragment = "507b0bfc893dbf98973b450012aed5bfbe3728bc8c4df83b8dc35f611d11dd74"
	// Previously packaged opaque PBR uses the same position.w encoding.
	previousSelectionFragment = "a786f2e9b51831408e1f75607205a0254536757f72f76e967078b2ae5248e6ad"
	// The contact reader uses the same vertex module and unmodified
	// location 1 flags, OR and position.w bitcast in the opaque fragment.
	bandSelectionFragment = "55f76522476fa325d4fc1e061b2bad1a1d307d7fe615f4938fa2ee9d56bfcac8"
	// Conforming cells change only the incident lookup. The reviewed
	// module retains the same flat uint input and flags in position.w.
	fanSelectionFragment        = "7187954bc43fcb47d0720186d28b8931c46ca886ed51f34c6826e389d1a5e825"
	polarSelectionFragment      = "12159c5ad3cdfdd45a73408ecb5db8bd573ef04a5d780e4e89946a51297ca738"
	horizonSelectionFragment    = "2efbd79e765de179df98d4396be5416b2157e83281bd930f92c0e2aa22a4585a"
	pointPlaneSelectionFragment = "89d8da5cf4259afb2187b988c34f28efe2733d074dd4141a2ee1deeded76a3bc"
	centreSelectionFragment     = "595a989b31a21b7346a225cef686d568382f6ea7ced419ffc7a0d87bb32dcce2"
	ringSelectionFragment       = "8de0d0d35c64e88291c6d16d26a680f11df99804f387bab384727cb838868761"
	chartSelectionVertex        = "30a21c7d2664354a7e468cfc8874fa6050efce921de85ae7d96a80e234eb57be"
	chartSelectionFragment      = "3543dc1a8be55fb7a9c6eebb959115ab0792b99e33069e68889f17587a64af54"
	stockInstanceBytes          = 116
	stockFlagsOffset            = 96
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
	if v == nil || f == nil ||
		!((v.SHA256 == stockSelectionVertex && (f.SHA256 == stockSelectionFragment || f.SHA256 == cascadeSelectionFragment || f.SHA256 == gridSelectionFragment || f.SHA256 == previousSelectionFragment || f.SHA256 == bandSelectionFragment || f.SHA256 == fanSelectionFragment || f.SHA256 == ringSelectionFragment || f.SHA256 == centreSelectionFragment || f.SHA256 == pointPlaneSelectionFragment || f.SHA256 == horizonSelectionFragment || f.SHA256 == polarSelectionFragment)) ||
			(v.SHA256 == chartSelectionVertex && f.SHA256 == chartSelectionFragment)) ||
		fmt.Sprintf("%x", sha256.Sum256(vertex)) != v.SHA256 ||
		fmt.Sprintf("%x", sha256.Sum256(fragment)) != f.SHA256 {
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
