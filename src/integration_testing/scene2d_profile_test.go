//go:build editor && debug

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kaijuengine.com/editor/automation"
)

// TestProfile2D uses a new process for each saved Stage. Point BASE at one
// completed TestScene2D evidence directory. Never write into the input set.
func TestProfile2D(t *testing.T) {
	exe, base := os.Getenv("KAIJU_SCENE2D_EDITOR"), os.Getenv("KAIJU_SCENE2D_BASE")
	if exe == "" || base == "" {
		t.Skip("set KAIJU_SCENE2D_EDITOR and KAIJU_SCENE2D_BASE")
	}
	if !filepath.IsAbs(exe) || !filepath.IsAbs(base) {
		t.Fatal("use absolute editor and evidence paths")
	}
	budget := os.Getenv("KAIJU_SCENE2D_BUDGET")
	limit, known := sceneBudgets[budget]
	if budget != "" && !known {
		t.Fatal("unknown KAIJU_SCENE2D_BUDGET", budget)
	}
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dest, err := os.MkdirTemp(filepath.Join(repo, ".cache"), "profile2d-")
	if err != nil {
		t.Fatal(err)
	}
	t.Log("Reports:", dest)
	for _, name := range []string{"Story", "Pixel", "Mixed", "Pan", "Artwork", "Puppet", "Isometric", "Platformer"} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
			defer cancel()
			src, out := filepath.Join(base, name), filepath.Join(dest, name)
			read := func(path string) []byte {
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				return raw
			}
			cmd := exec.CommandContext(ctx, exe, "-integrationtest=profile-2d")
			cmd.Dir = repo
			cmd.Env = append(os.Environ(), "KAIJU_SCENE2D_PROJECT="+src, "KAIJU_SCENE2D_PROFILE="+out)
			log, err := cmd.CombinedOutput()
			if err != nil || strings.Contains(string(log), "level=ERROR") || strings.Contains(string(log), "Validation Error:") {
				t.Fatalf("%v\n%s", err, log)
			}
			var profile sceneProfile
			if err := json.Unmarshal(read(out+".json"), &profile); err != nil {
				t.Fatal(err)
			}
			if profile.Scene != name || profile.Width != 640 || profile.Height != 360 || profile.Samples != 64 || profile.Settle != 16 {
				t.Fatal("unexpected profile configuration")
			}
			ref := map[string]string{"Artwork": "updated/artwork.png", "Puppet": "check/start.png", "Platformer": "check/start.png", "Isometric": "check/marsh.png"}[name]
			if ref == "" {
				ref = "baseline/framing.png"
			}
			_, rms, _, err := automation.CompareStudioPNGs(read(filepath.Join(src, ref)), read(out+".png"))
			t.Logf("%s %s %dx%d, first sample vs Play %.5f", profile.Device, profile.Platform, profile.Width, profile.Height, rms)
			if err != nil || rms > .025 {
				t.Errorf("unexpected rendered scene: %v", err)
			}
			checkSceneMeasurements(t, profile)
			if known {
				if profile.Platform != limit.platform || profile.Device != limit.device {
					t.Fatalf("no %s budget for %s %s", budget, profile.Platform, profile.Device)
				}
				for _, m := range profile.Passes {
					if err := limit.check(m); err != "" {
						t.Errorf("%s exceeded the %s budget", m.Name, err)
					}
				}
			}
		})
	}
}

