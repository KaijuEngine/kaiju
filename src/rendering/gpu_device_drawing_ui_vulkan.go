/******************************************************************************/
/* gpu_device_drawing_ui_vulkan.go                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"math"
	"runtime"
	"unsafe"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

// orderedUIPass is one view's ordered UI pass: every captured ordered UI
// instance, in paint order, batched into draw runs (see ui_batch.go), each
// drawing the spans of its instances that can show (see ui_visible.go). It
// is kept between frames and built again only when a group it was built
// from changed its placements or membership (see
// DrawInstanceFrameData.uiOrderGen), or an instance moved past its reach, so
// a static UI is not batched again every frame. Only the render thread uses
// it.
type orderedUIPass struct {
	sources []orderedUISource
	extent  vk.Extent2D
	runs    []uiDrawRun
	// segments are the stretches of instances that joined runs together,
	// and segOf holds, per source, the segment of each captured instance.
	segments []uiSegment
	segOf    [][]uint32
	// blocks and pages are every run's coarse index of bounds, each run's
	// in a stretch of its own (see uiDrawRun.blocks), and staleBlocks lists
	// the blocks that an instance's move made out of date.
	blocks      []uiBlock
	pages       []matrix.Vec4
	staleBlocks []uiBlockRef
	// moving holds, per source, the captured instances marked moving (see
	// markMoving), and escaped the instances that moved past their reach
	// this frame.
	moving         [][]bool
	escaped        []uiMovedInstance
	escapedTooMany bool

	// Space reused while runs are built: the sources with instances left
	// to batch, and per source, the next position to batch, its latest run
	// and, for a group not kept in paint order, its captured indexes in
	// paint order. covers is a ring of the latest runs' covers.
	live    []int32
	heads   []uint32
	lastRun []int32
	perm    [][]uint32
	covers  [uiBatchLookback + 1]uiRunCover
}

// orderedUISource is a group's captured order that the runs were built from.
type orderedUISource struct {
	state       *DrawInstanceViewState
	draw, group int
	gen         uint64
}

// uiDrawRun draws count adjacent instances of one group that share their
// view, scroll node and clip planes, or the spans of them that can show.
type uiDrawRun struct {
	state        *DrawInstanceViewState
	draw, group  int
	source       uint32 // index in orderedUIPass.sources
	first, count uint32
	view         *RenderView
	node         uint32                   // pushed as constants, see ui_nodes.go
	axes         [UIPaintAxes]matrix.Vec4 // pushed as constants
	extraAxes    []matrix.Vec4            // clip planes past the push constant budget
	scissors     []vk.Rect2D              // extraAxes as scissor rectangles at the pass extent
	// bounds holds what the run's instances can draw on, in the node's
	// content space (see ui_visible.go), and blocks and pages are where the
	// run's index starts in orderedUIPass.blocks and orderedUIPass.pages.
	bounds        matrix.Vec4
	blocks, pages uint32
	// spans are what the run draws: the ranges of its instances that can
	// show with its node placed at shownIn. spansStale is set when its
	// index changed since they were found.
	spans      [uiRunSpans]uiSpan
	spanCount  int
	shownIn    UINode
	spansStale bool
	// gap is how close a segment that moved past the run came to it, or
	// matrix.FloatMax when none did (see orderedUIPass.reach).
	gap matrix.Float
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
// in paint order, except where instances that share no pixel are batched
// into one draw (see ui_batch.go), and only those that can show in their
// node's clip are drawn (see ui_visible.go). Reusing vertex buffers and
// descriptors must not change A/B/A painter order where instances overlap.
func (g *GPUDevice) renderOrderedUI(cmd vk.CommandBuffer, draws []ShaderDraw, materials []*Material, active []bool, view RenderViewFrame, mask RenderLayerMask, extent vk.Extent2D) {
	pass := g.orderedUIPassFor(view.Key())
	if !pass.current(draws, active, view.Key(), mask, extent) || !pass.refreshBounds() {
		pass.rebuild(draws, active, view.Key(), mask, extent)
	}
	pass.show(g.uiNodes)
	var bind uiBindState
	for i := range pass.runs {
		run := &pass.runs[i]
		if run.spanCount == 0 {
			continue
		}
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
		scratch := &g.Painter.drawScratch
		scratch.scissor = vk.Rect2D{Extent: extent}
		vk.CmdSetScissor(cmd, 0, 1, &scratch.scissor)
	}
}

// uiBindState is what the ordered UI pass last bound in its command buffer.
// Runs alternate between few groups and shaders, and each native call costs
// time, so a run skips binds that would not change anything. The constants
// last pushed are kept in vulkanDrawScratch.uiConstants.
type uiBindState struct {
	pipeline       vk.Pipeline
	layout         vk.PipelineLayout
	pushed         bool
	set            vk.DescriptorSet
	instance       vk.Buffer
	instanceOffset vk.DeviceSize
	vertex         vk.Buffer
	index          vk.Buffer
}

// recordUIRun records the draws of run's spans, binding only what differs
// from bind.
func (g *GPUDevice) recordUIRun(cmd vk.CommandBuffer, bind *uiBindState, shader *Shader, group *DrawInstanceGroup, run *uiDrawRun) {
	state := run.state
	if !group.IsReady() || state.visibleCount == 0 {
		return
	}
	frame := g.Painter.currentFrame
	scratch := &g.Painter.drawScratch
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
	if shader.pipelineInfo.PushConstant.Size > 0 {
		// The node is read now, not when the runs were built, so a scroll
		// moves the run without rebuilding the pass.
		next := newUIPaintConstants(capturedUINode(g.uiNodes, run.node), &run.axes)
		if pushed := &scratch.uiConstants; !bind.pushed || *pushed != next {
			*pushed = next
			writePushConstants(shader, cmd, layout, (&pushWords{}).data(&uiPushLayout, unsafe.Pointer(pushed)))
			bind.pushed = true
		}
	}
	if set := vk.DescriptorSet(state.InstanceDriverData.descriptorSets[frame].Handle); set != bind.set {
		scratch.bindSet(cmd, layout, set)
		bind.set = set
	}
	base := state.instanceOffset(frame)
	instance := vk.Buffer(state.instanceBuffer.buffers[frame].Handle)
	meshId := group.Mesh.MeshId
	if state.geometry.original != nil {
		meshId = state.geometry.original.MeshId
	}
	if vertex := vk.Buffer(meshId.vertexBuffer.Handle); vertex != bind.vertex {
		scratch.bindVertex(cmd, 0, vertex, 0)
		bind.vertex = vertex
	}
	if index := vk.Buffer(meshId.indexBuffer.Handle); index != bind.index {
		vk.CmdBindIndexBuffer(cmd, index, 0, vulkan_const.IndexTypeUint32)
		bind.index = index
	}
	for _, span := range run.drawnSpans() {
		offset, first := base, span.first
		// Simulator Metal rejects nonzero base instances. UI instances
		// come from vertex attributes, so move the binding to the span.
		if runtime.GOOS == "ios" && !g.PhysicalDevice.Features.DrawIndirectFirstInstance {
			offset += vk.DeviceSize(first) * vk.DeviceSize(state.instanceBuffer.size)
			first = 0
		}
		if instance != bind.instance || offset != bind.instanceOffset {
			scratch.bindVertex(cmd, uint32(state.instanceBuffer.bindingId), instance, offset)
			bind.instance, bind.instanceOffset = instance, offset
		}
		vk.CmdDrawIndexed(cmd, meshId.indexCount, span.count, 0, 0, first)
	}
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
