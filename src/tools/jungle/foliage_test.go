package jungle

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestFoliageCuts(t *testing.T) {
	s := Scene{root: t.TempDir(), Materials: []Material{{Name: "bark"}, {Name: "leaf", AlphaLinked: true}, {Name: "culled", AlphaLinked: true, BackfaceCulling: true}},
		Meshes: []Mesh{{Name: "fern", Placements: 7, Corners: 4, Triangles: 4, UVLayers: []string{"uv"}, Sections: []Section{{0, 0, 1}, {1, 1, 2}, {2, 2, 1}}}}}
	f, err := os.Create(filepath.Join(s.root, "meshes.bin"))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []any{
		[]float32{0, 0, 0, 0, 0, 1, 0, 0, 1, 0, 0, 0, 0, 1, 1, 0, 1, 1, 0, 0, 0, 1, 1, 1, 0, 1, 0, 0, 0, 1, 0, 1},
		[]uint32{0, 1, 3, 0, 1, 2, 0, 2, 3, 2, 1, 0},
	} {
		if err := binary.Write(f, binary.LittleEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	r, err := s.FoliageCuts()
	if err != nil {
		t.Fatal(err)
	}
	if r.Material != "leaf" || r.Name != "fern" || !r.TwoSided || r.Expanded != 14 || r.Cuts.RootsOnly != 2 || r.Cuts.FullyResident != 2 || r.BoundaryEdges != 4 || r.RootsUVArea != 1 || r.SourceUVArea != 1 || r.SharedEdgesAcrossClusters != 0 {
		t.Fatalf("wrong section or altered coverage %+v", r)
	}
	s.Materials[1].AlphaLinked = false
	if _, err := s.FoliageCuts(); err == nil {
		t.Fatal("accepted a culled or opaque section")
	}
}
