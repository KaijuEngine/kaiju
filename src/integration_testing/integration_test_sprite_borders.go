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
	"time"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace/ui_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func init() { tests["sprite-borders"] = testSpriteBorders }

func testSpriteBorders(host *engine.Host) {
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
			must(fmt.Errorf("sprite borders at frame %d: %s", host.Frame(), msg))
		}
	}
	fs := ed.ProjectFileSystem()
	must(fs.MkdirAll("Content", 0755))
	img := image.NewNRGBA(image.Rect(0, 0, 32, 24))
	rect := func(r image.Rectangle, c color.NRGBA) {
		draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src)
	}
	rect(img.Bounds(), color.NRGBA{205, 96, 61, 255})
	rect(image.Rect(2, 2, 30, 22), color.NRGBA{253, 183, 67, 255})
	rect(image.Rect(5, 6, 24, 18), color.NRGBA{19, 72, 211, 255})
	rect(image.Rect(9, 2, 12, 5), color.NRGBA{44, 145, 141, 255})
	rect(image.Rect(26, 9, 29, 12), color.NRGBA{44, 145, 141, 255})
	var blob bytes.Buffer
	must(png.Encode(&blob, img))
	must(fs.WriteFile("Content/Frame.png", blob.Bytes(), 0644))
	must(ed.Cache().Build(fs))
	tex, err := ed.Cache().Resolve("Content/Frame.png")
	must(err)
	el := func(id string) *document.Element {
		node, ok := w.Doc.GetElementById(id)
		check(ok, "missing "+id)
		return node
	}
	click := func(id string) { el(id).UI.ExecuteEvent(ui.EventTypeClick) }
	input := func(id, value string) {
		node := el(id)
		node.UI.ToInput().SetTextWithoutEvent(value)
		node.UI.ExecuteEvent(ui.EventTypeSubmit)
	}
	field := func(id string) string { return el(id).UI.ToInput().Text() }
	visit := func(asset, region string) {
		result := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorOpenRelatedAsset, Params: map[string]string{"asset": asset, "workspace": "sprite", "region": region}})
		check(result.OK, result.Message)
		click("borders")
	}
	at := host.RunAfterFrames
	win := host.Window
	move := func(x float32) {
		area := el("canvas").UI
		center := moveToPaintedCenter(host, area)
		size := area.Layout().PixelSize()
		scale := matrix.Floor(min((size[0]-40)/32, (size[1]-40)/24, 32))
		win.Mouse.SetPosition(float32(center.X)+(x-16)*scale, float32(center.Y), float32(win.Width()), float32(win.Height()))
	}
	at(3, func() { visit(tex.Id(), "") })
	at(8, func() { move(8) })
	at(9, func() { move(8); win.Mouse.SetDown(hid.MouseButtonLeft) })
	at(10, func() { move(5) })
	at(11, func() { move(5); win.Mouse.SetUp(hid.MouseButtonLeft) })
	var ref string
	at(13, func() {
		check(field("borderLeft") == "5", "dragged left "+field("borderLeft"))
		click("undo")
		check(field("borderLeft") == "8", "undo drag")
		click("redo")
		check(field("borderLeft") == "5", "redo drag")
		click("borderX")
		click("borderX")
		click("borderY")
		input("borderWidth", "10")
		check(strings.Contains(el("borderMin").InnerLabel().Text(), "Compressed"), "no minimum warning")
		input("borderWidth", "81")
		input("borderHeight", "43")
		click("save")
		cc, err := ed.Cache().Resolve("Content/Frame.sprite")
		must(err)
		reopen := func(left string) {
			raw, err := fs.ReadFile(cc.Path)
			must(err)
			doc, err := visual2d.DecodeSprite(raw, cc.Id())
			must(err)
			r := doc.Regions[0]
			ref = cc.Id() + "#" + r.ID
			check(r.Borders != nil && r.Borders.X == "mirror" && r.Borders.Y == "repeat" && r.Borders.Fill, "missing saved border modes")
			visit(cc.Id(), r.ID)
			check(field("borderLeft") == left, "reopened inset "+field("borderLeft"))
		}
		reopen("5")
		input("borderLeft", "9")
		click("save")
		reopen("9")
		input("borderLeft", "5")
		click("save")
		reopen("5")
		input("borderWidth", "81")
		input("borderHeight", "43")
	})
	var panelID string
	var manager ui.Manager
	var doc *document.Document
	var panel, override *document.Element
	at(19, func() {
		shot, err := captureScreenshotImage(host)
		must(err)
		must(os.MkdirAll(".cache", 0755))
		must(writeScreenshotImage(shot, ".cache/integration_test_sprite_borders.png"))
		w.Close()
		// Reload a real KUI asset through the runtime CSS painter.
		source := fmt.Sprintf(`<kui version="1"><body key="root" style="background-color:#18191b;">
  <div key="frame" id="frame" style="position:absolute;left:40px;top:40px;width:180px;height:98px;border-image-source:url('%s')"></div>
  <div key="other" id="other" style="position:absolute;left:260px;top:40px;width:180px;height:98px;border-image-slice:6 8 6 5;border-image-source:url('%s');border-image-repeat:stretch"></div>
  </body></kui>`, ref, ref)
		must(fs.WriteFile("Content/Panel.kui", []byte(source), 0644))
		must(ed.Cache().Build(fs))
		asset, err := ed.Cache().Resolve("Content/Panel.kui")
		must(err)
		panelID = asset.Id()
		ed.Events().OnContentAdded.Execute([]string{asset.Id()})
		manager.Init(host)
		doc, err = kui.Load(&manager, asset.Id(), nil, nil)
		must(err)
		panel, _ = doc.GetElementById("frame")
		override, _ = doc.GetElementById("other")
		check(panel != nil && override != nil, "missing KUI elements")
	})
	at(28, func() {
		shot, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(shot, ".cache/integration_test_border_elements.png"))
		center := func(e *document.Element) color.RGBA {
			bounds := elementBoundsRectangle(host, shot.Bounds(), e.UI)
			return shot.RGBAAt(bounds.Min.X+bounds.Dx()/2, bounds.Min.Y+bounds.Dy()/2)
		}
		a, b := center(panel), center(override)
		check(a.B > 150 && a.R < 90 && b.B < 120, fmt.Sprintf("inherited %v override %v", a, b))
		doc.Destroy()
		manager.Shutdown()
		checkUIBorderEdit(ed, panelID, ref, must, check, func() {
			cleanup()
			fmt.Println("sprite-borders passed: Sprite and UI Studio drags, undo/redo, minimum, mirror/repeat, 5 -> 9 -> 5 across saves and reopens, inherited and overridden KUI pixels")
			os.Exit(0)
		})
	})
}

