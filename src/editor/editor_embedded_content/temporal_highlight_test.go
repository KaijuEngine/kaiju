package editor_embedded_content

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
)

// A vertical pan along a depth break should not switch filters when
// horizontal reprojection drifts a fraction of a pixel across an integer.
func TestTemporalHighlightHistoryVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for live shader checks")
	}
	compiler, err := exec.LookPath("glslc")
	if err != nil {
		t.Skip("Vulkan SDK glslc unavailable")
	}
	const dir = "editor_content/renderer/src"
	source, err := os.ReadFile(dir + "/temporal.comp")
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the actual filter with private history and fixed exposure.
	// glslc drops unused scene inputs together with the regular entry point.
	_, functions, _ := strings.Cut(string(source), "float exposure;")
	_, functions, _ = strings.Cut(functions, "};")
	functions, _, _ = strings.Cut(functions, "void main()")
	const inputs = `#version 450
layout(local_size_x=8) in;
layout(binding=0) buffer Results { uint result[]; };
layout(binding=1) uniform sampler2D scene[5];
const float exposure = 1.0;
const uint valid = 1u;
const vec4 jitter = vec4(0), cameraDepth = vec4(0,0,1,0);
const mat4 previousVP = mat4(1);
uint history[3*6*6], outputWords[3*6*6];
`
	const probe = `
void main() {
	uint n = gl_LocalInvocationIndex;
	// The first four lanes put a depth break on the right. The next
	// four put the only bright texels there, with matching depth.
	bool edge = n < 4u;
	for (int i = 0; i < 36; i++) {
		bool right = i % 6 >= 4;
		int y = i / 6;
		float v = edge ? (y < 4 ? 0. : (y == 4 ? .1 : 3.)) : (right ? 3. : 0.);
		history[2*i] = packHalf2x16(vec2(v));
		history[2*i+1] = packHalf2x16(vec2(v,1));
		history[72+i] = floatBitsToUint(edge && right ? 5. : 3.);
	}
	uint phase = n % 4u;
	float dx = phase == 3u ? .5 : (float(phase)-1.)*.0001;
	vec2 q = vec2(3,4.125) + vec2(dx,0);
	vec4 h = highlightHistory(ivec2(6), ivec2(floor(q)), fract(q), 3., false, vec2(0,6));
	result[n] = packHalf2x16(h.ra);
}`
	cmd := exec.Command(compiler, "-O", "-fshader-stage=compute", "-I"+dir, "-", "-o", "-")
	cmd.Stdin = strings.NewReader(inputs + functions + probe)
	var diag bytes.Buffer
	cmd.Stderr = &diag
	module, err := cmd.Output()
	if err != nil {
		t.Fatalf("glslc: %v: %s", err, diag.String())
	}
	var words [8]uint32
	if err := offscreen.Run(module, words[:], 1, 1); err != nil {
		t.Fatal(err)
	}
	for i, w := range words[:3] {
		light := matrix.UnpackHalf(uint16(w))
		confidence := matrix.UnpackHalf(uint16(w >> 16))
		if !(confidence > .99 && light > 0 && matrix.Abs(light-matrix.UnpackHalf(uint16(words[0]))) < .01) {
			t.Errorf("sample %d at depth boundary: light %g, confidence %g", i, light, confidence)
		}
		if peak := matrix.UnpackHalf(uint16(words[4+i] >> 16)); !(peak < .001) {
			t.Errorf("sample %d: negligible bright tap switched filters (confidence %g)", i, peak)
		}
	}
	if matrix.UnpackHalf(uint16(words[7]>>16)) != 1 {
		t.Error("missed a contributing highlight on the same surface")
	}
	if matrix.UnpackHalf(uint16(words[3]>>16)) != 0 {
		t.Error("accepted history halfway across depth boundary")
	}
}
