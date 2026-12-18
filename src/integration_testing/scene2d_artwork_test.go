//go:build editor && debug

package integration_testing

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/automation"
)

func checkArtwork(t *testing.T, root, scripts string, run func(string, ...string)) {
	t.Helper()
	save := func(file string, img image.Image) {
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, file), b.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(file string) []byte {
		raw, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	decode := func(data []byte) image.Image {
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	paint := func(img *image.NRGBA, rect image.Rectangle, c color.NRGBA) {
		draw.Draw(img, rect, image.NewUniform(c), image.Point{}, draw.Src)
	}
	pixelSources(func(name string, img image.Image) {
		if name == "Traveler" {
			save("Traveler.png", img)
		}
	})
	scarf := image.NewNRGBA(image.Rect(0, 0, 16, 24))
	band := image.Rect(3, 10, 15, 14)
	paint(scarf, band, color.NRGBA{242, 28, 32, 255})
	save("Scarf.png", scarf)
	panel := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	paint(panel, panel.Bounds(), color.NRGBA{255, 176, 24, 255})
	paint(panel, panel.Bounds().Inset(4), color.NRGBA{18, 62, 156, 255})
	save("Frame.png", panel)
	for _, file := range []string{"Traveler.png", "Scarf.png", "Frame.png"} {
		run("", "run", filepath.Join(scripts, "import.lua"), "--params", fmt.Sprintf(`{"file":%q}`, file), "--project", root, "--allow-save")
	}
	apply := func(op string) {
		run("", "run", filepath.Join(scripts, "artwork.lua"), "--params", fmt.Sprintf(`{"op":%q}`, op), "--project", root, "--allow-save")
	}
	for _, op := range []string{"import", "variations", "panel", "stage"} {
		apply(op)
	}
	dialogue := func(op string) {
		if op != "updated" {
			apply(op)
		}
		name := "dialogue-" + op + ".png"
		run("", "render", "--project", root, "--ui", "Content/Dialogue.kui", "--width", "520", "--height", "220", "--out", filepath.Join(root, name))
		img := decode(read(name))
		gold, blue := 0, 0
		for x := range img.Bounds().Dx() {
			r, g, b, _ := img.At(x, 112).RGBA()
			if r > 50000 && g > 30000 && b < 30000 {
				gold++
			}
			if b > g && b > 30000 && r < 25000 {
				blue++
			}
		}
		t.Logf("%s: dialogue gold=%d blue=%d", op, gold, blue)
		if gold < 4 || blue < 260 || (blue > 365) != (op == "wide") {
			t.Errorf("%s: dialogue width or border mismatch", op)
		}
	}
	for _, op := range []string{"dialogue", "wide", "restore"} {
		dialogue(op)
	}
	check := func(edit, name string) {
		run(edit, "-integrationtest=scene2d")
		run("", "validate", "--project", root)
		run("", "test", filepath.Join(scripts, "artwork_play.lua"), "--launch", "--project", root, "--checkpoints", filepath.Join(root, name), "--update-checkpoints")
		a, b := read("preview.png"), read(name+"/artwork.png")
		if err := os.WriteFile(filepath.Join(root, name, "editor.png"), a, 0600); err != nil {
			t.Fatal(err)
		}
		_, rms, _, err := automation.CompareStudioPNGs(a, b)
		t.Logf("%s: editor vs Play RMS %.5f", name, rms)
		if err != nil || rms > .025 {
			t.Errorf("editor/Play mismatch: %v %.5f", err, rms)
		}
		for _, raw := range [][]byte{a, b} {
			img := decode(raw)
			r, g, b, _ := img.At(160, 180).RGBA()
			if name == "dressed" && r <= g || name == "plain" && g <= r || name == "updated" && (b <= r || b <= g) {
				t.Errorf("%s: unexpected character color %x %x %x", name, r, g, b)
			}
			for _, x := range []int{246, 264, 400, 536, 554} {
				r, _, b, _ := img.At(x, 180).RGBA()
				if (r > b) != (x == 246 || x == 554) {
					t.Errorf("%s: sign at x=%d, color %x %x", name, x, r, b)
				}
			}
		}
	}
	check("", "dressed")
	check("plain", "plain")
	run("restore", "-integrationtest=scene2d")
	paint(scarf, band, color.NRGBA{22, 56, 244, 255})
	save("Content/Scarf.png", scarf)
	apply("update")
	dialogue("updated")
	check("", "updated")
}
