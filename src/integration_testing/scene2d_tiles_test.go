//go:build editor && debug

package integration_testing

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/automation"
)

func gardenTiles() image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 48, 16))
	for y := range 16 {
		for x := range 16 {
			grass := color.NRGBA{49, 117, 95, 255}
			if (x+3*y)%13 == 0 && y%5 < 2 {
				grass = color.NRGBA{91, 164, 103, 255}
			}
			stone := color.NRGBA{202, 165, 126, 255}
			if y%8 == 0 || (x+8*(y/8))%16 == 0 {
				stone = color.NRGBA{158, 112, 100, 255}
			} else if y%8 == 1 {
				stone = color.NRGBA{235, 204, 153, 255}
			}
			img.SetNRGBA(x, y, grass)
			img.SetNRGBA(16+x, y, stone)
			r := (x-8)*(x-8) + (y-6)*(y-6)
			var c color.NRGBA
			switch {
			case r < 5:
				c = color.NRGBA{255, 213, 86, 255}
			case r < 24 && (x >= 6 && x <= 10 || y >= 4 && y <= 8):
				c = color.NRGBA{255, 92, 99, 255}
			case x == 8 && y >= 6 && y < 15 || y > 9 && y <= 13 && (x == y-6 || x == 21-y):
				c = color.NRGBA{17, 78, 71, 255}
			}
			img.SetNRGBA(32+x, y, c)
		}
	}
	return img
}

func checkTiles(t *testing.T, root, scripts string, run func(string, ...string)) {
	t.Helper()
	save := func(name string, img image.Image) {
		file := name + ".png"
		f, err := os.Create(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, img)
		if closeErr := f.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if err != nil {
			t.Fatal(err)
		}
		run("", "run", filepath.Join(scripts, "import.lua"), "--params", fmt.Sprintf(`{"file":%q}`, file), "--project", root, "--allow-save")
	}
	save("Terrain", gardenTiles())
	pixelSources(func(name string, img image.Image) {
		if name == "Traveler" {
			save(name, img)
		}
	})
	for _, op := range []string{"sheet", "stage"} {
		run("", "run", filepath.Join(scripts, "tiles.lua"), "--params", fmt.Sprintf(`{"op":%q}`, op), "--project", root, "--allow-save")
	}
	run("", "validate", "--project", root)
	read := func(path string) []byte {
		data, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, op := range []string{"edit", "restore", "check"} {
		run(op, "-integrationtest=tile-paint")
		run("", "validate", "--project", root)
		if op == "restore" {
			continue
		}
		offset := 0
		if op == "edit" {
			offset = 1
		}
		run("", "test", filepath.Join(scripts, "tiles_play.lua"), "--params", fmt.Sprintf(`{"offset":%d}`, offset), "--launch", "--project", root, "--checkpoints", filepath.Join(root, op), "--update-checkpoints")
		play := read(op + "/tiles.png")
		img, err := png.Decode(bytes.NewReader(play))
		if err != nil {
			t.Fatal(err)
		}
		// The actor stays put while the flowers move with the grid. Check
		// rendered pixels as well as the cell metadata and capture agreement.
		if mintPixels(img, image.Rect(160, 142, 220, 200)) < 700 {
			t.Error("missing freeform Traveler")
		}
		for x := -1; x <= 1; x++ {
			center := 320 + (offset+x)*40
			petals := 0
			for y := 165; y < 195; y++ {
				for col := center - 15; col < center+15; col++ {
					r, g, b, _ := img.At(col, y).RGBA()
					if r > g+6000 && b > g {
						petals++
					}
				}
			}
			if petals < 60 {
				t.Errorf("missing flower at %d (only %d petal pixels)", x, petals)
			}
		}
		_, rms, _, err := automation.CompareStudioPNGs(read("preview.png"), play)
		if err != nil || rms > .025 {
			t.Fatalf("Stage vs Play RMS %v, %v", rms, err)
		}
		t.Logf("%s Stage vs Play RMS %.5f", op, rms)
	}
	_, rms, _, err := automation.CompareStudioPNGs(read("edit/tiles.png"), read("check/tiles.png"))
	if err != nil || rms < .025 {
		t.Fatalf("missing grid movement %v, %v", rms, err)
	}
}