// Exercise a local override through UI Studio's real Slices gesture. The other
// panel continues to inherit the document's cuts on both reopens.
func checkUIBorderEdit(ed *editor.Editor, id, ref string, must func(error), check func(bool, string), done func()) {
	workspace, _ := ed.Workspace(ui_workspace.ID)
	studio := workspace.(*ui_workspace.UIWorkspace)
	el := func(id string) *document.Element {
		e, ok := studio.Doc.GetElementById(id)
		check(ok, "missing control "+id)
		return e
	}
	host := ed.Host()
	win := host.Window
	at := host.RunAfterFrames
	deadline := time.Now().Add(70 * time.Second)
	var wait func(func())
	wait = func(next func()) {
		if ready, _ := studio.AutomationPreviewStatus(); ready {
			at(4, next)
			return
		}
		msg := el("status").InnerLabel().Text()
		check(time.Now().Before(deadline) && !strings.HasPrefix(msg, "Preview out of date"), "UI Studio render: "+msg)
		at(2, func() { wait(next) })
	}
	open := func() { ed.Events().OnRequestOpenUI.Execute(id) }
	pointer := func(x, y float32) { win.Mouse.SetPosition(x, y, float32(win.Width()), float32(win.Height())) }
	var edit func(int, int)
	edit = func(from, to int) {
		// Hit the right panel in the 1280 x 720 logical preview.
		frame := el("frame").UI
		center := moveToPaintedCenter(host, frame)
		size := frame.Layout().PixelSize()
		x, y := float32(center.X)+(350.0/1280-.5)*size[0], float32(center.Y)+(89.0/720-.5)*size[1]
		pointer(x, y)
		at(1, func() { pointer(x, y); win.Mouse.SetDown(hid.MouseButtonLeft) })
		at(2, func() { pointer(x, y); win.Mouse.SetUp(hid.MouseButtonLeft) })
		at(4, func() { el("dsTabPaint").UI.ExecuteEvent(ui.EventTypeClick) })
		at(6, func() {
			check(el("drawSlices").UI.IsActive(), "Paint tab did not expose Slices")
			el("drawSlices").UI.ExecuteEvent(ui.EventTypeClick)
		})
		at(9, func() {
			guide := el("sliceLine3").UI
			check(guide.IsActive(), "missing left guide: "+el("status").InnerLabel().Text())
			shot, err := captureScreenshotImage(host)
			must(err)
			must(writeScreenshotImage(shot, ".cache/integration_test_ui_borders.png"))
			start := moveToPaintedCenter(host, guide)
			width := el("sliceSource").UI.Layout().PixelSize()[0]
			end := float32(start.X) + float32(to-from)*width/32
			at(1, func() { moveToPaintedCenter(host, guide); win.Mouse.SetDown(hid.MouseButtonLeft) })
			at(2, func() { pointer(end, float32(start.Y)) })
			at(3, func() { pointer(end, float32(start.Y)); win.Mouse.SetUp(hid.MouseButtonLeft) })
			at(6, func() {
				wait(func() {
					want := fmt.Sprintf("6 8 6 %d", to)
					snap, err := studio.StudioSnapshot()
					must(err)
					check(snap.Document.Dirty() && strings.Contains(snap.Document.Source(), want), "missing override "+want+" in "+snap.Document.Source())
					el("drawSlices").UI.ExecuteEvent(ui.EventTypeClick)
					el("save").UI.ExecuteEvent(ui.EventTypeClick)
					check(strings.HasPrefix(el("status").InnerLabel().Text(), "Saved"), el("status").InnerLabel().Text())
					open()
					wait(func() {
						state, err := studio.StudioSnapshot()
						must(err)
						src := state.Document.Source()
						check(!state.Document.Dirty() && strings.Count(src, ref) == 2 && strings.Count(src, "border-image-slice") == 1 && strings.Contains(src, want), "reopen changed inheritance: "+src)
						if to == 9 {
							edit(9, 5)
							return
						}
						done()
					})
				})
			})
		})
	}
	open()
	wait(func() { edit(5, 9) })
}
