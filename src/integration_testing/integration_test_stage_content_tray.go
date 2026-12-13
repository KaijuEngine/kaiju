//go:build editor

package integration_testing

import (
	"fmt"
	"image"
	"os"

	"kaijuengine.com/editor/editor_workspace/content_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() { tests["stage-content-tray"] = integrationTestStageContentTray }

func hideStageTrayOverlays(tray *document.Document) {
	for _, id := range []string{"dragPreview", "shelfEmpty", "filterArea", "tagTemplate", "entryTemplate"} {
		hideStageHierarchyElement(tray, id)
	}
}

func integrationTestStageContentTray(host *engine.Host) {
	man := new(ui.Manager)
	man.Init(host)
	load := func(asset string, data any) *document.Document {
		doc, err := markup.DocumentFromHTMLAsset(man, "editor/ui/"+asset, data, stageHierarchyNoopFuncs())
		if err != nil {
			panic(err)
		}
		return doc
	}
	menu := load("global/menu_bar.go.html", map[string]any{
		"WorkspaceTabs": []map[string]string{{"ID": "stage", "DisplayName": "Stage"}},
		"ActiveTabID":   "stage",
	})
	for _, popup := range menu.GetElementsByClass("popup") {
		popup.UI.Hide()
	}
	stage := load("workspace/stage_workspace.go.html", stageViewportUIData())
	hideStageHierarchyElement(stage, "ftdePrompt")
	toggle, _ := stage.GetElementById("dimensionToggle")
	tray := load("workspace/stage_workspace_content.go.html", stageViewportUIData())
	hideStageTrayOverlays(tray)
	template, _ := tray.GetElementById("entryTemplate")
	names := []string{"Generator", "Propeller", "Albedo"}
	entries := tray.DuplicateElementRepeatWithoutApplyStyles(template, len(names))
	for i, entry := range entries {
		tray.SetElementIdWithoutApplyStyles(entry, names[i])
		entry.Children[1].InnerLabel().SetText(names[i])
		kind := "Mesh"
		if i == 2 {
			kind = "Texture"
		}
		entry.Children[2].InnerLabel().SetText(content_workspace.TypeIcon(kind))
		entry.Children[4].InnerLabel().SetText(kind)
		entry.Children[3].UI.SetVisibility(kind == "Mesh")
	}
	tray.ApplyStyles()
	host.RunAfterFrames(12, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, "integration_test_stage_content_tray.png"); err != nil {
			panic(err)
		}
		rect := func(el *document.Element) image.Rectangle {
			return elementBoundsRectangle(host, img.Bounds(), el.UI)
		}
		// Nested fractional transforms can round a shared edge to adjacent pixels.
		near := func(a, b int) bool { return a >= b-1 && a <= b+1 }
		bar := rect(menu.GetElementsByClass("bar")[0])
		if rect(toggle).Min.Y <= bar.Max.Y {
			panic(fmt.Errorf("dimension toggle %v overlaps menu bar %v", rect(toggle), bar))
		}
		for i, entry := range entries {
			tile := rect(entry)
			preview, caption := rect(entry.Children[0]), rect(entry.Children[1])
			badge, expand := rect(entry.Children[2]), rect(entry.Children[3])
			side := 70
			switch width := float32(host.Window.Width()) / host.UIScale(); {
			case width <= 1050:
				side = 56
			case width >= 1400:
				side = 94
			}
			if want := int(float32(side) * host.UIScale()); !near(preview.Dx(), want) || !near(preview.Dy(), want) {
				panic(fmt.Errorf("%s preview %v, expected a %dpx square", names[i], preview, want))
			}
			if entry.Children[1].InnerLabel().Text() != names[i] || !caption.In(tile.Inset(-1)) || !near(caption.Min.Y, preview.Max.Y+int(2*host.UIScale())) || !stageTrayHasInk(img, caption) {
				panic(fmt.Errorf("%s caption %q at %v, tile %v", names[i], entry.Children[1].InnerLabel().Text(), caption, tile))
			}
			kind := rect(entry.Children[4])
			if !badge.In(tile) || !kind.In(tile) || badge.Min.Y < caption.Max.Y || !near(badge.Min.X, caption.Min.X) || badge.Max.X > kind.Min.X || !stageTrayHasInk(img, badge) || !stageTrayHasInk(img, kind) {
				panic(fmt.Errorf("%s type icon %v or type label %v missing or misplaced under caption %v", names[i], badge, kind, caption))
			}
			if entry.Children[3].UI.IsActive() != (i < 2) {
				panic(fmt.Errorf("unexpected expand control visibility for %s", names[i]))
			}
			corner := tile.Inset(int(6 * host.UIScale()))
			if i < 2 && (!near(expand.Max.X, corner.Max.X) || !near(expand.Min.Y, corner.Min.Y) || !stageTrayHasInk(img, expand.Inset(2))) {
				panic(fmt.Errorf("%s expand control %v outside tile corner %v or missing +", names[i], expand, tile))
			}
		}
		os.Exit(0)
	})
}

func stageTrayHasInk(img *image.RGBA, region image.Rectangle) bool {
	darkest, lightest := 255, 0
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			p := img.RGBAAt(x, y)
			value := int(min(p.R, p.G, p.B))
			darkest, lightest = min(darkest, value), max(lightest, value)
			if lightest-darkest >= 48 {
				return true
			}
		}
	}
	return false
}
