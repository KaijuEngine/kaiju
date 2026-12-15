package materialstudio

import (
	"encoding/json"
	"errors"
	m "kaijuengine.com/materials"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestLightingCurvePreservesGraph(t *testing.T) {
	s, err := FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	original := s.Clone()
	for _, v := range []struct{ layer, axis string }{{"layer.toon", "diffuse"}, {"layer.highlight", "highlight"}, {"layer.rim", "rim"}} {
		c := DefaultLighting(v.layer, v.axis)
		c.Stops[1].Mode = "linear"
		if _, err := Patch(s, []Edit{{Op: "lighting.set", Lighting: &c}}, []Lock{{Kind: "layer", ID: v.layer}}, nil); err == nil {
			t.Fatal("locked edit")
		}
		if err := SetLighting(&s, c); err != nil {
			t.Fatal(err)
		}
		c.Stops[1].Mode = "smooth"
		if err := SetLighting(&s, c); err != nil {
			t.Fatal(err)
		}
		fn := (&Graph{doc: &s.Doc}).function(c.Layer + ".local")
		if fn == nil || !c.managed(fn) {
			t.Fatal("missing local function")
		}
		node := FindNode(&s.Doc, fn.ID, "visual.color1")
		node.Value[0] = .17
		baseline := Revision(s)
		if err := SetLighting(&s, c); err == nil || Revision(s) != baseline {
			t.Fatal("manual edit overwritten")
		}
	}
	if err := ValidateSource(s); err != nil {
		t.Fatal(err)
	}
	if len(s.Doc.Functions) != len(original.Doc.Functions)+3 {
		t.Fatal("shared effects lost")
	}
	c := DefaultLighting("layer.toon", "diffuse")
	c.Stops[1].Position = c.Stops[2].Position
	if err := SetLighting(&s, c); err == nil {
		t.Fatal("misordered stops")
	}
}

func TestResponseLayerAndPaintProtection(t *testing.T) {
	s, _ := FromPreset("toon-glass")
	mask := PaintMask{Layer: "layer.highlight", Strokes: []Stroke{{Points: []matrix.Vec2{{.5, .5}}, Radius: .1, Hardness: 1, Strength: 1, Spacing: .5}}}
	collision := s.Clone()
	collision.Doc.Nodes = append(collision.Doc.Nodes, m.Constant("layer.highlight.paint.mix", m.Float, .5))
	if err := SetMask(&collision, mask); err == nil {
		t.Fatal("overlapping paint namespace")
	}
	if err := SetMask(&s, mask); err != nil {
		t.Fatal(err)
	}
	n := FindNode(&s.Doc, "", "layer.highlight.paint.value")
	n.Op = "y"
	baseline := Revision(s)
	if err := SetMask(&s, PaintMask{Layer: mask.Layer}); err == nil || Revision(s) != baseline {
		t.Fatal("manual edit lost")
	}
	s, _ = FromPreset("toon-glass")
	response, err := ResponsePreset(s, "damage")
	if err != nil {
		t.Fatal(err)
	}
	if err := SetResponse(&s, response); err != nil {
		t.Fatal(err)
	}
	baseline = Revision(s)
	if err := SetLighting(&s, DefaultLighting(mask.Layer, "highlight")); err == nil || Revision(s) != baseline {
		t.Fatal("sculpt deactivated a gameplay target")
	}
	if err := RemoveStudioLayer(&s, mask.Layer); err == nil || Revision(s) != baseline {
		t.Fatal("removed a bound property")
	}
	if err := SetResponse(&s, Response{ID: "damage"}); err != nil {
		t.Fatal(err)
	}
	if err := SetLighting(&s, DefaultLighting(mask.Layer, "highlight")); err != nil {
		t.Fatal(err)
	}
	if err := SetResponse(&s, response); err == nil {
		t.Fatal("accepted a disconnected gameplay target")
	}
}

func TestExplorationHistoryStability(t *testing.T) {
	s, err := FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	c := DefaultLighting("layer.toon", "diffuse")
	c.Stops = c.Stops[:1]
	for i := 1; i <= 32; i++ {
		c.Stops = append(c.Stops, LightStop{Position: matrix.Float(i) / 32, Width: .01, Color: matrix.Vec3{1, .5, .25}, Mode: "smooth"})
	}
	if err := SetLighting(&s, c); err != nil {
		t.Fatal(err)
	}
	mask := PaintMask{Layer: "layer.highlight"}
	for i := range 64 {
		y := matrix.Float(i) / 64
		mask.Strokes = append(mask.Strokes, Stroke{Radius: .01, Strength: .8, Hardness: .3, Spacing: .5, Points: []matrix.Vec2{{.05, y}, {.5, y}, {.95, y}}})
	}
	if err := SetMask(&s, mask); err != nil {
		t.Fatal(err)
	}
	r, err := ResponsePreset(s, "charge")
	if err != nil {
		t.Fatal(err)
	}
	if err := SetResponse(&s, r); err != nil {
		t.Fatal(err)
	}
	var h History
	revs := []string{Revision(s)}
	for i := range 128 {
		for j := range 2 {
			changed, err := h.Edit(&s, "response-key", func(v *State) error {
				v.Responses[0].Tracks[0].Keys[1].Value[0] = matrix.Float(i*2+j+1) / 100
				return nil
			})
			if err != nil || !changed {
				t.Fatal("failed history edit", i, j, err)
			}
		}
		h.EndGesture()
		revs = append(revs, Revision(s))
	}
	if len(h.undo) != 100 || h.CanRedo() {
		t.Fatal("history limit or gesture coalescing")
	}
	for i := 127; i >= 28; i-- {
		if !h.Step(&s, false) || Revision(s) != revs[i] {
			t.Fatal("undo lost a snapshot", i)
		}
	}
	if h.CanUndo() {
		t.Fatal("evicted revision retained")
	}
	for i := 29; i <= 128; i++ {
		if !h.Step(&s, true) || Revision(s) != revs[i] {
			t.Fatal("redo lost a snapshot", i)
		}
	}
	if h.CanRedo() {
		t.Fatal("stale redo after replay")
	}
	if _, err := h.Edit(&s, "", func(v *State) error {
		v.Masks[0].Strokes[0].Points[0][0] = .5
		v.Lighting[0].Stops[1].Width = .2
		v.Responses[0].Range[1] = 2
		return errors.New("roll back")
	}); err == nil || Revision(s) != revs[128] {
		t.Fatal("failed gesture leaked mutable data")
	}
}

func TestPaintMaskReplayAndUndo(t *testing.T) {
	s, err := FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	layer := Layers(s.Doc)[1]
	layer.Mask = "opacity"
	if err := SetLayer(&s.Doc, layer); err != nil {
		t.Fatal(err)
	}
	source := Revision(s)
	var h History
	mask := PaintMask{Layer: layer.ID, Strokes: []Stroke{{Points: []matrix.Vec2{{.25, .5}, {.49, .5}}, Radius: .1, Hardness: .8, Strength: 1, Spacing: .25}}}
	for _, x := range []matrix.Float{.5, .6} {
		mask.Strokes[0].Points[1][0] = x
		if _, err := h.Edit(&s, "paint", func(n *State) error { return SetMask(n, mask) }); err != nil {
			t.Fatal(err)
		}
	}
	h.EndGesture()
	rev := Revision(s)
	if !h.Step(&s, false) || Revision(s) != source || h.CanUndo() {
		t.Fatal("expected one undo")
	}
	if !h.Step(&s, true) || Revision(s) != rev {
		t.Fatal("redo mismatch")
	}
	eraser := mask.Strokes[0]
	eraser.Erase = true
	eraser.Points = []matrix.Vec2{{.4, .5}}
	mask.Strokes = append(mask.Strokes, eraser)
	if _, err := Patch(s, []Edit{{Op: "mask.set", Mask: &mask}}, []Lock{{Kind: "layer", ID: layer.ID}}, nil); err == nil {
		t.Fatal("layer lock bypass")
	}
	if err := SetMask(&s, mask); err != nil {
		t.Fatal(err)
	}
	img, err := mask.Rasterize()
	if err != nil || img.GrayAt(102, 128).Y != 0 || img.GrayAt(64, 128).Y != 255 {
		t.Fatal("coverage", err)
	}
	if _, err := EmbeddedPNG(Parameter(&s.Doc, layer.ID+".paint.texture").Asset); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(struct{ Studio State }{s})
	next, err := ReadSource(raw)
	if err != nil || Revision(next) != Revision(s) {
		t.Fatal("read", err)
	}
	if err := SetMask(&next, PaintMask{Layer: layer.ID}); err != nil || Revision(next) != source {
		t.Fatal("restore failed", err, Compare(next, s))
	}
	mask.Strokes[0].Points = []matrix.Vec2{{.02, .5}, {.98, .5}}
	mask.Strokes = mask.Strokes[:1]
	img, _ = mask.Rasterize()
	if img.GrayAt(128, 128).Y != 0 {
		t.Fatal("crossed UV seam")
	}
	mask.Strokes[0].Spacing = 0
	if _, err := mask.Rasterize(); err == nil {
		t.Fatal("invalid brush")
	}
	uv := []matrix.Vec2{{0, 0}, {0, 1}, {1, 0}, {1, 1}}
	if len(UVWarnings(uv, []uint32{0, 1, 2, 1, 2, 3})) != 0 || len(UVWarnings(uv, []uint32{0, 1, 2, 2, 1, 0})) == 0 || len(UVWarnings(nil, nil)) == 0 {
		t.Fatal("UV diagnostics")
	}
}

func TestResponsesSamplingReviewAndDefaults(t *testing.T) {
	for id, preset := range map[string]string{"charge": "magic", "freeze": "ice", "damage": "toon-glass", "wetness": "wet", "corruption": "toon-glass"} {
		s, _ := FromPreset(preset)
		r, err := ResponsePreset(s, id)
		if err != nil {
			t.Fatal(err)
		}
		r.Range = &[2]matrix.Float{0, 100}
		e := Edit{Op: "response.set", Response: &r}
		if _, err := Patch(s, []Edit{e}, []Lock{{Kind: "parameter", ID: "tint"}}, nil); err == nil {
			t.Fatal("lock bypass")
		}
		next, err := Patch(s, []Edit{e}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		rev := Revision(next)
		r.Tracks[0].Keys[0].Value[0] = 12
		if rev != Revision(next) {
			t.Fatal("alias")
		}
		got, err := Accept(s, next, []string{"response/" + id}, nil)
		if err != nil || Revision(got) != rev {
			t.Fatal("accept", err)
		}
		sample, err := SampleResponse(got, id, 100)
		if err != nil || Revision(got) != rev || slices.Equal(Parameter(&sample.Doc, "tint").Default, Parameter(&s.Doc, "tint").Default) {
			t.Fatal("sample", err)
		}
		if err := SetResponse(&got, Response{ID: id}); err != nil || Revision(got) != Revision(s) {
			t.Fatal("remove", err)
		}
	}
}
