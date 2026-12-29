//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"strings"

	"kaijuengine.com/editor/editor_logging"
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_overlay/input_prompt"
	"kaijuengine.com/editor/editor_overlay/reference_viewer"
	"kaijuengine.com/editor/global_interface/status_bar"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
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
	var stream logging.LogStream
	logs.Initialize(host, &stream)
	stream.OnInfo.Execute(`time=2026-01-01T12:00:01Z level=INFO msg="Opened stage Forest"`)
	must(bar.Initialize(host, &logs, ed))
	checkCounts := func(errors, warnings, infos string) {
		for id, want := range map[string]string{"errorCount": errors, "warnCount": warnings, "infoCount": infos} {
			el, _ := doc.GetElementById(id)
			if got := el.InnerLabel().Text(); got != want {
				panic(fmt.Sprintf("%s = %s, want %s", id, got, want))
			}
		}
	}
	logs.OnNewLog(editor_logging.Message{Time: "12:00:02", Category: "warn", Message: "Terrain layer texture is missing, using fallback."})
	host.RunAfterFrames(4, func() {
		checkCounts("0", "1", "1")
		warn, _ := doc.GetElementById("warnCount")
		moveToPaintedCenter(host, warn.UI)
	})
	host.RunAfterFrames(6, func() { host.Window.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(8, func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(11, func() {
		if popup, _ := doc.GetElementById("logPopup"); !popup.UI.IsActive() {
			panic("clicking the warning count did not open the log")
		}
		logs.OnNewLog(editor_logging.Message{Time: "12:00:03", Category: "error", Message: "Unable to load material"})
	})
	host.RunAfterFrames(16, func() {
		checkCounts("1", "1", "1")
		takeScreenshotToFile(host, "integration_test_editor_log.png")
		list, _ := doc.GetElementById("logList")
		if len(list.Children) != 2 || !list.Children[1].UI.IsActive() || list.Children[0].UI.IsActive() || !strings.Contains(list.Children[1].InnerLabel().Text(), "Terrain") {
			panic("warning view should show only the terrain warning")
		}
		click := func(id string) { el, _ := doc.GetElementById(id); el.UI.ExecuteEvent(ui.EventTypeClick) }
		click("allLogs")
		if len(list.Children) != 4 || !list.Children[3].UI.IsActive() {
			panic("all logs should include the live error")
		}
		search, _ := doc.GetElementById("logSearch")
		search.UI.ToInput().SetText("  MATERIAL ")
		search.UI.ExecuteEvent(ui.EventTypeChange)
		if !strings.Contains(list.Children[1].InnerLabel().Text(), "material") || list.Children[2].UI.IsActive() {
			panic("log search should isolate the matching error")
		}
		search.UI.ToInput().SetText("")
		search.UI.ExecuteEvent(ui.EventTypeChange)
		if !list.Children[3].UI.IsActive() {
			panic("clearing log search lost rows")
		}
		click("closeLog")
	})
	host.RunAfterFrames(20, func() {
		if popup, _ := doc.GetElementById("logPopup"); popup.UI.IsActive() {
			panic("editor log did not close")
		}
		for range 100 {
			logs.OnNewLog(editor_logging.Message{Category: "debug", Message: "Loading assets"})
		}
	})
	host.RunAfterFrames(23, func() {
		logs.OnNewLog(editor_logging.Message{Category: "warn", Message: strings.Repeat("Missing texture ", 30)})
	})
	var navigated string
	host.RunAfterFrames(28, func() {
		checkCounts("1", "2", "101")
		takeScreenshotToFile(host, "integration_test_editor_counts.png")
		all, _ := doc.GetElementById("log")
		all.UI.ExecuteEvent(ui.EventTypeClick)
		collapse, _ := doc.GetElementById("collapseLogs")
		collapse.UI.ToCheckbox().SetCheckedWithoutEvent(true)
		collapse.UI.ExecuteEvent(ui.EventTypeChange)
		list, _ := doc.GetElementById("logList")
		if !strings.Contains(list.Children[1].InnerLabel().Text(), "×99") {
			panic("expected collapsed debug burst")
		}
		clearLogs, _ := doc.GetElementById("clearLogs")
		clearLogs.UI.ExecuteEvent(ui.EventTypeClick)
		checkCounts("0", "0", "0")
		closeLog, _ := doc.GetElementById("closeLog")
		closeLog.UI.ExecuteEvent(ui.EventTypeClick)
		viewer, err := reference_viewer.Show(host, ed.Project(), "oak-tree")
		must(err)
		viewer.OnNavigate = func(root, ref project.ContentReference) { navigated = ref.Id }
		markup.InspectDocument = previous
	})
	host.RunAfterFrames(48, func() {
		takeScreenshotToFile(host, "integration_test_references.png")
		status, _ := doc.GetElementById("status")
		list, _ := doc.GetElementById("entryList")
		if status.UI.IsActive() || len(list.Children) != 4 || !list.Children[2].UI.IsActive() || !list.Children[3].UI.IsActive() {
			panic("expected two visible source references")
		}
		count, _ := doc.GetElementById("resultCount")
		if count.InnerLabel().Text() != "2 sources" {
			panic("unexpected reference count")
		}
		list.Children[2].Children[0].Children[3].UI.ExecuteEvent(ui.EventTypeClick)
		if !strings.HasSuffix(navigated, ".go") {
			panic("reference didn't navigate to source")
		}
	})
	var choice string
	openMenu := func() {
		_, err := context_menu.Show(host, []context_menu.ContextMenuOption{
			{Label: "Open", Shortcut: "Ctrl+O", Call: func() { choice = "open" }},
			{Label: "Delete", Destructive: true, Call: func() { choice = "delete" }},
		}, host.Window.Cursor.ScreenPosition(), func() {})
		must(err)
	}
	host.RunAfterFrames(51, openMenu)
	host.RunAfterFrames(54, func() {
		host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyUp)
		host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyDown)
		host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyEnter)
	})
	host.RunAfterFrames(58, func() {
		if choice != "open" || context_menu.IsOpen() {
			panic("menu keyboard navigation failed")
		}
		openMenu()
		host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyEscape)
	})
	host.RunAfterFrames(62, func() {
		if context_menu.IsOpen() {
			panic("Escape did not dismiss menu")
		}
		_, err := input_prompt.Show(host, input_prompt.Config{Title: "Test", OnCancel: func() { choice = "cancel" }})
		must(err)
		host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyEscape)
	})
	host.RunAfterFrames(66, func() {
		if choice != "cancel" {
			panic("Escape did not cancel input prompt")
		}
		ed.project.FileSystem().Close()
		ed.cleanup()
		os.Exit(0)
	})
}
