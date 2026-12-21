package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func TestAtmosphereLUT(t *testing.T) {
	var c atmosphereCache
	var u GlobalShaderData
	var dir matrix.Vec3
	if packedSize(u.Atmosphere) != 1200 || packedOffset(u, unsafe.Offsetof(u.Atmosphere))%16 != 0 || packedSize(u) > 16384 {
		t.Fatalf("atmosphere layout broke std140, uniform buffer size is %d", packedSize(u))
	}
	p, _ := lighting.Preset("balanced")
	p.Atmosphere.Volumes[3] = lighting.FogVolume{Center: matrix.Vec3{4, 5, 6}, Color: matrix.Vec3One(), Radius: 3, Density: .5}
	c.prepare(p, 0, LightsForRender{}, &dir)
	c.apply(&u)
	if u.Atmosphere.Controls[2] != 1 || u.Atmosphere.Spheres[0] != (matrix.Vec4{4, 5, 6, 3}) || u.Atmosphere.Media[0][3] != .5 || u.Atmosphere.Media[0][0] <= 0 {
		t.Fatal("volume packing lost its data")
	}
	// At zenith the phase-averaged sky and LUT agree for isotropic haze.
	r := u.Atmosphere.Rayleigh[atmosphereBins-1]
	m := u.Atmosphere.Mie[atmosphereBins-1]
	mu := u.SceneSun[1]
	for i := range 3 {
		if matrix.Abs(r[i]*.75*(1+mu*mu)+m[i]-u.SceneSky[i]) > 1e-5 {
			t.Fatal("sky LUT disagrees with the sky lighting integral")
		}
	}
	// A sentinel proves the slant-path table is reused on an azimuth edit.
	c.uniforms.Rayleigh[1][0] = -1
	p.Azimuth += 30
	c.prepare(p, 0, LightsForRender{}, &dir)
	if c.uniforms.Rayleigh[1][0] != -1 {
		t.Fatal("changing azimuth regenerated optical depths")
	}
	p.Atmosphere.Haze = 0
	c.prepare(p, 0, LightsForRender{}, &dir)
	if c.uniforms.Rayleigh[1][0] <= 0 || c.uniforms.Mie != ([atmosphereBins]matrix.Vec4{}) {
		t.Fatal("stale optical depths after haze edit")
	}
}

func TestAtmosphereWorldSkyAndStageSun(t *testing.T) {
	p, _ := lighting.Preset("balanced")
	p.Atmosphere.StageSun, p.Atmosphere.WorldSky, p.Atmosphere.FogSquared = true, true, true
	var c atmosphereCache
	var u GlobalShaderData
	var dir matrix.Vec3
	c.prepare(p, 0, LightsForRender{}, &dir)
	if c.uniforms.Controls[3] != 1 {
		t.Fatal("missing world map should fall back to procedural sky")
	}
	p.Reflections.Map = "present"
	c.prepare(p, 0, LightsForRender{}, &dir)
	c.light = 0
	color := matrix.Vec3{.25, .5, .75}
	u.LightInfos[0].Diffuse, u.LightInfos[0].Intensity = color, 2
	c.apply(&u)
	if u.SceneSun[3] != 0 || u.Atmosphere.Controls[3] != 3 || u.Atmosphere.Color.AsVec3() != p.Atmosphere.FogColor {
		t.Fatal("mapped backdrop must not add procedural haze or tint fog")
	}
	if u.LightInfos[0].Diffuse != color || u.LightInfos[0].Intensity != 2 || u.SceneSunRadiance.AsVec3() != color.Scale(2) {
		t.Fatal("stage sun lost its color or intensity")
	}
}

func TestAtmosphereTracksShadowLight(t *testing.T) {
	var u GlobalShaderData
	g := GPUDevice{shadowCapacity: 3, globalUniforms: map[*RenderView]*globalUniformBufferSet{nil: {}}}
	g.globalUniforms[nil].mapped[0] = unsafe.Pointer(&u)
	cam := cameras.NewStandardCamera(800, 600, 800, 600, matrix.Vec3{0, 4, 10})
	cam.SetLookAt(matrix.Vec3Zero())
	source := NewLight(&g, nil, nil, LightTypeDirectional)
	source.SetCastsShadows(true)
	lights := LightsForRender{Lights: []Light{source}}
	p, _ := lighting.Preset("ultra")
	p.Atmosphere.Clock, p.Atmosphere.DaySeconds = true, 60
	v := newRenderViewFrame(newRenderView(RenderViewOptions{Name: DefaultRenderViewName, Lighting: p}, 0))
	var elapsed float32
	update := func() {
		if err := g.updateGlobalUniformBufferForView(v, cam, nil, lights, elapsed); err != nil {
			t.Fatal(err)
		}
	}
	update()
	noon := u.VertLights[0]
	if noon.Direction != p.Sun() || u.LightInfos[0].Direction != noon.Direction || u.LightInfos[0].Diffuse[0] <= 0 || u.SceneSunRadiance[3] != 1 {
		t.Fatal("sky sun diverged from directional shading and shadows")
	}
	elapsed = 30
	update()
	if u.VertLights[0].Matrix == noon.Matrix || u.LightInfos[0].Diffuse != (matrix.Vec3{}) || u.SceneSky[0] != 0 || u.Atmosphere.Color[0] != 0 || lights.Lights[0] != source {
		t.Fatal("day rollover failed or mutated the light snapshot")
	}
	if n := testing.AllocsPerRun(100, func() { elapsed += .016; update() }); n != 0 {
		t.Fatalf("animated atmosphere allocated %v times", n)
	}
}
