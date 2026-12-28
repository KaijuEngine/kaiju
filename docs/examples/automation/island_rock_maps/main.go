// Generate the Lantern Pass rock maps from src/ with
//
//	go run ../docs/examples/automation/island_rock_maps/main.go
//
// Import both PNGs as linear data. Supply height.json as the parameters
// to mesh_terrain_islands.lua for the "resculpt" pass. This small mip lets
// the Lua sculpt use the same relief as the material without pixel readback.
package main

import (
	"encoding/json"
	"flag"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"kaijuengine.com/matrix"
)

type scalar = matrix.Float

const (
	size         = 1024
	mipSize      = 64
	tileMetres   = 8
	reliefMetres = .20
)

// Wrap the integer lattice rather than the finished heights so the slope
// stays continuous through the edges of every tile.
func sample(x, y, w, h int, seed uint32) scalar {
	x, y = (x%w+w)%w, (y%h+h)%h
	n := uint32(y*w+x) + seed*0x9e3779b9
	n = (n ^ n>>16) * 0x7feb352d
	n = (n ^ n>>15) * 0x846ca68b
	return scalar((n^n>>16)>>8) / 16777216
}

func smooth(t scalar) scalar {
	t = matrix.Clamp(t, 0, 1)
	return t * t * (3 - 2*t)
}

func noise(u, v scalar, w, h int, seed uint32) scalar {
	u, v = u*scalar(w), v*scalar(h)
	x, y := int(matrix.Floor(u)), int(matrix.Floor(v))
	a, b := smooth(u-scalar(x)), smooth(v-scalar(y))
	row := func(j int) scalar {
		return matrix.Lerp(sample(x, j, w, h, seed), sample(x+1, j, w, h, seed), a)
	}
	return matrix.Lerp(row(y), row(y+1), b) - .5
}

// Cut interrupted, asymmetrically bevelled fissures. Every cut wanders
// independently along V and disappears into intact rock in places.
func cuts(u, v scalar, count, segments int, seed uint32) scalar {
	x := u * scalar(count)
	base := int(matrix.Floor(x))
	var depth scalar
	for i := base - 1; i <= base+1; i++ {
		a := scalar(i) / scalar(count)
		s := func(n uint32) scalar { return sample(i, 0, count, 1, seed+n) }
		// Linear interpolation gives chipped, angled changes of direction.
		y := (v + s(1)) * scalar(segments)
		j := int(matrix.Floor(y))
		bend := matrix.Lerp(sample(i, j, count, segments, seed+2),
			sample(i, j+1, count, segments, seed+2), y-scalar(j))
		d := x - scalar(i) - .5 - .86*(s(3)-.5) - .53*(bend-.5)
		wear := smooth(.52 + 1.8*noise(a, v, count, segments, seed+4))
		width := (.09 + .29*s(5)) * (.33 + .67*wear)
		if (d < 0) == (s(6) < .5) {
			width *= .36
		}
		t := matrix.Abs(d) / width
		bevel := max(0, 1-t)
		notch := 1 - smooth(t*4)
		depth = max(depth, (.48*bevel+.52*notch)*wear*(.38+.62*s(7)))
	}
	return depth
}

func rock(u, v scalar) scalar {
	// Long striations, with a loose fan of hairline cracks along the grain.
	u += .054*noise(u, v, 4, 2, 1) + .012*noise(u, v, 14, 9, 2) + .003*noise(u, v, 52, 36, 3)
	v += .13*noise(u, v, 4, 2, 4) + .024*noise(u, v, 19, 12, 5)
	h := .53 + .22*noise(u, v, 16, 3, 6) + .125*noise(u, v, 53, 7, 7)
	h -= .31*cuts(u, v, 13, 6, 10) + .14*cuts(u, v, 31, 13, 20)
	h -= .065 * cuts(u, v, 67, 20, 30)

	// Small weathered chips and sparse cross-grain sediment fractures.
	h -= .11 * cuts(v, u, 17, 14, 40) * smooth(2.5*noise(u, v, 9, 12, 50))
	h += .072*noise(u, v, 24, 56, 51) + .043*noise(u, v, 139, 31, 52)
	h += .025*noise(u, v, 83, 137, 53) + .017*noise(u, v, 264, 163, 54)
	return matrix.Clamp(h, 0, 1)
}

func channel(f scalar) uint8 { return uint8(255*matrix.Clamp(f, 0, 1) + .5) }

func maps() (*image.Gray, *image.RGBA, []int) {
	height := image.NewGray(image.Rect(0, 0, size, size))
	normal := image.NewRGBA(height.Bounds())
	field := make([]scalar, size*size)
	coarse := make([]int, mipSize*mipSize)
	const block = size / mipSize
	for y := range size {
		for x := range size {
			i := y*size + x
			field[i] = rock((scalar(x)+.5)/size, (scalar(y)+.5)/size)
			height.Pix[i] = channel(field[i])
			coarse[y/block*mipSize+x/block] += int(height.Pix[i])
		}
	}
	for i, sum := range coarse {
		coarse[i] = (sum + block*block/2) / (block * block)
	}
	at := func(x, y int) scalar {
		return field[(y+size)%size*size+(x+size)%size]
	}
	// Centered differences in metres, with +V running down the PNG.
	const scale = reliefMetres * size / (2 * tileMetres)
	for y := range size {
		for x := range size {
			n := matrix.Vec3{(at(x-1, y) - at(x+1, y)) * scale, (at(x, y-1) - at(x, y+1)) * scale, 1}.Normal()
			normal.SetRGBA(x, y, color.RGBA{channel(.5 + .5*n[0]), channel(.5 + .5*n[1]), channel(.5 + .5*n[2]), 255})
		}
	}
	return height, normal, coarse
}

func save(file string, img image.Image) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	if err = png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func main() {
	dir := flag.String("out", "../.cache/island-rock", "output directory")
	flag.Parse()
	if err := os.MkdirAll(*dir, 0755); err != nil {
		log.Fatal(err)
	}
	height, normal, coarse := maps()
	for name, img := range map[string]image.Image{"LanternRockHeight.png": height, "LanternRockNormal.png": normal} {
		if err := save(filepath.Join(*dir, name), img); err != nil {
			log.Fatal(err)
		}
	}
	params, err := json.Marshal(map[string]any{"step": "resculpt", "height": coarse})
	if err != nil {
		log.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(*dir, "height.json"), params, 0644); err != nil {
		log.Fatal(err)
	}
}
