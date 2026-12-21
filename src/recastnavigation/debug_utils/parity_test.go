package debug_utils

import (
	"bytes"
	"context"
	"os"
	"testing"

	"kaijuengine.com/recastnavigation/recast"
)

type memoryFile struct{ bytes.Buffer }

func (*memoryFile) IsReading() bool       { return true }
func (*memoryFile) IsWriting() bool       { return true }
func (f *memoryFile) Write(p []byte) bool { _, err := f.Buffer.Write(p); return err == nil }
func (f *memoryFile) Read(p []byte) bool  { n, _ := f.Buffer.Read(p); return n == len(p) }
func TestNativeIncline(t *testing.T) {
	ctx := context.Background()
	lo, hi := [3]float32{-2.5, -1.25, -2.5}, [3]float32{1.5, 2.75, 1.5}
	hf := recast.CreateHeightfield(ctx, 16, 16, lo, hi, .25, .0625)
	verts := []float32{-2.5, -.25, -2.5, 1.5, -.25, -2.5, 1.5, .25, 1.5, -2.5, .25, 1.5}
	if err := recast.RasterizeTriangles(ctx, verts, 4, []int{0, 2, 1, 0, 3, 2}, []uint8{1, 1}, 2, hf, 2); err != nil {
		t.Fatal(err)
	}
	recast.FilterLedgeSpans(ctx, 8, 2, hf)
	recast.FilterWalkableLowHeightSpans(ctx, 8, hf)
	chf, err := recast.BuildCompactHeightfield(ctx, 8, 2, hf)
	if err != nil {
		t.Fatal(err)
	}
	recast.ErodeWalkableArea(ctx, 1, chf)
	recast.BuildDistanceField(ctx, chf)
	if !recast.BuildRegions(ctx, chf, 0, 1, 4) {
		t.Fatal("regions")
	}
	cset := recast.BuildContours(ctx, chf, 1, 12, int(recast.ContourTessWallEdges))
	for _, ext := range []string{"chf", "cset"} {
		t.Run(ext, func(t *testing.T) {
			native, err := os.ReadFile("../testdata/incline." + ext)
			if err != nil {
				t.Fatal(err)
			}
			var generated, roundtrip, input memoryFile
			input.Write(native)
			if ext == "chf" {
				var field recast.CompactHeightfield
				if !ReadCompactHeightfield(&field, &input) || !DumpCompactHeightfield(&field, &roundtrip) || !DumpCompactHeightfield(chf, &generated) {
					t.Fatal("heightfield I/O failed")
				}
			} else {
				var cs recast.ContourSet
				if !ReadContourSet(&cs, &input) || !DumpContourSet(&cs, &roundtrip) || !DumpContourSet(cset, &generated) {
					t.Fatal("contour I/O failed")
				}
			}
			for label, got := range map[string][]byte{"Go pipeline": generated.Bytes(), "native round trip": roundtrip.Bytes()} {
				if !bytes.Equal(got, native) {
					for i := range min(len(got), len(native)) {
						if got[i] != native[i] {
							t.Fatalf("%s differs at byte %d: %#x != %#x (length %d/%d)", label, i, got[i], native[i], len(got), len(native))
						}
					}
					t.Fatalf("%s length %d, expected %d", label, len(got), len(native))
				}
			}
		})
	}
}
