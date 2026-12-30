// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
)

// Run the actual software shader's history test on both sides of the
// ordinary age boundary, without relying on a particular jitter phase.
func TestSoftwareGIReuseConfidenceVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 to check software GI history")
	}
	compiler, err := exec.LookPath("glslc")
	if err != nil {
		t.Skip("glslc unavailable")
	}
	const dir = "../editor/editor_embedded_content/editor_content/renderer/src"
	source, err := os.ReadFile(dir + "/ray_software.comp")
	if err != nil {
		t.Fatal(err)
	}
	kernel := strings.Replace(string(source), "#include \"ray_indirect.glsl\"", "#define main traceMain\n#include \"ray_indirect.glsl\"\n#undef main", 1) + `
void main() {
    int i = int(gl_LocalInvocationIndex);
    if (i >= 8) return;
    int at = i * 16;
    uint age = i==0 ? 2u : i==1 ? 4u : i==2 ? 5u : 3u;
    vec3 normal = vec3(0,1,0);
    raw[at] = floatBitsToUint(i==0 || i==3 ? 0.07 : 0.0);
    raw[at+1] = floatBitsToUint(i==4 ? 0.015 : 0.0);
    raw[at+2] = 0u;
    raw[at+3] = packSnorm4x8(vec4(normal,0)) | (age<<28u);
    raw[at+4] = 0xc0000000u;
    raw[at+5] = packF2x11_1x10(vec3(1));
    raw[at+6] = 123u;
    if (i==5) normal = normalize(vec3(0.16,1,0));
    vec3 light = vec3(i==6 ? 1.2 : 1.0);
    bool hit = reuseSample(at,at+7,at+14,vec4(0),normal,i==7 ? 0xc0000100u : 0xc0000000u,light,10.0,0u);
    raw[at+15] = hit ? (raw[at+10]>>28u) : 0u;
}
`
	cmd := exec.Command(compiler, "-I", dir, "-fshader-stage=compute", "-O", "-", "-o", "-")
	cmd.Stdin = strings.NewReader(kernel)
	cmd.Stderr = os.Stderr
	spv, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	out := make([]uint32, 8*16)
	if err := offscreen.RunBindings(spv, [][]uint32{{0}, {0}, {0}, out}, 1, 1); err != nil {
		t.Fatal(err)
	}
	for i, want := range []uint32{3, 5, 0, 0, 0, 0, 0, 0} {
		if got := out[i*16+15]; got != want || (want != 0 && out[i*16+14] != 123) {
			t.Fatalf("case %d returned age %d, want %d", i, got, want)
		}
	}
}

func TestSoftwareGIReuse(t *testing.T) {
	t.Setenv("KAIJU_GI_REUSE", "1")
	var cache surfaceReuse
	e := rayEffects{filtered: true, raw: &geometryBlock{capacity: 1280 * 720 * 4}}
	for i := range e.history {
		e.history[i] = &geometryBlock{capacity: 1280 * 720 * 8}
	}
	data := rayLighting{raster: [4]uint32{1280, 720, 2, 1}}
	materials := rayMaterials{records: []uint32{1, 2, 3}}
	e.push.ao[2], e.push.shadows[3], e.push.filter[0] = 4, 2, 1
	revision := uint64(1)
	prepare := func(bank int, canRead, history, keepDisplay bool) {
		t.Helper()
		e.dst = bank
		e.push.ao[1] = 0
		e.push.filter[1] = 0
		if history {
			e.push.filter[1] = .85
		}
		e.motionReprojection = history
		e.prepareSurfaceReuse(&data, &cache, revision, &materials)
		want := matrix.Float(1 + bank)
		if canRead {
			want += 2
		}
		if e.push.ao[1] != want || (e.push.filter[1] > 0) != keepDisplay || e.motionReprojection != keepDisplay {
			t.Fatalf("expected bank mode %v, got %+v, motion %v", want, e.push, e.motionReprojection)
		}
	}
	prepare(0, false, false, false)
	prepare(1, true, true, true)
	// Submission parity and display history validity are independent.
	prepare(0, false, false, false)
	data.lights[2].radiation[1] = 4
	prepare(1, true, true, true)
	for _, change := range []func(){
		func() { data.lights[0].radiation[0] = 4 },
		func() { data.lights[0].position[0] = 2 },
		func() { e.push.sunlight[0] = .5 },
		func() { e.push.filter[0] = 0 },
		func() { data.raster[0] = 1279 },
	} {
		change()
		prepare(0, false, true, false)
		prepare(1, true, true, true)
	}
	// Repacking the material table must not discard accumulated display
	// samples while panning across changing visibility sets.
	for _, change := range []func(){
		func() { materials.records[1]++ },
		func() { materials.resetAtlas() },
		func() { revision++ },
	} {
		change()
		prepare(0, false, true, true)
		prepare(1, true, true, true)
	}
}

func TestSoftwareGIReuseCapacity(t *testing.T) {
	t.Setenv("KAIJU_GI_REUSE", "1")
	var cache surfaceReuse
	var materials rayMaterials
	var data rayLighting
	e := rayEffects{filtered: true, raw: &geometryBlock{}}
	e.push.ao[2], e.push.shadows[3] = 4, 2
	check := func(w, h uint32, capacity int, enabled bool) {
		t.Helper()
		e.raw.capacity = capacity
		data.raster = [4]uint32{w, h}
		e.push.ao[1] = 0
		e.prepareSurfaceReuse(&data, &cache, 1, &materials)
		if got := e.push.ao[1] != 0; got != enabled {
			t.Fatalf("size %dx%d capacity %d got %v", w, h, capacity, got)
		}
	}
	check(4, 4, 64, false) // missing destination
	e.history[0] = &geometryBlock{capacity: 16 * 8}
	check(4, 4, 60, true)
	check(4, 4, 59, false)
	check(5, 4, 80, false)
	// Two partial cells need 30 entries plus the counter pair. Check the
	// actual destination bank, including when only the raw buffer fits.
	e.history[0].capacity = 30 * 8
	check(5, 4, 120, false)
	e.history[0].capacity = 31 * 8
	check(5, 4, 120, true)
	e.dst = 1
	check(5, 4, 120, false)
	e.history[1] = &geometryBlock{capacity: 1280 * 720 * 8}
	check(1, 1, 4, false)
	check(1280, 720, 1280*720*4, true)
	e.push.filter[3] = 2
	check(4, 4, 64, false)
	e.push.filter[3] = 0
	e.filtered = false
	check(4, 4, 64, false)
	e.filtered = true
	e.push.ao[2] = 2
	check(4, 4, 64, false)
	e.push.ao[2] = 4
	t.Setenv("KAIJU_GI_REUSE", "0")
	check(4, 4, 64, false)
}
