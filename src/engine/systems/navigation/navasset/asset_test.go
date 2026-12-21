package navasset

import (
	"bytes"
	nav "kaijuengine.com/engine/systems/navigation"
	"reflect"
	"slices"
	"testing"
)

func TestSectorProducts(t *testing.T) {
	p := nav.Profile{Name: "walker", Height: 1, Radius: .25, Grade: 1, Speed: 2, Step: .1}
	q := p
	q.Name = "wide"
	q.Radius = .5
	a, b, c, d := nav.Position{-8, 0, 0}, nav.Position{-8, 0, 6}, nav.Position{40, 0, 6}, nav.Position{40, 0, 0}
	geo := nav.Source{Faces: []nav.Face{{Points: [3]nav.Position{a, b, c}, Area: nav.Walk}, {Points: [3]nav.Position{a, c, d}, Area: nav.Walk}}}
	m, err := (nav.TerrainBaker{}).Bake(t.Context(), geo, []nav.Profile{p, q}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{0, 16} {
		files, err := Encode("level", m, size)
		if err != nil {
			t.Fatal(err)
		}
		var reads []string
		read := func(k string) ([]byte, error) { reads = append(reads, k); return files[k], nil }
		asset, err := Load(read, "level")
		if err != nil {
			t.Fatal(err)
		}
		if len(reads) != 1 || (size == 0) != (asset.Graph == nil) {
			t.Fatal("expected index only")
		}
		if size != 0 {
			if len(asset.Sectors) != 4 {
				t.Fatal(asset.Sectors)
			}
			k := coord{X: -1}
			got, err := asset.Detail([]coord{k, k, {X: 1000}})
			if err != nil || len(reads) != 2 || !reflect.DeepEqual(got, m.Detail(asset.Graph, []coord{k})) {
				t.Fatalf("sector selection: %v, %v", reads, err)
			}
		}
		keys := slices.Clone(asset.Sectors)
		slices.Reverse(keys)
		got, err := asset.Detail(keys)
		if err != nil || !reflect.DeepEqual(m, got) {
			t.Fatalf("mesh changed on round trip: %v", err)
		}
		w, err := nav.Open(got, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err = w.Trace(nav.Position{-5, 0, 3}, nav.Position{38, 0, 3}, "wide"); err != nil {
			t.Fatal(err)
		}
		repeat, err := Encode("level", got, size)
		if err != nil || !reflect.DeepEqual(files, repeat) {
			t.Fatalf("nondeterministic encoding: %v", err)
		}
		key := reads[len(reads)-1]
		files[key] = bytes.Clone(files[key])
		files[key][len(files[key])-1] ^= 1
		if _, err = asset.Detail(nil); err == nil {
			t.Fatal("accepted corrupt sector")
		}
		files[Key("level")][4]++
		if _, err = Load(read, "level"); err == nil {
			t.Fatal("accepted unsupported index")
		}
	}
}
