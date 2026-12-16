package main

import (
	"image"
	"image/png"
	"os"
	"testing"

	"kaijuengine.com/engine/markers/icons"
)

func TestStockAtlas(t *testing.T) {
	f, err := os.Open(output)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := img.(*image.Gray)
	if !ok || got.Bounds() != image.Rect(0, 0, icons.Count*cell, cell) {
		t.Fatalf("expected %d grayscale cells, got %T %v", icons.Count, img, img.Bounds())
	}
	want := atlas()
	for y := range cell {
		for x := range got.Bounds().Dx() {
			value := int(got.GrayAt(x, y).Y)
			// Allow a single quantization level for platform math differences.
			if delta := value - int(want.GrayAt(x, y).Y); delta < -1 || delta > 1 {
				t.Fatalf("stale distance at (%d,%d), run go generate ./generators/world_markers from src", x, y)
			}
			edge := x%cell == 0 || x%cell == cell-1 || y == 0 || y == cell-1
			if edge && value != 0 {
				t.Fatalf("insufficient guard band at (%d,%d), got %d", x, y, value)
			}
		}
	}
}

func TestMarkerSilhouettes(t *testing.T) {
	for i, tc := range []struct {
		name                                 string
		insideX, insideY, outsideX, outsideY float64
	}{
		{"light ray", 12, 4, 12, 5.8},
		{"camera hood and light cutout", 19, 12, 7, 9.6},
		{"effect sparkle", 17.6, 6.4, 14, 8},
		{"pin tip and center hole", 12, 19, 12, 10},
		{"speaker and gap", 19.8, 12, 13.2, 12},
		{"note and space between stems", 8.9, 17.8, 14, 12},
	} {
		if icons.Distance(i, tc.insideX, tc.insideY) <= 0 || icons.Distance(i, tc.outsideX, tc.outsideY) >= 0 {
			t.Errorf("unexpected silhouette for %s", tc.name)
		}
	}
}
