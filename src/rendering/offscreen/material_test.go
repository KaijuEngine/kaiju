package offscreen_test

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"kaijuengine.com/materials"
	"kaijuengine.com/rendering/offscreen"
)

// Compile both languages independently to SPIR-V and run the actual result.
// The partial final workgroup also exercises the storage buffer length guard.
func TestMaterialComputeReadback(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") == "" {
		t.Skip("set KAIJU_TEST_VULKAN=1 to run material compute shaders")
	}
	d := materials.New("Index ramp", materials.DomainCompute)
	d.Nodes = []materials.Node{
		materials.Apply("i", "index"),
		materials.Constant("half", materials.Float, 0.5),
		materials.Constant("threshold", materials.Float, 32),
		materials.Apply("ramp", "mul", "i", "half"),
		materials.Apply("low", "less", "i", "threshold"),
		materials.Apply("choice", "select", "low", "half", "threshold"),
		materials.Apply("uv", "make_uv", "ramp", "half"),
		materials.Apply("check", "checker", "uv"),
		materials.Apply("result", "vec4", "i", "ramp", "choice", "check"),
	}
	d.Outputs["value"] = "result"
	p, err := materials.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []materials.Backend{materials.GLSL{}, materials.WGSL{}} {
		t.Run(target.Name(), func(t *testing.T) {
			sources, err := p.Emit(target)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			run := func(name string, args ...string) {
				t.Helper()
				if _, err := exec.LookPath(name); err != nil {
					t.Skipf("requires %s", name)
				}
				cmd := exec.Command(name, args...)
				cmd.Dir = dir
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s: %v: %s", name, err, out)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "main."+target.Name()), []byte(sources[0].Code), 0600); err != nil {
				t.Fatal(err)
			}
			if target.Name() == "glsl" {
				run("glslc", "-fshader-stage=compute", "main.glsl", "-o", "main.spv")
			} else if script := os.Getenv("NAGA_WASI"); script != "" {
				run("node", script, "main.wgsl", "main.spv")
			} else {
				run("naga", "main.wgsl", "main.spv")
			}
			run("spirv-val", "--target-env", "vulkan1.0", "main.spv")
			spv, err := os.ReadFile(filepath.Join(dir, "main.spv"))
			if err != nil {
				t.Fatal(err)
			}
			words := make([]uint32, 4*79)
			if err := offscreen.Run(spv, words, 2, 1); err != nil {
				t.Fatal(err)
			}
			for i := range len(words) / 4 {
				choice := float32(0.5)
				if i >= 32 {
					choice = 32
				}
				for j, want := range []float32{float32(i), float32(i) * 0.5, choice, float32(i / 2 % 2)} {
					if got := math.Float32frombits(words[4*i+j]); got != want {
						t.Fatalf("invocation %d channel %d = %g, want %g", i, j, got, want)
					}
				}
			}
		})
	}
}
