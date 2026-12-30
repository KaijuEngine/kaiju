//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"strconv"

	"kaijuengine.com/editor/editor_overlay/sprite_editor"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["sprite-guides"] = testSpriteGuides }

func testSpriteGuides(host *engine.Host) {
	var modal *document.Document
	var saved *textures.TextureMeta
	open := func(meta *textures.TextureMeta) {
		previous := markup.InspectDocument
		markup.InspectDocument = func(_ string, doc *document.Document) { modal = doc }
		defer func() { markup.InspectDocument = previous }()
		_, err := sprite_editor.Show(host, sprite_editor.Config{
			TextureName: "panel.png", TextureData: makeTestNineSlicePanelPNG(),
			InitialTab: sprite_editor.TabNineSlice, InitialMeta: meta,
			OnSave: func(m *textures.TextureMeta) { saved = m },
		})
		if err != nil {
			panic(err)
		}
	}
	open(&textures.TextureMeta{Sprites: []textures.SpriteRect{
		{Key: "inset", Name: "Inset", X: 6, Y: 8, Width: 32, Height: 28},
	}})
	get := func(id string) *ui.UI {
		el, ok := modal.GetElementById(id)
		if !ok || !el.UI.IsActive() {
			panic("missing " + id)
		}
		return el.UI
	}
	check := func(side string, want int, enabled bool) {
		if got := get("ns" + side).ToInput().Text(); got != strconv.Itoa(want) {
			panic(fmt.Sprintf("%s border = %s, want %d", side, got, want))
		}
		if get("nsEnabled").ToCheckbox().IsChecked() != enabled {
			panic("incorrect nine-slice enabled state")
		}
	}
	win := host.Window
	frame := 10
	then := func(fn func()) { host.RunAfterFrames(frame, fn); frame += 3 }
	drag := func(side string, dx, dy float32, beforeRelease func()) {
		var x, y, zoom float32
		then(func() {
			point := moveToPaintedCenter(host, get("sliceHandle"+side))
			x, y = float32(point.X), float32(point.Y)
			_, _, width, _ := get("canvasTex").ScreenBounds()
			zoom = width / 48
		})
		then(func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		for _, fraction := range []float32{.5, 1} {
			then(func() {
				win.Mouse.SetPosition(x+dx*zoom*fraction, y+dy*zoom*fraction, float32(win.Width()), float32(win.Height()))
			})
		}
		then(func() {
			if beforeRelease != nil {
				beforeRelease()
			}
			win.Mouse.SetUp(hid.MouseButtonLeft)
		})
	}
	if err := os.MkdirAll(".cache/sprite", 0755); err != nil {
		panic(err)
	}
	then(func() {
		check("Left", 0, false)
		takeScreenshotToFile(host, ".cache/sprite/edges.png")
	})
	drag("Left", 12, 0, func() { check("Left", 12, true) })
	drag("Left", -12, 0, nil)
	then(func() {
		check("Left", 0, false)
		win.Keyboard.SetKeyDown(hid.KeyboardKeyLeftCtrl)
		win.Keyboard.SetKeyDown(hid.KeyboardKeyZ)
		win.Keyboard.SetKeyUp(hid.KeyboardKeyZ)
		win.Keyboard.SetKeyUp(hid.KeyboardKeyLeftCtrl)
	})
	then(func() { check("Left", 12, true) })
	drag("Right", -12, 0, nil)
	drag("Left", 32, 0, func() {
		check("Left", 36, true) // Clamped at the right guide.
		win.Keyboard.SetKeyDown(hid.KeyboardKeyEscape)
		win.Keyboard.SetKeyUp(hid.KeyboardKeyEscape)
	})
	then(func() { check("Left", 12, true) })
	drag("Top", 0, 12, nil)
	drag("Bottom", 0, -12, nil)
	then(func() {
		for _, side := range []string{"Left", "Right", "Top", "Bottom"} {
			check(side, 12, true)
		}
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, ".cache/sprite/guides.png"); err != nil {
			panic(err)
		}
		// The panel's three-pixel gold rim must be visible in the stretched preview.
		x, y, w, _ := get("nineSlicePreview").ScreenBounds()
		if c := img.RGBAAt(int(x+w/2), int(y)+1); c.R < 200 || c.G < 160 || c.B > 150 {
			panic(fmt.Sprintf("missing gold preview rim, got %v", c))
		}
		get("saveSprite").ExecuteEvent(ui.EventTypeClick)
	})
	want := textures.NineSlice{Top: 12, Right: 12, Bottom: 12, Left: 12}
	reopen := func(want textures.NineSlice) {
		if saved == nil || saved.NineSlice == nil || *saved.NineSlice != want {
			panic(fmt.Sprintf("saved texture slice should be %+v", want))
		}
		raw, err := saved.MarshalCompact()
		if err != nil {
			panic(err)
		}
		meta, err := textures.ParseTextureMeta(raw)
		if err != nil {
			panic(err)
		}
		open(meta)
	}
	setScale := func(text string) {
		input := get("nsScale")
		input.ToInput().SetTextWithoutEvent(text)
		input.ExecuteEvent(ui.EventTypeSubmit)
	}
	then(func() { reopen(want) })
	then(func() {
		if get("nsPreserve").ToCheckbox().IsChecked() {
			panic("existing slices should keep the background fill")
		}
		get("nsPreserve").ToCheckbox().SetChecked(true)
	})
	then(func() { setScale("44%") })
	then(func() {
		check("Top", 12, true)
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, ".cache/sprite/scaled.png"); err != nil {
			panic(err)
		}
		// At 44% the three-pixel rim ends before the third pixel.
		x, y, w, _ := get("nineSlicePreview").ScreenBounds()
		if c := img.RGBAAt(int(x+w/2), int(y)+2); c.B < 160 || c.R > 120 {
			panic(fmt.Sprintf("expected blue inside scaled preview rim, got %v", c))
		}
		get("saveSprite").ExecuteEvent(ui.EventTypeClick)
	})
	then(func() {
		scaled := want
		scaled.DisplayScale = .44
		scaled.PreserveTransparency = true
		reopen(scaled)
	})
	then(func() {
		if got := get("nsScale").ToInput().Text(); got != "0.44" {
			panic("incorrect display scale after reopening: " + got)
		}
		if !get("nsPreserve").ToCheckbox().IsChecked() {
			panic("preserve transparency lost after reopening")
		}
		get("nsPreserve").ToCheckbox().SetChecked(false)
	})
	then(func() {
		setScale("1")
		get("saveSprite").ExecuteEvent(ui.EventTypeClick)
	})
	then(func() { reopen(want) })
	then(func() {
		check("Top", 12, true)
		get("sliceScope").ToSelect().PickOptionByLabel("sprite")
	})
	then(func() {
		check("Top", 0, false)
		get("nsRepeat").ToSelect().PickOptionByLabel("repeat")
	})
	drag("Top", 0, 5, nil)
	then(func() {
		check("Top", 5, true)
		get("saveSprite").ExecuteEvent(ui.EventTypeClick)
		sprite := saved.Sprites[0].NineSlice
		if *saved.NineSlice != want || sprite == nil || sprite.Top != 5 || sprite.Repeat != "repeat" {
			panic("sprite and texture guides should be independent")
		}
		os.Exit(0)
	})
}
