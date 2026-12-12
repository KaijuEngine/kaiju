//go:build editor

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"strings"

	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
)

func init() { tests["settings-inputs"] = testSettingsInputs }

func testSettingsInputs(host *engine.Host) {
	man := new(ui.Manager)
	man.Init(host)
	cache := content_database.New()
	settings := project.Settings{Name: "Mesh Test", EntryPointStage: "af705082-bce6-4efa-aa5e-f4588f537933"}
	fields := common_workspace.ReflectUIStructure(&cache, &settings, "", nil)
	doc, err := markup.DocumentFromHTMLAsset(man, "editor/ui/workspace/settings_workspace.go.html",
		map[string]any{"Project": fields, "Editor": common_workspace.DataUISection{}}, nil)
	if err != nil {
		panic(err)
	}
	for _, id := range []string{"editorSettingsBox", "workspaceSettingsBox", "keyboardSettingsBox", "pluginSettingsBox"} {
		box, _ := doc.GetElementById(id)
		box.UI.Hide()
	}
	box, _ := doc.GetElementById("projectSettingsBox")
	inputs := box.FindElementsByTag("input")
	name, empty := inputs[0].UI.ToInput(), inputs[2].UI.ToInput()
	empty.SetPlaceholder(settings.Name)
	// New Project also focuses its first field before CSS layout has run.
	initialFocus := inputs[len(inputs)-1].UI.ToInput()
	initialFocus.Focus()

	host.RunAfterFrames(12, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err = writeScreenshotImage(img, "integration_test_settings_inputs.png"); err != nil {
			panic(err)
		}
		for _, input := range []*ui.Input{name, empty} {
			field := elementBoundsRectangle(host, img.Bounds(), input.Base())
			var ink image.Rectangle
			for y := field.Min.Y; y < field.Max.Y; y++ {
				for x := field.Min.X; x < field.Max.X; x++ {
					c := img.RGBAAt(x, y)
					if min(c.R, c.G, c.B) > 100 {
						ink = ink.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			layout := input.Base().Layout()
			left := ink.Min.X - field.Min.X
			wantLeft := int(layout.Border().Left() + layout.Padding().Left())
			top, bottom := ink.Min.Y-field.Min.Y, field.Max.Y-ink.Max.Y
			if ink.Empty() || left < wantLeft-1 || left > wantLeft+3 || top < bottom-3 || top > bottom+3 {
				panic(fmt.Errorf("input text %v in field %v: left inset %d (expected %d), top/bottom gaps %d/%d", ink, field, left, wantLeft, top, bottom))
			}
		}
		if initialFocus.Cursor().Base().Layout().Offset().X() != initialFocus.Base().Layout().Padding().Left() {
			panic("the initially focused field did not position its caret at the text inset")
		}
		name.Focus()
		name.SetCursorOffset(0)
	})
	host.RunAfterFrames(16, func() {
		layout := name.Base().Layout()
		caret := name.Cursor().Base().Layout()
		if caret.Offset().X() != layout.Padding().Left() ||
			name.Label().Base().Layout().Offset().X() != caret.Offset().X() {
			panic("the initial caret and text have different left insets")
		}
		text := strings.Repeat("M", 160)
		name.SetText(text)
		name.SetCursorOffset(len(text))
	})
	host.RunAfterFrames(20, func() {
		layout := name.Base().Layout()
		caret := name.Cursor().Base().Layout()
		right := caret.Offset().X() + caret.PixelSize().Width()
		want := layout.Padding().Left() + layout.ContentSize().Width()
		if right < want-1 || right > want+1 || name.Label().Base().Layout().Offset().X() >= 0 {
			panic(fmt.Errorf("long value did not scroll to the caret at the content edge: got %g, want %g", right, want))
		}
		os.Exit(0)
	})
}
