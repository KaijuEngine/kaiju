// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import "testing"

func TestSingleSunLighting(t *testing.T) {
	var u GlobalShaderData
	u.SceneSky[3], u.settings[0] = 2, 1
	u.LightInfos[0].Type = int32(LightTypeDirectional)
	u.SkyParams[0], u.SceneIndirect[0] = 48, .92
	grid := LocalLightGrid{Words: make([]uint32, localLightHeaderWords+3*localLightRecordWords)}
	grid.Words[0], grid.Words[8] = 3, 1
	if !u.singleSunLighting(&grid) {
		t.Fatal("rejected a sun with skylight and unshadowed local lights")
	}
	for _, test := range []struct {
		name   string
		change func(*GlobalShaderData, *LocalLightGrid)
	}{
		{"no grid", func(_ *GlobalShaderData, g *LocalLightGrid) { g.Words = nil }},
		{"no sun", func(_ *GlobalShaderData, g *LocalLightGrid) { g.Words[8] = 0 }},
		{"different slot", func(_ *GlobalShaderData, g *LocalLightGrid) { g.Words[8] = 2 }},
		{"multiple suns", func(_ *GlobalShaderData, g *LocalLightGrid) { g.Words[8] = 3 }},
		{"local shadow", func(_ *GlobalShaderData, g *LocalLightGrid) { g.hasShadowCaster = true }},
		{"clustered lookup", func(_ *GlobalShaderData, g *LocalLightGrid) { g.Words[1] = 100 }},
		{"shadow slot", func(u *GlobalShaderData, _ *LocalLightGrid) { u.LightInfos[0].ShadowIndex = 1 }},
		{"legacy fill", func(u *GlobalShaderData, _ *LocalLightGrid) { u.SceneSky[3] = 0 }},
		{"legacy BRDF", func(u *GlobalShaderData, _ *LocalLightGrid) { u.settings[0] = 0 }},
		{"environment map", func(u *GlobalShaderData, _ *LocalLightGrid) { u.environment[3] = 1 }},
		{"probe", func(u *GlobalShaderData, _ *LocalLightGrid) { u.settings[3] = 1 }},
	} {
		v, g := u, grid
		g.Words = append([]uint32(nil), grid.Words...)
		test.change(&v, &g)
		if v.singleSunLighting(&g) {
			t.Errorf("specialized with %s", test.name)
		}
	}
}
