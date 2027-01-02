package editor_embedded_content

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"

	"kaijuengine.com/rendering/offscreen"
)

// Compare every output against the full native sample window, including
// the frame that drops the last different sample and the first change
// after a long uniform run. Test adjacent pixels with independent histories.
func TestUpscaledCameraSamplesVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for live shader checks")
	}
	compiler, err := exec.LookPath("glslc")
	if err != nil {
		t.Skip("Vulkan SDK glslc unavailable")
	}
	const probe = `#version 450
layout(local_size_x=64) in;
layout(binding=0) buffer Results { uint words[]; };
#include "camera_samples.glsl"
void main() {
	uint i = gl_GlobalInvocationID.x;
	const uint pixels = 256u;
	for (uint frame = 0u; frame < 48u; frame++) {
		uint phase = frame % 24u;
		uint v = phase < 10u || phase >= 16u ? i : i + phase*41u;
		vec3 color = vec3(uvec3(v, v*71u, v*193u) & 255u)/255.;
		// Exercise the unquantized return value in flat interiors.
		if (v == i && i < 255u) color.r += float(frame & 1u)/1024.;
		float count = min(8., float(phase+1u));
		bool changed;
		vec3 full = integratePixel(pixels, pixels, i, color, count, false, changed);
		vec3 compact = integratePixel(7u*pixels, pixels, i, color, count, true, changed);
		if (any(notEqual(full, compact))) {
			words[i] = frame+1u;
			return;
		}
	}
}`
	cmd := exec.Command(compiler, "-O", "-fshader-stage=compute", "-Ieditor_content/renderer/src", "-", "-o", "-")
	cmd.Stdin = strings.NewReader(probe)
	var diag bytes.Buffer
	cmd.Stderr = &diag
	module, err := cmd.Output()
	if err != nil {
		t.Fatalf("glslc: %v: %s", err, diag.String())
	}
	const pixels = 256
	words := make([]uint32, 13*pixels)
	if err := offscreen.Run(module, words, pixels/64, 1); err != nil {
		t.Fatal(err)
	}
	for i, frame := range words[:pixels] {
		if frame != 0 {
			t.Fatalf("pixel %d diverged from the full window on sample %d", i, frame)
		}
	}
}
