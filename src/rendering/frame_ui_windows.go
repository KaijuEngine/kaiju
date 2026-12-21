//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"slices"
	"unsafe"

	"kaijuengine.com/rendering/internal/d3d12"
)

func (b *direct3D) drawUI(device *GPUDevice, pass *RenderPassGroup, view RenderViewFrame) error {
	width, height := b.SurfaceExtent()
	b.uiActive = slices.Grow(b.uiActive[:0], len(pass.draws))[:len(pass.draws)]
	active := b.uiActive
	for i := range pass.draws {
		active[i] = true
	}
	runs := device.planUI(pass.draws, active, view.Key(), view.LayerMask(), width, height)
	if b.uiPush == nil {
		b.uiPush = make([]byte, uiPushLayout.size)
	}
	push := b.uiPush
	for i := range runs {
		run := &runs[i]
		if run.spanCount == 0 || run.state.frameData.visibleCount == 0 {
			continue
		}
		group := &pass.draws[run.draw].instanceGroups[run.group]
		if group.destroyed {
			continue
		}
		c := newUIPaintConstants(capturedUINode(device.uiNodes, run.node), &run.axes)
		uiPushLayout.pack(unsafe.Pointer(&push[0]), unsafe.Pointer(&c))
		draw := func() error {
			for _, span := range run.drawnSpans() {
				call := directDraw{group: group, state: run.state, start: int(span.first), count: int(span.count), push: push}
				if err := b.draw(call, view, [MaxCascades]*d3d12.Texture{}, -1); err != nil {
					return err
				}
			}
			return nil
		}
		if len(run.extraAxes) == 0 {
			if err := draw(); err != nil {
				return err
			}
			continue
		}
		for _, s := range run.scissors {
			b.Scissor(s.Offset.X, s.Offset.Y, s.Extent.Width, s.Extent.Height)
			if err := draw(); err != nil {
				b.Scissor(0, 0, width, height)
				return err
			}
		}
		b.Scissor(0, 0, width, height)
	}
	return nil
}
