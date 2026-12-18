//go:build editor && debug

package integration_testing

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/automation"
)

// The two source regions share a sheet but deform independently. The visor
// gives us a high-contrast facial feature well away from the waving hand.
func puppetSheet() image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 448, 320))
	const (
		ink    = 0x17203d
		dark   = 0x2a3957
		shadow = 0xbe95a1
		shell  = 0xffe8c0
		coral  = 0xfb6050
		mint   = 0x64ffe2
	)
	box := func(x, y, w, h, r int, c uint32) {
		for j := range h {
			for i := range w {
				u, v := max(r-i, i-w+1+r, 0), max(r-j, j-h+1+r, 0)
				if u*u+v*v <= r*r {
					img.SetNRGBA(x+i, y+j, color.NRGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 255})
				}
			}
		}
	}
	dot := func(x, y, r int, c uint32) { box(x-r, y-r, 2*r+1, 2*r+1, r, c) }
	for _, x := range []int{127, 193} {
		box(x-13, 235, 26, 50, 10, ink)
		box(x-19, 262, 38, 31, 12, shadow)
		box(x-22, 272, 44, 26, 10, shell)
		box(x-23, 291, 46, 9, 4, dark)
	}
	box(79, 184, 42, 52, 18, ink)
	box(72, 199, 35, 49, 16, shell)
	dot(83, 246, 18, coral)
	box(103, 162, 114, 98, 36, dark)
	box(105, 160, 110, 93, 34, shadow)
	box(105, 158, 110, 83, 30, shell)
	box(120, 179, 80, 41, 17, coral)
	dot(160, 199, 14, ink)
	dot(160, 199, 9, mint)
	box(155, 15, 10, 37, 4, ink)
	dot(160, 16, 12, coral)
	dot(157, 13, 4, shell)
	box(53, 77, 214, 54, 16, coral)
	box(66, 42, 188, 128, 49, ink)
	box(69, 40, 182, 125, 48, shadow)
	box(69, 35, 182, 121, 47, shell)
	box(83, 53, 154, 94, 35, ink)
	box(90, 59, 140, 54, 24, dark)
	for _, x := range []int{125, 195} {
		box(x-7, 75, 14, 24, 7, mint)
		box(x-15, 104, 30, 4, 2, coral)
	}
	box(135, 117, 50, 7, 3, mint)
	// Arm artwork lives in its own 128 x 64 region.
	box(334, 20, 90, 24, 10, ink)
	box(335, 17, 46, 30, 13, shadow)
	box(335, 15, 46, 26, 12, shell)
	dot(343, 32, 21, coral)
	dot(343, 32, 11, dark)
	dot(343, 32, 6, mint)
	dot(384, 32, 13, dark)
	box(384, 18, 37, 28, 12, shell)
	dot(422, 32, 19, coral)
	box(417, 16, 17, 31, 8, 0xff9270)
	return img
}

func checkRig2D(t *testing.T, root, scripts string, run func(string, ...string)) {
	t.Helper()
	spriteSources(t, root)
	for _, name := range []string{"Puppet", "Harbor"} {
		run("", "run", filepath.Join(scripts, "import.lua"), "--params", fmt.Sprintf(`{"file":"%s.png"}`, name), "--project", root, "--allow-save")
	}
	for _, op := range []string{"rig", "layers", "stage", "camera"} {
		run("", "run", filepath.Join(scripts, "rig.lua"), "--params", fmt.Sprintf(`{"op":%q}`, op), "--project", root, "--allow-save")
	}
	run("", "validate", "--project", root)
	compare := func(a, b string) float64 {
		read := func(file string) []byte {
			data, err := os.ReadFile(filepath.Join(root, file+".png"))
			if err != nil {
				t.Fatal(err)
			}
			return data
		}
		_, rms, _, err := automation.CompareStudioPNGs(read(a), read(b))
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s vs %s RMS %.5f", a, b, rms)
		return float64(rms)
	}
	for _, op := range []string{"edit", "restore", "check"} {
		run(op, "-integrationtest=rig-inspector")
		run("", "validate", "--project", root)
		if op == "restore" {
			continue
		}
		run("", "test", filepath.Join(scripts, "rig_play.lua"), "--params", fmt.Sprintf(`{"edited":%t}`, op == "edit"), "--launch", "--project", root, "--checkpoints", filepath.Join(root, op), "--update-checkpoints")
		if compare(op+"-preview", op+"/start") > .025 {
			t.Fatal("Stage and Play disagree")
		}
	}
	if compare("edit/start", "check/start") < .015 || compare("check/end", "edit/start") > .005 || compare("check/start", "check/rest") > .005 {
		t.Fatal("wave, inspector time or restore mismatch")
	}
	// Verify each feature on screen as well as the numerical hand attachment.
	for _, item := range []struct {
		frame               string
		mouth, handX, handY int
	}{{"rest", 140, 399, 219}, {"half", 144, 385, 190}, {"end", 149, 353, 158}} {
		f, err := os.Open(filepath.Join(root, "check", item.frame+".png"))
		if err != nil {
			t.Fatal(err)
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		r, g, b, _ := img.At(270, item.mouth).RGBA()
		if g < 50000 || b < 42000 || r+4000 > g {
			t.Fatalf("missing mouth at y=%d in %s", item.mouth, item.frame)
		}
		r, g, b, _ = img.At(item.handX, item.handY).RGBA()
		if r < 50000 || r < g+4000 || r < b+4000 {
			t.Fatalf("missing glove in %s", item.frame)
		}
	}
}
