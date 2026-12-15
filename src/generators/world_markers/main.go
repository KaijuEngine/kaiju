// Command world_markers builds the stock world marker distance field.
// Run go generate ./generators/world_markers from src after changing an icon.
package main

//go:generate go run .

import (
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"

	"kaijuengine.com/engine/markers/icons"
)

const (
	output = "../../editor/editor_embedded_content/editor_content/textures/world_markers.png"
	cell   = 128
	spread = 16
)

func atlas() *image.Gray {
	img := image.NewGray(image.Rect(0, 0, cell*icons.Count, cell))
	const scale = cell / 24.0
	for i := range icons.Count {
		for y := range cell {
			for x := range cell {
				d := scale * icons.Distance(i, (float64(x)+.5)/scale, (float64(y)+.5)/scale)
				v := min(1, max(0, .5+d/(2*spread)))
				img.SetGray(i*cell+x, y, color.Gray{Y: uint8(math.Round(255 * v))})
			}
		}
	}
	return img
}

func main() {
	f, err := os.Create(output)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, atlas()); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}
