package main

import (
	"testing"

	"kaijuengine.com/matrix"
)

// Run from src/ with go test ../docs/examples/automation/island_rock_maps/main.go ../docs/examples/automation/island_rock_maps/main_test.go
func TestRockMaps(t *testing.T) {
	height, normal, coarse := maps()
	for i := range size {
		p := (scalar(i) + .5) / size
		for _, s := range []scalar{-.5 / size, 0, .5 / size} {
			if matrix.Abs(rock(s, p)-rock(s+1, p)) > .0001 || matrix.Abs(rock(p, s)-rock(p, s+1)) > .0001 {
				t.Fatalf("non-periodic relief at %v, edge offset %v", p, s)
			}
		}
	}

	// Reconstruct normals from the quantized displacement map, including
	// gradients across opposite edges where UVs wrap around the texture.
	at := func(x, y int) scalar {
		return scalar(height.GrayAt((x+size)%size, (y+size)%size).Y) / 255
	}
	const scale = reliefMetres * size / (2 * tileMetres)
	var worst scalar = 1
	for y := range size {
		for x := range size {
			c := normal.RGBAAt(x, y)
			got := matrix.Vec3{scalar(c.R) - 127.5, scalar(c.G) - 127.5, scalar(c.B) - 127.5}.Normal()
			want := matrix.Vec3{(at(x-1, y) - at(x+1, y)) * scale, (at(x, y-1) - at(x, y+1)) * scale, 1}.Normal()
			worst = min(worst, got.Dot(want))
		}
	}
	if worst < .996 {
		t.Fatalf("height and tangent normal disagree, minimum dot %v", worst)
	}
	t.Logf("minimum dot between displacement gradient and encoded normal %v", worst)

	const block = size / mipSize
	for i, got := range coarse {
		sum := 0
		for y := range block {
			for x := range block {
				sum += int(height.GrayAt(i%mipSize*block+x, i/mipSize*block+y).Y)
			}
		}
		if matrix.Abs(scalar(sum)/(block*block)-scalar(got)) > .5 {
			t.Fatalf("Lua displacement sample %d disagrees with full-resolution height", i)
		}
	}
}
