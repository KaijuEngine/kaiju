package editor_embedded_content

import (
	"bytes"
	"math"
	"os"
	"os/exec"
	"strings"
	"testing"

	"kaijuengine.com/rendering/offscreen"
)

func TestStaticDepthFootprintVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for live shader checks")
	}
	compiler, err := exec.LookPath("glslc")
	if err != nil {
		t.Skip("Vulkan SDK glslc unavailable")
	}
	src, err := os.ReadFile("editor_content/renderer/src/depth_occlusion.glsl")
	if err != nil {
		t.Fatal(err)
	}
	// The offscreen harness uses a single storage buffer. Append the
	// results after the 8x8, 4x4, 2x2 and 1x1 levels of a 16x16 view.
	const header = `#version 450
#define KAIJU_STATIC_HIZ
layout(local_size_x=1) in;
`
	const probe = `
void main() {
    const vec3 lo[6] = vec3[6](
        vec3(-.125,-.125,.5), vec3(-.25,-.25,.5), vec3(-1.2,-.1,.5),
        vec3(-.1,-.1,-.1), vec3(.8,.8,.20001), vec3(.8,.8,.5));
    const vec3 hi[6] = vec3[6](
        vec3(.125,.125,.6), vec3(.25,.25,.6), vec3(-.9,.1,.6),
        vec3(.1,.1,.1), vec3(1.2,1.2,.3), vec3(1.2,1.2,1.1));
    uint i = gl_GlobalInvocationID.x;
    bool hidden = depthBoxOccluded(lo[i],hi[i],mat4(1),uvec2(16));
    hiz.limits[85+i].x = hidden ? 1.0 : 0.0;
}`
	body := strings.Replace(string(src), "binding = 2) readonly buffer", "binding = 0) buffer", 1)
	cmd := exec.Command(compiler, "-O", "-fshader-stage=compute", "-", "-o", "-")
	cmd.Stdin = strings.NewReader(header + body + probe)
	var errors bytes.Buffer
	cmd.Stderr = &errors
	module, err := cmd.Output()
	if err != nil {
		t.Fatalf("glslc: %v: %s", err, errors.String())
	}
	// A hole at (5,5) lies outside the first padded rectangle, but
	// inside the older coarse footprint and the second padded rectangle.
	want := [...]bool{true, false, true, false, false, false}
	words := make([]uint32, 2*(85+len(want)))
	for _, hole := range [][2]int{{5, 5}, {0, 8}} {
		for i := range 2 * 85 {
			words[i] = math.Float32bits(.2)
		}
		x, y, base := hole[0], hole[1], 0
		for size := 8; size > 0; size /= 2 {
			x, y = x/2, y/2
			words[2*(base+y*size+x)+1] = math.Float32bits(1)
			base += size * size
		}
		if err := offscreen.Run(module, words, uint32(len(want)), 1); err != nil {
			t.Fatal(err)
		}
		for i, hidden := range want {
			if got := words[2*(85+i)] != 0; got != hidden {
				t.Errorf("hole %v, box %d: occluded=%t, want %t", hole, i, got, hidden)
			}
		}
		want[1], want[2] = true, false
	}
}
