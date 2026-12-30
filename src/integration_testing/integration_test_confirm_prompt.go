//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"strings"

	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
)

func init() { tests["confirm-prompt-long"] = testConfirmPromptLong }

// A long tag can wrap the title while the list of affected files scrolls.
// The confirmation buttons must remain accessible at either end of the list.
func testConfirmPromptLong(host *engine.Host) {
	host.Window.EnableScriptedInput()
	var doc *document.Document
	previous := markup.InspectDocument
	defer func() { markup.InspectDocument = previous }()
	markup.InspectDocument = func(_ string, d *document.Document) { doc = d }
	var files strings.Builder
	for i := range 60 {
		fmt.Fprintf(&files, "Content/Environment/Trees/Oak_%02d.glb\n", i)
	}
	confirmed := 0
	_, err := confirm_prompt.Show(host, confirm_prompt.Config{
		Title:       "Delete content with tag 'environment_imported_deciduous_tree_models'?",
		Description: "The following files will be removed.\n\n" + files.String(),
		ConfirmText: "Delete", CancelText: "Cancel",
		OnConfirm: func() { confirmed++ },
	})
	if err != nil {
		panic(err)
	}
	fields := doc.GetElementsByClass("modalFields")[0].UIPanel
	confirm := doc.GetElementsByClass("confirm")[0].UI
	host.RunAfterFrames(8, func() {
		takeScreenshotToFile(host, "integration_test_confirm_prompt_long.png")
		title := doc.GetElementsByClass("modalTitle")[0].InnerLabel()
		if float32(title.Base().Layout().PixelSize().Y()) < 1.6*title.FontSize() || fields.MaxScroll().Y() <= 0 {
			panic("expected a wrapped title and a scrollable description")
		}
		moveToPaintedCenter(host, confirm)
		fields.SetScrollY(float32(fields.MaxScroll().Y()))
	})
	host.RunAfterFrames(14, func() {
		if fields.ScrollY() <= 0 {
			panic("confirmation description did not scroll")
		}
		host.Window.Mouse.SetDown(hid.MouseButtonLeft)
	})
	host.RunAfterFrames(16, func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(22, func() {
		if confirmed != 1 {
			panic("expected one confirmation after scrolling")
		}
		os.Exit(0)
	})
}
