//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"kaijuengine.com/editor/editor_logging"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_workspace/content_workspace"
	"kaijuengine.com/editor/global_interface/status_bar"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
)

func init() { tests["editor-selection"] = testEditorSelection }

func testEditorSelection(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	var doc *document.Document
	previous := markup.InspectDocument
	inspect := func(_ string, d *document.Document) { doc = d }
	markup.InspectDocument = inspect
	bar := new(status_bar.StatusBar)
	logs := new(editor_logging.Logging)
	if err := bar.Initialize(host, logs, ed); err != nil {
		panic(err)
	}
	markup.InspectDocument = previous
	msg := editor_logging.Message{Time: "12:34:56", Message: "Cannot load Content/Scène.glb", Category: "error"}
	logs.OnNewLog(msg)
	win := host.Window
	at := host.RunAfterFrames
	shortcut := func(key hid.KeyboardKey) {
		modifier := hid.KeyboardKeyLeftCtrl
		if runtime.GOOS == "darwin" {
			modifier = hid.KeyboardKeyLeftMeta
		}
		win.Keyboard.SetKeyDown(modifier)
		win.Keyboard.SetKeyDownUp(key)
		win.Keyboard.SetKeyUp(modifier)
	}
	checkCopy := func(want string) {
		defer win.CopyToClipboard(win.ClipboardContents())
		shortcut(hid.KeyboardKeyC)
		if win.ClipboardContents() != want {
			panic("clipboard did not match selected text")
		}
	}
	var line *ui.Label
	move := func(dx float32) {
		m := line.Base().PaintModel()
		x := float32(win.Width())/2 + m[12] - m[0]/2 + dx*host.UIScale()
		y := float32(win.Height())/2 - m[13]
		win.Mouse.SetPosition(x, y, float32(win.Width()), float32(win.Height()))
	}
	at(5, func() {
		log, _ := doc.GetElementById("log")
		if log.InnerLabel().IsSelectable() {
			panic("status bar click must open the log")
		}
		moveToPaintedCenter(host, log.InnerLabel().Base())
	})
	at(7, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	at(9, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	at(15, func() {
		list, _ := doc.GetElementById("logList")
		line = list.Children[len(list.Children)-1].InnerLabel()
		if !line.Base().IsActive() || !line.IsSelectable() || line.Text() != msg.ToString() {
			panic(fmt.Sprintf("log row %q active=%t selectable=%t", line.Text(), line.Base().IsActive(), line.IsSelectable()))
		}
		move(1)
	})
	at(17, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	at(20, func() { move(65) })
	at(23, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	at(26, func() {
		got := line.SelectedText()
		if !line.Base().IsActive() || !strings.HasPrefix(got, "12:") || got == line.Text() {
			panic(fmt.Sprintf("drag selected %q, active=%t", got, line.Base().IsActive()))
		}
		checkCopy(got)
		takeScreenshotToFile(host, "integration_test_editor_selection.png")
		shortcut(hid.KeyboardKeyA)
		if line.SelectedText() != msg.ToString() {
			panic("select all missed log text")
		}
		checkCopy(msg.ToString())
		popup, _ := doc.GetElementById("logPopup")
		popup.UI.ExecuteEvent(ui.EventTypeClick)
		checkCopy(win.ClipboardContents())
	})

	// Click, select all and copy each read-only value.
	selectLabel := func(frame int, get func() *ui.Label) {
		var line *ui.Label
		at(frame, func() {
			line = get()
			moveToPaintedCenter(host, line.Base())
		})
		at(frame+2, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		at(frame+4, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
		at(frame+6, func() {
			shortcut(hid.KeyboardKeyA)
			if !line.IsSelectable() || line.Text() == "" || line.SelectedText() != line.Text() {
				panic(fmt.Sprintf("selection failed for %q, got %q", line.Text(), line.SelectedText()))
			}
			checkCopy(line.Text())
		})
	}
	label := func(id string) *ui.Label {
		e, _ := doc.GetElementById(id)
		return e.InnerLabel()
	}
	content := new(content_workspace.ContentWorkspace)
	at(29, func() {
		if err := content.Initialize(ed); err != nil {
			panic(err)
		}
		content.Open()
		doc = content.Doc
		details, _ := doc.GetElementById("rightBody")
		details.UI.Show()
		label("sourcePath").SetText("Content/Scène.glb")
		label("entrySize").SetText("12.5 KB")
	})
	selectLabel(35, func() *ui.Label { return label("sourcePath") })
	selectLabel(44, func() *ui.Label { return label("entrySize") })
	var prompt *confirm_prompt.ConfirmPrompt
	at(52, func() {
		content.Close()
		markup.InspectDocument = inspect
		prompt, err = confirm_prompt.Show(host, confirm_prompt.Config{
			Title: "Import failed", Description: msg.Message, CancelText: "Close",
		})
		markup.InspectDocument = previous
		if err != nil {
			panic(err)
		}
	})
	selectLabel(58, func() *ui.Label { return doc.GetElementsByClass("modalDescription")[0].InnerLabel() })
	at(66, func() {
		prompt.Close()
		man := new(ui.Manager)
		man.Init(host)
		doc, err = markup.DocumentFromHTMLAsset(man, "editor/ui/global/console.go.html", nil, nil)
		if err != nil {
			panic(err)
		}
		input, _ := doc.GetElementById("consoleInput")
		input.UI.ToInput().Focus()
	})
	selectLabel(72, func() *ui.Label { return label("consoleContent") })
	at(81, func() {
		ed.cleanup()
		os.Exit(0)
	})
}
