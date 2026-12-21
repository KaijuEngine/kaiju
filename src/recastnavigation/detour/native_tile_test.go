package detour

import (
	"bytes"
	"os"
	"slices"
	"testing"
)

func TestNativeTile(t *testing.T) {
	native, err := os.ReadFile("../testdata/pair.detour")
	if err != nil {
		t.Fatal(err)
	}
	p := NavMeshCreateParams{Verts: []uint16{0, 0, 0, 0, 0, 4, 4, 0, 4, 4, 0, 0, 8, 0, 4, 8, 0, 0}, VertCount: 6, Polys: []uint16{0, 1, 2, 3, 0xffff, 0xffff, 1, 0xffff, 3, 2, 4, 5, 0, 0xffff, 0xffff, 0xffff}, PolyCount: 2, Nvp: 4, PolyAreas: []uint8{1, 1}, PolyFlags: []uint16{2, 2}, Bmax: [3]float32{8, 2, 4}, Cs: 1, Ch: .25, WalkableHeight: 1, WalkableRadius: .25, WalkableClimb: .125, BuildBvTree: true}
	data, _, ok := CreateNavMeshData(&p)
	if !ok {
		t.Fatal("building native fixture in Go")
	}
	if !bytes.Equal(data, native) {
		for i := 0; i < min(len(data), len(native)); i++ {
			if data[i] != native[i] {
				t.Fatalf("tile byte %d: got %d, want %d (lengths %d/%d)", i, data[i], native[i], len(data), len(native))
			}
		}
		t.Fatal("tile lengths differ")
	}
	swapped := slices.Clone(native)
	if !NavMeshDataSwapEndian(swapped) || bytes.Equal(swapped, native) || !NavMeshHeaderSwapEndian(swapped) || !NavMeshHeaderSwapEndian(swapped) || !NavMeshDataSwapEndian(swapped) || !bytes.Equal(swapped, native) {
		t.Fatal("tile endian round trip")
	}
	m := &NavMesh{}
	if err = m.InitSingleTile(native, 0); err != nil {
		t.Fatal(err)
	}
	q := NewNavMeshQuery()
	if err = q.Init(m, 32); err != nil {
		t.Fatal(err)
	}
	a, b, ext := [3]float32{1, 0, 2}, [3]float32{7, 0, 2}, [3]float32{.3, 1, .3}
	filter := NewQueryFilter()
	start, _, _ := q.FindNearestPoly(a, ext, filter)
	end, _, _ := q.FindNearestPoly(b, ext, filter)
	var refs [8]PolyRef
	n, err := q.FindPath(start, end, a, b, filter, refs[:])
	if err != nil || n != 2 || refs[0] != start || refs[1] != end {
		t.Fatalf("native corridor %v (%v)", refs[:n], err)
	}
	if err = m.InitSingleTile(native[:len(native)-1], 0); err == nil {
		t.Fatal("truncated native tile accepted")
	}
}
