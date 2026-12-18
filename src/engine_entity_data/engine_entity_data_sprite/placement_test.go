package engine_entity_data_sprite

import (
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func TestSpriteOrderingGroupsAndLocalOrigin(t *testing.T) {
	world := matrix.Mat4Identity()
	world.Scale(matrix.Vec3{1, 2, 1})
	world.SetTranslation(matrix.Vec3{0, 3, 0})
	a := SpriteRendererEntityData{LayerName: "Cast", SortingGroup: "Left", Order: -5, GroupOrder: 1, SortY: true, SortOrigin: matrix.Vec2{0, -2}}
	first := a.DrawOrder(world, "a")
	if first.Y != -1 {
		t.Fatal(first)
	}
	a.SortOrigin[1] = 0
	behind := a.DrawOrder(world, "b")
	a.Order = 50
	last := a.DrawOrder(world, "c")
	a.SortingGroup = "Right"
	a.Order = -10
	right := a.DrawOrder(world, "d")
	a.SortingGroup = ""
	a.Order = 2
	free := a.DrawOrder(world, "e")
	stack := []rendering.DrawOrder{behind, first, last, right, free}
	for i := 1; i < len(stack); i++ {
		if rendering.CompareDrawOrder(&stack[i-1], &stack[i]) >= 0 {
			t.Fatalf("order changed at %d, %+v", i, stack)
		}
	}
}

func TestSpriteViewPlacement(t *testing.T) {
	d := SpriteRendererEntityData{Parallax: matrix.Vec2{.5, 1}}
	camera := cameras.NewStandardCameraOrthographic(8, 4, 800, 400, matrix.Vec3{2, 1, 5})
	camera.SetPositionAndLookAt(matrix.Vec3{2, 1, 5}, matrix.Vec3{2, 1, 0})
	world := matrix.Mat4Identity()
	world.SetTranslation(matrix.Vec3{.137, .073, -2})
	q := visual2d.Quad{Size: matrix.Vec2{2, 1}}
	var shader shader_data_registry.ShaderDataOrderedSprite
	check := func(want matrix.Vec3) {
		t.Helper()
		got := d.placement(q, 10)(world, camera, &shader)
		if got.ExtractPosition().Subtract(want).Length() > .0001 {
			t.Fatal(got.ExtractPosition(), want)
		}
	}
	check(matrix.Vec3{1.137, .073, -2})
	d.PixelSnap = true
	check(matrix.Vec3{1.1, .1, -2})
	camera.SetViewportLayout(func(w, h float32) (float32, float32, cameras.Presentation) {
		return w / 100, h / 100, cameras.Presentation{SpritePPU: 4}
	})
	d.PixelSnap = false
	check(matrix.Vec3{1.25, 0, -2})
	d.CameraRelative = true
	check(matrix.Vec3{2.25, 1, -2})
	d.RepeatX = true
	first := d.placement(q, 10)(world, camera, &shader)
	if shader.Repeat[0] < 5 || shader.Repeat[1] != 1 || first.ExtractScale()[0] != shader.Repeat[0] {
		t.Fatal(first, shader.Repeat)
	}
	if world.ExtractPosition() != (matrix.Vec3{.137, .073, -2}) {
		t.Fatal("mutated simulation")
	}
	n := shader.Repeat[0]
	camera.ViewportChanged(2000, 400)
	d.placement(q, 10)(world, camera, &shader)
	if shader.Repeat[0] <= n {
		t.Fatal("resize did not extend repeats")
	}
}
