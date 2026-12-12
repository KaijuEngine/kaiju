/******************************************************************************/
/* integration_test_select.go                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package integration_testing

import (
	"fmt"
	"image"
	"image/color"
	"log/slog"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
)

const selectScreenshotOutput = "integration_test_select.png"
const selectCollapsedScreenshotOutput = "integration_test_select_collapsed.png"

func init() {
	tests["select"] = IntegrationTestSelect
}

func IntegrationTestSelect(host *engine.Host) {
	uiMan := ui.Manager{}
	uiMan.Init(host)
	doc := markup.DocumentFromHTMLString(&uiMan, selectHTML, "", nil, nil, nil)

	host.RunAfterFrames(8, func() {
		expanded, ok := doc.GetElementById("expandedSelect")
		if !ok {
			slog.Error("select integration test failed", "error", "missing #expandedSelect")
			os.Exit(1)
		}
		expanded.UI.ExecuteEvent(ui.EventTypeClick)
		host.RunAfterFrames(8, func() {
			img, err := captureScreenshotImage(host)
			if err != nil {
				slog.Error("select integration test failed", "error", err)
				os.Exit(1)
			}
			if err := assertSelectPixels(host, doc, img); err != nil {
				if writeErr := writeScreenshotImage(img, selectScreenshotOutput); writeErr != nil {
					slog.Error("failed to write select screenshot", "error", writeErr)
				}
				slog.Error("select integration test failed", "error", err)
				os.Exit(1)
			}
			if err := writeScreenshotImage(img, selectScreenshotOutput); err != nil {
				slog.Error("failed to write select screenshot", "error", err)
				os.Exit(1)
			}
			// Click the second row through the popup's scrolling viewport.
			sel := expanded.UI.ToSelect()
			menu := elementBoundsRectangle(host, img.Bounds(), sel.OptionsPanel().Base())
			control := elementBoundsRectangle(host, img.Bounds(), expanded.UI)
			win := host.Window
			win.Mouse.SetPosition(float32(menu.Min.X+64), float32(menu.Min.Y+5+control.Dy()*3/2),
				float32(win.Width()), float32(win.Height()))
			host.RunAfterFrames(2, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
			host.RunAfterFrames(4, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
			host.RunAfterFrames(8, func() {
				if sel.IsOpen() || sel.Value() != "1" {
					panic("clicking the second option did not select it and close the popup")
				}
				img, err := captureScreenshotImage(host)
				if err != nil {
					slog.Error("select collapse integration test failed", "error", err)
					os.Exit(1)
				}
				if err := assertSelectCollapsedPixels(host, doc, img); err != nil {
					if writeErr := writeScreenshotImage(img, selectCollapsedScreenshotOutput); writeErr != nil {
						slog.Error("failed to write collapsed select screenshot", "error", writeErr)
					}
					slog.Error("select collapse integration test failed", "error", err)
					os.Exit(1)
				}
				if err := writeScreenshotImage(img, selectCollapsedScreenshotOutput); err != nil {
					slog.Error("failed to write collapsed select screenshot", "error", err)
					os.Exit(1)
				}
				testLongSelect(host, doc)
			})
		})
	})
}

func testLongSelect(host *engine.Host, doc *document.Document) {
	long, _ := doc.GetElementById("longSelect")
	long.UI.ExecuteEvent(ui.EventTypeClick)
	host.RunAfterFrames(8, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, "integration_test_select_long.png"); err != nil {
			panic(err)
		}
		sel := long.UI.ToSelect()
		list := sel.OptionsPanel()
		bounds := elementBoundsRectangle(host, img.Bounds(), list.Base())
		control := elementBoundsRectangle(host, img.Bounds(), long.UI)
		if bounds.Max.Y >= control.Min.Y || !bounds.In(img.Bounds()) {
			panic(fmt.Errorf("select popup %v should fit above %v", bounds, control))
		}
		if bounds.Dy() > 8*control.Dy()+10 || !selectHasAccentPixel(img, float32(bounds.Min.X+8),
			float32(bounds.Max.Y-30), float32(bounds.Min.X+30), float32(bounds.Max.Y-4)) {
			panic("last selected row was not visible on opening a long list")
		}
		win := host.Window
		win.Mouse.SetPosition(float32(bounds.Min.X+55), float32(bounds.Min.Y+20),
			float32(win.Width()), float32(win.Height()))
		host.RunAfterFrames(2, func() { win.Mouse.SetScroll(0, 10) })
		host.RunAfterFrames(7, func() {
			first := list.Base().FindByName("First")
			if first == nil || !elementBoundsRectangle(host, img.Bounds(), first).In(bounds) {
				panic("scrolling up did not reveal the first option")
			}
			os.Exit(0)
		})
	})
}

func assertSelectPixels(host *engine.Host, doc *document.Document, img *image.RGBA) error {
	collapsed, ok := doc.GetElementById("collapsedSelect")
	if !ok {
		return fmt.Errorf("missing #collapsedSelect")
	}
	left, top, right, bottom := elementBoundsPixels(host, img.Bounds(), collapsed.UI)
	controlFill := selectPixelAt(img, right-44, (top+bottom)*0.5)
	if !selectNeutralInRange(controlFill, 20, 30) {
		return fmt.Errorf("collapsed select fill was %#v, expected dark neutral gray", controlFill)
	}
	controlBorder := selectPixelAt(img, left, (top+bottom)*0.5)
	if !selectNeutralInRange(controlBorder, 55, 90) {
		return fmt.Errorf("collapsed select border was %#v, expected dark border", controlBorder)
	}

	if !selectHasLightPixel(img, right-29, top+6, right-10, bottom-6) {
		return fmt.Errorf("missing dropdown chevron")
	}
	if collapsed.UI.ToSelect().Caption().Base().Layout().Offset().X() != 10 {
		return fmt.Errorf("missing caption padding")
	}
	expanded, ok := doc.GetElementById("expandedSelect")
	if !ok {
		return fmt.Errorf("missing #expandedSelect")
	}
	left, top, _, bottom = elementBoundsPixels(host, img.Bounds(), expanded.UI)
	rowHeight := bottom - top
	_, menuTop, menuRight, _ := elementBoundsPixels(host, img.Bounds(), expanded.UI.ToSelect().OptionsPanel().Base())
	if menuTop <= bottom || !selectNeutralInRange(selectPixelAt(img, left+5, top+rowHeight*0.5), 20, 30) {
		return fmt.Errorf("expanded list covered the select control")
	}
	selectedFill := selectPixelAt(img, menuRight-16, menuTop+5+rowHeight*0.5)
	unselectedFill := selectPixelAt(img, menuRight-16, menuTop+5+rowHeight*1.5)
	if !selectNeutralInRange(unselectedFill, 30, 45) ||
		selectedFill.R < unselectedFill.R+12 || selectedFill.R <= selectedFill.G+4 {
		return fmt.Errorf("expected a warm selection tint over neutral rows, got %#v and %#v", selectedFill, unselectedFill)
	}
	if !selectHasAccentPixel(img, left+8, menuTop+5, left+30, menuTop+5+rowHeight) {
		return fmt.Errorf("missing selected option checkmark")
	}
	return nil
}

func assertSelectCollapsedPixels(host *engine.Host, doc *document.Document, img *image.RGBA) error {
	expanded, ok := doc.GetElementById("expandedSelect")
	if !ok {
		return fmt.Errorf("missing #expandedSelect")
	}
	left, top, _, bottom := elementBoundsPixels(host, img.Bounds(), expanded.UI)
	rowHeight := bottom - top
	if selectHasAccentPixel(img, left+6, top+rowHeight+4, left+30, top+(rowHeight*2)-4) {
		return fmt.Errorf("collapsed select rendered the hidden selected-option check")
	}
	return nil
}

func selectPixelAt(img *image.RGBA, x, y float32) color.RGBA {
	bounds := img.Bounds()
	return img.RGBAAt(
		clampPixel(x, float32(bounds.Dx())),
		clampPixel(y, float32(bounds.Dy())),
	)
}

func selectNeutralInRange(c color.RGBA, minValue, maxValue int) bool {
	r, g, b := int(c.R), int(c.G), int(c.B)
	if r < minValue || r > maxValue || g < minValue || g > maxValue || b < minValue || b > maxValue {
		return false
	}
	return absInt(r-g) <= 14 && absInt(g-b) <= 14 && absInt(r-b) <= 14
}

func selectAccent(c color.RGBA) bool {
	return c.R > 165 && c.G > 120 && c.B > 110 && int(c.R) > int(c.G)+20
}

func selectHasLightPixel(img *image.RGBA, left, top, right, bottom float32) bool {
	bounds := img.Bounds()
	minX := clampPixel(left, float32(bounds.Dx()))
	minY := clampPixel(top, float32(bounds.Dy()))
	maxX := clampPixel(right, float32(bounds.Dx()))
	maxY := clampPixel(bottom, float32(bounds.Dy()))
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			c := img.RGBAAt(x, y)
			if c.R > 125 && c.G > 125 && c.B > 125 {
				return true
			}
		}
	}
	return false
}

func selectHasAccentPixel(img *image.RGBA, left, top, right, bottom float32) bool {
	bounds := img.Bounds()
	minX := clampPixel(left, float32(bounds.Dx()))
	minY := clampPixel(top, float32(bounds.Dy()))
	maxX := clampPixel(right, float32(bounds.Dx()))
	maxY := clampPixel(bottom, float32(bounds.Dy()))
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			if selectAccent(img.RGBAAt(x, y)) {
				return true
			}
		}
	}
	return false
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

const selectHTML = `
<html>
	<head>
		<style>
			body {
				background-color: #252525;
				color: #d2d2d2;
				margin: 0px;
			}
			.caption {
				color: #cfcfcf;
				font-size: 18px;
				font-weight: 600;
				height: 30px;
				position: fixed;
				width: 180px;
			}
			#collapsedCaption {
				left: 32px;
				top: 36px;
			}
			#expandedCaption {
				left: 496px;
				top: 18px;
			}
			#scaleCaption {
				left: 496px;
				top: 54px;
			}
			#referenceCaption {
				left: 496px;
				top: 84px;
				width: 210px;
			}
			select {
				height: 30px;
				position: fixed;
			}
			#collapsedSelect {
				left: 216px;
				top: 32px;
				width: 222px;
			}
			#expandedSelect {
				left: 690px;
				top: 8px;
				width: 236px;
			}
			#longSelect {
				left: 216px;
				top: 605px;
				width: 222px;
				font-size: 13px;
			}
		</style>
	</head>
	<body>
		<div id="collapsedCaption" class="caption">UI Scale Mode</div>
		<select id="collapsedSelect" value="0">
			<option value="0">Constant Pixel Size</option>
			<option value="1">Scale With Screen Size</option>
			<option value="2">Constant Physical Size</option>
		</select>
		<div id="expandedCaption" class="caption">UI Scale Mode</div>
		<div id="scaleCaption" class="caption">Scale Factor</div>
		<div id="referenceCaption" class="caption">Reference Pixels Per Unit</div>
		<select id="expandedSelect" value="0">
			<option value="0">Constant Pixel Size</option>
			<option value="1">Scale With Screen Size</option>
			<option value="2">Constant Physical Size</option>
		</select>
		<select id="longSelect">
			<option>First</option>
			<option>Second</option>
			<option>Third</option>
			<option>Fourth</option>
			<option>Fifth</option>
			<option>Sixth</option>
			<option>Seventh</option>
			<option>Eighth</option>
			<option>Ninth</option>
			<option disabled>Unavailable</option>
			<option selected>Long option name that should truncate before the chevron</option>
		</select>
	</body>
</html>
`
