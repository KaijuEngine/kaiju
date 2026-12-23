//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"path/filepath"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_overlay/sprite_editor"
	"kaijuengine.com/editor/editor_workspace/settings_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["sprite-ppu"] = testSpritePPU }

// Use the Settings and Sprite Editor controls, then measure a moving sprite in
// the rendered output. All content and settings belong to a temporary project.
func testSpritePPU(host *engine.Host) {
	ed, err := newWorkspaceTestEditorWithStageView(host)
	if err != nil {
		panic(err)
	}
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	ed.actions = editor_action.NewService()
	fs := ed.ProjectFileSystem()
	for _, path := range []string{"Content", "database/stock", "src"} {
		must(fs.MkdirAll(path, 0755))
	}
	ed.project.Settings.Name = "Sprite PPU"
	ed.project.Settings.PixelsPerUnit = 100
	ed.project.Settings.VirtualizedGeometry = host.MeshCache().GeometrySettings().Normalized()
	must(ed.project.Settings.Save(fs))
	sheet, _ := makeTestSpriteSheetPNG()
	must(fs.WriteFile("Content/grid.png", sheet, 0644))
	must(ed.Cache().Build(fs))
	cc, err := ed.Cache().Resolve("grid.png")
	must(err)
	db := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = fs
	db.SetProjectContentIndex(ed.Cache().List())
	must(ed.contentPreview.Initialize(ed))
	settings := new(settings_workspace.SettingsWorkspace)
	must(settings.Initialize(ed))
	settings.Open()
	control := func(doc *document.Document, id string) *ui.UI {
		el, ok := doc.GetElementById(id)
		if !ok || !el.UI.IsActive() {
			panic("missing control " + id)
		}
		return el.UI
	}
	var modal *document.Document
	markup.InspectDocument = func(path string, doc *document.Document) {
		if filepath.Base(path) == "sprite_editor.go.html" {
			modal = doc
		}
	}
	open := func() {
		cc, err := ed.Cache().Resolve("grid.png")
		must(err)
		_, err = sprite_editor.Show(host, sprite_editor.Config{TextureName: "grid.png", TextureData: sheet, InitialMeta: cc.Config.Texture,
			OnSave: func(m *textures.TextureMeta) {
				must(ed.Cache().SetTextureMeta(fs, cc.Id(), m))
				db.SetProjectContentIndex(ed.Cache().List())
			}})
		must(err)
	}
	host.RunAfterFrames(6, func() { control(settings.Doc, "PixelsPerUnit").ToInput().SetText("32") })
	host.RunAfterFrames(10, func() {
		settings.Close()
		if host.PixelsPerUnit() != 32 {
			panic("project scale did not reach host")
		}
		open()
	})
	for i, want := range []string{"32", "64", "32"} {
		frame := 16 + i*10
		host.RunAfterFrames(frame, func() {
			input := control(modal, "ppuInput").ToInput()
			if input.Text() != want {
				panic(fmt.Sprintf("reopened at %s PPU, expected %s", input.Text(), want))
			}
			switch i {
			case 0:
				input.SetText("64")
			case 1:
				control(modal, "ppuSource").ExecuteEvent(ui.EventTypeClick)
			}
		})
		host.RunAfterFrames(frame+3, func() { control(modal, "saveSprite").ExecuteEvent(ui.EventTypeClick) })
		host.RunAfterFrames(frame+5, func() {
			if i < 2 {
				open()
				return
			}
			markup.InspectDocument = nil
			var s sprite.Sprite
			must(s.InitAuto(0, 0, host, cc.Id(), "", matrix.ColorRed()))
			if s.Entity.Transform.Scale() != matrix.NewVec3(6, 3, 1) {
				panic("automatic Go sprite sizing")
			}
			s.SetSize(1, 1)
			if s.Entity.Transform.Scale() != matrix.Vec3One() {
				panic("explicit size override")
			}
			host.DestroyEntity(&s.Entity)
			testPixelMotion(host, ed.cleanup)
		})
	}
}

func testPixelMotion(host *engine.Host, cleanup func()) {
	w, h := host.Window.GameWidth(), host.Window.GameHeight()
	c := camera.NewCameraDataBinding()
	c.Type, c.PixelPerfect, c.IsMainCamera = camera.CameraTypeOrthographic, true, true
	c.ReferenceWidth, c.ReferenceHeight = w/8*2, h/8*2
	e := host.NewEntity()
	e.Transform.SetPosition(matrix.NewVec3(0, 0, 5))
	c.Init(e, host)
	var s sprite.Sprite
	s.Init(0, 0, 1, 1, host, assets.TextureSquare, matrix.ColorRed())
	var origin int
	var next func(int)
	next = func(i int) {
		if i == 10 {
			cleanup()
			os.Exit(0)
		}
		if i == 5 {
			c.PixelSnapping = "screen"
			screen := host.NewEntity()
			screen.Transform.SetPosition(e.Transform.Position())
			c.Init(screen, host)
		}
		x := matrix.Float(i%5) / 128
		s.SetPosition(x, 0)
		host.RunAfterFrames(8, func() {
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			left, count := -1, 0
			for col := range img.Rect.Dx() {
				p := img.RGBAAt(col, img.Rect.Dy()/2)
				if p.R > 180 && p.G < 32 && p.B < 32 {
					if left < 0 {
						left = col
					}
					count++
				}
			}
			if i == 0 {
				origin = left
			}
			want := []int{0, 0, 4, 4, 4, 0, 1, 2, 3, 4}[i]
			fmt.Printf("%s step %d: offset %d width %d\n", c.PixelSnapping, i%5, left-origin, count)
			if count != 128 || left-origin != want || s.Position().X() != x {
				panic("pixel motion mismatch")
			}
			next(i + 1)
		})
	}
	next(0)
}
