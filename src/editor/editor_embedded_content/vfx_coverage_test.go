package editor_embedded_content

import (
	"bytes"
	"math"
	"os"
	"os/exec"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
)

// Check the actual vertex helper on the GPU. The fragment masks decrease
// monotonically from the outer envelope sampled here. Smoke and flame add
// noise, so test the worst case where their noise factors are both one.
func TestVFXMaskCoverageVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for live shader checks")
	}
	compiler, err := exec.LookPath("glslc")
	if err != nil {
		t.Skip("Vulkan SDK glslc unavailable")
	}
	const probe = `#version 450
#include "vfx_coverage.glsl"
layout(local_size_x=64) in;
layout(binding=0) buffer Results { float radius[]; };
void main() {
    uint i = gl_GlobalInvocationID.x;
    radius[i] = vfxMaskRadius(i % 4u, radius[i]);
}`
	cmd := exec.Command(compiler, "-O", "-fshader-stage=compute", "-Ieditor_content/renderer/src", "-", "-o", "-")
	cmd.Stdin = strings.NewReader(probe)
	var errors bytes.Buffer
	cmd.Stderr = &errors
	module, err := cmd.Output()
	if err != nil {
		t.Fatalf("glslc: %v: %s", err, errors.String())
	}
	const n = 4096
	var areas [4]matrix.Float
	words := make([]uint32, n*4)
	for i := range words {
		words[i] = math.Float32bits(float32(matrix.Float(i/4) / (n - 1)))
	}
	if err := offscreen.Run(module, words, uint32(len(words)/64), 1); err != nil {
		t.Fatal(err)
	}
	for i, bits := range words {
		shape := i % 4
		alpha := matrix.Float(i/4) / (n - 1)
		radius := math.Float32frombits(bits)
		r := radius * radius
		k := [...]matrix.Float{4.8, 0, 0, 3.8}[shape]
		edge := [...]matrix.Float{.45, .74, .02, .5}[shape]
		x := max(0, (matrix.Float(r)-edge)/(1-edge))
		mask := matrix.Pow(matrix.Float(math.E), -k*matrix.Float(r)) * (1 - x*x*(3-2*x))
		if !(radius >= 0 && radius <= 1 && alpha*mask < .001) {
			t.Fatalf("shape %d alpha %g: radius %g clips alpha %g", shape, alpha, radius, alpha*mask)
		}
		areas[shape] += matrix.Float(1 - r)
	}
	for i, minSaving := range [...]matrix.Float{.12, .008, .03, .08} {
		if got := areas[i] / n; got < minSaving {
			t.Fatalf("shape %d saved only %.1f%% of projected area", i, 100*got)
		}
		t.Logf("shape %d, uniform opacity sweep: %.2f%% less projected area", i, 100*areas[i]/n)
	}
}
