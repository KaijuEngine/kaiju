package ui_workspace

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"slices"
	"testing"

	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/engine/ui/paint"
	"kaijuengine.com/matrix"
)

func TestCanvasPixelSampleAndSliceManipulation(t *testing.T) {
	frame := image.NewNRGBA(image.Rect(0, 0, 120, 96))
	frame.SetNRGBA(90, 64, color.NRGBA{0x0a, 0xcf, 0x51, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, frame); err != nil {
		t.Fatal(err)
	}
	if got, err := canvasSample(buf.Bytes(), matrix.Vec2{45, 32}, matrix.Vec2{60, 48}); err != nil || got != "#0acf51" {
		t.Fatalf("DPR sample %q, %v", got, err)
	}
	if _, err := canvasSample(buf.Bytes(), matrix.Vec2{60, 32}, matrix.Vec2{60, 48}); err == nil {
		t.Fatal("sampled beyond viewport")
	}
	s := newCanvasSlices("frame", "25% 4 8 3 fill", matrix.Vec2{40, 20})
	if got := s.css(); got != "5 4 8 3 fill" {
		t.Fatal(got)
	}
	view := canvasRect{matrix.Vec2{30, 40}, matrix.Vec2{400, 200}}
	if y := s.line(2, view, 1).at[1]; y != 159 {
		t.Fatalf("bottom guide %g", y)
	}
	if got := s.move(1, matrix.Vec2{340, 90}, view).css(); got != "5 9 8 3 fill" {
		t.Fatal(got)
	}
	if got := s.move(0, matrix.Vec2{300, 220}, view).css(); got != "12 4 8 3 fill" {
		t.Fatalf("opposite guides crossed: %s", got)
	}
}

func TestCanvasPackedBorderOverrides(t *testing.T) {
	source := paint.SpriteBorder{Texture: "atlas", Frame: visual2d.Frame{Source: matrix.Vec4i{32, 64, 18, 10}, Size: matrix.Vec2i{20, 16}, Trim: matrix.Vec2i{2, 3}}, Default: visual2d.Borders{Insets: [4]matrix.Float{4, 2, 4, 5}, Fill: true}}
	size := matrix.Vec2FromArray(source.Frame.Size)
	base := frameSlices("a", "", size, source)
	local := frameSlices("b", "25% 5", size, source)
	view := canvasRect{at: matrix.Vec2{15, 20}, size: matrix.Vec2{100, 80}}
	if got := base.visibleSource(view); got != (canvasRect{at: matrix.Vec2{25, 35}, size: matrix.Vec2{90, 50}}) {
		t.Fatal("visible atlas crop", got)
	}
	if local.css() != "4 5 4 5" || base.css() != "4 2 4 5 fill" {
		t.Fatal(base, local)
	}
	local = local.move(3, matrix.Vec2{30, 45}, view)
	if local.css() != "4 5 4 3" || base.css() != "4 2 4 5 fill" || source.Default.Insets[3] != 5 {
		t.Fatal("local override escaped its element")
	}
}

func TestCanvasWheelKeepsLogicalPixel(t *testing.T) {
	for _, dpi := range []matrix.Float{1, 1.5, 2} {
		c := canvasView{area: matrix.Vec2{750, 500}.Scale(dpi), viewport: matrix.Vec2{1280, 720}, dpi: dpi}
		c.fit()
		at := matrix.Vec2{521, 192}.Scale(dpi)
		p := c.point(at)
		for _, zoom := range []matrix.Float{.25, 1, 2, 10} {
			c.zoomAt(at, zoom)
			if got := c.point(at); got.Distance(p) > .01 {
				t.Fatalf("anchor drift: %v -> %v, DPR %g", p, got, dpi)
			}
		}
		c.fit()
		if c.pan != (matrix.Vec2{}) || c.manual {
			t.Fatal("fit retained manual pan")
		}
	}
}

func TestCanvasProportionalSplitAndAuthoredLength(t *testing.T) {
	makePane := func(at, w, grow float64) map[string]any {
		return map[string]any{"rect": map[string]any{"x": at, "width": w, "height": float64(100)},
			"contentSize": []any{w, float64(100)}, "flexGrow": grow,
			"styles":       map[string]any{"left": "12px"},
			"declarations": map[string]any{"left": map[string]any{"value": "var(--inset)"}}}
	}
	panes := canvasBoxes([]kui.Node{{Key: "a", Path: "root/a"}, {Key: "b", Path: "root/b"}, {Key: "c", Path: "root/c"}},
		map[string]any{"root/a": makePane(0, 100, 1), "root/b": makePane(110, 200, 2), "root/c": makePane(320, 100, 1)}, matrix.Vec2{420, 100})
	edits := canvasSplit(panes, panes[0], 0, 50)
	if len(edits) != 2 || edits[0].Value != "1.5" || edits[1].Value != "1.5" || edits[0].Key != "a" || edits[1].Key != "b" {
		t.Fatalf("incorrect split %v", edits)
	}
	if got := canvasSplit(panes, panes[2], 0, 30); len(got) > 0 {
		t.Fatal("last pane resized unrelated layer")
	}
	if got := canvasInsets(panes[0], canvasRect{}, matrix.Vec2{4, 0}, false); got[0].Value != "calc(var(--inset) + 4px)" {
		t.Fatal(got)
	}
}

func TestCanvasInstanceHitClippingAndOrder(t *testing.T) {
	nodes := []kui.Node{
		{Key: "scene", Path: "scene"},
		{Key: "card", Path: "scene/card[a]"},
		{Key: "heading", Path: "scene/card[a]/heading", Source: "card.kui"},
		{Key: "card", Path: "scene/card[b]"},
		{Key: "heading", Path: "scene/card[b]/heading", Source: "card.kui"},
		{Key: "slotOwner", Path: "scene/card[b]/heading/slotOwner"},
		{Key: "overlay", Path: "scene/overlay"},
		{Key: "footer", Path: "scene/footer"},
	}
	rect := func(x, y, width, height float64, styles map[string]any) map[string]any {
		return map[string]any{"rect": map[string]any{"x": x, "y": y, "width": width, "height": height}, "styles": styles}
	}
	boxes := canvasBoxes(nodes, map[string]any{
		"scene":                           rect(0, 0, 300, 300, nil),
		"scene/card[a]":                   rect(0, 0, 100, 80, map[string]any{"overflow": "hidden"}),
		"scene/card[a]/heading":           rect(0, 0, 120, 100, nil),
		"scene/card[b]":                   rect(0, 100, 100, 100, nil),
		"scene/card[b]/heading":           rect(0, 110, 130, 100, nil),
		"scene/card[b]/heading/slotOwner": rect(10, 120, 70, 10, nil),
		"scene/overlay":                   rect(50, 50, 30, 30, map[string]any{"z-index": "2"}),
		"scene/footer":                    rect(45, 45, 35, 35, nil),
	}, matrix.Vec2{300, 300})
	for p, want := range map[matrix.Vec2]string{{10, 10}: "scene/card[a]", {110, 84}: "scene", {115, 130}: "scene/card[b]", {30, 125}: "scene/card[b]/heading/slotOwner", {70, 70}: "scene/overlay", {-1, 0}: ""} {
		if got := canvasHit(boxes, p); got != want {
			t.Errorf("point %v got %q, want %q", p, got, want)
		}
	}
	w := &UIWorkspace{selected: []string{"card"}, canvas: canvasState{boxes: boxes, occurrence: "scene/card[b]"}}
	if w.canvasPath() != "scene/card[b]" {
		t.Fatal("lost repeated occurrence")
	}
	w.metrics = map[string]any{"scene/card[a]": map[string]any{"color": "blue"}, "scene/card[b]": map[string]any{"color": "red"}}
	if !w.repickCanvas(w.canvas.box("scene/card[a]")) || w.designMetrics()["color"] != "blue" {
		t.Fatal("changing occurrence must refresh inspector")
	}
	if w.repickCanvas(w.canvas.box("scene/card[a]")) {
		t.Fatal("same occurrence needlessly refreshed")
	}
	w.selected = append(w.selected, "footer")
	if !w.repickCanvas(w.canvas.box("scene/card[b]")) || !slices.Equal(w.selected, []string{"footer", "card"}) || w.designMetrics()["color"] != "red" {
		t.Fatal("lost other selected layers or inspected wrong occurrence")
	}
}

func TestCanvasGuidesAndInsets(t *testing.T) {
	a := canvasBox{canvasRect: canvasRect{matrix.Vec2{50, 80}, matrix.Vec2{100, 30}}, key: "a", parent: "root", style: map[string]any{"position": "absolute", "right": "15%", "top": "80px", "bottom": "10px"}}
	b := canvasBox{canvasRect: canvasRect{matrix.Vec2{200, 50}, matrix.Vec2{50, 50}}, key: "b", parent: "root"}
	view := matrix.Vec2{360, 200}
	snap := canvasAlign(a, matrix.Vec2{47, 3}, 0, []canvasBox{a, b}, []string{"a"}, view, 5)
	if snap.delta != (matrix.Vec2{50, 0}) || snap.active != [2]bool{true, false} || snap.line[0] != 200 {
		t.Fatalf("width snap %v", snap)
	}
	off := canvasAlign(a, matrix.Vec2{47, 3}, 0, []canvasBox{a, b}, []string{"a"}, view, 0)
	if off.delta != (matrix.Vec2{47, 0}) {
		t.Fatalf("disabled snap %v", off)
	}
	edits := canvasInsets(a, canvasRect{size: view}, matrix.Vec2{3, -4}, false)
	var values []string
	for _, e := range edits {
		values = append(values, e.Name+"="+e.Value)
	}
	if !slices.Equal(values, []string{"right=calc(15% - 3px)", "top=76px", "bottom=14px"}) {
		t.Fatalf("lost anchors %v", values)
	}
	if x := canvasLength("auto", 4, 20); x != "24px" {
		t.Fatal(x)
	}
	if x := canvasLength("var(--size)", 4, 20); x != "calc(var(--size) + 4px)" {
		t.Fatal(x)
	}
}

func TestCanvasSiblingOrderAndViewportResize(t *testing.T) {
	parent := canvasBox{path: "root", style: map[string]any{"display": "flex"}}
	var boxes []canvasBox
	for i, key := range []string{"a", "b", "c"} {
		boxes = append(boxes, canvasBox{canvasRect: canvasRect{matrix.Vec2{100 * matrix.Float(i), 0}, matrix.Vec2{100, 50}}, key: key, parent: "root"})
	}
	for x, want := range map[matrix.Float]string{101: "b", 195: "c", 260: ""} {
		before, mark := canvasFlow(boxes, boxes[0], matrix.Vec2{x, 20}, []string{"a"}, parent, 2)
		if before != want || mark.size != (matrix.Vec2{2, 50}) {
			t.Fatalf("drop %g: %q, %v", x, before, mark)
		}
	}
	w := new(UIWorkspace)
	w.canvas.canvasView = canvasView{area: matrix.Vec2{900, 700}, viewport: matrix.Vec2{600, 300}, scale: 1.5, dpi: 2}
	drag := canvasDrag{mode: "viewport", start: matrix.Vec2{420, 340}, point: matrix.Vec2{300, 400}}
	if got := w.canvasPreview(drag).rect.size; got != (matrix.Vec2{520, 300}) {
		t.Fatal(got)
	}
	drag.mode = "drawPanel"
	if got := w.canvasPreview(drag).rect.size; got != (matrix.Vec2{80, 40}) {
		t.Fatal(got)
	}
}
