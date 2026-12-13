/******************************************************************************/
/* integration_test_label_move.go                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package integration_testing

import (
	"fmt"
	"image"
	"log/slog"
	"os"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

// This test moves text with layout and checks that every caption is drawn at
// its new place, and that nothing is left where a caption moved away from.
// Captions placed by HTML flow (snapped to the pixel grid) and by native flow
// move when a block above them changes height, by whole and by fractional
// pixels. Captions in a list move when it scrolls, and switching tabs swaps
// the caption shown and moves the caption after the tabs. Each step writes a
// screenshot named integration_test_label_move_<step>.png.

func init() {
	tests["label-move"] = IntegrationTestLabelMove
}

const (
	// labelMoveSettleFrames is how long a step waits before its screenshot.
	labelMoveSettleFrames = 5
	// labelMoveMinInk is the fewest dark pixels a visible caption may have.
	labelMoveMinInk = 30
)

type labelMoveTest struct {
	host         *engine.Host
	doc          *document.Document
	spacer       *document.Element
	list         *document.Element
	tabA, tabB   *document.Element
	nativeSpacer *ui.Panel
	stack        []*ui.Label // HTML captions below the spacer
	native       []*ui.Label // native captions below the native spacer
	listRows     []*ui.Label
	after        *ui.Label // the caption after the tabs
	failures     []string
}

type labelMoveStep struct {
	name   string
	change func()
	// check verifies the screenshot taken after the change settled. before
	// holds the caption bounds from the previous step's screenshot.
	check func(img *image.RGBA, before map[*ui.Label]image.Rectangle)
}

func IntegrationTestLabelMove(host *engine.Host) {
	man := &ui.Manager{}
	man.Init(host)
	t := &labelMoveTest{host: host}
	t.doc = markup.DocumentFromHTMLString(man, labelMoveHTML, "", nil, nil, nil)
	t.spacer = t.element("spacer")
	t.list = t.element("list")
	t.tabA = t.element("tabA")
	t.tabB = t.element("tabB")
	t.stack = labelMoveCaptions(t.element("stack"))
	t.listRows = labelMoveCaptions(t.list)
	t.after = labelMoveCaptions(t.element("after"))[0]
	t.tabB.UI.Hide()
	t.createNativeColumn(man)
	steps := []labelMoveStep{
		{"0_initial", func() {}, t.checkVisible},
		{"1_taller_row", func() { t.setSpacerHeight(51) }, t.checkMovedAway(t.stack[0], t.native[0])},
		{"2_fractional_row", func() { t.setSpacerHeight(35.5) }, t.checkVisible},
		{"3_scroll", func() { t.list.UI.ToPanel().SetScrollY(40) }, t.checkVisible},
		{"4_fractional_scroll", func() { t.list.UI.ToPanel().SetScrollY(53.5) }, t.checkVisible},
		{"5_tab_b", func() { t.tabA.UI.Hide(); t.tabB.UI.Show() }, t.checkMovedAway(t.after)},
		{"6_tab_a", func() { t.tabB.UI.Hide(); t.tabA.UI.Show() }, t.checkVisible},
	}
	host.RunAfterFrames(8, func() { t.run(steps, 0, nil) })
}

func (t *labelMoveTest) element(id string) *document.Element {
	elm, ok := t.doc.GetElementById(id)
	if !ok {
		slog.Error("label-move integration test failed", "error", "missing #"+id)
		os.Exit(1)
	}
	return elm
}

// createNativeColumn builds a native (non-markup) column: a spacer panel and
// captions below it, placed by the panel's own flow layout.
func (t *labelMoveTest) createNativeColumn(man *ui.Manager) {
	tex, err := t.host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		slog.Error("label-move integration test failed", "error", err)
		os.Exit(1)
	}
	column := man.Add().ToPanel()
	column.Init(tex, ui.ElementTypePanel)
	column.DontFitContent()
	column.SetColor(matrix.NewColor(0.79, 0.83, 0.87, 1))
	layout := column.Base().Layout()
	layout.SetPositioning(ui.PositioningAbsolute)
	layout.SetOffset(760, 20)
	layout.Scale(300, 420)
	layout.SetZ(1)
	t.nativeSpacer = man.Add().ToPanel()
	t.nativeSpacer.Init(tex, ui.ElementTypePanel)
	t.nativeSpacer.DontFitContent()
	t.nativeSpacer.SetColor(matrix.NewColor(0.54, 0.63, 0.72, 1))
	t.nativeSpacer.Base().Layout().Scale(300, 20)
	column.AddChild(t.nativeSpacer.Base())
	for i := range 6 {
		label := man.Add().ToLabel()
		label.Init(fmt.Sprintf("Native caption %d", i+1))
		label.SetFontSize(16)
		label.SetColor(matrix.NewColor(0.06, 0.08, 0.09, 1))
		column.AddChild(label.Base())
		t.native = append(t.native, label)
	}
}

// setSpacerHeight moves every caption below the HTML and native spacers.
func (t *labelMoveTest) setSpacerHeight(height float32) {
	t.doc.SetElementStyleProperty(t.spacer, "height", fmt.Sprintf("%gpx", height))
	t.nativeSpacer.Base().Layout().ScaleHeight(height)
}

// run applies steps[i], lets the layout settle, then screenshots and checks
// the result before moving on to the next step.
func (t *labelMoveTest) run(steps []labelMoveStep, i int, before map[*ui.Label]image.Rectangle) {
	if i == len(steps) {
		t.finish()
		return
	}
	steps[i].change()
	t.host.RunAfterFrames(labelMoveSettleFrames, func() {
		img, err := captureScreenshotImage(t.host)
		if err != nil {
			slog.Error("label-move integration test failed", "error", err)
			os.Exit(1)
		}
		path := fmt.Sprintf("integration_test_label_move_%s.png", steps[i].name)
		if err := writeScreenshotImage(img, path); err != nil {
			slog.Error("failed to write label-move screenshot", "path", path, "error", err)
			os.Exit(1)
		}
		bounds := t.captionBounds(img)
		if before == nil {
			before = bounds
		}
		steps[i].check(img, before)
		for _, failure := range t.failures {
			slog.Error("label-move check failed", "step", steps[i].name, "error", failure)
		}
		if len(t.failures) > 0 {
			os.Exit(1)
		}
		t.run(steps, i+1, bounds)
	})
}

func (t *labelMoveTest) finish() {
	slog.Info("label-move integration test passed")
	os.Exit(0)
}

// visibleCaptions lists the captions that must be drawn: the stack, the
// native column, the list rows inside the list's viewport, the caption of the
// active tab and the caption after the tabs.
func (t *labelMoveTest) visibleCaptions(img *image.RGBA) []*ui.Label {
	captions := append(append([]*ui.Label{}, t.stack...), t.native...)
	viewport := labelMoveRect(t.host, img, t.list.UI)
	for _, row := range t.listRows {
		if labelMoveRect(t.host, img, row.Base()).In(viewport) {
			captions = append(captions, row)
		}
	}
	for _, tab := range []*document.Element{t.tabA, t.tabB} {
		if tab.UI.IsActive() {
			captions = append(captions, labelMoveCaptions(tab)...)
		}
	}
	return append(captions, t.after)
}

func (t *labelMoveTest) captionBounds(img *image.RGBA) map[*ui.Label]image.Rectangle {
	bounds := map[*ui.Label]image.Rectangle{}
	for _, label := range t.visibleCaptions(img) {
		bounds[label] = labelMoveRect(t.host, img, label.Base())
	}
	return bounds
}

// checkVisible requires ink inside every caption that should be drawn.
func (t *labelMoveTest) checkVisible(img *image.RGBA, _ map[*ui.Label]image.Rectangle) {
	for _, label := range t.visibleCaptions(img) {
		r := labelMoveRect(t.host, img, label.Base())
		if ink := labelMoveInk(img, r); ink < labelMoveMinInk {
			t.failures = append(t.failures, fmt.Sprintf("%q at %v has %d ink pixels, want at least %d",
				label.Text(), r, ink, labelMoveMinInk))
		}
	}
}

// checkMovedAway returns a check for a step that moves captions away from
// where they were drawn: on top of checkVisible, the places they left must
// now be blank.
func (t *labelMoveTest) checkMovedAway(moved ...*ui.Label) func(*image.RGBA, map[*ui.Label]image.Rectangle) {
	return func(img *image.RGBA, before map[*ui.Label]image.Rectangle) {
		t.checkVisible(img, before)
		for _, label := range moved {
			old := before[label]
			now := labelMoveRect(t.host, img, label.Base())
			if old.Overlaps(now) {
				t.failures = append(t.failures, fmt.Sprintf("%q moved from %v to %v, which overlap", label.Text(), old, now))
			} else if ink := labelMoveInk(img, old); ink > 0 {
				t.failures = append(t.failures, fmt.Sprintf("%q left %d ink pixels at %v after moving to %v",
					label.Text(), ink, old, now))
			}
		}
	}
}

// labelMoveCaptions returns the labels below elm that show text, skipping the
// whitespace between elements.
func labelMoveCaptions(elm *document.Element) []*ui.Label {
	var captions []*ui.Label
	for _, label := range labelsForElement(elm) {
		if strings.TrimSpace(label.Text()) != "" {
			captions = append(captions, label)
		}
	}
	return captions
}

// labelMoveRect returns the screenshot pixels covered by an element.
func labelMoveRect(host *engine.Host, img *image.RGBA, elm *ui.UI) image.Rectangle {
	left, top, right, bottom := elementBoundsPixels(host, img.Bounds(), elm)
	return image.Rect(int(matrix.Floor(left)), int(matrix.Floor(top)),
		int(matrix.Ceil(right)), int(matrix.Ceil(bottom)))
}

// labelMoveInk counts the dark text pixels in r. Every panel that holds
// captions is light, so only glyphs are dark there.
func labelMoveInk(img *image.RGBA, r image.Rectangle) int {
	r = r.Intersect(img.Bounds())
	ink := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if c := img.RGBAAt(x, y); max(c.R, c.G, c.B) < 110 {
				ink++
			}
		}
	}
	return ink
}

const labelMoveHTML = `<!doctype html>
<html>
	<head>
		<style>
			body {
				color: #101418;
				font-size: 16px;
				margin: 0px;
			}
			#stack, #list, #tabs {
				background-color: #c9d3de;
				position: fixed;
			}
			#stack { height: 420px; left: 20px; top: 20px; width: 360px; }
			#list { height: 150px; left: 420px; overflow-y: scroll; top: 20px; width: 300px; }
			#tabs { height: 220px; left: 420px; top: 200px; width: 300px; }
			#spacer { background-color: #8aa0b8; display: block; height: 20px; }
			.row, #after {
				background-color: #e6ebf1;
				display: block;
				height: 28px;
				margin-top: 2px;
			}
			#tabA { background-color: #e6ebf1; display: block; height: 40px; }
			#tabB { background-color: #efe7da; display: block; height: 70px; }
		</style>
	</head>
	<body>
		<div id="stack">
			<div id="spacer"></div>
			<div class="row">Stack caption one</div>
			<div class="row">Stack caption two</div>
			<div class="row">Stack caption three</div>
			<div class="row">Stack caption four</div>
			<div class="row">Stack caption five</div>
			<div class="row">Stack caption six</div>
		</div>
		<div id="list">
			<div class="row">List caption 1</div>
			<div class="row">List caption 2</div>
			<div class="row">List caption 3</div>
			<div class="row">List caption 4</div>
			<div class="row">List caption 5</div>
			<div class="row">List caption 6</div>
			<div class="row">List caption 7</div>
			<div class="row">List caption 8</div>
			<div class="row">List caption 9</div>
			<div class="row">List caption 10</div>
		</div>
		<div id="tabs">
			<div id="tabA">First tab caption</div>
			<div id="tabB">Second tab caption</div>
			<div id="after">Caption after the tabs</div>
		</div>
	</body>
</html>
`
