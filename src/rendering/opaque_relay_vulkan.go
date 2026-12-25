// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Only identical sample positions in this subpass communicate. Between
// submitted frames a different camera can consume any of the same storage.
func relayBarrier(cmd vk.CommandBuffer, local bool) {
	access := vk.AccessFlags(vc.AccessShaderWriteBit | vc.AccessShaderReadBit)
	dep := vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: access, DstAccessMask: access}
	flags := vk.DependencyFlags(0)
	if local {
		flags = vk.DependencyFlags(vc.DependencyByRegionBit)
		dep.SrcAccessMask = vk.AccessFlags(vc.AccessShaderWriteBit)
		dep.DstAccessMask = vk.AccessFlags(vc.AccessShaderReadBit)
	}
	const stage = vk.PipelineStageFlags(vc.PipelineStageFragmentShaderBit)
	vk.CmdPipelineBarrier(cmd, stage, stage, flags, 1, &dep, 0, nil, 0, nil)
}

func relayDependency(deps []RenderPassSubpassDependencyCompiled) bool {
	for _, d := range deps {
		if d.SrcSubpass == 0 && d.DstSubpass == 0 && d.SrcStageMask&gpu_types.PipelineStageFragmentShaderBit != 0 && d.DstStageMask&gpu_types.PipelineStageFragmentShaderBit != 0 &&
			d.SrcAccessMask&gpu_types.AccessShaderWriteBit != 0 && d.DstAccessMask&gpu_types.AccessShaderReadBit != 0 && uint32(d.DependencyFlags) == uint32(vc.DependencyByRegionBit) {
			return true
		}
	}
	return false
}

func (a *chartGPU) incidentTag() uint32 {
	if a.relayShape == 1 {
		return tileTag
	}
	return relayTag
}

// Validate the current frame's fenced row. The render command may only
// activate it after the complete set of visible writers has passed.
func (a *chartGPU) relayRow(state *DrawInstanceViewState, frame int) []uint32 {
	d := state.chart
	n := state.visibleCount
	if d == nil || a.draws[state] != d || n < 1 || n > d.capacity || a.addresses == nil || !a.fixed || a.relayShape == 0 || frame < 0 || frame >= maxFramesInFlight {
		return nil
	}
	at := frame*a.stride + d.offset
	if state.stationaryOffset != at || at < 0 || at%4 != 0 || at+4*(4+n) > a.stride*(frame+1) || a.relayStart > len(a.addresses.mapped) || a.relayStart < a.stride*(maxFramesInFlight+1) {
		return nil
	}
	row := unsafe.Slice((*uint32)(unsafe.Pointer(&a.addresses.mapped[at])), 4+n)
	if row[1] != uint32(n) || row[2] != a.incidentTag() || row[3] != uint32(d.vertices) {
		return nil
	}
	return row
}

// A stationary submission can only skip the whole pair, never its producer.
// The actual row is in a fenced slice so a rejected frame can keep shape
// zero. Compare its descriptor-relative mesh bases with the canonical row.
func (a *chartGPU) relayCanonical(state *DrawInstanceViewState, frame int) bool {
	row := a.relayRow(state, frame)
	if row == nil || row[0] != a.relayShape || state.visibleCount != state.chart.capacity {
		return false
	}
	start := maxFramesInFlight*a.stride + state.chart.offset
	fixed := unsafe.Slice((*uint32)(unsafe.Pointer(&a.addresses.mapped[start])), len(row))
	for i, v := range fixed {
		if i >= 4 {
			v += uint32((start - state.stationaryOffset) / 4)
		}
		if v != row[i] {
			return false
		}
	}
	return true
}

func (g *GPUDevice) activateRelay(p *RenderPass, view RenderViewFrame, mask RenderLayerMask, draws []ShaderDraw, mats []*Material, active []bool, extent vk.Extent2D, depth bool) bool {
	tile := view.Options.surfaceGI.ChartCheck.tileInput()
	if view.Key() == nil || p.construction.Name != "opaque" || (!tile && view.Options.surfaceGI.ChartCheck != SurfaceChartRelayZero) {
		return false
	}
	u := g.globalUniformsForView(view.Key())
	if u == nil || u.surface == nil || !u.surface.ready || u.surface.chart == nil {
		return false
	}
	s := u.surface
	a := s.chart
	valid := depth && g.stationary.enabled && a.relayShape != 0 && extent.Width == a.relayShape&65535 && extent.Height == a.relayShape>>16 && relayDependency(p.construction.SubpassDependencies)
	if tile {
		valid = depth && g.stationary.enabled && a.relayShape == 1 && opaqueTilePass(p)
	}
	count := 0
	frame := g.Painter.currentFrame
	for i := range draws {
		if !active[i] {
			continue
		}
		if mats[i] == nil || mats[i].Shader == nil || !mats[i].Shader.RenderId.depthIncident.IsValid() || mats[i].Shader.RenderId.tileReader != tile {
			valid = false
			break
		}
		for j := range draws[i].instanceGroups {
			group := &draws[i].instanceGroups[j]
			if !group.MatchesLayer(mask) {
				continue
			}
			state := group.viewStates[view.Key()]
			if state == nil {
				valid = false
				break
			}
			if state.visibleCount == 0 {
				continue
			}
			row := a.relayRow(state, frame)
			if row == nil || row[0] != 0 {
				valid = false
				break
			}
			count++
		}
	}
	if !valid || count == 0 {
		if g.stationary.enabled {
			g.stationary.reject("incident")
		}
		stats := s.stats
		stats.Fallback = "unverified opaque incident pass"
		view.Key().publishSurfaceGIStats(&view.Options, stats)
		return false
	}
	for i := range draws {
		if !active[i] {
			continue
		}
		for j := range draws[i].instanceGroups {
			group := &draws[i].instanceGroups[j]
			if !group.MatchesLayer(mask) {
				continue
			}
			state := group.viewStates[view.Key()]
			if state.visibleCount > 0 {
				a.relayRow(state, frame)[0] = a.relayShape
			}
		}
	}
	return true
}
