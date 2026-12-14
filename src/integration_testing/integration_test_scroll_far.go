/******************************************************************************/
/* integration_test_scroll_far.go                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package integration_testing

import (
	"bytes"
	"fmt"
	"image"
	"log/slog"
	"os"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
)

// This test jumps a long list from its top to rows far below its view in
// one scroll, and a list nested among those rows to rows far below its own
// view, so the renderer draws content that was far outside its scroll
// node's clip (see rendering/ui_visible.go). It screenshots the far rows,
// scrolls back to the top, and jumps down again with every element painted
// again: the screenshots of each place must match byte for byte. The far
// rows are written as integration_test_scroll_far.png and the top as
// integration_test_scroll_far_top.png.

func init() {
	tests["scroll-far"] = IntegrationTestScrollFar
}

const (
	scrollFarSettleFrames = 6
	scrollFarRows         = 2000
	scrollFarInnerAt      = 1500 // the row the nested list follows
	scrollFarInnerRows    = 60
	scrollFarInnerY       = 1200
)

type scrollFarTest struct {
	host   *engine.Host
	man    *ui.Manager
	doc    *document.Document
	outerY float32 // where the jump down scrolled the list
	top    *image.RGBA
	far    *image.RGBA
}

func IntegrationTestScrollFar(host *engine.Host) {
	t := &scrollFarTest{host: host, man: &ui.Manager{}}
	t.man.Init(host)
	t.doc = markup.DocumentFromHTMLString(t.man, scrollFarHTML(), "", nil, nil, nil)
	steps := []func(){
		func() { t.top = t.screenshot() },
		// Jump down to the nested list, then scroll it far down too.
		func() { t.scroller("outer").ScrollToChild(t.element("inner")) },
		func() { t.scroller("inner").SetScrollY(scrollFarInnerY) },
		func() {
			t.outerY = t.scroller("outer").ScrollY()
			t.requireScrolled()
			t.far = t.screenshot()
		},
		// Back to the top, which must look as it did.
		func() { t.scroller("outer").SetScrollY(0) },
		func() { t.compare(t.top, t.screenshot(), "the top after a scroll back") },
		// Down again, with every element painted again: a new element
		// makes the next paint a full walk, and hidden it paints nothing.
		func() { t.scroller("outer").SetScrollY(t.outerY) },
		func() {
			added := t.man.Add().ToPanel()
			added.Init(nil, ui.ElementTypePanel)
			added.Base().Hide()
		},
		func() {
			t.requireScrolled()
			t.compare(t.far, t.screenshot(), "the far rows painted again")
			writeScreenshotImage(t.far, "integration_test_scroll_far.png")
			writeScreenshotImage(t.top, "integration_test_scroll_far_top.png")
			os.Exit(0)
		},
	}
	host.RunAfterFrames(8, func() { t.run(steps, 0) })
}

func (t *scrollFarTest) run(steps []func(), i int) {
	steps[i]()
	if i+1 < len(steps) {
		t.host.RunAfterFrames(scrollFarSettleFrames, func() { t.run(steps, i+1) })
	}
}

func (t *scrollFarTest) element(id string) *ui.UI {
	elm, ok := t.doc.GetElementById(id)
	if !ok {
		t.fail(fmt.Errorf("missing #%s", id))
	}
	return elm.UI
}

func (t *scrollFarTest) scroller(id string) *ui.Panel { return t.element(id).ToPanel() }

func (t *scrollFarTest) screenshot() *image.RGBA {
	img, err := captureScreenshotImage(t.host)
	if err != nil {
		t.fail(err)
	}
	return img
}

// requireScrolled fails unless the list is scrolled far past its first
// screens, and the nested list past its own.
func (t *scrollFarTest) requireScrolled() {
	outer, inner := t.scroller("outer").ScrollY(), t.scroller("inner").ScrollY()
	if outer != t.outerY || outer < 40*1000 || inner != scrollFarInnerY {
		t.fail(fmt.Errorf("scrolled to %v and %v, want %v past 40,000 and %v", outer, inner, t.outerY, scrollFarInnerY))
	}
}

func (t *scrollFarTest) compare(want, got *image.RGBA, what string) {
	if want.Rect == got.Rect && bytes.Equal(want.Pix, got.Pix) {
		return
	}
	differ := 0
	for i := 0; i+3 < len(want.Pix) && i+3 < len(got.Pix); i += 4 {
		if !bytes.Equal(want.Pix[i:i+4], got.Pix[i:i+4]) {
			differ++
		}
	}
	writeScreenshotImage(got, "integration_test_scroll_far_differs.png")
	t.fail(fmt.Errorf("%d pixels of %s differ", differ, what))
}

func (t *scrollFarTest) fail(err error) {
	slog.Error("scroll-far integration test failed", "error", err)
	os.Exit(1)
}

// scrollFarHTML returns a clipping box holding a long list of rows, each a
// bordered box with a caption that its cell clips and a number, with a
// nested list among them.
func scrollFarHTML() string {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><style>
		body { margin: 0; background-color: #E8ECEF; color: #102030; font-size: 15px; }
		.box { position: absolute; left: 40px; top: 30px; width: 460px; height: 360px; overflow: hidden;
			border: 2px solid #405060; background-color: #FFFFFF; }
		#outer { width: 460px; height: 360px; overflow-y: auto; background-color: #F4F6F8; }
		.row { display: flex; align-items: center; width: 400px; height: 34px; margin: 4px 8px;
			border-radius: 6px; background-color: #C9D6E2; border: 1px solid #7890A8; }
		.cell { width: 190px; height: 24px; margin: 4px 10px; overflow: hidden; white-space: nowrap;
			background-color: #DCE5EE; }
		.num { width: 80px; height: 24px; padding: 0 6px; border-radius: 4px; background-color: #304050;
			color: #F0F4F8; }
		#inner { width: 360px; height: 120px; margin: 6px 20px; overflow-y: auto; background-color: #FFF4E0;
			border: 1px solid #C08040; }
		.innerRow { width: 300px; height: 28px; margin: 3px 6px; background-color: #F0C890; }
	</style></head><body><div class="box"><div id="outer">`)
	for i := range scrollFarRows {
		if i == scrollFarInnerAt {
			b.WriteString(`<div id="inner">`)
			for j := range scrollFarInnerRows {
				fmt.Fprintf(&b, `<div class="innerRow">Nested row %d far down its list</div>`, j+1)
			}
			b.WriteString(`</div>`)
		}
		fmt.Fprintf(&b, `<div class="row"><div class="cell">Row %d caption that its cell clips</div>`, i+1)
		fmt.Fprintf(&b, `<div class="num">%d</div></div>`, (i*7919)%100000)
	}
	b.WriteString(`</div></div></body></html>`)
	return b.String()
}
