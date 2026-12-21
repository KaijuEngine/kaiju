package motiondoc

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/motion"
	"kaijuengine.com/matrix"
)

type args = map[string]any
type list = []any

func TestBuildMatchesGo(t *testing.T) {
	commands := list{list{"M", 2, 10}, list{"L", 15, 5}, list{"Q", 25, 40, 50, 10}, list{"C", 50, 4, 70, 18, 80, 20}, list{"Z"}}
	doc := args{"width": int64(180), "height": float64(120), "background": "#123", "shapes": list{
		args{"type": "group", "x": 7, "y": 8, "rotation": 5, "opacity": .8, "pivot": list{50, 40}, "scale": list{1, .9}, "clip": list{3, 3, 90, 72}, "children": list{
			args{"type": "circle", "x": 20, "y": 30, "radius": 18, "blend": "additive", "fill": args{"radial": list{"#fa0", "#00000000"}}},
			args{"type": "rect", "width": 90, "height": 80, "radius": 8, "order": -3, "fill": args{"linear": list{"#039", "#FF9911"}}, "shadow": args{"color": "#00000080", "y": 3, "blur": 2}},
			args{"type": "ellipse", "x": 50, "y": 30, "rx": 13, "ry": 10, "blend": "multiply"},
			args{"type": "line", "x": 4, "y": 12, "x2": 34, "y2": 45, "stroke": "#fde", "strokeWidth": 3, "roundCaps": true},
			args{"type": "arc", "x": 50, "y": 40, "radius": 20, "start": -50, "sweep": 225, "glow": args{"color": "#ffa", "blur": 2}},
			args{"type": "path", "y": 33, "commands": commands, "trim": list{.1, .75}, "roundJoins": true},
		}},
		args{"type": "image", "x": 96, "y": 8, "width": 60, "height": 60, "key": "kaiju-icon.png", "uv": list{1, 0, 0, 1}},
		args{"type": "text", "x": 10, "y": 96, "text": "Kaiju", "size": 20, "font": "OpenSans-Regular", "align": "left", "bold": true, "tracking": 2,
			"glyphs": list{args{"index": 0, "rotation": 15, "scale": list{1.2, 1}, "offset": list{0, -2}, "opacity": .7}}},
	}}
	fromDoc, err := Build(doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Build(doc); err != nil {
		t.Fatal("input mutated", err)
	}
	goCanvas := motion.New(180, 120)
	goCanvas.Rect(0, 0, 180, 120).Fill("#123")
	goCanvas.Save().At(7, 8).Rotate(5).Opacity(.8).Pivot(50, 40).Scale(1, .9).Clip(3, 3, 90, 72)
	goCanvas.Circle(20, 30, 18).Blend(motion.Additive).FillPaint(motion.Radial("#fa0", "#00000000"))
	goCanvas.Rect(0, 0, 90, 80).Radius(8).Order(-3).FillPaint(motion.Linear("#039", "#FF9911")).Shadow("#00000080", 0, 3, 2)
	goCanvas.Ellipse(50, 30, 13, 10).Blend(motion.Multiply)
	goCanvas.Line(4, 12, 34, 45).Stroke("#fde", 3).RoundCaps()
	goCanvas.Arc(50, 40, 20, -50, 225).Glow("#ffa", 2)
	goCanvas.Path(new(motion.Path).MoveTo(2, 10).LineTo(15, 5).QuadTo(25, 40, 50, 10).CubicTo(50, 4, 70, 18, 80, 20).Close().Trim(.1, .75)).At(0, 33).RoundJoins()
	goCanvas.Restore()
	goCanvas.Image("kaiju-icon.png", 96, 8, 60, 60).UV(1, 0, 0, 1)
	goCanvas.Text("Kaiju", 20).At(10, 96).Font("OpenSans-Regular").Align("left").Bold().Tracking(2).EachGlyph(func(g *motion.Glyph) {
		if g.Index == 0 {
			g.Rotation = 15
			g.Scale = matrix.Vec2{1.2, 1}
			g.Offset = matrix.Vec2{0, -2}
			g.Opacity = .7
		}
	})
	raw := map[string][]byte{}
	for _, file := range []string{"fonts/OpenSans-Bold.bin", "fonts/OpenSans-Bold.png", "textures/kaiju-icon.png"} {
		data, err := os.ReadFile(filepath.Join("../../../editor/editor_embedded_content/editor_content", file))
		if err != nil {
			t.Fatal(err)
		}
		raw[filepath.Base(file)] = data
	}
	db := assets.NewMockDB(raw)
	fromDoc.SetAssets(db)
	goCanvas.SetAssets(db)
	for _, w := range []int{180, 320} {
		a, err := fromDoc.Preview(t.Context(), w, 120)
		if err != nil {
			t.Fatal(err)
		}
		b, err := goCanvas.Preview(t.Context(), w, 120)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Fatalf("Go and decoded drawing differ at width %d", w)
		}
	}
}

