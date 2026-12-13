//go:build editor

package integration_testing

import (
	"fmt"
	"image"
	"os"

	"kaijuengine.com/editor/editor_workspace/content_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

func init() {
	tests["stage-asset-hover"] = func(host *engine.Host) { testAssetHover(host, "stage_workspace_content") }
	tests["content-asset-hover"] = func(host *engine.Host) { testAssetHover(host, "content_workspace") }
}

func testAssetHover(host *engine.Host, workspace string) {
	man := new(ui.Manager)
	man.Init(host)
	cache := content_database.New()
	var tip content_workspace.EntryTooltip
	funcs := stageHierarchyNoopFuncs()
	funcs["entryMouseEnter"], funcs["entryMouseMove"], funcs["entryMouseLeave"] = tip.Enter, tip.Move, tip.Leave
	if workspace == "stage_workspace_content" {
		stage, err := markup.DocumentFromHTMLAsset(man, "editor/ui/workspace/stage_workspace.go.html", stageViewportUIData(), funcs)
		if err != nil {
			panic(err)
		}
		hideStageHierarchyElement(stage, "ftdePrompt")
	}
	doc, err := markup.DocumentFromHTMLAsset(man, "editor/ui/workspace/"+workspace+".go.html", stageViewportUIData(), funcs)
	if err != nil {
		panic(err)
	}
	tip.Init(man, &cache)
	for _, id := range []string{"dragPreview", "filterArea", "shelfEmpty", "ftdePrompt", "rightBody", "empty", "tagSearch", "tagFilterTemplate", "folderTemplate"} {
		if e, ok := doc.GetElementById(id); ok {
			e.UI.Hide()
		}
	}
	template, _ := doc.GetElementById("entryTemplate")
	template.UI.Hide()
	entries := doc.DuplicateElementRepeatWithoutApplyStyles(template, 2)
	for i, name := range []string{"Generator", "Portable generator propeller"} {
		entry := entries[i]
		cache.IndexCachedContent(content_database.CachedContent{
			Path:   "Content/" + name + ".html",
			Config: content_database.ContentConfig{ID: name, Name: name, Type: "Mesh"},
		})
		doc.SetElementIdWithoutApplyStyles(entry, name)
		entry.Children[1].InnerLabel().SetText(name)
	}
	doc.ApplyStyles()
	w, h := host.Window.Width(), host.Window.Height()
	bounds := image.Rect(0, 0, w, h)
	// Cross a nested interactive control, jump to the neighboring tile,
	// then leave the tray. Pause the pointer after every move.
	var lastBorder image.Point
	var lastWidth int
	targets := []*document.Element{entries[0].Children[0], entries[0].Children[3], entries[1].Children[1], nil}
	for i, target := range targets {
		host.RunAfterFrames(12+i*10, func() {
			p := image.Pt(1, 1)
			if target != nil {
				rect := elementBoundsRectangle(host, bounds, target.UI)
				p = rect.Min.Add(rect.Max).Div(2)
			}
			host.Window.Mouse.SetPosition(float32(p.X), float32(p.Y), float32(w), float32(h))
		})
		host.RunAfterFrames(18+i*10, func() {
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			fail := func(msg string) {
				_ = writeScreenshotImage(img, "integration_test_asset_hover.png")
				panic(fmt.Sprintf("%s hover step %d: %s", workspace, i, msg))
			}
			for j, entry := range entries {
				want, hover := matrix.ColorRGBInt(43, 41, 39), matrix.ColorRGBInt(57, 53, 50)
				if target != nil && entry == target.Parent.Value() {
					want = hover
				}
				if got := entry.UIPanel.Color(); !got.Equals(want) {
					fail(fmt.Sprintf("tile %d has color %v, want %v", j, got, want))
				}
			}
			if target != nil {
				p, width := assetTooltipBorder(img, host.Window.Mouse.ScreenPosition(), int(host.Window.ScalePixels(20)))
				if width == 0 {
					fail("no tooltip rendered beside the pointer")
				}
				if i == 2 && width <= lastWidth {
					fail("tooltip did not expand to show the second asset's longer name")
				}
				if i == 2 {
					if err := writeScreenshotImage(img, "integration_test_"+workspace+"_hover.png"); err != nil {
						panic(err)
					}
				}
				lastBorder, lastWidth = p, width
			} else {
				if isTooltipEdge(img, lastBorder.X, lastBorder.Y) {
					fail("tooltip still visible after leaving the tiles")
				}
				os.Exit(0)
			}
		})
	}
}

func isTooltipEdge(img *image.RGBA, x, y int) bool {
	p := img.RGBAAt(x, y)
	return p.R >= 80 && p.R <= 92 && p.G >= 75 && p.G <= 87 && p.B >= 71 && p.B <= 83
}

// Look for the tooltip's warm gray horizontal border and dark padding. Near the
// bottom edge of the window the tooltip ends above the pointer instead.
func assetTooltipBorder(img *image.RGBA, cursor matrix.Vec2, gap int) (image.Point, int) {
	x := int(cursor.X()) + gap
	for _, side := range []int{1, -1} {
		for dy := -2; dy <= 2; dy++ {
			y := int(cursor.Y()) + side*gap + dy
			if img.RGBAAt(x, y+side*4).R > 80 {
				continue
			}
			width := 0
			for x+width < img.Bounds().Max.X && isTooltipEdge(img, x+width, y) {
				width++
			}
			if width >= 60 {
				return image.Pt(x+width-5, y), width
			}
		}
	}
	return image.Point{}, 0
}
