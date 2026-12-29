package editor_stage_view

import (
	"slices"
	"testing"

	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

func TestCycleAndMenuUseSameHits(t *testing.T) {
	v := stageViewWithTestWindow()
	v.displayContext = stageDisplay
	p := &v.stagePicking
	p.Initialize(v)
	h := new(memento.History)
	h.Initialize(32)
	m := v.Manager()
	m.Initialize(engine.NewHost("cycle", nil, nil), h, nil)
	cam := v.Camera().Camera()
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 10}, matrix.Vec3Zero())
	mesh := rendering.NewMesh("stack", []rendering.Vertex{{Position: matrix.Vec3{-2, -2, 0}}, {Position: matrix.Vec3{2, -2, 0}}, {Position: matrix.Vec3{0, 2, 0}}}, []uint32{0, 1, 2})
	var stack []*editor_stage_manager.StageEntity
	for i := range 3 {
		e := m.AddEntity("cube", matrix.Vec3{0, 0, matrix.Float(2 - i)})
		e.StageData.Mesh = mesh
		stack = append(stack, e)
	}
	req := stagePickingRequest{point: matrix.Vec2{400, 300}, stamp: p.currentView()}
	check := func(index int) {
		t.Helper()
		if len(m.Selection()) != 1 || m.LastSelected() != stack[index] {
			t.Fatalf("expected layer %d, got %d selections", index, len(m.Selection()))
		}
	}
	click := func(x matrix.Float, index int) {
		t.Helper()
		req.point[0] = x
		p.resolvePoint(req, stack[0].PickID, true)
		check(index)
	}
	click(400, 0)
	click(402, 1)
	click(403, 2)
	click(400, 0)
	click(403, 1)
	click(406, 0) // relative to original anchor
	click(406, 1)
	req.stamp.pane++
	click(406, 0)
	req.stamp = p.currentView()
	req.kind = stagePickingRequestMenu
	var choose func(*editor_stage_manager.StageEntity)
	v.OnPickEntities = func(hits []*editor_stage_manager.StageEntity, _ matrix.Vec2, fn func(*editor_stage_manager.StageEntity)) {
		if !slices.Equal(hits, stack) {
			t.Fatalf("unexpected menu with %d rows", len(hits))
		}
		choose = fn
	}
	p.resolvePoint(req, 0, false)
	check(0)
	choose(stack[1])
	check(1)
	req.kind = stagePickingRequestClick
	click(406, 2)
	req.kind = stagePickingRequestMenu
	p.resolvePoint(req, 0, false)
	stack[0].Deactivate()
	choose(stack[0])
	check(2)
	stack[0].Activate()
	req.kind = stagePickingRequestClick
	req.mode = editor_stage_manager.SelectionModeAppend
	p.resolvePoint(req, stack[0].PickID, true)
	if !slices.Equal(m.Selection(), []*editor_stage_manager.StageEntity{stack[2], stack[0]}) {
		t.Fatal("Shift-click should append the visible entity")
	}
	req.mode = editor_stage_manager.SelectionModeToggle
	p.resolvePoint(req, stack[0].PickID, true)
	check(2)
	req.mode = editor_stage_manager.SelectionModeReplace
	p.resolvePoint(req, 0, true)
	if m.HasSelection() || p.cycle.last != nil {
		t.Fatal("empty click should clear the selection")
	}
}

func TestStationaryRightRelease(t *testing.T) {
	for _, gesture := range []string{"click", "tap", "move", "locked", "wheel", "camera", "alt", "outside"} {
		t.Run(gesture, func(t *testing.T) {
			v := stageViewWithTestWindow()
			v.displayContext = stageDisplay
			v.OnPickEntities = func([]*editor_stage_manager.StageEntity, matrix.Vec2, func(*editor_stage_manager.StageEntity)) {}
			p := &v.stagePicking
			p.Initialize(v)
			m := &v.host.Window.Mouse
			m.SetPosition(100, 150, 800, 600)
			if gesture == "outside" {
				m.SetPosition(850, 150, 800, 600)
			}
			m.SetDown(hid.MouseButtonRight)
			if gesture == "tap" {
				m.SetUp(hid.MouseButtonRight)
				if req := p.trackRightClick(); req == nil || req.point != (matrix.Vec2{100, 450}) {
					t.Fatal("expected menu at the tap position")
				}
				m.EndUpdate()
				if p.trackRightClick() != nil || p.right != nil {
					t.Fatal("tap left a pending menu")
				}
				return
			}
			if p.trackRightClick() != nil {
				t.Fatal("opened on press")
			}
			m.EndUpdate()
			switch gesture {
			case "move":
				m.SetPosition(115, 150, 800, 600)
			case "locked":
				m.SetMoveDelta(8, 9)
			case "wheel":
				m.ScrollY = 1
			case "camera":
				v.activeViewport++
			case "alt":
				v.host.Window.Keyboard.SetKeyDown(hid.KeyboardKeyLeftAlt)
			}
			p.trackRightClick()
			m.EndUpdate()
			m.SetPosition(100, 150, 800, 600)
			m.SetUp(hid.MouseButtonRight)
			req := p.trackRightClick()
			if (req != nil) != (gesture == "click") {
				t.Fatalf("unexpected menu request %v", req)
			}
			if req != nil && req.point != (matrix.Vec2{100, 450}) {
				t.Fatal(req.point)
			}
		})
	}
}
