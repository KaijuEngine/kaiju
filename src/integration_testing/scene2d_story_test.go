//go:build editor && debug

package integration_testing

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/authoring/dialoguestudio"
	"kaijuengine.com/editor/automation"
)

func checkStoryDialogue(t *testing.T, root, scripts string, run func(string, ...string)) {
	t.Helper()
	read := func(parts ...string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(parts...))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	write := func(name string, data []byte) {
		t.Helper()
		f := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(f), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	create := func(file, params string) {
		t.Helper()
		run("", "run", filepath.Join(scripts, file+".lua"), "--params", params, "--project", root, "--allow-save")
	}
	illustratedSources(func(name string, img image.Image) {
		if name == "Harbor" || name == "Traveler" {
			saveExamplePNG(t, root, name, img)
			create("import", fmt.Sprintf(`{"file":"%s.png"}`, name))
		}
	})
	write("HarborVoice.wav", read(scripts, "HarborVoice.wav"))
	create("import", `{"file":"HarborVoice.wav"}`)
	write(dialoguestudio.Config, []byte(`{"enabled":true}`))
	// Component discovery compiles the project before Stage links exist.
	write(dialoguestudio.DefaultPath, []byte(`{"version":1,"start":"intro","nodes":[{"id":"intro","text":"The last boat leaves at dawn."}]}`))
	write("src/gameplay/story.go", read(scripts, "story.go"))
	for _, op := range []string{"input", "create", "edit", "restore", "check", "stage", "dialogue", "preview"} {
		create("story", fmt.Sprintf(`{"op":%q}`, op))
	}
	run("", "validate", "--project", root)
	// The HUD is game-owned. Compare only the world above it to Stage.
	crop := func(name string, rect image.Rectangle) []byte {
		img, err := png.Decode(bytes.NewReader(read(root, name)))
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img.(interface {
			SubImage(image.Rectangle) image.Image
		}).SubImage(rect)); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	compare := func(a, b string, rect image.Rectangle, low, high float64) {
		t.Helper()
		_, rms, _, err := automation.CompareStudioPNGs(crop(a, rect), crop(b, rect))
		t.Logf("%s vs %s RMS %.5f", a, b, rms)
		if err != nil || float64(rms) < low || float64(rms) > high {
			t.Fatalf("expected RMS in [%g,%g]: %v", low, high, err)
		}
	}
	world, hud := image.Rect(0, 0, 640, 225), image.Rect(0, 235, 640, 360)
	for _, op := range []string{"edit", "restore", "check"} {
		run(op, "-integrationtest=example-inspector")
		run("", "validate", "--project", root)
		if op == "restore" {
			continue
		}
		run("", "test", filepath.Join(scripts, "story_play.lua"), "--params", fmt.Sprintf(`{"edited":%t}`, op == "edit"), "--launch", "--project", root, "--checkpoints", filepath.Join(root, op), "--update-checkpoints")
		compare(op+"-preview.png", op+"/start.png", world, 0, .025)
		compare(op+"/start.png", op+"/wait.png", hud, .01, 1)
		compare(op+"/start.png", op+"/from-click.png", hud, 0, .001)
		compare(op+"/wait.png", op+"/wait-key.png", hud, 0, .001)
		compare(op+"/start.png", op+"/return.png", hud, 0, .001)
		compare(op+"/start.png", op+"/restart.png", hud, 0, .001)
	}
	compare("edit/start.png", "check/start.png", hud, .01, 1)
	compare("check/start.png", "check/reply.png", world, .02, 1)
	compare("check/wait.png", "check/reply.png", hud, .01, 1)
}
