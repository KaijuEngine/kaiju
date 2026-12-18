//go:build editor && debug

package integration_testing

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/automation"
)

func checkRendering2D(t *testing.T, root, scripts string, run func(string, ...string)) {
	t.Helper()
	scene := filepath.Base(root)
	spriteSources(t, root)
	img, err := os.Create(filepath.Join(root, "Quay.png"))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(img, gardenTiles())
	if e := img.Close(); e != nil {
		t.Fatal(e)
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Lights", "Traveler", "Harbor", "Quay"} {
		run("", "run", filepath.Join(scripts, "import.lua"), "--params", fmt.Sprintf(`{"file":"%s.png"}`, name), "--project", root, "--allow-save")
	}
	run("", "run", filepath.Join(scripts, "sheet.lua"), "--project", root, "--allow-save")
	apply := func(op string) {
		run("", "run", filepath.Join(scripts, "rendering.lua"), "--params", fmt.Sprintf(`{"scene":%q,"op":%q}`, scene, op), "--project", root, "--allow-save")
	}
	for _, op := range []string{"material", "effect", "sheet", "stage", "camera"} {
		apply(op)
	}
	run("", "validate", "--project", root)
	diff := func(a, b string) float64 {
		read := func(path string) []byte {
			data, err := os.ReadFile(filepath.Join(root, path+".png"))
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
	for _, op := range []string{"initial", "edit", "restore"} {
		if op != "initial" {
			apply(op)
		}
		run(op, "-integrationtest=rendering2d")
		run("", "validate", "--project", root)
		run("", "test", filepath.Join(scripts, "rendering_play.lua"), "--launch", "--project", root, "--checkpoints", filepath.Join(root, op), "--update-checkpoints")
		for _, target := range []string{"stage", "lighting"} {
			if diff(op+"-"+target, op+"/harbor") > .025 {
				t.Fatalf("unexpected %s difference", target)
			}
		}
		if diff(op+"-lighting", op+"-transition") < .08 {
			t.Fatal("transition preview did not change")
		}
	}
	// The zero-degree wipe must darken the left half only. Sample away from
	// the moving ribbon, transition boundary and character.
	for _, sample := range []struct {
		x    int
		dark bool
	}{{116, true}, {538, false}} {
		data, err := os.ReadFile(filepath.Join(root, "initial-wipe.png"))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		r, g, b, _ := img.At(sample.x, 134).RGBA()
		if (r+g+b < 1000) != sample.dark {
			t.Fatalf("unexpected wipe coverage at x=%d", sample.x)
		}
	}
	if diff("initial/harbor", "edit/harbor") < .015 || diff("initial/harbor", "restore/harbor") > .012 {
		t.Fatal("material edit or restore failed")
	}
	if scene == "PixelHarbor" {
		for _, op := range []string{"edit", "restore", "check"} {
			run(op, "-integrationtest=beacon")
			run("", "validate", "--project", root)
			if op == "restore" {
				continue
			}
			dir := "beacon-" + op
			run("", "test", filepath.Join(scripts, "rendering_play.lua"), "--launch", "--project", root, "--checkpoints", filepath.Join(root, dir), "--update-checkpoints")
		}
		if diff("initial/harbor", "beacon-edit/harbor") < .01 || diff("initial/harbor", "beacon-check/harbor") > .005 {
			t.Fatal("VFX offset edit or restore failed")
		}
	}
	if scene == "LitHarbor" {
		for _, op := range []string{"edit", "restore", "check"} {
			run(op, "-integrationtest=light2d-inspector")
			run("", "validate", "--project", root)
			if op == "restore" {
				continue
			}
			dir := "light-" + op
			run("", "test", filepath.Join(scripts, "rendering_play.lua"), "--launch", "--project", root, "--checkpoints", filepath.Join(root, dir), "--update-checkpoints")
			if diff(dir+"-preview", dir+"/harbor") > .025 {
				t.Fatalf("%s light preview differed from Play", op)
			}
		}
		if diff("initial/harbor", "light-edit/harbor") < .015 || diff("initial/harbor", "light-check/harbor") > .012 {
			t.Fatal("inspector light edit or restore failed")
		}
	}
}
