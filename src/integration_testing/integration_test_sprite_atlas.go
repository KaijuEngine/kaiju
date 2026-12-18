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

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/engine"
	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

func init() { tests["sprite-atlas"] = testSpriteAtlas }

func testSpriteAtlas(host *engine.Host) {
	root := automationEditorFixture()
	ed, w, closeEditor, err := editor.IntegrationSpriteEditor(host, root)
	if err != nil {
		panic(err)
	}
	cleanup := func() { closeEditor(); _ = os.RemoveAll(root) }
	must := func(err error) {
		if err != nil {
			cleanup()
			panic(err)
		}
	}
	check := func(ok bool, msg string) {
		if !ok {
			must(fmt.Errorf("sprite-atlas: %s", msg))
		}
	}
	fs := ed.ProjectFileSystem()
	must(fs.MkdirAll("Content", 0755))
	img := image.NewNRGBA(image.Rect(0, 0, 48, 24))
	for i, c := range []color.NRGBA{{220, 58, 55, 255}, {24, 140, 211, 255}} {
		draw.Draw(img, image.Rect(i*24, 0, (i+1)*24, 24), image.NewUniform(c), image.Point{}, draw.Src)
	}
	var b bytes.Buffer
	must(png.Encode(&b, img))
	must(fs.WriteFile("Content/Pair.png", b.Bytes(), 0644))
	must(ed.Cache().Build(fs))
	e, err := authoring.NewSprite(fs, ed.Cache(), "Content/Pair.png", "Content/Pair.sprite")
	must(err)
	d := e.Document()
	d.Regions = nil
	for i, name := range []string{"red", "blue"} {
		d.Regions = append(d.Regions, v.Region{ID: name, Name: name, Frame: v.Frame{Size: matrix.Vec2i{24, 24}, Source: matrix.Vec4i{int32(i * 24), 0, 24, 24}, Pivot: matrix.Vec2{12, 12}}, Borders: &v.Borders{Insets: [4]matrix.Float{2, 2, 2, 2}, Fill: true}})
	}
	must(e.Edit(d))
	must(e.Save())
	size := 64
	const dest = "Content/Packed.atlas"
	p, err := authoring.PreviewAtlas(fs, ed.Cache(), authoring.AtlasRequest{Path: dest, PageSize: &size, Inputs: []string{e.Path()}})
	must(err)
	must(p.ApplyTo(fs, ed.Cache()))
	ed.Events().OnContentAdded.Execute(p.Added)
	key := p.Definition.Inputs[1].Baseline.ID
	el := func(id string) *document.Element { e, ok := w.Doc.GetElementById(id); check(ok, id); return e }
	back := func() {
		r := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorReturnFromAsset})
		check(r.OK, r.Message)
	}
	open := func(want string) {
		r := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorOpenRelatedAsset, Params: map[string]string{"asset": p.Definition.Sprite, "region": key, "workspace": "sprite"}})
		check(r.OK, r.Message)
		got := el("pivotX").UI.ToInput().Text()
		check(got == want, "reopened pivot "+got+" expected "+want)
	}
	save := func(value string) {
		el("pivotX").UI.ToInput().SetTextWithoutEvent(value)
		el("pivotX").UI.ExecuteEvent(ui.EventTypeSubmit)
		check(w.EditingSprite(p.Definition.Sprite), "pivot edit not dirty")
		el("save").UI.ExecuteEvent(ui.EventTypeClick)
		check(!w.EditingSprite(p.Definition.Sprite), "sprite did not save")
	}
	host.RunAfterFrames(3, func() { open("12"); save("7") })
	host.RunAfterFrames(6, back)
	host.RunAfterFrames(9, func() {
		n := 3
		next, err := authoring.PreviewAtlas(fs, ed.Cache(), authoring.AtlasRequest{Path: dest, Padding: &n})
		must(err)
		check(next.Moved > 0 && next.Definition.Inputs[1].Baseline.ID == key, "missing placement change")
		must(next.ApplyTo(fs, ed.Cache()))
		open("7")
		save("12")
	})
	host.RunAfterFrames(12, back)
	host.RunAfterFrames(15, func() { open("12") })
	host.RunAfterFrames(21, func() {
		capture, err := captureScreenshotImage(host)
		must(err)
		area := elementBoundsRectangle(host, capture.Bounds(), el("canvas").UI)
		red, blue := 0, 0
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				c := capture.RGBAAt(x, y)
				if c.R > 150 && c.B < 90 {
					red++
				}
				if c.B > 150 && c.R < 90 {
					blue++
				}
			}
		}
		check(red > 100 && blue > 100, fmt.Sprintf("missing atlas pixels %d / %d", red, blue))
		m, err := authoring.OpenSprite(fs, ed.Cache(), p.Definition.Sprite)
		must(err)
		region, ok := m.Document().Region(key)
		check(ok && region.Borders != nil && region.Borders.Insets[0] == 2, "border lost")
		must(os.MkdirAll(".cache", 0755))
		must(writeScreenshotImage(capture, ".cache/sprite-atlas.png"))
		back()
		cleanup()
		fmt.Println("sprite-atlas passed: Studio pivot 12 -> 7 -> repack -> 12, both colors, stable region and border")
		os.Exit(0)
	})
}
