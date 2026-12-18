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
	"strings"
	"testing"

	"kaijuengine.com/editor/automation"
)

// Each layout uses the same logical palette, cut to the appropriate footprint.
func meadowSheet(layout string) image.Image {
	w := 16
	if layout == "isometric" {
		w = 32
	}
	dst := image.NewNRGBA(image.Rect(0, 0, 5*w, 16))
	abs := func(x int) int { return max(x, -x) }
	for i := range 5 {
		for y := range 16 {
			for x := range w {
				dx, dy := abs(2*x+1-w), abs(2*y+1-16)
				inset := min(15-dy, w-1-dx)
				switch layout {
				case "isometric":
					inset = (32 - dx - 2*dy) / 2
				case "hexagonal":
					inset = min(inset, 16-dy-(dx+1)/2)
				}
				if inset < 0 {
					continue
				}
				c := color.NRGBA{65, 145, 96, 255}
				if i >= 3 {
					c = color.NRGBA{32, 106, 155, 255}
				}
				if inset <= 1 {
					c.R = c.R * 3 / 4
					c.G -= 20
					c.B -= 12
				}
				if i <= 2 && (x+3*y)%11 == 1 && inset >= 3 {
					c = color.NRGBA{113, 179, 96, 255}
				}
				if i == 1 && dx < 6 && dy < 4 {
					c = color.NRGBA{255, 200, 79, 255}
				}
				if i == 2 && x > w/2 && inset <= 4 {
					c = color.NRGBA{247, 195, 114, 255}
				}
				if i >= 3 && y%6 == 3 && inset > 2 {
					c = color.NRGBA{87, 174, 187, 255}
				}
				if i == 4 && dx < 7 && dy <= 3 {
					c = color.NRGBA{122, 204, 126, 255}
				}
				if i == 4 && dx < 3 && dy <= 1 {
					c = color.NRGBA{255, 148, 175, 255}
				}
				dst.SetNRGBA(i*w+x, y, c)
			}
		}
	}
	return dst
}

func checkWorldTiles(t *testing.T, root, scripts string, run func(string, ...string)) {
	t.Helper()
	name := filepath.Base(root)
	layout := strings.ToLower(name)
	f, err := os.Create(filepath.Join(root, "Meadow.png"))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, meadowSheet(layout))
	if closeErr := f.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	run("", "run", filepath.Join(scripts, "import.lua"), "--params", `{"file":"Meadow.png"}`, "--project", root, "--allow-save")
	for _, op := range []string{"sheet", "stage"} {
		run("", "run", filepath.Join(scripts, "world_tiles.lua"), "--params", fmt.Sprintf(`{"op":%q,"projection":%q,"name":%q}`, op, layout, name), "--project", root, "--allow-save")
	}
	run("", "validate", "--project", root)
	read := func(file string) []byte {
		b, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for _, op := range []string{"edit", "restore", "check"} {
		run(op, "-integrationtest=world-tiles")
		run("", "validate", "--project", root)
		if op == "restore" {
			continue
		}
		run("", "test", filepath.Join(scripts, "world_tiles_play.lua"), "--params", fmt.Sprintf(`{"projection":%q,"edited":%t}`, layout, op == "edit"), "--launch", "--project", root, "--checkpoints", filepath.Join(root, op), "--update-checkpoints")
		play := read(op + "/marsh.png")
		img, err := png.Decode(bytes.NewReader(play))
		if err != nil {
			t.Fatal(err)
		}
		// Matching empty captures would also have a near-zero RMS. Require the
		// island and water to appear in Play, fully inside the camera.
		land, water := 0, 0
		for y := range img.Bounds().Dy() {
			for x := range img.Bounds().Dx() {
				r, g, b, _ := img.At(x, y).RGBA()
				if g > r+6500 && g > b+1800 {
					land++
					if x == 0 || y == 0 || x == img.Bounds().Dx()-1 || y == img.Bounds().Dy()-1 {
						t.Fatal("terrain touches the camera boundary")
					}
				}
				if b > r+14500 && g > r+10500 {
					water++
				}
			}
		}
		if land < 20000 || water < 500 {
			t.Fatalf("missing terrain pixels, land %d water %d", land, water)
		}
		_, rms, _, err := automation.CompareStudioPNGs(read(op+"-preview.png"), play)
		if err != nil || rms > .025 {
			t.Fatalf("%s: Stage vs Play RMS %.5f (%v)", op, rms, err)
		}
		t.Logf("%s: Stage vs Play RMS %.5f", op, rms)
	}
	_, rms, _, err := automation.CompareStudioPNGs(read("edit/marsh.png"), read("check/marsh.png"))
	if err != nil || rms > .005 {
		t.Fatalf("cold edit changed visible terrain %.5f %v", rms, err)
	}
}
