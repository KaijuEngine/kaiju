package editor_stage_view

import (
	"slices"

	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

// A render readback arrives one frame after the request. Never apply a
// result to a different pane, camera pose or Stage.
type pickView struct {
	pane             int
	bounds           stageViewportBounds
	stage            string
	view, projection matrix.Mat4
}

func (p *StagePicking) currentView() pickView {
	v := p.view
	cam := v.activeCamera().Camera()
	return pickView{v.activeViewport, v.viewport, v.manager.StageId(), cam.View(), cam.Projection()}
}

type pickCycle struct {
	stamp  pickView
	anchor matrix.Vec2
	last   *editor_stage_manager.StageEntity
}

func (c pickCycle) repeats(req stagePickingRequest, tolerance matrix.Float) bool {
	return c.last != nil && req.stamp == c.stamp && req.point.Distance(c.anchor) <= tolerance
}

func (p *StagePicking) canCycle(req stagePickingRequest) bool {
	v := p.view
	return req.mode == editor_stage_manager.SelectionModeReplace && p.cycle.repeats(req, matrix.Float(v.host.Window.ScalePixels(4))) &&
		len(v.manager.Selection()) == 1 && v.manager.LastSelected() == p.cycle.last
}

func (p *StagePicking) repeatUnderGizmo() {
	v := p.view
	if v.displayContext != stageDisplay {
		return
	}
	mouse := &v.host.Window.Mouse
	point := v.ViewportMousePosition(mouse)
	if p.canCycle(stagePickingRequest{point: point, stamp: p.currentView()}) {
		p.RequestClick(point, editor_stage_manager.SelectionModeReplace, v.activeCamera().RayCast(mouse))
	}
}

func (p *StagePicking) resolvePoint(req stagePickingRequest, id uint32, sampled bool) {
	v := p.view
	m := &v.manager
	// Ordinary first clicks only need the visible GPU result. Build
	// deeper geometry on demand for a repeat, a menu or a CPU fallback.
	if sampled && req.kind == stagePickingRequestClick && !p.canCycle(req) {
		if e, ok := m.EntityByPickID(id); ok && e.IsActive() && !e.IsDestroyed() {
			p.selectPick(req, e, req.point)
			return
		}
	}
	hits := m.PointPicks(v.activeCamera().Camera(), req.point, id, sampled)
	if len(hits) == 0 {
		if req.kind == stagePickingRequestClick {
			p.cycle = pickCycle{}
			m.SelectEntities(nil, req.mode)
		}
		return
	}
	if req.kind == stagePickingRequestMenu {
		if v.OnPickEntities != nil {
			v.OnPickEntities(hits, req.screen, func(e *editor_stage_manager.StageEntity) {
				if !v.open || req.stamp != p.currentView() {
					return
				}
				if current, ok := m.EntityByPickID(e.PickID); !ok || current != e || !e.IsActive() || e.IsDestroyed() {
					return
				}
				p.selectPick(req, e, req.point)
			})
		}
		return
	}
	anchor := req.point
	next := 0
	// Modified clicks retain the existing add/toggle semantics.
	if p.canCycle(req) {
		if i := slices.Index(hits, p.cycle.last); i >= 0 {
			next = (i + 1) % len(hits)
			anchor = p.cycle.anchor
		}
	}
	p.selectPick(req, hits[next], anchor)
}

func (p *StagePicking) selectPick(req stagePickingRequest, e *editor_stage_manager.StageEntity, anchor matrix.Vec2) {
	p.view.manager.SelectEntities([]*editor_stage_manager.StageEntity{e}, req.mode)
	p.cycle = pickCycle{req.stamp, anchor, e}
}

// Track the press before fly capture. A captured cursor can return to the
// same pixel after a drag, so also check relative input and the camera pose.
func (p *StagePicking) trackRightClick() *stagePickingRequest {
	v := p.view
	win := v.host.Window
	m, kb := &win.Mouse, &win.Keyboard
	if v.OnPickEntities == nil || v.displayContext != stageDisplay || kb.HasAlt() || m.Scrolled() ||
		v.toolOwner != nil || v.transformTool.IsActive() || v.selectTool.IsActive() || kb.KeyDown(hid.KeyboardKeyEscape) {
		p.right = nil
		return nil
	}
	if m.Pressed(hid.MouseButtonRight) {
		p.right = nil
		if v.viewportContainsScreenPosition(m.ScreenPosition()) {
			p.right = &stagePickingRequest{kind: stagePickingRequestMenu, point: v.ViewportMousePosition(m),
				viewportSize: v.ViewportSize(), screen: m.ScreenPosition(), stamp: p.currentView(), mode: stageSelectionMode(kb)}
		}
		if !m.Released(hid.MouseButtonRight) {
			return nil
		}
	}
	req := p.right
	if req == nil {
		return nil
	}
	if req.stamp != p.currentView() || m.RelativeMotion() != matrix.Vec2Zero() ||
		m.ScreenPosition().Distance(req.screen) > matrix.Float(win.ScalePixels(4)) ||
		m.Pressed(hid.MouseButtonLeft) || m.Pressed(hid.MouseButtonMiddle) {
		p.right = nil
		return nil
	}
	if !m.Held(hid.MouseButtonRight) {
		p.right = nil
	}
	if m.Released(hid.MouseButtonRight) {
		return req
	}
	return nil
}

func (p *StagePicking) requestMenu(req stagePickingRequest) {
	if !p.request(req) {
		p.resolvePoint(req, 0, false)
	}
}

// PicksAtViewportPoint is read-only. Sampling must not advance the click cycle.
func (v *StageView) PicksAtViewportPoint(point matrix.Vec2) ([]*editor_stage_manager.StageEntity, bool) {
	id, ok := v.PickIDAtViewportPoint(point)
	if !ok {
		return nil, false
	}
	return v.manager.PointPicks(v.activeCamera().Camera(), point, id, true), true
}
