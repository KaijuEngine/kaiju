package rendering

import (
	"encoding/base64"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func TestReflectionUniforms(t *testing.T) {
	var u GlobalShaderData
	r := &u.reflectionUniforms
	if packedSize(*r) != 2912 || packedOffset(*r, unsafe.Offsetof(r.texels)) != 96 || packedOffset(*r, unsafe.Offsetof(r.brdf)) != 2400 || packedOffset(u, unsafe.Offsetof(u.reflectionUniforms))%16 != 0 {
		t.Fatal("reflection data no longer matches std140 layout")
	}
	p := lighting.ReflectionPreset("balanced")
	var raw [lighting.ReflectionWords * 4]byte
	raw[0], raw[1] = 1, 2
	p.Map = base64.StdEncoding.EncodeToString(raw[:])
	raw[0] = 4
	p.Probes[1] = lighting.ReflectionProbe{Center: matrix.Vec3{1, 2, 3}, Radius: 4, Rotation: 90, Intensity: .25, Map: base64.StdEncoding.EncodeToString(raw[:])}
	if n := testing.AllocsPerRun(50, func() { u.setReflections(p) }); n != 0 {
		t.Fatalf("reflection upload allocated %v times", n)
	}
	if r.settings[3] != 1 || r.environment[3] != 1 || r.texels[0][0] != 513 || r.texels[1][0] != 516 || r.probes[0] != (matrix.Vec4{1, 2, 3, 4}) || r.probeSettings[0][1] < .999 {
		t.Fatal("reflection data lost during upload")
	}
	if r.brdf[15]&65535 < 65000 || r.brdf[127]&65535 > 23000 || r.brdf[127]&65535 < 18000 {
		t.Fatal("unexpected smooth or rough directional energy at normal incidence")
	}
	p.Enabled = false
	u.setReflections(p)
	if *r != (reflectionUniforms{}) {
		t.Fatal("stale reflections after disable")
	}
}
