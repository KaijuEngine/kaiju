//go:build editor && debug

package integration_testing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"kaijuengine.com/editor/automation"
)

// Set KAIJU_SCENE2D_EDITOR to the absolute path of the freshly built rawsrc
// editor. Keep projects and measurements for inspection, outside source control.
func TestScene2D(t *testing.T) {
	exe := os.Getenv("KAIJU_SCENE2D_EDITOR")
	if exe == "" {
		t.Skip("set KAIJU_SCENE2D_EDITOR to exercise Stage and Play")
	}
	if !filepath.IsAbs(exe) {
		t.Fatal("expected an absolute editor path")
	}
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(repo, ".cache")
	if err = os.MkdirAll(cache, 0755); err != nil {
		t.Fatal(err)
	}
	base, err := os.MkdirTemp(cache, "scene2d-")
	if err != nil {
		t.Fatal(err)
	}
	t.Log("Evidence:", base)
	scripts := filepath.Join(repo, "src", "integration_testing", "testdata", "scene2d")
	for _, scene := range []string{"Story", "Pixel", "Mixed"} {
		t.Run(scene, func(t *testing.T) {
			root := filepath.Join(base, scene)
			run := func(edit string, args ...string) {
				t.Helper()
				ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, exe, args...)
				cmd.Dir = repo
				cmd.Env = append(os.Environ(), "KAIJU_SCENE2D_PROJECT="+root, "KAIJU_SCENE2D_EDIT="+edit)
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%v: %v\n%s", args, err, out)
				}
				if args[0] == "validate" {
					t.Logf("%s", out)
				}
			}
			run("", "-newproject="+root, "-enginemode=custom", "-enginepath="+filepath.Join(repo, "src"), "-projectname="+scene)
			run("", "validate", "--project", root)
			run("", "run", filepath.Join(scripts, "create.lua"), "--params", fmt.Sprintf(`{"scene":%q}`, scene), "--project", root, "--allow-save")
			read := func(parts ...string) []byte {
				t.Helper()
				data, err := os.ReadFile(filepath.Join(root, filepath.Join(parts...)))
				if err != nil {
					t.Fatal(err)
				}
				return data
			}
			check := func(edit, label string, width float32) {
				t.Helper()
				run(edit, "-integrationtest=scene2d")
				run("", "validate", "--project", root)
				run("", "test", filepath.Join(scripts, "play.lua"), "--launch", "--project", root, "--checkpoints", filepath.Join(root, label), "--update-checkpoints")
				var state struct {
					Framing struct {
						Camera struct{ Projection [16]float32 }
					}
				}
				if err := json.Unmarshal(read(label, "checkpoints.json"), &state); err != nil {
					t.Fatal(err)
				}
				if got := state.Framing.Camera.Projection[0]; got != 2/width {
					t.Fatalf("Play projection %v after setting camera width %v", got, width)
				}
				var profile struct {
					Result struct {
						Frame   struct{ Samples int }
						Metrics struct{ RecordMaxMS float64 }
					}
				}
				if err := json.Unmarshal(read("profile.json"), &profile); err != nil {
					t.Fatal(err)
				}
				if profile.Result.Frame.Samples != 8 || profile.Result.Metrics.RecordMaxMS <= 0 {
					t.Fatal("missing render measurements")
				}
				preview, play := read("preview.png"), read(label, "framing.png")
				// Two equally empty captures would pass a relative comparison.
				// Check the warm Beacon against the cooler sky in both renders.
				beaconY := map[string]int{"Story": 71, "Pixel": 140, "Mixed": 84}[scene]
				for _, frame := range [][]byte{preview, play} {
					img, err := png.Decode(bytes.NewReader(frame))
					if err != nil {
						t.Fatal(err)
					}
					sky, _, _, _ := img.At(320, 20).RGBA()
					mark, _, _, _ := img.At(320, beaconY).RGBA()
					if mark <= sky+0x3000 {
						t.Fatalf("expected Beacon at (320, %d)", beaconY)
					}
				}
				diff, rms, _, err := automation.CompareStudioPNGs(preview, play)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("%s: preview vs Play RMS %.5f, recordMaxMS %.3f", label, rms, profile.Result.Metrics.RecordMaxMS)
				// Stage and Play can rasterize edges differently.
				if rms > 0.025 {
					if err := os.WriteFile(filepath.Join(root, label, "diff.png"), diff, 0600); err != nil {
						t.Fatal(err)
					}
					t.Error("Stage and Play disagree, inspect diff.png")
				}
			}
			if scene == "Story" {
				check("widen", "wide", 20)
				run("restore", "-integrationtest=scene2d")
			}
			check("", "baseline", 16)
		})
	}
}
