/******************************************************************************/
/* gpu_device_drawing_ui_vulkan.go                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"cmp"
	"math"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

// orderedUIPass is one view's ordered UI pass: every captured ordered UI
// instance, sorted into paint order and batched into draw runs. It is kept
// between frames and rebuilt only when a group it was built from changed its
// placements or membership (see DrawInstanceFrameData.uiOrderGen), so a
// static UI is not gathered and sorted again every frame. Only the render
// thread uses it.
type orderedUIPass struct {
	sources []orderedUISource
	extent  vk.Extent2D
	entries []uiDrawRange // sorting space, empty between rebuilds
	runs    []uiDrawRun
}

// orderedUISource is a group's captured order that the runs were built from.
type orderedUISource struct {
	state       *DrawInstanceViewState
	draw, group int
	gen         uint64
}

// uiDrawRange is one captured instance while the runs are built.
type uiDrawRange struct {
	state       *DrawInstanceViewState
	draw, group int
	first       uint32
	placement   *UIPaintPlacement
}

// uiDrawRun draws count adjacent instances of one group that share their
// clip planes.
type uiDrawRun struct {
	state        *DrawInstanceViewState
	draw, group  int
	first, count uint32
	axes         [8]matrix.Vec4 // pushed as constants
	extraAxes    []matrix.Vec4  // clip planes past the push constant budget
	scissors     []vk.Rect2D    // extraAxes as scissor rectangles at the pass extent
}

// orderedUIPassFor returns the pass kept for view, creating it if needed.
func (g *GPUDevice) orderedUIPassFor(view *RenderView) *orderedUIPass {
	if g.orderedUI == nil {
		g.orderedUI = make(map[*RenderView]*orderedUIPass)
	}
	pass := g.orderedUI[view]
	if pass == nil {
		pass = &orderedUIPass{}
		g.orderedUI[view] = pass
	}
	return pass
}

// forgetOrderedUI drops the pass kept for a destroyed view.
func (g *GPUDevice) forgetOrderedUI(view *RenderView) {
	if g != nil {
		delete(g.orderedUI, view)
	}
}

// renderOrderedUI records the ordered UI pass. Captured instances are drawn
// in paint order, and adjacent compatible instances share a draw. Reusing
// vertex buffers and descriptors must not change A/B/A painter order.
func (g *GPUDevice) renderOrderedUI(cmd vk.CommandBuffer, draws []ShaderDraw, materials []*Material, active []bool, view RenderViewFrame, mask RenderLayerMask, extent vk.Extent2D) {
	pass := g.orderedUIPassFor(view.Key())
	if !pass.current(draws, active, view.Key(), mask, extent) {
		pass.rebuild(draws, active, view.Key(), mask, extent)
	}
	var bind uiBindState
	for i := range pass.runs {
		run := &pass.runs[i]
		shader := materials[run.draw].Shader
		group := &draws[run.draw].instanceGroups[run.group]
		if len(run.extraAxes) == 0 {
			g.recordUIRun(cmd, &bind, shader, group, run)
			continue
		}
		for j := range run.scissors {
			vk.CmdSetScissor(cmd, 0, 1, &run.scissors[j])
			g.recordUIRun(cmd, &bind, shader, group, run)
		}
		g.drawScratch.scissor = vk.Rect2D{Extent: extent}
		vk.CmdSetScissor(cmd, 0, 1, &g.drawScratch.scissor)
	}
}

// current reports whether the runs were built from the orders the groups
// hold now.
func (p *orderedUIPass) current(draws []ShaderDraw, active []bool, view *RenderView, mask RenderLayerMask, extent vk.Extent2D) bool {
	if p.extent != extent {
		return false
	}
	n := 0
	for i := range draws {
		if !active[i] {
			continue
		}
		for j := range draws[i].instanceGroups {
			group := &draws[i].instanceGroups[j]
			if !group.IsReady() || !group.MatchesLayer(mask) {
				continue
			}
			state := group.viewStateForView(view)
			if n == len(p.sources) || p.sources[n] != (orderedUISource{state, i, j, state.frameData.uiOrderGen}) {
				return false
			}
			n++
		}
	}
	return n == len(p.sources)
}

// rebuild gathers every group's captured order, sorts it into paint order
// and batches it into runs.
func (p *orderedUIPass) rebuild(draws []ShaderDraw, active []bool, view *RenderView, mask RenderLayerMask, extent vk.Extent2D) {
	p.extent = extent
	p.sources = p.sources[:0]
	for i := range draws {
		if !active[i] {
			continue
		}
		for j := range draws[i].instanceGroups {
			group := &draws[i].instanceGroups[j]
			if !group.IsReady() || !group.MatchesLayer(mask) {
				continue
			}
			state := group.viewStateForView(view)
			p.sources = append(p.sources, orderedUISource{state, i, j, state.frameData.uiOrderGen})
			for k := range state.frameData.uiOrder {
				p.entries = append(p.entries, uiDrawRange{state, i, j, uint32(k), &state.frameData.uiOrder[k]})
			}
		}
	}
	slices.SortStableFunc(p.entries, compareUIDrawRange)
	clear(p.runs)
	p.runs = p.runs[:0]
	for i := 0; i < len(p.entries); {
		e := &p.entries[i]
		end := i + 1
		for end < len(p.entries) && continuesUIRun(e, &p.entries[end], uint32(end-i)) {
			end++
		}
		run := uiDrawRun{
			state:     e.state,
			draw:      e.draw,
			group:     e.group,
			first:     e.first,
			count:     uint32(end - i),
			axes:      e.placement.Axes,
			extraAxes: e.placement.ExtraAxes,
		}
		if len(run.extraAxes) > 0 {
			run.scissors = appendUIClipScissors(nil, extent, run.extraAxes)
		}
		p.runs = append(p.runs, run)
		i = end
	}
	// The entries point into the captured orders, which the next capture
	// may replace.
	clear(p.entries)
	p.entries = p.entries[:0]
}

func compareUIDrawRange(a, b uiDrawRange) int {
	if c := cmp.Compare(a.placement.RootZ, b.placement.RootZ); c != 0 {
		return c
	}
	if c := cmp.Compare(a.placement.Manager, b.placement.Manager); c != 0 {
		return c
	}
	return cmp.Compare(a.placement.Order, b.placement.Order)
}

// continuesUIRun reports whether next, offset entries after first, can be
// drawn by first's run: the next instance of the same group, clipped alike.
func continuesUIRun(first, next *uiDrawRange, offset uint32) bool {
	return next.draw == first.draw && next.group == first.group &&
		next.first == first.first+offset &&
		next.placement.Axes == first.placement.Axes &&
		slices.Equal(next.placement.ExtraAxes, first.placement.ExtraAxes)
}

// uiBindState is what the ordered UI pass last bound in its command buffer.
// Runs alternate between few groups and shaders, and each native call costs
// time, so a run skips binds that would not change anything.
type uiBindState struct {
	pipeline vk.Pipeline
	layout   vk.PipelineLayout
	pushed   bool
	axes     [8]matrix.Vec4
	set      vk.DescriptorSet
	instance vk.Buffer
	vertex   vk.Buffer
	index    vk.Buffer
}

// recordUIRun records one draw of run, binding only what differs from bind.
func (g *GPUDevice) recordUIRun(cmd vk.CommandBuffer, bind *uiBindState, shader *Shader, group *DrawInstanceGroup, run *uiDrawRun) {
	state := run.state
	if !group.IsReady() || state.visibleCount == 0 {
		return
	}
	frame := g.Painter.currentFrame
	pipeline := vk.Pipeline(shader.RenderId.graphicsPipeline.Handle)
	if pipeline != bind.pipeline {
		vk.CmdBindPipeline(cmd, vulkan_const.PipelineBindPointGraphics, pipeline)
		bind.pipeline = pipeline
	}
	layout := vk.PipelineLayout(shader.RenderId.pipelineLayout.Handle)
	if layout != bind.layout {
		// Sets and constants bound through another layout may not carry over.
		bind.layout, bind.pushed, bind.set = layout, false, nil
	}
	if shader.pipelineInfo.PushConstant.Size > 0 && (!bind.pushed || bind.axes != run.axes) {
		writePushConstants(shader, cmd, layout, unsafe.Pointer(&run.axes))
		bind.pushed, bind.axes = true, run.axes
	}
	if set := vk.DescriptorSet(state.InstanceDriverData.descriptorSets[frame].Handle); set != bind.set {
		g.bindDescriptorSet(cmd, layout, set)
		bind.set = set
	}
	if instance := vk.Buffer(state.instanceBuffer.buffers[frame].Handle); instance != bind.instance {
		g.bindVertexBuffer(cmd, uint32(state.instanceBuffer.bindingId), instance, 0)
		bind.instance = instance
	}
	g.bindBoundBuffers(cmd, state)
	meshId := group.Mesh.MeshId
	if state.geometry.original != nil {
		meshId = state.geometry.original.MeshId
	}
	if vertex := vk.Buffer(meshId.vertexBuffer.Handle); vertex != bind.vertex {
		g.bindVertexBuffer(cmd, 0, vertex, 0)
		bind.vertex = vertex
	}
	if index := vk.Buffer(meshId.indexBuffer.Handle); index != bind.index {
		vk.CmdBindIndexBuffer(cmd, index, 0, vulkan_const.IndexTypeUint32)
		bind.index = index
	}
	vk.CmdDrawIndexed(cmd, meshId.indexCount, run.count, 0, 0, run.first)
}

// appendUIClipScissors appends to dst the scissor rectangles that clip to
// axes. Custom shaders and deeply nested transformed boxes can exceed the
// available fragment push constants, so their remaining slabs are
// intersected at pixel centers, combining identical adjacent scanlines into
// one native scissor rectangle.
func appendUIClipScissors(dst []vk.Rect2D, extent vk.Extent2D, axes []matrix.Vec4) []vk.Rect2D {
	var run vk.Rect2D
	w, h := float64(extent.Width), float64(extent.Height)
	for row := uint32(0); row < extent.Height; row++ {
		y := h/2 - float64(row) - 0.5
		left, right := 0.0, w-1
		for _, a := range axes {
			ax := float64(a[0])
			bias := ax*(0.5-w/2) + float64(a[1])*y + float64(a[2])
			half := float64(a[3])
			if ax == 0 {
				if math.Abs(bias) > half {
					right = -1
					break
				}
				continue
			}
			x0, x1 := (-half-bias)/ax, (half-bias)/ax
			left = max(left, math.Ceil(min(x0, x1)))
			right = min(right, math.Floor(max(x0, x1)))
			if left > right {
				break
			}
		}
		visible := left <= right
		if visible && run.Extent.Height != 0 && int32(left) == run.Offset.X && uint32(right-left+1) == run.Extent.Width {
			run.Extent.Height++
			continue
		}
		if run.Extent.Height != 0 {
			dst = append(dst, run)
		}
		run = vk.Rect2D{}
		if visible {
			run.Offset = vk.Offset2D{X: int32(left), Y: int32(row)}
			run.Extent = vk.Extent2D{Width: uint32(right - left + 1), Height: 1}
		}
	}
	if run.Extent.Height != 0 {
		dst = append(dst, run)
	}
	return dst
}