func TestBuildRejectsInvalidRequests(t *testing.T) {
	for _, shape := range []args{
		{"type": "unknown"},
		{"type": "circle", "radius": 1, "strokeWidth": -1},
		{"type": "circle", "radius": 1, "widht": 1},
		{"type": "rect", "width": 100, "height": matrix.NaN()},
		{"type": "rect", "width": 1, "height": 1, "fill": "#0zz"},
		{"type": "ellipse", "rx": 1, "ry": 2, "fill": args{"linear": list{"#fff"}}},
		{"type": "group", "children": list{args{"type": "line", "x2": "0", "y2": 1}}},
		{"type": "image", "key": "../square.png", "width": 1, "height": 1},
		{"type": "text", "text": "test", "size": 12, "font": "../file"},
		{"type": "text", "text": "A B", "size": 12, "glyphs": list{args{"index": 2}}},
		{"type": "text", "text": "A B", "size": 12, "glyphs": list{args{"index": 1}, args{"index": 1}}},
		{"type": "path", "commands": list{list{"L", 0, 0}}},
		{"type": "path", "commands": list{list{"M", 0, 0}, list{"Z", 1}}},
		{"type": "path", "commands": list{list{"M", 0, 0}, list{"L", 1, 1}}, "trim": list{.7, .2}},
	} {
		if c, err := BuildWithImages(args{"width": 1, "height": 1, "shapes": list{shape}}, func(string) bool { return true }); err == nil || c != nil {
			t.Fatalf("unexpected acceptance of %v", shape)
		}
	}
	nested := list{}
	for i := 0; i < maxDepth+1; i++ {
		nested = list{args{"type": "group", "children": nested}}
	}
	label := args{"type": "text", "text": strings.Repeat("a", maxText), "size": 12}
	for _, a := range []args{
		{"width": 10.1, "height": 1, "shapes": list{}},
		{"width": 1, "height": 1, "shapes": list{}, "extra": false},
		{"width": 1, "height": 1, "shapes": nested},
		{"width": 1, "height": 1, "shapes": list{label, label}},
		{"width": 1, "height": 1, "shapes": make(list, maxShapes+1)},
	} {
		if _, err := Build(a); err == nil {
			t.Fatal("expected bad request")
		}
	}
}

func TestQueriesAndProjectImages(t *testing.T) {
	p, err := Path(list{list{"M", 2, 1}, list{"L", 14, 6}})
	if err != nil || p.Length() != 13 {
		t.Fatalf("path %v %v", p, err)
	}
	if _, err := Path(make(list, maxPoints+1)); err == nil {
		t.Fatal("unbounded commands")
	}
	if _, err := Text(motion.New(1, 1), args{"text": "test", "size": 24, "bold": true}); err != nil {
		t.Fatal(err)
	}
	a := args{"width": 1, "height": 1, "shapes": list{args{"type": "image", "key": "project-image", "width": 1, "height": 1}}}
	if _, err := Build(a); err == nil {
		t.Fatal("project image requires explicit approval")
	}
	if _, err := BuildWithImages(a, func(key string) bool { return key == "project-image" }); err != nil {
		t.Fatal(err)
	}
}
