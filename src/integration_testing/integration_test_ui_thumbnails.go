//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/editor/editor_workspace/content_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/editor/editor_workspace/ui_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/rendering"
)

func init() { tests["ui-thumbnails"] = testUIThumbnails }

func testUIThumbnails(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	must := func(err error) {
		if err != nil {
			ed.cleanup()
			panic(err)
		}
	}
	fs := ed.ProjectFileSystem()
	must(fs.MkdirAll("Content", 0755))
	must(ed.Cache().SetFolder("Content"))
	const screen = `<kui version="1"><prop name="title" type="string" default="DEPARTURE"/>
	<style>
	body { margin: 0; background-color: #102139; color: white; }
	.card { position: absolute; left: 8vw; top: 12vh; width: 84vw; height: 76vh;
	      background-color: #ce3548; border-radius: 48px; }
	.title { position: absolute; left: 56px; top: 50px; font-size: 56px; }
	.time { position: absolute; left: 48px; top: 144px; font-size: 172px; }
	.track { position: absolute; left: 56px; bottom: 72px; width: 75vw; height: 12px; background-color: white; }
	@media (max-width: 760px) { .card { background-color: blue; } }
	</style><body key="root"><div key="card" class="card">
	<div key="title" class="title">{title}</div><div key="clock" class="time">18:42</div>
	<div key="track" class="track"></div></div></body></kui>`
	item, err := db.CreateDocumentAt(fs, ed.Cache(), "Content/Board.kui", []byte(screen))
	must(err)
	id := item.Id()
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
	var selected string
	_, err = content_selector.Show(ed, item.Config.Type, func(id string) { selected = id }, nil)
	must(err)
	markup.InspectDocument = nil
	art, ok := docs["content_selector_overlay.go.html"].GetElementById("preview-" + id)
	if !ok {
		must(fmt.Errorf("missing UI preview in picker"))
	}
	// Use the real Studio save handler, including its change notification.
	studio := new(ui_workspace.UIWorkspace)
	must(studio.Initialize(ed))
	studio.Close()
	ed.Events().OnRequestOpenUI.Execute(id)
	save := func(source string) {
		input, _ := studio.Doc.GetElementById("source")
		input.UI.ToTextArea().SetTextWithoutEvent(source)
		button, _ := studio.Doc.GetElementById("save")
		button.UI.ExecuteEvent(ui.EventTypeClick)
		ed.Events().OnRequestOpenUI.Execute(id)
		snap, err := studio.StudioSnapshot()
		must(err)
		if snap.Document.ID() != id || snap.Document.Dirty() || snap.Document.Source() != source {
			must(fmt.Errorf("UI Studio did not reopen the saved screen"))
		}
		studio.Close()
	}
	start := time.Now()
	var original *rendering.Texture
	var check func()
	check = func() {
		if time.Since(start) > 30*time.Second {
			must(fmt.Errorf("timed out waiting for UI thumbnail (after save: %v)", original != nil))
		}
		if !art.HasClass("ready") {
			host.RunAfterFrames(3, check)
			return
		}
		img, err := captureScreenshotImage(host)
		must(err)
		panel := art.Children[0]
		m := panel.UI.PaintModel()
		c := img.RGBAAt(host.Window.Width()/2+int(m[12]+m[0]*.25), host.Window.Height()/2-int(m[13]))
		if (original == nil && int(c.R)-int(c.G) < 60) || (original != nil && int(c.G)-int(c.R) < 60) {
			host.RunAfterFrames(3, check)
			return
		}
		tex := panel.UIPanel.Background()
		tile, ok := library.Doc.GetElementById(id)
		entry, found := docs["stage_workspace_content.go.html"].GetElementById(id)
		if !ok || !found || !tile.Children[0].HasClass("ready") ||
			tile.Children[0].Children[0].UIPanel.Background() != tex || entry.Children[0].UIPanel.Background() != tex {
			must(fmt.Errorf("Stage, Content and picker must share the rendered screen"))
		}
		if original == nil {
			original = tex
			must(writeScreenshotImage(img, "integration_test_ui_thumbnails_picker.png"))
			save(strings.Replace(screen, "#ce3548", "#189c71", 1))
			host.RunAfterFrames(4, check)
			return
		}
		if tex != original {
			must(fmt.Errorf("save replaced the live UI texture"))
		}
		art.Parent.Value().UI.ExecuteEvent(ui.EventTypeClick)
		if selected != id {
			must(fmt.Errorf("picker returned %q instead of %q", selected, id))
		}
		host.RunAfterFrames(6, func() {
			takeScreenshotToFile(host, "integration_test_ui_thumbnails_stage.png")
			stage.Close()
			library.Open()
			tile.UI.ExecuteEvent(ui.EventTypeClick)
		})
		host.RunAfterFrames(14, func() {
			takeScreenshotToFile(host, "integration_test_ui_thumbnails_browser.png")
			save(screen)
			studio.Shutdown()
			ed.Events().OnContentPreviewGenerated.Add(func(changed string) {
				if changed == id {
					ed.cleanup()
					os.Exit(0)
				}
			})
			host.RunAfterTime(20*time.Second, func() { must(fmt.Errorf("missing restored UI thumbnail")) })
		})
	}
	host.RunAfterFrames(8, check)
}
