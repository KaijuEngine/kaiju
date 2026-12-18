//go:build editor && debug

package integration_testing

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine_entity_data/content_id"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/engine_entity_data/engine_entity_data_tilemap/testdata"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gpu_types"
)

func init() { tests["tilemap-runtime"] = integrationTilemapRuntime }

// Exercise live GPU submissions, dirty chunk identity, culling, and ordering
// between two different chunks and an independently ordered sprite.
func integrationTilemapRuntime(h *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	check := func(ok bool, detail any) {
		if !ok {
			panic(fmt.Sprint("tilemap runtime: ", detail))
		}
	}
	ed, err := newWorkspaceTestEditor(h)
	must(err)
	fs, cache := ed.ProjectFileSystem(), ed.Cache()
	must(fs.MkdirAll("Content", 0755))
	atlas := image.NewNRGBA(image.Rect(0, 0, 48, 16))
	for i, c := range []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}} {
		draw.Draw(atlas, image.Rect(i*16, 0, (i+1)*16, 16), image.NewUniform(c), image.Point{}, draw.Src)
	}
	var buf bytes.Buffer
	must(png.Encode(&buf, atlas))
	must(fs.WriteFile("Content/Tiles.png", buf.Bytes(), 0644))
	must(cache.Build(fs))
	src, err := authoring.NewSprite(fs, cache, "Content/Tiles.png", "Content/Tiles.sprite")
	must(err)
	doc := src.Document()
	doc.PixelsPerUnit = 16
	doc.Regions = nil
	for i, id := range []string{"red", "green", "blue"} {
		f := visual2d.Frame{Source: matrix.Vec4i{int32(16 * i), 0, 16, 16}, Size: matrix.Vec2i{16, 16}, Pivot: matrix.Vec2{8, 8}}
		doc.Regions = append(doc.Regions, visual2d.Region{ID: id, Name: id, Frame: f})
		doc.Tiles = append(doc.Tiles, visual2d.Tile{ID: "t" + id, Name: id, Region: id, Pivot: f.Pivot, Collision: "solid"})
	}
	must(src.Edit(doc))
	must(src.Save())
	db := h.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = fs
	db.SetProjectContentIndex(cache.List())

	parent, e, front := h.NewEntity(), h.NewEntity(), h.NewEntity()
	check(h.SetEntityId(e, "tiles"), "layer ID")
	e.SetParent(parent)
	g := grid.GridEntityData{CellSize: matrix.Vec2{1, 1}, Origin: matrix.Vec2{0, -.5}}
	g.Init(parent, h)
	d := grid.LayerEntityData{Tileset: content_id.Sprite(doc.ContentID), Visible: true, Cells: `[{"x":-1,"y":0,"tile":"tred"},{"x":0,"y":0,"tile":"tgreen"},{"x":1,"y":0,"tile":"tred"},{"x":128,"y":0,"tile":"tgreen"}]`}
	d.Init(e, h)
	// Reuse the same sheet for a separately painted hidden collision map.
	walls := h.NewEntity()
	check(h.SetEntityId(walls, "walls"), "wall ID")
	walls.SetParent(parent)
	grid.TileColliderEntityData{Layer: 1, Mask: ^uint32(0), CollisionOnly: true}.Init(walls, h)
	d.Init(walls, h)
	wallLayer := grid.LayerFor(walls)
	check(wallLayer != nil && len(wallLayer.Drawings()) == 0 && !wallLayer.Visible(), "collision layer created artwork")
	world := h.Physics2D()
	inside := func(x matrix.Float) bool { return len(world.Point(matrix.Vec2{x, 0}, 1)) == 1 }
	check(inside(-.5) && inside(128.5) && !inside(2.5), "missing wall collider")
	must(wallLayer.Erase(tilemap.Coord{X: -1}))
	check(!inside(-.5) && inside(.5) && grid.ColliderFor(walls).Stats().Edges == 8, "collision edit")
	parent.Transform.SetPosition(matrix.Vec3{3, 0, 0})
	world.Step(1.0 / 60)
	check(inside(3.5) && !inside(.5), "moving parent")
	parent.Deactivate()
	check(!inside(3.5), "inactive layer collides")
	parent.Activate()
	check(inside(3.5), "reactivated collision missing")
	wallLayer.Close()
	check(world.Body("walls") == nil, "dangling collider")
	parent.Transform.SetPosition(matrix.Vec3{})
	l := grid.LayerFor(e)
	check(l != nil && len(l.Drawings()) == 3, "expected three batches for four tiles")
	front.Transform.SetPosition(matrix.Vec3{.5, 0, 0})
	sprite.SpriteRendererEntityData{Sprite: d.Tileset, Region: "blue", Tint: matrix.ColorWhite(), Opacity: 1, Parallax: matrix.Vec2{1, 1}, Order: 1}.Init(front, h)
	cam := cameras.NewStandardCameraOrthographic(4, 2, 160, 80, matrix.Vec3{0, 0, 5})
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 5}, matrix.Vec3{})
	for i, draw := range l.Drawings() {
		box := draw.Mesh.Bounds().Transform(e.Transform.WorldMatrix())
		check(box.IntersectsFrustum(cam.Frustum()) == (i < 2), box)
	}
	target, err := h.RenderTargets.Create(rendering.RenderTargetOptions{Name: "tilemap-runtime", Width: 160, Height: 80, Depth: true, ColorFormat: gpu_types.FormatR8g8b8a8Unorm})
	must(err)
	_, err = h.RenderViews.Create(rendering.RenderViewOptions{Name: target.Name(), Target: target, Camera: cam, LayerMask: rendering.RenderLayerWorld, Clear: true})
	must(err)
	var verify func(int)
	verify = func(step int) {
		pixels := captureTemporalPane(h, target)
		pixel := func(x, y, want int) {
			c := pixels.RGBAAt(x, y)
			rgb := [3]int{int(c.R), int(c.G), int(c.B)}
			check(rgb[want] > max(rgb[(want+1)%3], rgb[(want+2)%3])+60, fmt.Sprintf("step %d, (%d,%d), want %d, got %v", step, x, y, want, c))
		}
		switch step {
		case 0:
			pixel(60, 40, 0)
			pixel(100, 40, 2)
			pixel(140, 40, 0)
			before := l.Drawings()
			must(l.SetCell(tilemap.Cell{X: -1, Tile: "tgreen"}))
			after := l.Drawings()
			for i := range before {
				check((before[i].Mesh == after[i].Mesh) == (i != 0), "wrong dirty chunks")
			}
			check(l.SetCell(tilemap.Cell{X: -1, Tile: "missing"}) != nil, "unknown tile accepted")
			d = l.Settings()
			d.Order = 2
			must(l.Refresh(g, d))
		case 1:
			pixel(60, 40, 1)
			pixel(100, 40, 1)
			must(l.Erase(tilemap.Coord{X: -1}))
			check(len(l.Drawings()) == 2, "empty chunk retained")
			parent.Transform.SetPosition(matrix.Vec3{-1, 0, 0})
		case 2:
			pixel(60, 40, 1)
			pixel(100, 40, 0)
			parent.Deactivate()
		case 3:
			pixel(100, 40, 2)
			parent.Activate()
			parent.Transform.SetPosition(matrix.Vec3{})
			g.CellSize, g.Origin = matrix.Vec2{.5, .5}, matrix.Vec2{-16, -1}
			d.Cells = `[{"x":32,"y":1,"tile":"tgreen"},{"x":31,"y":2,"tile":"tred"}]`
			must(l.Refresh(g, d))
		case 4:
			// The higher row on the left draws last in the center overlap.
			pixel(80, 40, 0)
			pixel(100, 50, 1)
			d.Visible = false
			must(l.Refresh(g, d))
		case 5:
			pixel(100, 40, 2)
		default:
			// Overlap cells (-1,0) and (0,0) across a chunk boundary.
			// Only the diamond layout puts the negative column in front.
			want := 1
			if g.Projection == "diamond" {
				want = 0
			}
			pixel(80, 40, want)
		}
		if step >= 5 && step-4 < len(testdata.Projections) {
			tc := testdata.Projections[step-4]
			g.Projection, g.Orientation = tc.Projection, tc.Orientation
			g.Origin = matrix.Vec2{-.25, -.25}
			g.Origin = g.Origin.Subtract(g.Center(tilemap.Coord{X: -1}).Scale(.5))
			d.Visible = true
			d.Cells = `[{"x":-1,"y":0,"tile":"tred"},{"x":0,"y":0,"tile":"tgreen"},{"x":96,"y":0,"tile":"tred"}]`
			must(l.Refresh(g, d))
			inView := 0
			for _, draw := range l.Drawings() {
				box := draw.Mesh.Bounds().Transform(e.Transform.WorldMatrix())
				if box.IntersectsFrustum(cam.Frustum()) {
					inView++
				}
			}
			check(len(l.Drawings()) == 3 && inView == 2, tc)
		} else if step >= 5 {
			ed.cleanup()
			fmt.Println("tilemap-runtime passed")
			os.Exit(0)
		}
		h.RunAfterFrames(4, func() { verify(step + 1) })
	}
	h.RunAfterFrames(5, func() { verify(0) })
}
