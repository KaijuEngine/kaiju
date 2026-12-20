//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"strings"
	"time"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	studio "kaijuengine.com/editor/editor_workspace/material_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	m "kaijuengine.com/materials"
)

func init() { tests["material-flipbook"] = testStudioFlipbook }

// Drive the same inspector controls used by artists. Publishing must leave the
// original graph intact and reopening the alternative must recover its recipe.
func testStudioFlipbook(h *engine.Host) {
	ed, err := newWorkspaceTestEditorWithStageView(h)
	if err != nil {
		panic(err)
	}
	check := func(err error) {
		if err != nil {
			ed.cleanup()
			panic(err)
		}
	}
	check(ed.ProjectFileSystem().MkdirAll("Content", 0755))
	check(ed.ProjectFileSystem().WriteFile("database/project.json", []byte("{}"), 0600))
	w := new(studio.Workspace)
	check(w.Initialize(ed))
	w.Open()
	// Keep the playback and pause checks independent of host frame rate.
	h.Updater.AddUpdate(func(float64) { w.Update(1.0 / 60) })
	source := ms.State{Doc: m.New("Iridescence", m.DomainUnlit), Blend: "opaque"}
	source.Doc.Nodes = []m.Node{m.Apply("uv", "uv"), m.Apply("u", "x", "uv"), m.Apply("v", "y", "uv"), m.Apply("clock", "time"), m.Apply("wave", "sin", "clock"), m.Apply("shade", "color", "u", "wave", "v")}
	source.Doc.Outputs["color"] = "shade"
	element := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			panic(id)
		}
		return e
	}
	choose := func(label, value string) {
		for _, row := range element("properties").Children {
			if len(row.Children) == 2 && row.Children[1].UI.IsType(ui.ElementTypeSelect) && row.Children[0].InnerLabel().Text() == label {
				row.Children[1].UI.ToSelect().PickOptionByLabel(value)
				return
			}
		}
		check(fmt.Errorf("missing selector %s", label))
	}
	click := func(label string) {
		for _, row := range element("properties").Children {
			if text := row.InnerLabel(); text != nil && text.Text() == label {
				row.UI.ExecuteEvent(ui.EventTypeClick)
				return
			}
		}
		check(fmt.Errorf("missing button %s", label))
	}
	play := func(on bool) {
		for _, row := range element("properties").Children {
			if len(row.Children) == 2 && row.Children[1].UI.IsType(ui.ElementTypeCheckbox) && row.Children[0].InnerLabel().Text() == "Play flipbook" {
				row.Children[1].UI.ToCheckbox().SetChecked(on)
				return
			}
		}
		check(fmt.Errorf("missing playback control"))
	}
	var green uint8
	start := time.Now()
	last := ""
	var advance func()
	step := 0
	advance = func() {
		msg := element("message").InnerLabel().Text()
		build := element("build").InnerLabel().Text()
		if status := fmt.Sprintf("step %d: %s (%s)", step, msg, build); status != last {
			fmt.Println(status)
			last = status
		}
		if time.Since(start) > 24*time.Second {
			check(fmt.Errorf("timeout at %s", last))
		}
		step++
		switch step {
		case 1:
			check(w.Publish(source, "", "", "", studio.PreviewOptions{Origin: source, Mesh: "bottle"}))
		case 2:
			if build != "Live" {
				step--
				break
			}
			element("explore").UI.ExecuteEvent(ui.EventTypeClick)
		case 3:
			choose("Explore", "Quality")
		case 4:
			choose("Wire", "shade")
		case 5:
			choose("Shader time", "Flipbook")
		case 6:
			choose("Format", "rgba16f")
		case 7:
			click("Generate and compare")
		case 8:
			if !strings.HasPrefix(msg, "Original on left") || build != "Live" {
				step--
				break
			}
			img, err := captureScreenshotImage(h)
			check(err)
			green = img.RGBAAt(img.Bounds().Dx()*61/100, img.Bounds().Dy()/2).G
			play(true)
			h.RunAfterFrames(20, advance)
			return
		case 9:
			play(false)
		case 10:
			p := element("properties").UIPanel
			p.SetScrollY(max(0, float32(p.MaxScroll().Y())-115*h.UIScale()))
		case 11:
			img, err := captureScreenshotImage(h)
			check(err)
			check(writeScreenshotImage(img, "integration_test_material-flipbook.png"))
			if v := img.RGBAAt(img.Bounds().Dx()*61/100, img.Bounds().Dy()/2).G; int(v)-int(green) < 25 {
				check(fmt.Errorf("playback did not advance the candidate from frame zero: green %d to %d", green, v))
			}
			click("Publish as new asset")
		case 12:
			if !strings.HasPrefix(msg, "Published ") {
				step--
				break
			}
			before, err := w.AutomationState()
			check(err)
			if ms.Revision(before["state"].(ms.State)) != ms.Revision(source) {
				check(fmt.Errorf("master changed"))
			}
			mat := ed.Cache().ListByType("Material")
			if len(mat) != 1 || !w.OpenMaterial(mat[0].Id()) {
				check(fmt.Errorf("unable to reopen candidate"))
			}
			info, err := w.AutomationState()
			check(err)
			s := info["state"].(ms.State)
			if !s.IsAlternative() || s.Quality.Recipe.Format != "rgba16f" || s.Quality.Recipe.Frames != 16 {
				check(fmt.Errorf("incorrect bake recipe"))
			}
			restored, err := s.SourceMaterial()
			check(err)
			if ms.Revision(restored) != ms.Revision(source) {
				check(fmt.Errorf("source did not round-trip"))
			}
			w.Shutdown()
			ed.cleanup()
			fmt.Println("material-flipbook passed")
			os.Exit(0)
		}
		h.RunAfterFrames(4, advance)
	}
	h.RunAfterFrames(5, advance)
}
