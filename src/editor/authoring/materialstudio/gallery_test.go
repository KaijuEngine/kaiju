// Copyright (c) 2026 Brent Farris. MIT License.
package materialstudio

import (
	"encoding/json"
	"kaijuengine.com/matrix"
	"slices"
	"testing"
)

func TestGalleryRoundTripAndMerge(t *testing.T) {
	s, err := FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	before := Revision(s)
	recipe := Generation{Seed: 19, Ranges: map[string][2]matrix.Float{"opacity": {.1, .8}}, Protect: []Lock{{Kind: "layer", ID: "layer.highlight"}}}
	a, err := recipe.Generate(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := recipe.Generate(s, nil)
	if err != nil || Revision(a) != Revision(b) || Revision(s) != before {
		t.Fatal("nondeterministic generation", err)
	}
	if _, err = recipe.Generate(s, []Lock{{Kind: "parameter", ID: "opacity"}}); err == nil {
		t.Fatal("ignored protection")
	}
	var g Gallery
	if err := g.Fork(Branch{Name: "Azure", Recipe: &recipe}, s, a); err != nil {
		t.Fatal(err)
	}
	if err := g.Fork(Branch{Name: "Deep", Parent: "Azure"}, s, s); err != nil {
		t.Fatal(err)
	}
	if len(g.Sources) != 2 || g.Branches[1].Base != Revision(a) {
		t.Fatal("lost fork ancestry")
	}
	for _, bad := range []Branch{{Name: "Deep"}, {Name: "Unknown", Parent: "Missing"}, {Name: " "}} {
		if g.Fork(bad, s, s) == nil {
			t.Fatal("accepted", bad)
		}
	}
	Parameter(&a.Doc, "opacity").Default[0] = .99
	raw, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	var gallery Gallery
	if err = json.Unmarshal(raw, &gallery); err != nil {
		t.Fatal(err)
	}
	proposal := gallery.Sources[Revision(b)]
	if Revision(proposal) != Revision(b) {
		t.Fatal("aliased branch")
	}
	local := s.Clone()
	Parameter(&local.Doc, "tint").Default[0] = .7
	diff := Review(s, local, proposal)
	merged, err := diff.Merge(local, proposal, nil, nil)
	if err != nil || Parameter(&merged.Doc, "tint").Default[0] != .7 || Parameter(&merged.Doc, "opacity").Default[0] != Parameter(&b.Doc, "opacity").Default[0] {
		t.Fatal(diff, err)
	}
	Parameter(&local.Doc, "opacity").Default[0] = .9
	diff = Review(s, local, proposal)
	if !slices.Equal(diff.Conflicts, []string{"parameter/opacity"}) {
		t.Fatal(diff)
	}
	if _, err = diff.Merge(local, proposal, nil, nil); err == nil {
		t.Fatal("ignored conflicting edit")
	}
	if _, err = BlendControls(local, proposal, .5, []Lock{{Kind: "parameter", ID: "opacity"}}); err == nil {
		t.Fatal("blend bypassed lock")
	}
	blended, err := BlendControls(local, proposal, .5, nil)
	if err != nil || Revision(blended) == Revision(local) {
		t.Fatal(err)
	}
}
func TestTransplantPaintedLayer(t *testing.T) {
	donor, _ := FromPreset("toon-glass")
	s, _ := FromPreset("metal")
	const id = "layer.highlight"
	if err := SetLighting(&donor, DefaultLighting(id, "highlight")); err != nil {
		t.Fatal(err)
	}
	if err := SetMask(&donor, PaintMask{Layer: id, Strokes: []Stroke{{Points: []matrix.Vec2{{.5, .4}}, Radius: .2, Hardness: .9, Strength: 1, Spacing: .2}}}); err != nil {
		t.Fatal(err)
	}
	before := Revision(donor)
	next, err := Transplant(s, donor, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	ls := Layers(next.Doc)
	if len(ls) != len(Layers(s.Doc))+1 || len(next.Masks) != 1 || len(next.Lighting) != 1 || next.Masks[0].Layer != ls[len(ls)-1].ID {
		t.Fatal("incomplete transfer")
	}
	mask := next.Masks[0]
	mask.Strokes = nil
	if err = SetMask(&next, mask); err != nil {
		t.Fatal("copied mask is not editable", err)
	}
	if Revision(donor) != before {
		t.Fatal("donor mutated")
	}
	if _, err := Transplant(s, donor, "unknown", nil); err == nil {
		t.Fatal("unknown layer")
	}
}
func FuzzGalleryMerge(f *testing.F) {
	f.Add(int64(1), "parameter/opacity", false)
	f.Add(int64(-76), "parameter/tint", true)
	base, _ := FromPreset("toon-glass")
	f.Fuzz(func(t *testing.T, seed int64, path string, conflict bool) {
		original := Revision(base)
		s, err := (Generation{Seed: seed}).Generate(base, nil)
		if err != nil {
			t.Fatal(err)
		}
		local := base.Clone()
		if conflict {
			Parameter(&local.Doc, "opacity").Default[0] = .99
		}
		r := Review(base, local, s)
		out, err := r.Merge(local, s, []string{path}, nil)
		if err == nil && (!slices.Contains(r.Available, path) || ValidateSource(out) != nil) {
			t.Fatal("invalid acceptance")
		}
		if Revision(base) != original {
			t.Fatal("mutated base")
		}
	})
}
func BenchmarkGalleryReview(b *testing.B) {
	s, _ := FromPreset("toon-glass")
	other, _ := (Generation{Seed: 32}).Generate(s, nil)
	b.ReportAllocs()
	for b.Loop() {
		_ = Review(s, s, other)
	}
}
