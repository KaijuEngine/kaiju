//go:build editor

package integration_testing

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	studio "kaijuengine.com/editor/editor_workspace/material_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/rendering"
)

func init() { tests["material-studio"] = testMaterialStudio }

// Exercise editor controls and the renderer in a disposable project. The
// shader build completes asynchronously, so advance on visible readiness.
func testMaterialStudio(host *engine.Host) {
	ed, err := newWorkspaceTestEditorWithStageView(host)
	if err != nil {
		panic(err)
	}
	fail := func(s string) { ed.cleanup(); panic("material-studio: " + s) }
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}
	w := new(studio.Workspace)
	must(w.Initialize(ed))
	w.Open()
	get := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			fail("missing " + id)
		}
		return e
	}
	click := func(id string) { get(id).UI.ExecuteEvent(ui.EventTypeClick) }
	layerGuard := func() *ui.Checkbox {
		for _, row := range get("properties").Children {
			if len(row.Children) == 2 && row.Children[1].Attribute("data-protection") == "layer" {
				return row.Children[1].UI.ToCheckbox()
			}
		}
		fail("missing layer protection")
		return nil
	}
	capture := func(mode string) {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, "integration_test_material_"+mode+".png"))
		// A reparented control can exist, accept events and still be invisible.
		// Check for rendered text in both dynamic sidebars after tab switches.
		var left, right, accent, wire int
		for y := img.Bounds().Dy() / 3; y < 4*img.Bounds().Dy()/5; y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				c := img.RGBAAt(x, y)
				switch {
				case x < 160:
					if c.R > 155 && c.G > 120 {
						left++
					}
				case x >= img.Bounds().Dx()-240:
					if c.R > 155 && c.G > 120 {
						right++
					}
				case x > img.Bounds().Dx()/3 && x < 2*img.Bounds().Dx()/3:
					if y > img.Bounds().Dy()/2 && c.R > 100 && c.G < 60 && c.B < 60 {
						accent++
					}
					if c.G > 120 && int(c.G) > int(c.R)+20 {
						wire++
					}
				}
			}
		}
		if left < 30 || right < 30 {
			fail(fmt.Sprintf("%s sidebar text missing: %d %d", mode, left, right))
		}
		if mode == "layers" && accent < 100 {
			fail("selected layer missing from the rendered stack")
		}
		if mode == "graph" && wire < 20 {
			fail("graph canvas missing its connections")
		}
		if mode == "studio" {
			aqua := 0
			for y := img.Bounds().Dy() / 4; y < 3*img.Bounds().Dy()/4; y++ {
				for x := img.Bounds().Dx() / 3; x < 2*img.Bounds().Dx()/3; x++ {
					c := img.RGBAAt(x, y)
					if c.B > 100 && int(c.B)-int(c.R) > 32 && int(c.G) > int(c.R)+20 {
						aqua++
					}
				}
			}
			if aqua < 200 {
				fail("no glass pixels in the studio viewport")
			}
		}
	}
	start := time.Now()
	frame := 0
	var id string
	var path, draggedName string
	var external []byte
	var advance func()
	advance = func() {
		w.Update(1.0 / 60)
		build := get("build").InnerLabel().Text()
		if time.Since(start) > 45*time.Second {
			fail(fmt.Sprintf("timeout at frame %d: %s / %s", frame, build, get("message").InnerLabel().Text()))
		}
		frame++
		switch frame {
		case 10:
			if build != "Live" {
				frame--
				break
			}
		case 17:
			capture("studio")
			click("compare")
			for _, row := range get("properties").Children {
				if len(row.Children) == 2 && row.Children[0].UI.IsType(ui.ElementTypeSlider) {
					row.Children[0].UI.ToSlider().SetValue(.72)
					break
				}
			}
		case 20:
			click("layers")
		case 23:
			rows := get("layerRows").Children
			if len(rows) < 3 {
				fail("missing editable layers")
			}
			rows[0].Children[1].UI.ExecuteEvent(ui.EventTypeClick)
		case 25:
			if get("layerRows").Children[0].Children[1].InnerLabel().Text() != "Off" {
				fail("toggle did not change layer")
			}
			click("undo")
		case 27:
			if get("layerRows").Children[0].Children[1].InnerLabel().Text() != "On" {
				fail("undo did not restore layer")
			}
			click("redo")
		case 29:
			layerGuard().SetChecked(true)
		case 32:
			if !layerGuard().IsChecked() || !strings.HasPrefix(get("layerRows").Children[0].Children[0].InnerLabel().Text(), "Protected") {
				fail("protected layer is not marked")
			}
			capture("layers")
			click("graph")
			click("expand")
		case 40:
			capture("graph")
			click("arrange")
			click("code")
		case 45:
			capture("code")
			if len(get("codeRows").Children) < 5 {
				fail("no shader source")
			}
			click("appearance")
			click("save")
		case 50:
			if !strings.HasPrefix(get("message").InnerLabel().Text(), "Saved ") {
				frame--
				break
			}
			assets := ed.Cache().ListByType("Material")
			if len(assets) != 1 {
				fail("expected one material")
			}
			cc := assets[0]
			id = cc.Id()
			data, err := ed.ProjectFileSystem().ReadFile(cc.Path)
			must(err)
			source, err := ms.ReadSource(data)
			must(err)
			layers := ms.Layers(source.Doc)
			if p := ms.Parameter(&source.Doc, "opacity"); p == nil || p.Default[0] != .72 {
				fail(fmt.Sprint("lost slider value ", source.Doc.Parameters))
			}
			if len(layers) != 3 || layers[2].Enabled {
				fail("changed layer was not persisted")
			}
			if len(source.Protections) != 1 || source.Protections[0] != (ms.Lock{Kind: "layer", ID: layers[2].ID}) {
				fail("layer protection missing from material source")
			}
			var cooked rendering.MaterialData
			must(json.Unmarshal(data, &cooked))
			must(cooked.ValidateProgram())
			w.Shutdown()
			w = new(studio.Workspace)
			must(w.Initialize(ed))
			w.Open()
			if !w.OpenMaterial(id) {
				fail("could not reopen saved material")
			}
			click("layers")
		case 58:
			if build != "Live" {
				frame--
				break
			}
			if get("layerRows").Children[0].Children[1].InnerLabel().Text() != "Off" {
				fail("fresh workspace lost layer state")
			}
			if !layerGuard().IsChecked() {
				fail("fresh workspace lost the protection")
			}
			get("layerRows").Children[0].Children[1].UI.ExecuteEvent(ui.EventTypeClick)
		case 59:
			if get("layerRows").Children[0].Children[1].InnerLabel().Text() != "Off" || !strings.Contains(get("message").InnerLabel().Text(), "locked layer") {
				fail("protected layer accepted an edit")
			}
			layerGuard().SetChecked(false)
		case 61:
			if layerGuard().IsChecked() {
				fail("release left protection enabled")
			}
			get("layerRows").Children[0].Children[1].UI.ExecuteEvent(ui.EventTypeClick)
		case 62:
			if get("layerRows").Children[0].Children[1].InnerLabel().Text() != "On" {
				fail("released layer still protected")
			}
			click("undo")
			click("undo")
			click("new")
		case 65:
			if get("name").UI.ToInput().Text() != "New Material" {
				fail("New did not reset the graph")
			}
			for _, row := range get("properties").Children {
				if lab := row.InnerLabel(); lab != nil && lab.Text() == "Expose in Controls" {
					row.UI.ExecuteEvent(ui.EventTypeClick)
					break
				}
			}
			click("appearance")
		case 68:
			if len(get("properties").Children) < 4 {
				fail("could not expose a new control")
			}
			click("save")
		case 72:
			if len(ed.Cache().ListByType("Material")) != 2 {
				frame--
				break
			}
			click("layers")
		case 75:
			// A drag between native controls uses a workspace-local payload.
			get("palette").Children[1].UI.ExecuteEvent(ui.EventTypeClick)
		case 78:
			if len(get("layerRows").Children) != 3 {
				fail("could not add a library effect")
			}
			get("palette").Children[2].UI.ExecuteEvent(ui.EventTypeDragStart)
			get("layerRows").Children[0].Children[0].UI.ExecuteEvent(ui.EventTypeUp)
		case 82:
			rows := get("layerRows").Children
			if len(rows) != 4 {
				fail("drop did not insert the second effect")
			}
			draggedName = rows[0].Children[0].InnerLabel().Text()
			rows[0].Children[0].UI.ExecuteEvent(ui.EventTypeDragStart)
			rows[1].Children[0].UI.ExecuteEvent(ui.EventTypeUp)
		case 85:
			if get("layerRows").Children[1].Children[0].InnerLabel().Text() != draggedName {
				fail("drag did not reorder layers")
			}
			click("save")
		case 88:
			if !strings.HasPrefix(get("message").InnerLabel().Text(), "Saved ") {
				frame--
				break
			}
			for _, cc := range ed.Cache().ListByType("Material") {
				if cc.Id() == id {
					continue
				}
				path = cc.Path
				raw, err := ed.ProjectFileSystem().ReadFile(path)
				must(err)
				s, err := ms.ReadSource(raw)
				must(err)
				if len(ms.Layers(s.Doc)) != 2 {
					fail("save did not update existing source")
				}
				external = append(raw, '\n')
				must(ed.ProjectFileSystem().WriteFile(path, external, 0600))
			}
			click("save")
		case 90:
			if !strings.Contains(get("message").InnerLabel().Text(), "changed on disk") {
				frame--
				break
			}
			raw, err := ed.ProjectFileSystem().ReadFile(path)
			must(err)
			if !bytes.Equal(raw, external) {
				fail("overwrote external material edit")
			}
			click("copyAsset")
		case 93:
			if len(ed.Cache().ListByType("Material")) != 3 {
				frame--
				break
			}
			w.Shutdown()
			ed.cleanup()
			os.Exit(0)
		}
		host.RunAfterFrames(1, advance)
	}
	host.RunAfterFrames(1, advance)
}
