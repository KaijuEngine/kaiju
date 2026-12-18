//go:build editor && debug

package integration_testing

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// Tiny, asymmetric fixtures expose an inverted axis, the wrong sheet cell,
// missing transparency and mistakes in layer order in either render.
func spriteSources(t *testing.T, root string) {
	t.Helper()
	save := func(name string, img image.Image) {
		f, err := os.Create(filepath.Join(root, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if filepath.Base(root) == "Puppet" {
		save("Puppet", puppetSheet())
		illustratedSources(func(name string, img image.Image) {
			if name == "Harbor" {
				save(name, img)
			}
		})
		return
	}
	if filepath.Base(root) == "Illustration" || filepath.Base(root) == "LitHarbor" {
		illustratedSources(save)
	} else {
		pixelSources(save)
	}
	sheet := image.NewNRGBA(image.Rect(0, 0, 32, 16))
	for y := range 16 {
		for x := range 16 {
			sheet.SetNRGBA(x, y, color.NRGBA{220, 0, 255, 255})
			dx, dy := 2*x-15, 2*y-15
			if dx*dx+dy*dy <= 120 {
				sheet.SetNRGBA(x+16, y, color.NRGBA{255, 207, 30, 255})
			}
		}
	}
	save("Lights", sheet)
}

func pixelSources(save func(string, image.Image)) {
	sky := image.NewNRGBA(image.Rect(0, 0, 160, 90))
	for y := range 90 {
		for x := range 160 {
			c := color.NRGBA{uint8(22 + y*2), uint8(52 + y), uint8(100 + y), 255}
			if (x-119)*(x-119)+(y-36)*(y-36) < 100 {
				c = color.NRGBA{255, 211, 150, 255}
			}
			if y >= 51 {
				c = color.NRGBA{22, 96, 122, 255}
				if (y%4) == 0 && x > 106+y%7 && x < 135-y%9 {
					c = color.NRGBA{244, 167, 115, 255}
				}
			}
			if y >= 68+x/6 {
				c = color.NRGBA{12, 28, 48, 255}
			}
			sky.SetNRGBA(x, y, c)
		}
	}
	save("Harbor", sky)
	person := image.NewNRGBA(image.Rect(0, 0, 16, 24))
	for y := range 24 {
		for x := range 16 {
			c := color.NRGBA{}
			if y > 17 && x >= 4 && x < 12 && x != 8 {
				c = color.NRGBA{19, 21, 49, 255}
			}
			if y < 20 && y >= 9 && x >= 5-y/5 && x < 11+y/5 {
				c = color.NRGBA{41, 217, 157, 255}
			}
			if y < 10 && (x-8)*(x-8)+(y-5)*(y-5) <= 23 {
				c = color.NRGBA{255, 207, 152, 255}
				if y < 4 || x > 9 || x == 5 && y == 6 {
					c = color.NRGBA{36, 22, 57, 255}
				}
			}
			if y >= 9 && y < 11 && x > 0 && x < 13 {
				c = color.NRGBA{251, 93, 65, 255}
			}
			person.SetNRGBA(x, y, c)
		}
	}
	save("Traveler", person)
}
