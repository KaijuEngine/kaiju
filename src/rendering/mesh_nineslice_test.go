package rendering

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

func approxFloat(a, b matrix.Float) bool {
	return math.Abs(float64(a-b)) < 1e-4
}

func TestMeshNineSliceDataPreservesCornersAndOmitCenter(t *testing.T) {
	opts := NineSliceMeshOptions{
		Width:         4.0,
		Height:        2.0,
		Pivot:         [2]float32{0.5, 0.5},
		TexWidth:      64,
		TexHeight:     64,
		Borders:       textures.NineSlice{Left: 8, Top: 16, Right: 8, Bottom: 16},
		PixelsPerUnit: 32, // 8px = 0.25u, 16px = 0.5u
	}
	verts, idx := MeshNineSliceData(opts)
	if len(verts) != 16 {
		t.Fatalf("expected 16 vertices, got %d", len(verts))
	}
	if len(idx) != 54 {
		t.Fatalf("expected 54 indices (9 quads), got %d", len(idx))
	}
	// Left corner width should be 0.25u regardless of 4.0u total width.
	if !approxFloat(verts[0].Position.X(), -2.0) || !approxFloat(verts[1].Position.X(), -1.75) {
		t.Fatalf("unexpected left border positions: %v -> %v", verts[0].Position.X(), verts[1].Position.X())
	}
	if !approxFloat(verts[1].UV0.X(), 8.0/64.0) || !approxFloat(verts[4].UV0.Y(), 16.0/64.0) {
		t.Fatalf("unexpected inner UV stops: u=%v v=%v", verts[1].UV0.X(), verts[4].UV0.Y())
	}

	opts.Borders.OmitCenter = true
	_, idxOmit := MeshNineSliceData(opts)
	if len(idxOmit) != 48 {
		t.Fatalf("expected 48 indices when OmitCenter=true, got %d", len(idxOmit))
	}
}

func TestMeshNineSliceDataClampsBordersAndSupportsSubRectXZ(t *testing.T) {
	sub := textures.SpriteRect{Key: "btn", Name: "btn", X: 32, Y: 0, Width: 32, Height: 32}
	opts := NineSliceMeshOptions{
		Width:         0.2, // smaller than 16+16 px at ppu=32 (1.0u)
		Height:        0.2,
		Pivot:         [2]float32{0.5, 0.5},
		TexWidth:      64,
		TexHeight:     64,
		SubRect:       &sub,
		Borders:       textures.NineSlice{Left: 16, Top: 16, Right: 16, Bottom: 16},
		PixelsPerUnit: 32,
		PlaneXZ:       true,
	}
	verts, _ := MeshNineSliceData(opts)
	// Clamped borders should meet cleanly at x=0 without crossing.
	if !approxFloat(verts[1].Position.X(), 0) || !approxFloat(verts[2].Position.X(), 0) {
		t.Fatalf("expected clamped border meet at x=0, got %v and %v", verts[1].Position.X(), verts[2].Position.X())
	}
	if verts[0].Normal.Y() != 1 {
		t.Fatalf("expected +Y normal for XZ plane, got %v", verts[0].Normal)
	}
	if !approxFloat(verts[0].UV0.X(), 0.5) || !approxFloat(verts[3].UV0.X(), 1.0) {
		t.Fatalf("expected sub-rect UVs [0.5, 1.0], got [%v, %v]", verts[0].UV0.X(), verts[3].UV0.X())
	}
}

func TestNineSliceProjectDensity(t *testing.T) {
	var meta *textures.TextureMeta
	for _, ppu := range []float32{32, 64} {
		opts := NineSliceMeshOptions{Width: 2, Height: 2, TexWidth: 32, TexHeight: 32, Borders: textures.NineSlice{Left: 8}, PixelsPerUnit: meta.ResolvePPU(ppu)}
		vertices, _ := MeshNineSliceData(opts)
		if width := vertices[1].Position.X() - vertices[0].Position.X(); width != 8/matrix.Float(ppu) {
			t.Errorf("%g PPU: got %g", ppu, width)
		}
	}
}
