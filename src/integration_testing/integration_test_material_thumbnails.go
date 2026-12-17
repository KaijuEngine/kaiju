//go:build editor && debug

package integration_testing

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"uuid"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/editor/editor_workspace/content_workspace"
	"kaijuengine.com/editor/editor_workspace/material_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/rendering"
)

func init() { tests["material-thumbnails"] = testMaterialThumbnails }

func testMaterialThumbnails(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	fail := func(msg string) { ed.cleanup(); panic("material-thumbnails: " + msg) }
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}
	fs := ed.ProjectFileSystem()
	must(fs.MkdirAll("Content", 0755))
	must(ed.Cache().SetFolder("Content"))
	save := func(id, preset string) {
		state, err := ms.FromPreset(preset)
		must(err)
		raw, err := authoring.CookStudio(context.Background(), state, id)
		must(err)
		_, err = db.SaveDocument(state.Doc.Name, id, raw, db.Material{}, fs, ed.Cache())
		must(err)
	}
	var ids []string
	for _, preset := range []string{"plastic", "metal", "toon-glass", "fabric", "camera-effect"} {
		id := uuid.NewV7().String()
		save(id, preset)
		ids = append(ids, id)
	}
	native, err := host.AssetDatabase().Read("pbr_opaque.material")
	must(err)
	cc, err := db.SaveDocument("Native", "", native, db.Material{}, fs, ed.Cache())
	must(err)
	ids = append(ids, cc.Id())
	assets := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	assets.Pfs = fs
	assets.SetProjectContentIndex(ed.Cache().List())
	must(ed.contentPreview.Initialize(ed))
	docs := map[string]*document.Document{}
	markup.InspectDocument = func(path string, doc *document.Document) { docs[filepath.Base(path)] = doc }
	stage := new(stage_workspace.StageWorkspace)
	must(stage.Initialize(ed))
	library := new(content_workspace.ContentWorkspace)
	must(library.Initialize(ed))
	library.Close()
	stage.Open()
	host.Updater.AddUpdate(stage.Update)
	host.SetFrameRateLimit(60)
	first := ids[0]
	var selected string
	openPicker := func() {
		_, err := content_selector.Show(ed, "Material", func(id string) { selected = id }, func() { fail("unexpected close") })
		must(err)
	}
	// Subscribe before the first rendered frame, then reopen from the cache.
	openPicker()
	el := func(doc *document.Document, id string) *document.Element {
		e, ok := doc.GetElementById(id)
		if !ok {
			fail("missing " + id)
		}
		return e
	}
	pickerEntry := func(id string) *document.Element {
		for _, entry := range el(docs["content_selector_overlay.go.html"], "list").Children {
			if entry.Attribute("data-id") == id {
				return entry
			}
		}
		fail("no picker entry for " + id)
		return nil
	}
	verify := func(id string, tex *rendering.Texture) {
		art := pickerEntry(id).Children[0]
		if !art.HasClass("ready") || art.Children[0].UIPanel.Background() != tex || art.Children[1].UI.IsActive() {
			fail(fmt.Sprintf("picker preview %s ready=%v correct texture=%v fallback=%v", id, art.HasClass("ready"), art.Children[0].UIPanel.Background() == tex, art.Children[1].UI.IsActive()))
		}
		if el(docs["stage_workspace_content.go.html"], id).Children[0].UIPanel.Background() != tex {
			fail("Stage preview " + id)
		}
		tile := el(library.Doc, id).Children[0]
		if !tile.HasClass("ready") || tile.Children[0].UIPanel.Background() != tex {
			fail("Content preview " + id)
		}
	}
	shot := func(name string) { takeScreenshotToFile(host, "integration_test_material_thumbnails_"+name+".png") }
	var original *rendering.Texture
	start := time.Now()
	// Painted positions include the picker grid's scroll offset.
	checkColor := func(green bool) bool {
		img, err := captureScreenshotImage(host)
		must(err)
		m := pickerEntry(first).Children[0].Children[0].UI.PaintModel()
		c := img.RGBAAt(host.Window.Width()/2+int(m[12]), host.Window.Height()/2-int(m[13]))
		if green {
			return int(c.G) > int(c.R)+30
		}
		return int(c.R) > int(c.G)+30
	}
	var wait func()
	wait = func() {
		for _, id := range ids {
			_, err := ed.contentPreview.LoadPreviewImage(id)
			if err != nil || (id == first && original != nil && !checkColor(true)) {
				if time.Since(start) > 30*time.Second {
					fail(fmt.Sprintf("timeout %s %v", id, err))
				}
				host.RunAfterFrames(2, wait)
				return
			}
		}
		host.RunAfterFrames(5, func() {
			for _, id := range ids {
				tex, err := ed.contentPreview.LoadPreviewImage(id)
				must(err)
				verify(id, tex)
			}
			if original == nil {
				if !checkColor(false) {
					fail("expected red plastic in picker")
				}
				shot("picker")
				original, err = ed.contentPreview.LoadPreviewImage(first)
				must(err)
				save(first, "clear-coat")
				start = time.Now()
				ed.Events().OnContentChangesSaved.Execute(first)
				host.RunAfterFrames(3, wait)
				return
			}
			if pickerEntry(first).Children[0].Children[0].UIPanel.Background() != original {
				fail("replaced the live texture during save")
			}
			pickerEntry(first).UI.ExecuteEvent(ui.EventTypeClick)
			if selected != first {
				fail("picker changed the selected ID")
			}
			host.RunAfterFrames(5, func() {
				shot("stage")
				stage.Close()
				library.Open()
				el(library.Doc, first).UI.ExecuteEvent(ui.EventTypeClick)
			})
			host.RunAfterFrames(12, func() {
				shot("browser")
				openPicker()
			})
			host.RunAfterFrames(16, func() {
				tex, err := ed.contentPreview.LoadPreviewImage(first)
				must(err)
				verify(first, tex)
				pickerEntry(first).UI.ExecuteEvent(ui.EventTypeClick)
				ed.Events().OnContentPreviewGenerated.Execute(first)
			})
			studio := new(material_workspace.Workspace)
			host.RunAfterFrames(20, func() {
				library.Close()
				must(studio.Initialize(ed))
				studio.Open()
				host.Updater.AddUpdate(studio.Update)
				if !studio.OpenMaterial(first) {
					fail("could not open the existing Studio graph")
				}
				el(studio.Doc, "open").UI.ExecuteEvent(ui.EventTypeClick)
			})
			host.RunAfterFrames(25, func() {
				tile := pickerEntry(cc.Id())
				if b := tile.UIPanel.BorderSize(); b[2] != 0 || b[3] == 0 {
					fail(fmt.Sprint("expected bottom border on picker tile, got ", b))
				}
				tile.UI.ExecuteEvent(ui.EventTypeClick)
			})
			host.RunAfterFrames(30, func() {
				prompt := docs["confirm_prompt.go.html"]
				if prompt == nil {
					fail("no explanation for a native material")
				}
				message := prompt.GetElementsByClass("modalDescription")[0].InnerLabel().Text()
				if !strings.Contains(message, "no editable Studio graph") || !strings.Contains(message, "Open in editor") {
					fail(message)
				}
				shot("native")
				prompt.GetElementsByClass("cancel")[0].UI.ExecuteEvent(ui.EventTypeClick)
				info, err := studio.AutomationState()
				must(err)
				if info["id"] != first || len(ed.Cache().ListByType("Material")) != len(ids) {
					fail("selecting a native material changed the open document or material count")
				}
				studio.Shutdown()
				markup.InspectDocument = nil
				ed.cleanup()
				os.Exit(0)
			})
		})
	}
	host.RunAfterFrames(5, wait)
}
