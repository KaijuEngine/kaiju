/******************************************************************************/
/* integration_test_scroll_nodes.go                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package integration_testing

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
)

// This test scrolls a list, and a list nested in it, by whole pixels, which
// the renderer applies by moving their scroll nodes without painting
// anything again. The list sits in a box that clips it, and its rows clip
// their captions. It then adds an element, which makes the next paint walk
// and paint every element where it now is. The screenshots before and
// after must match byte for byte. They are written as
// integration_test_scroll_nodes_in_place.png and
// integration_test_scroll_nodes_full.png.

func init() {
	tests["scroll-nodes"] = IntegrationTestScrollNodes
}

const (
	scrollNodesSettleFrames = 6
	scrollNodesOuterY       = 237
	scrollNodesInnerY       = 30
)

type scrollNodesTest struct {
	host *engine.Host
	man  *ui.Manager
	doc  *document.Document
}

func IntegrationTestScrollNodes(host *engine.Host) {
	t := &scrollNodesTest{host: host, man: &ui.Manager{}}
	t.man.Init(host)
	t.doc = markup.DocumentFromHTMLString(t.man, scrollNodesHTML(), "", nil, nil, nil)
	// Scroll out and back, the inner list too.
	steps := []func(){
		func() { t.scroller("outer").SetScrollY(120) },
		func() { t.scroller("inner").SetScrollY(60) },
		func() { t.scroller("outer").SetScrollY(400) },
		func() { t.scroller("inner").SetScrollY(scrollNodesInnerY) },
		func() { t.scroller("outer").SetScrollY(scrollNodesOuterY) },
	}
	host.RunAfterFrames(8, func() { t.run(steps, 0) })
}

func (t *scrollNodesTest) scroller(id string) *ui.Panel {
	elm, ok := t.doc.GetElementById(id)
	if !ok {
		t.fail(fmt.Errorf("missing #%s", id))
	}
	return elm.UI.ToPanel()
}

func (t *scrollNodesTest) run(steps []func(), i int) {
	if i == len(steps) {
		t.host.RunAfterFrames(scrollNodesSettleFrames, t.compare)
		return
	}
	steps[i]()
	t.host.RunAfterFrames(scrollNodesSettleFrames, func() { t.run(steps, i+1) })
}

// compare screenshots the scrolled document, paints all of it again, and
// screenshots that.
func (t *scrollNodesTest) compare() {
	t.requireScrolled()
	inPlace, err := captureScreenshotImage(t.host)
	if err != nil {
		t.fail(err)
	}
	// A new element makes the next paint a full walk; hidden, it paints
	// nothing itself.
	added := t.man.Add().ToPanel()
	added.Init(nil, ui.ElementTypePanel)
	added.Base().Hide()
	t.host.RunAfterFrames(scrollNodesSettleFrames, func() {
		t.requireScrolled()
		full, err := captureScreenshotImage(t.host)
		if err != nil {
			t.fail(err)
		}
		writeScreenshotImage(inPlace, "integration_test_scroll_nodes_in_place.png")
		writeScreenshotImage(full, "integration_test_scroll_nodes_full.png")
		if inPlace.Rect != full.Rect || !bytes.Equal(inPlace.Pix, full.Pix) {
			differ := 0
			for i := 0; i+3 < len(inPlace.Pix) && i+3 < len(full.Pix); i += 4 {
				if !bytes.Equal(inPlace.Pix[i:i+4], full.Pix[i:i+4]) {
					differ++
				}
			}
			t.fail(fmt.Errorf("%d pixels of the list scrolled in place differ from a full paint", differ))
		}
		os.Exit(0)
	})
}

func (t *scrollNodesTest) requireScrolled() {
	outer, inner := t.scroller("outer").ScrollY(), t.scroller("inner").ScrollY()
	if outer != scrollNodesOuterY || inner != scrollNodesInnerY {
		t.fail(fmt.Errorf("scrolled to %v and %v, want %v and %v",
			outer, inner, scrollNodesOuterY, scrollNodesInnerY))
	}
}

func (t *scrollNodesTest) fail(err error) {
	slog.Error("scroll-nodes integration test failed", "error", err)
	os.Exit(1)
}

// scrollNodesHTML returns a clipping box holding a list of rows whose
// captions are wider than their clipped cells, with a nested list among
// them.
func scrollNodesHTML() string {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><style>
		body { margin: 0; background-color: #E8ECEF; color: #102030; font-size: 15px; }
		.box { position: absolute; left: 40px; top: 30px; width: 420px; height: 330px; overflow: hidden;
			border: 2px solid #405060; background-color: #FFFFFF; }
		#outer { width: 460px; height: 400px; overflow-y: auto; background-color: #F4F6F8; }
		.row { width: 400px; height: 34px; margin: 4px 8px; border-radius: 6px; background-color: #C9D6E2;
			border: 1px solid #7890A8; }
		.cell { width: 150px; height: 24px; margin: 4px 10px; overflow: hidden; white-space: nowrap;
			background-color: #DCE5EE; }
		#inner { width: 360px; height: 120px; margin: 6px 20px; overflow-y: auto; background-color: #FFF4E0;
			border: 1px solid #C08040; }
		.innerRow { width: 300px; height: 28px; margin: 3px 6px; background-color: #F0C890; }
	</style></head><body><div class="box"><div id="outer">`)
	for i := range 30 {
		if i == 8 {
			b.WriteString(`<div id="inner">`)
			for j := range 12 {
				fmt.Fprintf(&b, `<div class="innerRow">Nested row %d scrolls inside a row</div>`, j+1)
			}
			b.WriteString(`</div>`)
		}
		fmt.Fprintf(&b, `<div class="row"><div class="cell">Row %d caption that its cell clips</div></div>`, i+1)
	}
	b.WriteString(`</div></div></body></html>`)
	return b.String()
}
