//go:build editor && debug

package integration_testing

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/matrix"
)

// Generate separate editable poses with the same canvas, pivot and palette.
func travelerSheet(src image.Image) image.Image {
	dst := image.NewNRGBA(image.Rect(0, 0, 4*384, 576))
	for i := range 4 {
		x := 384 * i
		draw.Draw(dst, image.Rect(x, 0, x+384, 576), src, image.Point{}, draw.Src)
		switch i {
		case 1:
			// Closed eye and a curved smile.
			for j := 100; j < 173; j++ {
				for u := -18; u <= 18; u++ {
					px := x + 138 + u
					if j > 145 {
						px -= 29
					}
					skin := color.NRGBA{255, 210, 160, 255}
					if j < 133 && j > 103 {
						dst.SetNRGBA(px, j, skin)
					}
					if j >= 150 && j <= 161 && u >= -10 {
						dst.SetNRGBA(px, j, skin)
					}
				}
			}
			for u := -14; u <= 14; u++ {
				for j := range 5 {
					ink := color.NRGBA{41, 35, 63, 255}
					dst.SetNRGBA(x+138+u, 111+u*u/35+j, ink)
					dst.SetNRGBA(x+111+u, 163-u*u/26+j, ink)
				}
			}
		case 2, 3:
			for j := 440; j < 576; j++ {
				left, right := (j-440)/4, -(j-440)/4
				if i == 3 {
					left, right = -(j-440)/4, -(j-440)/3
				}
				for u := range 384 {
					v := left
					if u > 188 {
						v = right
					}
					y := j
					if i == 3 || u < 188 {
						y += (j - 440) / 2
					}
					dst.Set(x+u, j, src.At(u+v, y))
				}
			}
		}
	}
	return dst
}
func checkSequence(t *testing.T, root, scripts string, run func(string, ...string)) {
	t.Helper()
	checkDialogue(t, root, scripts, run)
	decode := func(raw []byte) image.Image {
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	save := func(file string, raw []byte) {
		if err := os.WriteFile(filepath.Join(root, file), raw, 0600); err != nil {
			t.Fatal(err)
		}
		run("", "run", filepath.Join(scripts, "import.lua"), "--params", fmt.Sprintf(`{"file":%q}`, file), "--project", root, "--allow-save")
	}
	illustratedSources(func(name string, img image.Image) {
		if name == "Traveler" {
			img = travelerSheet(img)
		}
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		save(name+".png", b.Bytes())
	})
	const n = 12000
	var wav bytes.Buffer
	wav.WriteString("RIFF")
	binary.Write(&wav, binary.LittleEndian, uint32(36+n*2))
	wav.WriteString("WAVEfmt ")
	binary.Write(&wav, binary.LittleEndian, []uint32{16, 0x10001, 48000, 96000, 0x100002})
	wav.WriteString("data")
	binary.Write(&wav, binary.LittleEndian, uint32(n*2))
	for i := range n {
		x := matrix.Float(i) / 48000
		binary.Write(&wav, binary.LittleEndian, int16(12000*matrix.Sin(4150*x)*(1-4*x)))
	}
	save("Chime.wav", wav.Bytes())
	for _, op := range []string{"clips", "stage"} {
		run("", "run", filepath.Join(scripts, "sequence.lua"), "--params", fmt.Sprintf(`{"op":%q}`, op), "--project", root, "--allow-save")
	}
	read := func(path string) []byte {
		raw, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	run("", "validate", "--project", root)
	for _, op := range []string{"edit", "restore", "check"} {
		run(op, "-integrationtest=sequence")
		// The world and the KUI overlay must both render in Animation.
		workspace := decode(read("workspace-" + op + ".png"))
		if mintPixels(workspace, workspace.Bounds().Inset(220)) < 750 {
			t.Fatal("Animation preview is missing the illustrated character")
		}
		run("", "validate", "--project", root)
		if op == "restore" {
			continue
		}
		end := 1
		if op == "edit" {
			end = 2
		}
		run("", "test", filepath.Join(scripts, "sequence_play.lua"), "--params", fmt.Sprintf(`{"endX":%d}`, end), "--launch", "--project", root, "--checkpoints", filepath.Join(root, op), "--update-checkpoints")
		compare := func(a, b string) float64 {
			_, rms, _, err := automation.CompareStudioPNGs(read(a), read(b))
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s vs %s RMS %.5f", a, b, rms)
			return float64(rms)
		}
		if compare("preview.png", op+"/leap.png") > .025 {
			t.Error("Stage and Play disagree")
		}
		if compare(op+"/stride.png", op+"/leap.png") < .005 || compare(op+"/start.png", op+"/end.png") < .05 {
			t.Error("missing animated poses")
		}
		glyphs := func(frame string) int {
			img := decode(read(op + "/" + frame + ".png"))
			count := 0
			for y := 300; y < 330; y++ {
				for x := 48; x < 590; x++ {
					r, g, b, _ := img.At(x, y).RGBA()
					if min(r, g, b) > 50000 {
						count++
					}
				}
			}
			return count
		}
		a, b, c := glyphs("line"), glyphs("half"), glyphs("end")
		if a != 0 || b < 40 || c < b+40 {
			t.Fatalf("dialogue reveal pixels %d, %d, %d", a, b, c)
		}
		t.Logf("Dialogue pixels %d, %d, %d", a, b, c)
	}
}

func mintPixels(img image.Image, area image.Rectangle) int {
	n := 0
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if g > r+10000 && g > b && b > 35000 {
				n++
			}
		}
	}
	return n
}
