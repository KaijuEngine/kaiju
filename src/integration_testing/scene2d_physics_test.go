//go:build editor && debug

package integration_testing

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/automation"
)

func checkPhysics2D(t *testing.T, root, scripts string, run func(string, ...string)) {
	t.Helper()
	scene := filepath.Base(root)
	save := func(name string, img image.Image) {
		if name == "Lights" {
			return
		}
		file := name + ".png"
		f, err := os.Create(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, img)
		if e := f.Close(); e != nil {
			t.Fatal(e)
		}
		if err != nil {
			t.Fatal(err)
		}
		run("", "run", filepath.Join(scripts, "import.lua"), "--params", fmt.Sprintf(`{"file":%q}`, file), "--project", root, "--allow-save")
	}
	create := func(op string) {
		run("", "run", filepath.Join(scripts, "physics2d.lua"), "--params", fmt.Sprintf(`{"scene":%q,"op":%q}`, scene, op), "--project", root, "--allow-save")
	}
	component := "hotspot.go"
	if scene == "Platformer" {
		component = "runner.go"
		pixelSources(save)
		save("Terrain", gardenTiles())
		create("sheet")
		create("input")
	} else {
		illustratedSources(save)
	}
	dir := filepath.Join(root, "src", "gameplay")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	read := func(path string) []byte {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	if err := os.WriteFile(filepath.Join(dir, component), read(filepath.Join(scripts, component)), 0600); err != nil {
		t.Fatal(err)
	}
	create("stage")
	run("", "validate", "--project", root)
	for _, op := range []string{"edit", "restore", "check"} {
		run(op, "-integrationtest=physics2d")
		run("", "validate", "--project", root)
		if op == "restore" {
			continue
		}
		run("", "test", filepath.Join(scripts, "physics2d_play.lua"), "--params", fmt.Sprintf(`{"scene":%q,"edited":%t}`, scene, op == "edit"), "--launch", "--project", root, "--checkpoints", filepath.Join(root, op), "--update-checkpoints")
		start := read(filepath.Join(root, op, "start.png"))
		_, rms, _, err := automation.CompareStudioPNGs(read(filepath.Join(root, op+"-preview.png")), start)
		if err != nil || rms > .025 {
			t.Fatalf("%s Stage vs Play RMS %.5f (%v)", op, rms, err)
		}
		t.Logf("%s Stage vs Play RMS %.5f", op, rms)
		action := "clicked"
		if scene == "Platformer" {
			action = "jump"
		}
		_, delta, _, err := automation.CompareStudioPNGs(read(filepath.Join(root, op, action+".png")), start)
		if err != nil || delta < .01 {
			t.Fatalf("%s missing visible %s response %.5f (%v)", op, action, delta, err)
		}
	}
	if scene == "Platformer" {
		run("collision", "-integrationtest=tile-paint")
		run("", "validate", "--project", root)
		run("diagnostics", "-integrationtest=tile-paint")
		run("", "validate", "--project", root)
	}
}
