//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/editor/editor_overlay/sprite_editor"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["sprite-inputs"] = testSpriteInputs }

func testSpriteInputs(host *engine.Host) {
	var modal *document.Document
	previous := markup.InspectDocument
	markup.InspectDocument = func(_ string, doc *document.Document) { modal = doc }
	defer func() { markup.InspectDocument = previous }()
	overlay, err := sprite_editor.Show(host, sprite_editor.Config{
		TextureName: "panel.png",
		TextureData: makeTestNineSlicePanelPNG(),
		InitialMeta: &textures.TextureMeta{
			PixelsPerUnit: 100,
			NineSlice:     &textures.NineSlice{Left: 12},
		},
	})
	if err != nil {
		panic(err)
	}
	ppu, _ := modal.GetElementById("ppuInput")
	left, _ := modal.GetElementById("nsLeft")
	win := host.Window
	down := func() { win.Mouse.SetDown(hid.MouseButtonLeft) }
	up := func() { win.Mouse.SetUp(hid.MouseButtonLeft) }
	typeSeven := func() { win.Keyboard.SetKeyDownUp(hid.KeyboardKey7) }

	// Click beyond the last digit in the centered dialog.
	host.RunAfterFrames(8, func() { moveToPaintedCenter(host, ppu.UI) })
	host.RunAfterFrames(10, down)
	host.RunAfterFrames(12, up)
	host.RunAfterFrames(14, typeSeven)
	host.RunAfterFrames(16, func() {
		if got := ppu.UI.ToInput().Text(); got != "1007" {
			panic(fmt.Sprintf("click past PPU digits, then type 7: got %q, want 1007", got))
		}
		moveToPaintedCenter(host, left.UI)
	})

	// Drag back to the gap between the two border digits, then replace only the last one.
	host.RunAfterFrames(18, down)
	host.RunAfterFrames(20, func() {
		x, y, _, h := left.UI.ScreenBounds()
		layout, input := left.UI.Layout(), left.UI.ToInput()
		x += float32(layout.Border().Left() + layout.Padding().Left())
		x += host.FontCache().MeasureString(input.FontFace(), "1", input.FontSize())
		win.Mouse.SetPosition(x, y+h/2, float32(win.Width()), float32(win.Height()))
	})
	host.RunAfterFrames(23, up)
	host.RunAfterFrames(24, func() { takeScreenshotToFile(host, "integration_test_sprite_inputs.png") })
	host.RunAfterFrames(25, typeSeven)
	host.RunAfterFrames(27, func() {
		if got := left.UI.ToInput().Text(); got != "17" {
			panic(fmt.Sprintf("select last left border digit, then type 7: got %q, want 17", got))
		}
		overlay.Close()
		os.Exit(0)
	})
}
