package editor_stage_manager

import (
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/markers"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// CPU pointer tests can run without a device. The GPU handles are nil.
func newMarkerTestScene() (*StageManager, *StageEntity, *StageEntity) {
	m := &StageManager{}
	m.Initialize(nil, nil, nil)
	a, b := &StageEntity{}, &StageEntity{}
	a.Init(nil)
	b.Init(nil)
	m.AssignPickID(a)
	m.AssignPickID(b)
	a.Transform.SetPosition(matrix.Vec3{0, 0, -5})
	b.Transform.SetPosition(matrix.Vec3{0, 0, -15})
	m.markers.byEntity = map[*StageEntity][]stageMarker{
		a: {{kind: markers.Light}},
		b: {{kind: markers.Camera}},
	}
	return m, a, b
}

func TestAudioMarkerStack(t *testing.T) {
	m, a, b := newMarkerTestScene()
	cam := cameras.NewStandardCamera(640, 480, 640, 480, matrix.Vec3Zero())
	a.SetName("Sound")
	b.SetName("Music")
	m.markers.byEntity[a] = []stageMarker{{kind: markers.Sound}}
	m.markers.byEntity[b] = []stageMarker{{kind: markers.Music}}
	center := matrix.Vec2{320, 240}
	if m.MarkerAtPoint(cam, center) != a || len(m.AudioMarkerStack(a)) != 1 {
		t.Fatal("a distant source should not be in the same group")
	}
	b.Transform.SetPosition(a.Transform.Position())
	stack := m.AudioMarkerStack(a)
	if len(stack) != 2 || stack[0] != b || stack[1] != a {
		t.Fatal("expected both coincident sources in alphabetical order")
	}
	m.SetEntityLocked(a, true)
	if m.MarkerAtPoint(cam, center) != b || len(m.AudioMarkerStack(b)) != 1 {
		t.Fatal("locked source intercepted audio selection")
	}
	m.SetEntityLocked(a, false)
	a.Deactivate()
	if len(m.AudioMarkerStack(b)) != 1 {
		t.Fatal("inactive source in picker")
	}
	a.Activate()
	d := rendering.DefaultViewportDisplay()
	d.Markers.Audio = false
	m.SetMarkerDisplay(d)
	if m.MarkerAtPoint(cam, center) != nil || len(m.AudioMarkerStack(a)) != 0 {
		t.Fatal("disabled audio markers still pickable")
	}
}

func TestMarkerHoverUsesVisibleKindsAndWorldAnchor(t *testing.T) {
	m, a, b := newMarkerTestScene()
	cam := cameras.NewStandardCamera(640, 480, 640, 480, matrix.Vec3Zero())
	center := matrix.Vec2{320, 240}
	if m.MarkerAtPoint(cam, center) != a {
		t.Fatal("expected nearest icon")
	}
	a.Transform.SetScale(matrix.Vec3{100, 100, 100})
	if m.MarkerAtPoint(cam, center.Add(matrix.Vec2{11, 11})) != nil {
		t.Fatal("transparent corners should pass through")
	}
	ring := center.Add(matrix.Vec2{13, 0})
	if m.MarkerAtPoint(cam, ring) != nil {
		t.Fatal("empty edge should pass through before selection")
	}
	m.SelectEntity(a)
	if m.MarkerAtPoint(cam, ring) != a {
		t.Fatal("selected marker ring should have coverage")
	}
	m.ClearSelection()
	d := rendering.DefaultViewportDisplay()
	d.Markers.Lights = false
	m.SetMarkerDisplay(d)
	if m.MarkerAtPoint(cam, center) != b {
		t.Fatal("hidden light should not obscure the camera")
	}
	d.Helpers = false
	m.SetMarkerDisplay(d)
	if m.MarkerAtPoint(cam, center) != nil {
		t.Fatal("helper-free view should ignore icons")
	}
	m.SetMarkerDisplay(rendering.DefaultViewportDisplay())
	m.SetEntityLocked(a, true)
	if markerPickID(a) != 0 || m.MarkerAtPoint(cam, center) != b {
		t.Fatal("locked entities should be ignored")
	}
	m.SetEntityLocked(a, false)
	if markerPickID(a) == 0 {
		t.Fatal("unlock should restore the original pick ID")
	}
	a.Deactivate()
	b.Transform.SetPosition(matrix.Vec3{0, 0, 2})
	if m.MarkerAtPoint(cam, center) != nil {
		t.Fatal("inactive and behind-camera icons should be ignored")
	}
	a.Activate()
	parent := &StageEntity{}
	parent.Init(nil)
	a.SetParent(&parent.Entity)
	parent.Transform.SetPosition(matrix.Vec3{1, 1, 0})
	pos, ok := matrix.Mat4ToScreenSpace(matrix.Vec3{1, 1, -5}, cam.View(), cam.Projection(), cam.Viewport())
	if !ok || m.MarkerAtPoint(cam, pos.AsVec2()) != a || m.MarkerAtPoint(cam, center) != nil {
		t.Fatal("icon should follow the parent")
	}
}

func TestMarkerHoverOcclusion(t *testing.T) {
	m, a, _ := newMarkerTestScene()
	center := matrix.Vec2{320, 240}
	wall := newSelectionBoundsTestEntity(matrix.Vec3{0, 0, -2}, geometry.AABB{Extent: matrix.Vec3One()})
	wall.StageData.Bvh.Refit()
	m.AddBVH(wall)
	for _, cam := range []cameras.Camera{
		cameras.NewStandardCamera(640, 480, 640, 480, matrix.Vec3Zero()),
		cameras.NewStandardCameraOrthographic(8, 6, 640, 480, matrix.Vec3Zero()),
	} {
		for _, mode := range []string{"visible", "ghost", "occluded"} {
			d := rendering.DefaultViewportDisplay()
			d.Markers.Occlusion = mode
			m.SetMarkerDisplay(d)
			want := a
			if mode == "occluded" {
				want = nil
			}
			if m.MarkerAtPoint(cam, center) != want {
				t.Fatalf("unexpected hover behind a wall in %s mode, orthographic %t", mode, cam.IsOrthographic())
			}
		}
	}
}

func TestDetachMarkerPreservesMeshAndOtherBindings(t *testing.T) {
	m, a, _ := newMarkerTestScene()
	mesh := &geometry.BVH{}
	a.StageData.Bvh = mesh
	m.markers.byEntity[a] = append(m.markers.byEntity[a], stageMarker{kind: markers.Effect})
	m.HoverMarker(a)
	m.DetachMarker(a, markers.Light)
	if len(m.markers.byEntity[a]) != 1 || m.markers.byEntity[a][0].kind != markers.Effect {
		t.Fatal("detaching a light removed the effect marker")
	}
	m.DetachMarker(a, markers.Effect)
	if m.markers.byEntity[a] != nil || m.markers.hovered != nil || a.StageData.Bvh != mesh {
		t.Fatal("marker state leaked or replaced the mesh BVH")
	}
}

func BenchmarkMarkerHover4096(b *testing.B) {
	m, _, _ := newMarkerTestScene()
	cam := cameras.NewStandardCamera(1920, 1080, 1920, 1080, matrix.Vec3Zero())
	for i := 0; i < 4094; i++ {
		e := &StageEntity{}
		e.Init(nil)
		m.AssignPickID(e)
		e.Transform.SetPosition(matrix.Vec3{matrix.Float(i%64 - 32), matrix.Float(i/64 - 32), -50})
		m.markers.byEntity[e] = []stageMarker{{kind: markers.Light}}
	}
	b.ReportAllocs()
	for b.Loop() {
		m.MarkerAtPoint(cam, matrix.Vec2{960, 540})
	}
}
