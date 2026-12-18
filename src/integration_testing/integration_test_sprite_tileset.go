//go:build editor && debug

package integration_testing

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"kaijuengine.com/editor/authoring"
	"os"
	"strings"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() {
	tests["sprite-tileset"] = func(h *engine.Host) { testSpriteTileset(h, false) }
	tests["sprite-terrain"] = func(h *engine.Host) { testSpriteTileset(h, true) }
}

func testSpriteTileset(host *engine.Host, terrain bool) {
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
			must(fmt.Errorf("sprite-tileset: %s", msg))
		}
	}
	fs := ed.ProjectFileSystem()
	const dest = "Content/Terrain.sprite"
	writeImage := func(name string, img *image.NRGBA) {
		var b bytes.Buffer
		must(png.Encode(&b, img))
		must(fs.WriteFile("Content/"+name+".png", b.Bytes(), 0644))
	}

	// Eight tiles with distinct seams and a directional highlight on top.
	sheet := image.NewNRGBA(image.Rect(0, 0, 8*32, 32))
	for i, c := range []color.NRGBA{
		{81, 162, 112, 255}, {231, 152, 64, 255}, {59, 143, 201, 255}, {141, 107, 194, 255},
		{207, 89, 98, 255}, {147, 171, 184, 255}, {189, 126, 85, 255}, {66, 176, 171, 255},
	} {
		paint := func(x, y, w, h int, c color.NRGBA) {
			r := image.Rect(i*32+x, y, i*32+x+w, y+h)
			draw.Draw(sheet, r, image.NewUniform(c), image.Point{}, draw.Src)
		}
		dark := color.NRGBA{c.R / 2, c.G / 2, c.B / 2, 255}
		light := color.NRGBA{c.R + 21, c.G + 39, c.B + 32, 255}
		paint(0, 0, 32, 32, dark)
		for row := range 4 {
			split := 4 + (row+i)%2*8
			for _, start := range []int{0, split, split + 16} {
				width := min(16, 32-start) - 1
				if start == 0 {
					width = split - 1
				}
				paint(start, row*8, width, 7, c)
				paint(start, row*8, width, 1, light)
				paint(start, row*8+5, width, 2, dark)
			}
		}
		paint(0, 0, 32, 6, c)
		paint(0, 0, 32, 2, light)
		for j := 0; j < 5; j++ {
			paint(2+j*6, 4, 3, 3+(i+j)%4, c)
			paint(2+j*6, 2, 2, 1, light)
		}
	}
	writeImage("Terrain", sheet)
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
	open := func(name, key string) {
		cc, err := ed.Cache().Resolve(name)
		must(err)
		result := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorOpenRelatedAsset, Params: map[string]string{"asset": cc.Id(), "workspace": "sprite", "region": key}})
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

	var selected string
	if terrain {
		label := func(id string) string { return el(id).InnerLabel().Text() }
		host.RunAfterFrames(3, func() {
			open("Content/Terrain.png", "")
			click("sheet")
			click("apply")
			click("animate")
			click("clipNew")
			submit("clipName", "Ripple")
			submit("frameMS", "10")
			el("entries").Children[2].UI.ExecuteEvent(ui.EventTypeClick)
			click("frameAppend")
			submit("frameMS", "500")
			click("animate")
			click("tileset")
			click("tileAll")
			// Use a different thumbnail from both animated poses so that
			// the paused first frame also exercises a real batch update.
			el("entries").Children[3].UI.ExecuteEvent(ui.EventTypeClick)
			click("tileBind")
			click("tileClipNext")
			check(label("tileClip") == "Ripple", "clip selection")
			click("tileRules")
			submit("ruleTerrain", "shore")
			click("ruleSame")
			check(label("ruleMatch") == "Missing rule" && strings.Contains(label("status"), "no occupied neighbors"), "missing-rule diagnostic "+label("status"))
			click("ruleDirE")
			submit("ruleCondition", "sand")
			click("sampleRule")
			check(label("ruleMatch") == "Region 1", "layout preview "+label("ruleMatch"))
			submit("ruleWeight", "4")
			click("undo")
			check(field("ruleWeight") == "1", "undo variant weight")
			click("redo")
			check(field("ruleWeight") == "4", "redo variant weight")
			click("save")
			d := read()
			selected = d.Tiles[0].ID
			check(d.Tiles[0].Clip == d.Clips[0].ID && d.Tiles[0].Weight == 4, "clip or weight lost")
			check(d.Tiles[0].Region == d.Regions[2].ID, "expected blue thumbnail")
			check(d.Clips[0].Frames[0].Region == d.Regions[0].ID && d.Clips[0].Frames[1].Region == d.Regions[1].ID, "green and orange regions expected")
			back()
		})
		host.RunAfterFrames(9, func() {
			open(dest, "tile:"+selected)
			check(label("tileClip") == "Ripple", "clip reopen")
			click("tileRules")
			check(field("ruleWeight") == "4" && field("ruleCondition") == "same", "reopen rules")
			click("ruleDirE")
			check(field("ruleCondition") == "sand", "transition lost")
			submit("sampleValue", "sand")
			click("ruleDirN")
			submit("sampleValue", "same")
			check(label("ruleMatch") == "Region 1", "preview layout did not match")
		})
		host.RunAfterFrames(16, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			must(os.MkdirAll(".cache", 0755))
			must(writeScreenshotImage(img, ".cache/sprite-terrain.png"))
			submit("ruleWeight", "1")
			click("tileInfo")
			click("tileClipPrev")
			check(label("tileClip") == "Static", "unlink clip")
			click("tileClipNext")
			click("save")
			back()
		})
		host.RunAfterFrames(21, func() {
			open(dest, "tile:"+selected)
			click("tileRules")
			check(field("ruleWeight") == "1" && label("tileClip") == "Ripple", "restore weight and clip")
			back()
			project, err := authoring.Open(root, "")
			must(err)
			report, err := project.ValidateProject(context.Background())
			must(err)
			check(report.Valid && report.Materials == 0, fmt.Sprintf("validation %+v", report))
			project.Close()
			testTileClipFrames(host, ed, read(), cleanup)
		})
		return
	}
	host.RunAfterFrames(3, func() {
		open("Content/Terrain.png", "")
		click("sheet")
		click("apply")
		click("tileset")
		click("tileAll")
		click("tileAll")
		click("save")
		d := read()
		check(len(d.Tiles) == 8, "bulk add duplicated tiles")
		selected = d.Tiles[1].ID
	})
	host.RunAfterFrames(8, func() {
		win := host.Window
		p := el("tilePalette").UI
		x, y, width, height := elementBoundsPixels(host, image.Rect(0, 0, win.Width(), win.Height()), p)
		win.Mouse.SetPosition(x+width*1.5/8, y+height/2, float32(win.Width()), float32(win.Height()))
		click("tilePalette")
		check(field("tileName") == "Region 2", "palette selection "+field("tileName"))
		submit("tileName", "Sandstone")
		submit("tileDX", "3")
		click("undo")
		check(field("tileDX") == "0", "undo offset")
		click("redo")
		check(field("tileDX") == "3", "redo offset")
		submit("tilePY", "14")
		submit("tileCollision", "ledge")
		click("tileFlipY")
		set("tileKey", "surface")
		set("tileValue", "stone")
		click("tileMetaSet")
		click("tileShapes")
		check(field("tileShapeKey") == "ledge", "collision shape key")
		set("tileShapeY", "-0.25")
		set("tileShapeH", "0.5")
		click("tileShapeApply")
		click("undo")
		check(field("tileShapeH") == "1", "undo collision shape")
		click("redo")
		check(field("tileShapeH") == "0.5", "redo collision shape")
		click("tileShapeNone")
		click("tileShapeNext")
		check(field("tileShapeKey") == "ledge", "reuse collision shape")
		click("save")
		d := read()
		tile, ok := d.Tile(selected)
		check(ok && tile.Name == "Sandstone" && tile.Metadata["surface"] == "stone" && tile.Collision == "ledge" && tile.AllowFlipX && !tile.AllowFlipY && tile.Pivot[1] == 14, "incomplete tile save")
		check(d.TileShapes["ledge"].Size[1] == .5 && d.TileShapes["ledge"].Center[1] == -.25, "missing collision shape")
		back()
	})
	host.RunAfterFrames(13, func() {
		open(dest, "tile:"+selected)
		check(field("tileDX") == "3" && field("tileValue") == "stone" && field("tileName") == "Sandstone", "tile reopen")
		click("tileTurn")
		click("tileMirrorX")
	})
	host.RunAfterFrames(20, func() {
		capture, err := captureScreenshotImage(host)
		must(err)
		must(os.MkdirAll(".cache", 0755))
		must(writeScreenshotImage(capture, ".cache/sprite-tileset.png"))
		palette := elementBoundsRectangle(host, capture.Bounds(), el("tilePalette").UI)
		seen := map[color.RGBA]bool{}
		for i := range 8 {
			col := capture.RGBAAt(palette.Min.X+palette.Dx()*(2*i+1)/16, palette.Min.Y+palette.Dy()/2)
			seen[col] = true
		}
		check(len(seen) == 8, fmt.Sprintf("missing palette previews %v", seen))
		canvas := elementBoundsRectangle(host, capture.Bounds(), el("canvas").UI)
		mid := capture.RGBAAt(canvas.Min.X+canvas.Dx()/2, canvas.Min.Y+canvas.Dy()/2)
		check(mid.R > 90 && mid.G > 60 && mid.B < 110, fmt.Sprintf("missing tile on canvas %v", mid))
		submit("tileDX", "0")
		click("tileReset")
		click("tileFlipY")
		click("tileShapes")
		check(field("tileShapeH") == "0.5" && field("tileShapeY") == "-0.25", "reopen ledge")
		set("tileShapeH", "1")
		set("tileShapeY", "0")
		click("tileShapeApply")
		click("save")
		click("tileset")
		click("single")
		check(strings.Contains(el("status").InnerLabel().Text(), "would lose its region"), "reslice did not warn")
		click("cancel")
		back()
	})
	host.RunAfterFrames(25, func() {
		open(dest, "tile:"+selected)
		check(field("tileDX") == "0" && field("tilePY") == "16" && field("tileValue") == "stone" && field("tileCollision") == "ledge", "restored controls")
		d := read()
		check(d.Tiles[1].ID == selected && d.Tiles[1].AllowFlipY, "lost tile identity or restored transform")
		click("tileShapes")
		check(d.TileShapes["ledge"].Size[1] == 1 && field("tileShapeH") == "1" && field("tileShapeY") == "0", "restored shape")
	})
	host.RunAfterFrames(31, func() {
		capture, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(capture, ".cache/sprite-tile-collision.png"))
		canvas := elementBoundsRectangle(host, capture.Bounds(), el("canvas").UI)
		green := 0
		for y := canvas.Min.Y; y < canvas.Max.Y; y++ {
			for x := canvas.Min.X; x < canvas.Max.X; x++ {
				p := capture.RGBAAt(x, y)
				if p.G > 235 && p.R < 108 && p.B < 155 {
					green++
				}
			}
		}
		check(green > 100, fmt.Sprintf("missing collision outline, %d green pixels", green))
		back()
		project, err := authoring.Open(root, "")
		must(err)
		report, err := project.ValidateProject(context.Background())
		must(err)
		check(report.Valid && report.Materials == 0, fmt.Sprintf("validation %+v", report))
		project.Close()
		cleanup()
		fmt.Println("sprite-tileset passed, 8 previews, source validation, offset undo/redo, metadata, stable ID and transform round-trip, 0/0 project materials")
		os.Exit(0)
	})
}
