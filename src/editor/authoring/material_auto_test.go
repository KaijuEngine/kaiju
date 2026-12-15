// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func TestAutoQualityLayerGuards(t *testing.T) {
	d := &Document{}
	s, err := ms.FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	original := ms.Revision(s)
	locks := []ms.Lock{{Kind: "layer", ID: "layer.toon"}, {Kind: "layer", ID: "layer.rim"}}
	var rev string
	for i := range 2 {
		next, err := d.OptimizeStudio(t.Context(), s, "Mobile", locks)
		if err != nil {
			t.Fatal(err)
		}
		if next.Quality.Recipe.Layers[0] != "layer.highlight" || len(next.Quality.Approved) != 0 || ms.Revision(s) != original || i > 0 && ms.Revision(next) != rev {
			t.Fatal("unexpected automatic edit", next.Quality.Recipe)
		}
		rev = ms.Revision(next)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.OptimizeStudio(ctx, s, "Mobile", locks); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	noCandidate := func(s ms.State) {
		t.Helper()
		if _, err := d.OptimizeStudio(t.Context(), s, "Mobile", locks); err == nil {
			t.Fatal("unexpected automatic edit")
		}
	}
	response, err := ms.ResponsePreset(s, "damage")
	if err != nil {
		t.Fatal(err)
	}
	bound := s.Clone()
	if err = ms.SetResponse(&bound, response); err != nil {
		t.Fatal(err)
	}
	noCandidate(bound)
	mask := ms.PaintMask{Layer: "layer.highlight", Strokes: []ms.Stroke{{Points: []matrix.Vec2{{.5, .5}}, Radius: .1, Hardness: 1, Strength: 1, Spacing: .5}}}
	if err = ms.SetMask(&s, mask); err != nil {
		t.Fatal(err)
	}
	noCandidate(s)
	if _, err = d.OptimizeStudio(t.Context(), bakeFixture(), "Mobile", nil); err == nil {
		t.Fatal("automatically froze a numeric input")
	}
}

func TestAutoQualityBudgetSelection(t *testing.T) {
	tex := func(value byte) string {
		img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
		img.Pix[0] = value
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		return ms.EmbeddedTexture(b.Bytes())
	}
	doc := m.New("Auto", m.DomainUnlit)
	doc.Parameters = []m.Parameter{{ID: "ta", Type: m.Texture2D, Asset: tex(11)}, {ID: "tb", Type: m.Texture2D, Asset: tex(22)}, {ID: "filter", Type: m.Sampler}}
	doc.Nodes = []m.Node{{ID: "a", Op: "param", Ref: "ta"}, {ID: "b", Op: "param", Ref: "tb"}, {ID: "f", Op: "param", Ref: "filter"}, m.Apply("uv", "uv"), m.Apply("sa", "sample", "a", "f", "uv"), m.Apply("sb", "sample", "b", "f", "uv"), m.Apply("r", "x", "sa"), m.Apply("g", "y", "sb"), m.Apply("color", "color", "r", "g", "r")}
	doc.Outputs["color"] = "color"
	s := ms.State{Doc: doc, Blend: "opaque"}
	b, _ := s.Budget("Mobile")
	b.Samples = 1
	if err := s.SetBudget("Mobile", b); err != nil {
		t.Fatal(err)
	}
	d := &Document{}
	next, err := d.OptimizeStudio(t.Context(), s, "Mobile", nil)
	if err != nil || next.Quality.Recipe.Kind != "pack" {
		t.Fatal("expected pack", err)
	}
	next, err = d.OptimizeStudio(t.Context(), s, "Mobile", []ms.Lock{{Kind: "node", ID: "r"}, {Kind: "parameter", ID: "ta"}})
	if err != nil || next.Quality.Recipe.Kind != "resize" || next.Quality.Recipe.Node != "tb" || next.Quality.Recipe.Width != 4 {
		t.Fatal("expected resize", err)
	}
}