func checkSceneMeasurements(t *testing.T, p sceneProfile) {
	t.Helper()
	byName := map[string]sceneMeasurement{}
	for _, m := range p.Passes {
		byName[m.Name] = m
		t.Logf("%s GPU %.3f/%.3f record %.3f/%.3f max %.3f wall %.3f action %.4f ms; %d batches/%d instances, largest %d, %d materials/%d bindings/%d changes, %d transparent/%d ordered, %d triangles; %d buffers + %d images bytes (+%d/-%d requests)",
			m.Name, m.GPU50, m.GPU95, m.Record50, m.Record95, m.RecordMax, m.Wall95, m.Action95, m.Batches, m.Instances, m.Largest, m.Materials, m.Bindings, m.Changes, m.Transparent, m.Ordered, m.Triangles, m.Device.BufferBytes, m.Device.ImageBytes, m.IntervalAllocations, m.IntervalFrees)
		if m.GPU50 <= 0 || m.Record50 <= 0 || m.Device.PeakBytes == 0 {
			t.Error("missing device counters", m.Name)
		}
	}
	still, retired, final := byName["still"], byName["retire"], byName["retire-again"]
	if still.Batches == 0 || still.Instances != byName["reload"].Instances || retired.Batches != 0 || final.Batches != 0 {
		t.Error("unexpected visibility across reload")
	}
	if final.Device.BufferBytes > retired.Device.BufferBytes || final.Device.ImageBytes > retired.Device.ImageBytes {
		t.Error("device allocations grew across retirement")
	}
	switch p.Scene {
	case "Story", "Pixel", "Mixed", "Pan":
		if byName["away"].Instances >= still.Instances || byName["return"].Instances != still.Instances {
			t.Error("camera motion did not cull and restore the scene")
		}
		if still.Transparent == 0 || byName["pan"].Action95 <= 0 {
			t.Error("missing transparent draws or camera samples")
		}
		if p.Scene == "Pixel" && (still.Largest != 68 || still.Batches != 1 || still.Bindings != 1) {
			t.Error("pixel scene no longer shares one instanced draw")
		}
		if p.Scene == "Mixed" && (byName["performance"].Instances != still.Instances || byName["balanced"].Instances != still.Instances) {
			t.Error("quality preset changed visibility")
		}
	case "Artwork":
		if byName["plain"].Ordered+1 != still.Ordered || byName["dressed"].Ordered != still.Ordered {
			t.Error("unexpected layer visibility")
		}
	case "Puppet":
		if byName["wave"].Action95 <= 0 {
			t.Error("no deformation samples")
		}
	case "Isometric":
		cold, restored := byName["cold"].Stream, byName["return"].Stream
		if cold == nil || restored == nil || cold.Evicted == 0 || restored.Loaded <= cold.Loaded || restored.Resident >= restored.Chunks {
			t.Error("no streaming transition", cold, restored)
		}
	case "Platformer":
		contact := byName["collision"].Physics
		if contact == nil || contact.Contacts == 0 || byName["collision"].Action95 <= 0 || final.Physics == nil || final.Physics.Bodies != 0 {
			t.Error("missing contact or retained body", contact)
		}
	}
}

// Keep thresholds opt-in. Timings include the debug renderer, instance
// capture and Vulkan validation. See docs/engine/performance_2d.md.
type sceneBudget struct {
	platform, device string
	gpu95            float64
}

var sceneBudgets = map[string]sceneBudget{
	"windows-rtx4080-super": {"windows/amd64", "NVIDIA GeForce RTX 4080 SUPER", .5},
	"wsl-llvmpipe-20":       {"linux/amd64", "llvmpipe (LLVM 20.1.2, 256 bits)", 25},
}

func (b sceneBudget) check(m sceneMeasurement) string {
	switch {
	case m.GPU95 > b.gpu95:
		return fmt.Sprintf("GPU p95 (%g ms)", b.gpu95)
	case m.Record95 > 3:
		return "CPU recording p95 (3 ms)"
	case m.Device.PeakBytes > 384<<20:
		return "device allocation peak (384 MiB)"
	case m.Stream != nil && (m.Stream.Resident > 4 || m.Stream.MeshBytes > 64<<10):
		return "streamed terrain (4 chunks, 64 KiB of mesh data)"
	case m.Name == "wave" && m.Action95 > .25:
		return "rig deformation p95 (0.25 ms)"
	case m.Name == "collision" && m.Action95 > .1:
		return "contact step p95 (0.1 ms)"
	case (m.Name == "plain" || m.Name == "dressed") && m.IntervalAllocations > 8:
		return "variation refresh (8 Vulkan allocations)"
	case (m.Name == "pan" || m.Name == "collision" || m.Name == "wave") && m.IntervalAllocations != 0:
		return "steady motion (no Vulkan allocations)"
	case (m.Name == "performance" || m.Name == "balanced") && m.IntervalAllocations > 6:
		return "preset switch (6 Vulkan allocations)"
	}
	return ""
}

func TestScene2DBudget(t *testing.T) {
	linux := sceneBudgets["wsl-llvmpipe-20"]
	if linux.check(sceneMeasurement{GPU95: 25}) != "" || linux.check(sceneMeasurement{GPU95: 25.01}) == "" {
		t.Fatal("software Vulkan limit")
	}
	windows := sceneBudgets["windows-rtx4080-super"]
	if windows.check(sceneMeasurement{GPU95: .5, Record95: 3}) != "" {
		t.Fatal("exact limit should pass")
	}
	for _, m := range []sceneMeasurement{
		{GPU95: .501}, {Record95: 3.01}, {Name: "collision", Action95: .11},
		{Name: "wave", Action95: .26}, {Name: "pan", IntervalAllocations: 1},
		{Name: "dressed", IntervalAllocations: 9}, {Name: "balanced", IntervalAllocations: 7},
	} {
		if windows.check(m) == "" {
			t.Errorf("missed budget regression: %+v", m)
		}
	}
}
