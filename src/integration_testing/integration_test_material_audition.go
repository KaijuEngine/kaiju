//go:build editor

package integration_testing

import (
	"fmt"
	"os"
	"time"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	studio "kaijuengine.com/editor/editor_workspace/material_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() { tests["material-audition"] = materialAudition }

// Exercise a real preview target, shadow variant switch, and asynchronous
// Vulkan diagnostics from the editor rather than just calling the worker.
func materialAudition(host *engine.Host) {
	ed, err := newWorkspaceTestEditorWithStageView(host)
	if err != nil {
		panic(err)
	}
	fail := func(v any) { ed.cleanup(); panic(fmt.Sprint("material audition: ", v)) }
	must := func(err error) {
		if err != nil {
			fail(err)
		}
	}
	must(ed.ProjectFileSystem().Mkdir("Content", 0755))
	w := new(studio.Workspace)
	must(w.Initialize(ed))
	w.Open()
	get := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			fail(id)
		}
		return e
	}
	choose := func(name string) {
		rows := get("properties").Children
		rows[0].Children[1].UI.ToSelect().PickOptionByLabel(name)
	}
	capture := func(name string) {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, "integration_test_material_"+name+".png"))
	}
	start := time.Now()
	frame := 0
	var advance func()
	advance = func() {
		w.Update(1.0 / 60)
		message := get("message").InnerLabel().Text()
		build := get("build").InnerLabel().Text()
		if time.Since(start) > 60*time.Second {
			fail(fmt.Sprintf("timeout %d %s %s", frame, build, message))
		}
		frame++
		switch frame {
		case 8:
			if build != "Live" {
				frame--
				break
			}
			source, err := ms.FromPreset("pbr")
			must(err)
			must(w.Publish(source, "", "", "", studio.PreviewOptions{Origin: source, Mesh: "cube"}))
			get("explore").UI.ExecuteEvent(ui.EventTypeClick)
		case 13:
			choose("Audition")
		case 18:
			found := false
			for _, row := range get("properties").Children {
				if len(row.Children) == 2 && row.Children[1].UI.IsType(ui.ElementTypeCheckbox) && row.Children[0].InnerLabel().Text() == "Directional shadows" {
					row.Children[1].UI.ToCheckbox().SetChecked(true)
					found = true
					break
				}
			}
			if !found {
				fail("shadow control not found")
			}
		case 28:
			if build != "Live" {
				frame--
				break
			}
			f, err := w.DiagnosticSnapshot()
			must(err)
			if f.Mesh != "cube" || !f.Board || !f.Lighting.Enabled || !f.Frozen {
				fail("preview snapshot diverged")
			}
		case 34:
			capture("audition")
			choose("Performance")
		case 39:
			if build != "Live" {
				frame--
				break
			}
			found := false
			for _, row := range get("properties").Children {
				if lab := row.InnerLabel(); lab != nil && lab.Text() == "Measure GPU time" {
					row.UI.ExecuteEvent(ui.EventTypeClick)
					found = true
					break
				}
			}
			if !found {
				fail("performance control not found")
			}
		case 46:
			if message != "Profile ready" {
				if message != "Measuring GPU time…" {
					fail(message)
				}
				frame--
				break
			}
		case 52:
			capture("performance")
			w.Shutdown()
			ed.cleanup()
			fmt.Println("material-audition: rendered shadow receiver and measured the active preview")
			os.Exit(0)
		}
		host.RunAfterFrames(1, advance)
	}
	host.RunAfterFrames(1, advance)
}
