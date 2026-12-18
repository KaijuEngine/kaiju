//go:build editor && debug

package integration_testing

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
)

func init() { tests["rig-studio"] = testRigStudio }
func testRigStudio(h *engine.Host) {
	root := automationEditorFixture()
	ed, w, closeEditor, err := editor.IntegrationSpriteEditor(h, root)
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
			e, _ := w.Doc.GetElementById("status")
			must(fmt.Errorf("rig-studio: %s (%s)", msg, e.InnerLabel().Text()))
		}
	}
	fs := ed.ProjectFileSystem()
	const source = "Content/Ribbon.png"
	const dest = "Content/Ribbon.sprite"
	img := image.NewNRGBA(image.Rect(0, 0, 96, 64))
	for y := range 64 {
		for x := range 96 {
			if y < 14 || y >= 50 || x < 4 || x > 91 {
				continue
			}
			c := color.NRGBA{41, 141, 168, 255}
			switch {
			case x < 7 || x > 88 || y < 17 || y > 46:
				c = color.NRGBA{25, 73, 107, 255}
			case x%24 < 4:
				c = color.NRGBA{125, 225, 211, 255}
			case (x-70)*(x-70)+(y-32)*(y-32) < 80:
				c = color.NRGBA{242, 181, 77, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var data bytes.Buffer
	must(png.Encode(&data, img))
	must(fs.WriteFile(source, data.Bytes(), 0644))
	must(ed.Cache().Build(fs))
	el := func(id string) *document.Element { e, ok := w.Doc.GetElementById(id); check(ok, id); return e }
	click := func(ids ...string) {
		for _, id := range ids {
			e := el(id)
			check(e.UI.IsActive(), "inactive "+id)
			e.UI.ExecuteEvent(ui.EventTypeClick)
		}
	}
	set := func(id, value string) { el(id).UI.ToInput().SetTextWithoutEvent(value) }
	submit := func(id, value string) { set(id, value); el(id).UI.ExecuteEvent(ui.EventTypeSubmit) }
	field := func(id string) string { return el(id).UI.ToInput().Text() }
	open := func(path string) {
		cc, err := ed.Cache().Resolve(path)
		must(err)
		result := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorOpenRelatedAsset, Params: map[string]string{"asset": cc.Id(), "workspace": "sprite"}})
		check(result.OK, result.Message)
	}
	back := func() {
		result := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorReturnFromAsset})
		check(result.OK, result.Message)
	}
	read := func() visual2d.SpriteDocument {
		cc, err := ed.Cache().Resolve(dest)
		must(err)
		data, err := fs.ReadFile(dest)
		must(err)
		d, err := visual2d.DecodeSprite(data, cc.Id())
		must(err)
		return d
	}
	capture := func(name string) *image.RGBA {
		im, err := captureScreenshotImage(h)
		must(err)
		must(os.MkdirAll(".cache", 0755))
		must(writeScreenshotImage(im, ".cache/rig-"+name+".png"))
		return im
	}
	win := h.Window
	move := func(offset float32) {
		center := moveToPaintedCenter(h, el("canvas").UI)
		win.Mouse.SetPosition(float32(center.X)+offset, float32(center.Y), float32(win.Width()), float32(win.Height()))
	}
	at := h.RunAfterFrames
	at(3, func() {
		open(source)
		click("layers", "addRegion")
		check(!el("rigModes").UI.IsActive(), "variation editor leaked rig modes")
		set("varName", "Default")
		click("saveVar", "save")
		d := read()
		check(d.Rig == nil && len(d.Variations) == 1, "optional rig")
		click("layers", "geometry", "rigGrid")
		set("rigA", "1")
		set("rigB", "4")
		set("rigC", "2")
		click("rigTriangleSet")
		click("rigLayerNext", "rigGrid", "rigRegion")
	})
	at(7, func() { capture("geometry"); move(0) })
	at(8, func() { move(0); win.Mouse.SetDown(hid.MouseButtonLeft) })
	at(9, func() { move(15) })
	at(10, func() { move(15); win.Mouse.SetUp(hid.MouseButtonLeft) })
	at(12, func() {
		check(field("rigVX") != "48" && strings.Contains(el("rigVertexInfo").InnerLabel().Text(), "5 / 9"), "vertex drag "+field("rigVX")+" "+el("rigVertexInfo").InnerLabel().Text())
		click("undo")
		check(field("rigVX") == "48", "undo drag")
		click("redo", "save")
		d := read()
		check(len(d.Rig.Meshes) == 2 && d.Rig.Meshes[1].Layer == d.Layers[0].ID && d.Rig.Meshes[0].Triangles[1] == 3, "manual triangle, layer and region mesh")
		click("rig", "rigBoneNew", "rigBoneNew")
		submit("rigBoneName", "Tip")
		check(field("rigParent") == "1", "bone parent")
		click("rigMountNew")
		submit("rigMountName", "Socket")
		click("rigWeights", "rigAuto", "rigBonePrev")
		set("rigStrength", "0.4")
		click("rigSetWeight", "rigBoneNext")
		set("rigStrength", "0.9")
		set("rigRadius", "10")
		click("rigPaint")
	})
	at(16, func() { move(-12) })
	at(17, func() { move(-12); win.Mouse.SetDown(hid.MouseButtonLeft) })
	at(18, func() { move(15) })
	at(19, func() { move(15); win.Mouse.SetUp(hid.MouseButtonLeft) })
	at(21, func() {
		capture("weight")
		check(strings.Contains(el("rigWeightInfo").InnerLabel().Text(), "90.0%"), "weight stroke "+el("rigWeightInfo").InnerLabel().Text())
		click("undo")
		check(!strings.Contains(el("rigWeightInfo").InnerLabel().Text(), "90.0%"), "undo weight stroke")
		click("redo", "rigNormalize", "rigMotion", "rigClipNew", "rigBoneSet", "rigVertexSet")
		submit("rigTime", "1")
		set("rigAngle", "35")
		click("rigBoneSet")
		set("rigUY", "-9")
		click("rigVertexSet")
		click("rigPoses", "rigPoseNew")
		set("rigAngle", "15")
		click("rigBoneSet")
		set("rigParameter", "raise")
		set("rigDefault", "0")
		click("rigParamSet")
		click("rigMotion", "rigBind", "save")
		d := read()
		check(len(d.Rig.Parameters) == 1 && len(d.Rig.Clips) == 1 && len(d.Rig.Clips[0].Vertices) == 1, "motion / parameter")
	})
	var bind *image.RGBA
	at(28, func() { bind = capture("bind"); click("rigBind") })
	at(35, func() {
		shot := capture("motion")
		canvas := elementBoundsRectangle(h, shot.Bounds(), el("canvas").UI)
		changed := 0
		for y := canvas.Min.Y; y < canvas.Max.Y; y++ {
			for x := canvas.Min.X; x < canvas.Max.X; x++ {
				a, b := bind.RGBAAt(x, y), shot.RGBAAt(x, y)
				if a != b && (a.G == 141 || b.G == 141) {
					changed++
				}
			}
		}
		check(changed > 400, fmt.Sprintf("no textured deformation (%d)", changed))
		back()
	})
	at(39, func() {
		open(dest)
		click("rig", "rigBoneNext", "rigMotion", "rigNextKey")
		check(field("rigAngle") == "35" && field("rigTime") == "1", "reopened clip")
		set("rigAngle", "20")
		click("rigBoneSet", "save")
		back()
	})
	at(44, func() {
		open(dest)
		click("rig", "rigBoneNext", "rigMotion", "rigNextKey")
		check(field("rigAngle") == "20", "edit did not persist")
		set("rigAngle", "35")
		click("rigBoneSet", "save")
		back()
	})
	at(49, func() {
		open(dest)
		click("rig", "rigBoneNext", "rigMotion", "rigNextKey")
		check(field("rigAngle") == "35", "restored key")
		click("rigDone", "layers")
		check(!el("rigModes").UI.IsActive() && el("saveVar").UI.IsActive(), "variation panel")
		back()
		project, err := authoring.Open(root, "")
		must(err)
		report, err := project.ValidateProject(context.Background())
		must(err)
		check(report.Valid && report.Materials == 0, fmt.Sprintf("validation %+v", report))
		project.Close()
		cleanup()
		fmt.Println("rig-studio passed, optional geometry, standalone and layer meshes, painted weights, sampled deformation, keys 35/20/35, 0/0 project materials")
		os.Exit(0)
	})
}
