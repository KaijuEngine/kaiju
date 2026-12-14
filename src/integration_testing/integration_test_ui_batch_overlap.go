/******************************************************************************/
/* integration_test_ui_batch_overlap.go                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package integration_testing

import (
	"fmt"
	"image/color"
	"log/slog"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
)

// The ordered UI pass draws primitives of different materials out of paint
// order when they cannot share a pixel (see rendering/ui_batch.go). This
// scene paints rows that may merge, next to primitives of other materials
// that overlap their neighbours: panels over text, an outline and a box
// shadow over a label, a rotated box over text, and text over the rotated
// box. Its screenshot must match a build that draws in paint order.

func init() {
	tests["ui-batch-overlap"] = integrationTestUIBatchOverlap
}

const uiBatchOverlapHTML = `<!doctype html><html><head><style>
body {margin:0; background-color:#202020; color:white; font-size:14px}
.row {position:absolute; left:20px; width:300px; height:24px; background-color:#2e3a4e}
.row span {position:absolute; left:6px; top:4px}
.row .box {position:absolute; left:180px; top:3px; width:60px; height:18px; background-color:#11151c}
.row .box span {left:4px; top:1px; font-size:13px}
.row .unit {left:248px; font-size:12px}
.over {position:absolute; background-color:#c03030}
#badge {left:60px; top:92px; width:40px; height:14px}
#label {position:absolute; left:360px; top:20px; font-size:20px}
#outlined {position:absolute; left:470px; top:24px; width:30px; height:16px; background-color:#3060c0; outline:6px solid #e0c020; outline-offset:2px}
#shadowed {position:absolute; left:360px; top:60px; width:50px; height:20px; background-color:#40a040; box-shadow:30px 10px 0 #a040a0}
#shadowLabel {position:absolute; left:400px; top:72px; font-size:16px}
#under {position:absolute; left:360px; top:120px; font-size:20px}
#rotated {position:absolute; left:400px; top:115px; width:60px; height:30px; background-color:#e08020; transform:rotate(30deg)}
#overText {position:absolute; left:380px; top:128px; font-size:18px; color:#101010}
</style></head><body>
<div class="row" style="top:20px"><span>Width</span><div class="box"><span>128</span></div><span class="unit">px</span></div>
<div class="row" style="top:44px"><span>Height</span><div class="box"><span>256</span></div><span class="unit">px</span></div>
<div class="row" style="top:70px"><span>Depth</span><div class="box"><span>512</span></div><span class="unit">mm</span></div>
<div class="row" style="top:96px"><span>Opacity overlapped</span><div class="box"><span>0.75</span></div><span class="unit">%</span></div>
<div class="row" style="top:122px"><span>Scale</span><div class="box"><span>1.5</span></div><span class="unit">x</span></div>
<div id="badge" class="over"></div>
<span id="label">Outline over</span>
<div id="outlined"></div>
<span id="shadowLabel">Shadow over text</span>
<div id="shadowed"></div>
<span id="under">Rotated over text</span>
<div id="rotated"></div>
<span id="overText">Text on top</span>
</body></html>`

func integrationTestUIBatchOverlap(host *engine.Host) {
	man := new(ui.Manager)
	man.Init(host)
	doc := markup.DocumentFromHTMLString(man, uiBatchOverlapHTML, "", nil, nil, nil)
	host.RunAfterFrames(10, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			slog.Error("UI batch overlap screenshot", "error", err)
			os.Exit(1)
		}
		if err = writeScreenshotImage(img, "integration_test_ui_batch_overlap.png"); err != nil {
			slog.Error("UI batch overlap screenshot", "error", err)
			os.Exit(1)
		}
		// Sample where a later primitive covers an earlier one of another
		// material, away from anti-aliased edges.
		problems := 0
		for _, sample := range []struct {
			name    string
			x, y    int
			r, g, b byte
		}{
			{"badge over row text", 80, 99, 0xc0, 0x30, 0x30},
			{"outline over label", 466, 32, 0xe0, 0xc0, 0x20},
			{"shadow over label", 425, 84, 0xa0, 0x40, 0xa0},
			{"rotated box over label", 432, 125, 0xe0, 0x80, 0x20},
		} {
			scale := host.UIScale()
			x, y := int(float32(sample.x)*scale), int(float32(sample.y)*scale)
			pix := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			near := func(got, want byte) bool { d := int(got) - int(want); return d >= -8 && d <= 8 }
			if !near(pix.R, sample.r) || !near(pix.G, sample.g) || !near(pix.B, sample.b) {
				slog.Error("UI batch overlap pixel mismatch", "sample", sample.name, "x", x, "y", y, "actual", fmt.Sprint(pix))
				problems++
			}
		}
		_ = doc
		if problems > 0 {
			os.Exit(1)
		}
		os.Exit(0)
	})
}
