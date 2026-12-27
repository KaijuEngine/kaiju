//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"strings"
	"time"

	"kaijuengine.com/editor/editor_workspace/ui_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() { tests["ui-samples"] = testUIStudioSamples }

// Open through the same event as a double-click in Content. Exercise the
// source panel and native preview worker without touching a user project.
func testUIStudioSamples(host *engine.Host) {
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
	const screen = `<kui version="1">
		<prop name="title" type="string"/>
		<prop name="message" type="string"/>
		<prop name="showDetails" type="bool" default="false"/>
		<prop name="action" type="string" default="Continue"/>
		<style>
			body { background-color: #101e34; color: white; }
			.card { margin: 16vh 20vw; padding: 48px; background-color: #294863; }
			.title { font-size: 44px; }
			.message { font-size: 24px; margin: 22px 0; }
		</style>
		<body key="root"><div key="panel" class="card">
			<div key="header" class="title">{title}</div>
			<div key="text" class="message">{message}</div>
			<div key="extra" if="showDetails">Extra</div>
			<button key="next">{action}</button>
		</div></body></kui>`
	item, err := db.CreateDocumentAt(ed.ProjectFileSystem(), ed.Cache(), "Content/Notice.kui", []byte(screen))
	must(err)
	w := new(ui_workspace.UIWorkspace)
	must(w.Initialize(ed))
	w.Open()
	host.Updater.AddUpdate(w.Update)
	host.SetFrameRateLimit(60)
	get := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			must(fmt.Errorf("missing %s", id))
		}
		return e
	}
	click := func(id string) { get(id).UI.ExecuteEvent(ui.EventTypeClick) }
	ed.Events().OnRequestOpenUI.Execute(item.Id())
	snap, err := w.StudioSnapshot()
	must(err)
	if snap.Document.Dirty() || len(snap.Data) != 2 || snap.Data["title"] != "title" || snap.Data["message"] != "message" {
		must(fmt.Errorf("expected only required inputs, got %v", snap.Data))
	}
	must(os.MkdirAll(capturePath("ui"), 0755))
	start := time.Now()
	var wait func()
	retry := false
	wait = func() {
		ready, dirty := w.AutomationPreviewStatus()
		if !ready {
			if time.Since(start) > 30*time.Second {
				must(fmt.Errorf("preview timed out: %s", get("status").InnerLabel().Text()))
			}
			host.RunAfterFrames(2, wait)
			return
		}
		if dirty || get("previewError").UI.IsActive() {
			must(fmt.Errorf("unexpected source changes or lingering error"))
		}
		if retry {
			snap, err := w.StudioSnapshot()
			must(err)
			if snap.Data["title"] != "Arrival" || snap.Document.Source() != screen {
				must(fmt.Errorf("edited sample or original document lost"))
			}
			w.Shutdown()
			ed.cleanup()
			fmt.Println("ui-samples passed")
			os.Exit(0)
		}
		host.RunAfterFrames(5, func() {
			takeScreenshotToFile(host, capturePath("ui/generated-sample.png"))
			click("codeMode")
			get("sample").UI.ToTextArea().SetTextWithoutEvent(`{"title":"Arrival"}`)
			click("applyCode")
			host.RunAfterFrames(6, func() {
				takeScreenshotToFile(host, capturePath("ui/sample-error.png"))
				if !get("previewError").UI.IsActive() || !strings.Contains(get("previewErrorText").InnerLabel().Text(), "missing property \"message\"") {
					must(fmt.Errorf("expected canvas error for missing message, active=%t, text=%q, footer=%q", get("previewError").UI.IsActive(), get("previewErrorText").InnerLabel().Text(), get("status").InnerLabel().Text()))
				}
				click("codeMode")
				get("sample").UI.ToTextArea().SetTextWithoutEvent(`{"title":"Arrival","message":"Ready"}`)
				click("applyCode")
				retry = true
				host.RunAfterFrames(5, wait)
			})
		})
	}
	host.RunAfterFrames(5, wait)
}
