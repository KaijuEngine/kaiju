package editor_stage_manager

import (
	"slices"
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/markers"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestPointPicks(t *testing.T) {
	m, es := surfaceStage(3)
	cam := cameras.NewStandardCamera(640, 480, 640, 480, matrix.Vec3{0, 0, 10})
	cam.SetLookAt(matrix.Vec3Zero())
	center := matrix.Vec2{320, 240}
	back, front, mid := es[0], es[1], es[2]
	front.Transform.SetPosition(matrix.Vec3{0, 0, 4})
	front.Transform.SetScale(matrix.Vec3{-2, 1, .5})
	mid.Transform.SetPosition(matrix.Vec3{0, 0, 2})
	m.RefitBVH(front)
	m.RefitBVH(mid)
	check := func(id uint32, sampled bool, want ...*StageEntity) {
		t.Helper()
		got := m.PointPicks(cam, center, id, sampled)
		if !slices.Equal(got, want) {
			ids := func(es []*StageEntity) []uint32 {
				var out []uint32
				for _, e := range es {
					out = append(out, e.PickID)
				}
				return out
			}
			t.Fatalf("got %v want %v", ids(got), ids(want))
		}
	}
	check(front.PickID, true, front, mid, back)
	check(0, false, front, mid, back)
	check(0, true)
	check(mid.PickID, true, mid, front, back)
	m.markers.byEntity = map[*StageEntity][]stageMarker{mid: {{kind: markers.Sound}}}
	extra := m.AddEntity("music", mid.Transform.Position())
	m.markers.byEntity[extra] = []stageMarker{{kind: markers.Music}}
	check(0, false, front, mid, extra, back)
	extra.Deactivate()
	m.SetEntityLocked(mid, true)
	check(0, false, front, back)
	// Overlap the bounding box but miss the triangular mesh.
	back.Transform.SetPosition(matrix.Vec3{-.9, -.9, 0})
	m.RefitBVH(back)
	check(0, false, front)
	unindexed := m.AddEntity("pending", matrix.Vec3Zero())
	unindexed.StageData.Mesh = front.StageData.Mesh
	check(0, false, front, unindexed)
	sprite := m.AddEntity("sprite", matrix.Vec3{20, 0, 0})
	m.SetSpritePick(sprite, rendering.Drawing{Mesh: front.StageData.Mesh, Transform: &mid.Transform})
	check(0, false, front, sprite, unindexed)
	m.SetSpritePick(sprite, rendering.Drawing{})
	check(0, false, front, unindexed)
}

func TestPointPicksOffCenter(t *testing.T) {
	m, es := surfaceStage(2)
	position := matrix.Vec3{0, 0, 10}
	for _, cam := range []cameras.Camera{
		cameras.NewStandardCamera(640, 480, 640, 480, position),
		cameras.NewStandardCameraOrthographic(12, 9, 640, 480, position),
	} {
		cam.SetLookAt(matrix.Vec3Zero())
		top := matrix.Vec2{420, 120}
		point := matrix.Vec2{420, 360}
		cursor := point
		if cam.IsOrthographic() {
			cursor = top
		}
		ray := cam.RayCast(cursor)
		for i, e := range es {
			e.Transform.SetPosition(ray.Point(matrix.Float(i + 3)))
			m.RefitBVH(e)
		}
		if got := m.PointPicks(cam, point, 0, false); !slices.Equal(got, es) {
			t.Fatalf("orthographic=%v, got %d off-center picks", cam.IsOrthographic(), len(got))
		}
		if got := m.PointPicks(cam, top, 0, false); len(got) != 0 {
			t.Fatal("mirrored pointer also hit geometry")
		}
	}
}
