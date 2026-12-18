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
	"strings"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() { tests["artwork-studio"] = testArtworkStudio }

func testArtworkStudio(host *engine.Host) {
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
			must(fmt.Errorf("artwork-studio: %s", msg))
		}
	}
	fs := ed.ProjectFileSystem()
	const dest = "Content/Evening.sprite"
	writeImage := func(name string, img *image.NRGBA) {
		var b bytes.Buffer
		must(png.Encode(&b, img))
		must(fs.WriteFile("Content/"+name+".png", b.Bytes(), 0644))
	}
	sky := image.NewNRGBA(image.Rect(0, 0, 96, 72))
	for y := range 72 {
		for x := range 96 {
			c := color.NRGBA{byte(53 + 3*y), byte(46 + 2*y), byte(112 + y), 255}
			if y >= 27+absArtwork(x-59)/2 || y >= 34+absArtwork(x-25)/2 {
				c = color.NRGBA{88, 69, 134, 255}
			}
			if y >= 52+absArtwork(x-52)/5 {
				c = color.NRGBA{86, 129, 175, 255}
			}
			if y >= 43+x/3 || y >= 38+(96-x)/2 {
				c = color.NRGBA{32, 46, 85, 255}
			}
			sky.SetNRGBA(x, y, c)
		}
	}
	writeImage("Twilight", sky)
	moon := image.NewNRGBA(sky.Bounds())
	paintMoon := func(c color.NRGBA) {
		for y := range 72 {
			for x := range 96 {
				if (x-35)*(x-35)+(y-20)*(y-20) <= 81 {
					moon.SetNRGBA(x, y, c)
				}
			}
		}
		for _, p := range []image.Point{{12, 11}, {25, 31}, {59, 19}, {72, 8}, {80, 29}} {
			draw.Draw(moon, image.Rect(p.X-1, p.Y, p.X+2, p.Y+1), image.NewUniform(c), image.Point{}, draw.Src)
			draw.Draw(moon, image.Rect(p.X, p.Y-1, p.X+1, p.Y+2), image.NewUniform(c), image.Point{}, draw.Src)
		}
		writeImage("Moon", moon)
	}
	paintMoon(color.NRGBA{255, 149, 72, 255})
	must(ed.Cache().Build(fs))
	el := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		check(ok, "missing "+id)
		return e
	}
	click := func(id string) {
		e := el(id)
		check(e.UI.IsActive(), "inactive "+id)
		e.UI.ExecuteEvent(ui.EventTypeClick)
	}
	field := func(id string) string { return el(id).UI.ToInput().Text() }
	set := func(id, value string) { el(id).UI.ToInput().SetTextWithoutEvent(value) }
	submit := func(id, value string) { set(id, value); el(id).UI.ExecuteEvent(ui.EventTypeSubmit) }
	open := func(name string) {
		cc, err := ed.Cache().Resolve(name)
		must(err)
		result := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorOpenRelatedAsset, Params: map[string]string{"asset": cc.Id(), "workspace": "sprite"}})
		check(result.OK, result.Message)
	}
	back := func() {
		r := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorReturnFromAsset})
		check(r.OK, r.Message)
	}
	read := func() visual2d.SpriteDocument {
		cc, err := ed.Cache().Resolve(dest)
		must(err)
		raw, err := fs.ReadFile(dest)
		must(err)
		d, err := visual2d.DecodeSprite(raw, cc.Id())
		must(err)
		return d
	}
	var layerID, variationID string
	host.RunAfterFrames(3, func() {
		open("Content/Twilight.png")
		click("save")
		click("importArt")
		set("artworkSource", "Twilight.png, Moon.png")
		set("artworkPath", dest)
		click("artworkPreview")
		check(!fs.FileExists(dest) && strings.Contains(el("artworkChanges").InnerLabel().Text(), "Moon"), "read-only preview missing layer")
	})
	host.RunAfterFrames(8, func() {
		click("artworkApply")
		d := read()
		check(len(d.Layers) == 2 && d.Artwork != nil, "import did not persist both layers")
		layerID = d.Layers[1].ID
		click("layers")
		click("nextLayer")
		check(field("layerX") == "48" && field("layerName") == "Moon", "wrong layer")
		submit("layerX", "42")
		click("undo")
		check(field("layerX") == "48", "offset undo")
		click("redo")
		check(field("layerX") == "42", "offset redo")
		set("varName", "Dusk")
		click("saveVar")
		click("layerVisible")
		submit("varName", "Moonrise")
		click("undo")
		check(field("varName") == "Dusk", "variation undo")
		click("redo")
		check(field("varName") == "Moonrise", "variation redo")
		click("save")
		d = read()
		check(len(d.Variations) == 1 && len(d.Variations[0].Layers) == 1, "variation visibility was not saved")
		variationID = d.Variations[0].ID
		back()
	})
	host.RunAfterFrames(13, func() {
		open(dest)
		click("layers")
		click("nextLayer")
		click("nextVar")
		check(field("layerX") == "42" && field("varName") == "Moonrise", "saved controls did not reopen")
		click("importArt")
		paintMoon(color.NRGBA{255, 225, 130, 255})
		click("artworkPreview")
		changes := el("artworkChanges").InnerLabel().Text()
		check(strings.Contains(changes, "Moon") && strings.Contains(changes, "offset"), "missing update or manual override in "+changes)
	})
	host.RunAfterFrames(19, func() {
		capture, err := captureScreenshotImage(host)
		must(err)
		must(os.MkdirAll(".cache", 0755))
		must(writeScreenshotImage(capture, ".cache/artwork-preview.png"))
		click("artworkApply")
		d := read()
		check(d.Layers[1].ID == layerID && d.Layers[1].Offset[0] == 42 && d.Variations[0].ID == variationID && len(d.Variations[0].Layers) == 1, "reimport lost manual edits")
		click("layers")
		click("nextLayer")
		click("nextVar")
		submit("layerX", "48")
		submit("varName", "Dusk")
		click("layerVisible")
		click("save")
		back()
	})
	host.RunAfterFrames(24, func() {
		open(dest)
		click("layers")
		click("nextLayer")
		click("nextVar")
		check(field("layerX") == "48" && field("varName") == "Dusk", "restored controls did not reopen")
		d := read()
		check(d.Variations[0].ID == variationID && len(d.Variations[0].Layers) == 2, "restored variation visibility")
	})
	host.RunAfterFrames(32, func() {
		capture, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(capture, ".cache/artwork-studio.png"))
		bounds := elementBoundsRectangle(host, capture.Bounds(), el("canvas").UI)
		gold, blue := 0, 0
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				c := capture.RGBAAt(x, y)
				if c.R > 240 && c.G > 210 && c.B < 155 {
					gold++
				}
				if c.B > 150 && c.R < 100 {
					blue++
				}
			}
		}
		check(gold > 100 && blue > 100, fmt.Sprintf("missing composited sky or updated moon, %d gold and %d blue pixels", gold, blue))
		back()
		cleanup()
		fmt.Println("artwork-studio passed. Imported two layers, previewed source changes, retained overrides, restored visibility, offset and variation name across undo, redo, save and reopen.")
		os.Exit(0)
	})
}

func absArtwork(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
