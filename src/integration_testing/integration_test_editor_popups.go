//go:build editor && debug

package integration_testing

import (
	"os"

	"kaijuengine.com/editor/editor_logging"
	"kaijuengine.com/editor/editor_overlay/reference_viewer"
	"kaijuengine.com/editor/global_interface/status_bar"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() { tests["editor-popups"] = testEditorPopups }

// Both popups add rows at runtime. Exercise their templates after cloning and
// styling the rows, including a message received while the log is open.
func testEditorPopups(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	fs := ed.ProjectFileSystem()
	for _, path := range []string{"Content", "database/stock", "src"} {
		must(fs.MkdirAll(path, 0755))
	}
	must(ed.project.Settings.Save(fs))
	must(ed.project.Open(ed.projectDir))
	for _, name := range []string{"forest", "garden"} {
		must(fs.WriteFile("src/"+name+".go", []byte("package game\n// oak-tree\n"), 0644))
	}
	var doc *document.Document
	previous := markup.InspectDocument
	markup.InspectDocument = func(_ string, d *document.Document) { doc = d }
	var bar status_bar.StatusBar
	var logs editor_logging.Logging
	must(bar.Initialize(host, &logs, ed))
	logs.OnNewLog(editor_logging.Message{Time: "12:00:01", Category: "info", Message: "Opened stage Forest"})
	logs.OnNewLog(editor_logging.Message{Time: "12:00:02", Category: "warn", Message: "Terrain layer texture is missing, using fallback."})
	host.RunAfterFrames(6, func() {
		log, _ := doc.GetElementById("log")
		log.UI.ExecuteEvent(ui.EventTypeClick)
		logs.OnNewLog(editor_logging.Message{Time: "12:00:03", Category: "error", Message: "Unable to load material"})
	})
	host.RunAfterFrames(14, func() {
		takeScreenshotToFile(host, "integration_test_editor_log.png")
		list, _ := doc.GetElementById("logList")
		if len(list.Children) != 4 || !list.Children[3].UI.IsActive() || list.Children[0].UI.IsActive() {
			panic("expected three visible log entries and a hidden template")
		}
		doc.GetElementsByTagName("button")[0].UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(20, func() {
		if popup, _ := doc.GetElementById("logPopup"); popup.UI.IsActive() {
			panic("editor log did not close")
		}
		_, err := reference_viewer.Show(host, ed.Project(), "oak-tree")
		must(err)
		markup.InspectDocument = previous
	})
	host.RunAfterFrames(48, func() {
		takeScreenshotToFile(host, "integration_test_references.png")
		status, _ := doc.GetElementById("status")
		list, _ := doc.GetElementById("entryList")
		if status.UI.IsActive() || len(list.Children) != 4 || !list.Children[2].UI.IsActive() || !list.Children[3].UI.IsActive() {
			panic("expected two visible source references")
		}
		doc.GetElementsByClass("modalClose")[0].UI.ExecuteEvent(ui.EventTypeClick)
		ed.project.FileSystem().Close()
		ed.cleanup()
		os.Exit(0)
	})
}
