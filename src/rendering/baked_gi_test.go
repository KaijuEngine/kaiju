// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"runtime"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/lighting"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestBakedProbeViewIsolation(t *testing.T) {
	p, _ := lighting.Preset("performance")
	p.BakedGI = lighting.BakedGI{Enabled: true, Strength: 2}
	v := newRenderView(RenderViewOptions{Lighting: p}, 1)
	f, err := lighting.NewProbeField([]lighting.ProbeGrid{{Size: [3]int{3, 3, 3}, Spacing: 1}})
	if err != nil {
		t.Fatal(err)
	}
	before := newRenderViewFrame(v)
	v.SetProbeField(f)
	active := newRenderViewFrame(v)
	v.SetProbeSamplingDisabled(true)
	diagnostic := newRenderViewFrame(v)
	v.SetProbeField(nil)
	after := newRenderViewFrame(v)
	scene := LightsForRender{Lights: make([]Light, 11), Live: make([]Light, 1), HasBaked: true, BakedCount: 10}
	for _, frame := range []RenderViewFrame{before, after} {
		if frame.Options.ActiveProbeField() != nil || len(frame.Options.localLights(scene).Lights) != 11 {
			t.Fatal("missing bake did not restore authored lighting")
		}
	}
	if len(active.Options.localLights(scene).Lights) != 1 || len(diagnostic.Options.localLights(scene).Lights) != 1 || active.Options.ActiveProbeField() != f {
		t.Fatal("baked view used fallback light list")
	}
	var u GlobalShaderData
	active.applyProbes(&u, f, len(probeBytes(f)), active.Options.localLights(scene), false)
	stats := v.ProbeStats()
	if u.SceneIndirect[2] != -2 || stats.Regions != 1 || stats.LiveLights != 1 || stats.BakedLights != 10 || stats.UploadedBytes != len(f.Words)*4 {
		t.Fatalf("invalid globals or stats: %#v", stats)
	}
	active.applyProbes(&u, f, 0, active.Options.localLights(scene), true)
	if u.SceneIndirect[2] != -130 || !v.ProbeStats().VertexSampling {
		t.Fatal("vertex sampling lost strength or selected the wrong stage")
	}
	diagnostic.applyProbes(&u, f, 0, diagnostic.Options.localLights(scene), true)
	if u.SceneIndirect[2] != 0 || v.ProbeStats().UploadedBytes != 0 {
		t.Fatal("sampling toggle reuploaded the field or left bounce enabled")
	}
}

func TestBakedSunPreservesAtmosphere(t *testing.T) {
	p, _ := lighting.Preset("balanced")
	p.Atmosphere.Enabled, p.Atmosphere.StageSun = true, true
	p.Atmosphere.Clock = false
	c := atmosphereCache{}
	override := matrix.Vec3Up()
	key := SkyEnvironment{SunDirection: matrix.Vec3Up(), SunRadiance: matrix.Vec3{2, 1, .5}}
	other := NewLight(new(GPUDevice), nil, nil, LightTypeDirectional)
	c.prepare(p, 0, LightsForRender{Lights: []Light{other}, BakedSun: key}, &override)
	var u GlobalShaderData
	c.apply(&u)
	if c.light != -1 || override != (matrix.Vec3{}) || u.Atmosphere.Controls[0] != 0 || u.SceneSun[1] != 1 || u.SceneSunRadiance[0] != 2 || u.LightInfos[0].Direction != (matrix.Vec3{}) {
		t.Fatal("baked sun cannot own live shadows or change a second directional light")
	}
}

func TestBakedProbeBinding(t *testing.T) {
	for _, name := range []string{"pbr", "pbr_masked", "pbr_opaque", "pbr_transparent"} {
		d := ShaderData{Name: name}
		if err := ReflectShader(&d, map[string][]byte{"Vertex": stockStage(t, "pbr.vert"), "Fragment": stockStage(t, name+".frag")}); err != nil {
			t.Fatal(err)
		}
		sd := d.Compile()
		for _, stage := range []string{"Vertex", "Fragment"} {
			found := false
			for _, l := range sd.SelectLayout(stage).Layouts {
				if l.isProbeField() {
					found = true
					if err := validateDrawBinding(stage, name, l); err != nil {
						t.Fatal(err)
					}
				}
			}
			if !found {
				t.Fatalf("%s: %s lacks the shared probe binding", name, stage)
			}
		}
		if !sd.probeField || sd.DescriptorCount(probeFieldBinding, vc.DescriptorTypeStorageBuffer) != 1 || len(sd.DrawBuffers()) != 0 {
			t.Fatalf("%s: missing per-view baked GI buffer", name)
		}
	}
}

func TestBakedProbePolicy(t *testing.T) {
	var device GPUDevice
	device.PhysicalDevice.Properties.DeviceType = gpu_types.PhysicalDeviceTypeIntegratedGpu
	cfg := lighting.BakedGI{Enabled: true}
	if !device.UsesVertexProbes(cfg) {
		t.Fatal("integrated GPU did not default to vertex sampling")
	}
	cfg.Sampling = "pixel"
	if device.UsesVertexProbes(cfg) {
		t.Fatal("pixel override ignored")
	}
	device.PhysicalDevice.Properties.DeviceType = gpu_types.PhysicalDeviceTypeDiscreteGpu
	cfg.Sampling = "vertex"
	if !device.UsesVertexProbes(cfg) {
		t.Fatal("vertex override ignored")
	}
	cfg.Enabled = false
	if device.UsesVertexProbes(cfg) {
		t.Fatal("disabled field caused vertex work")
	}
}

func TestAutomaticProbeSampling(t *testing.T) {
	const integrated = gpu_types.PhysicalDeviceTypeIntegratedGpu
	for _, tc := range []struct {
		name, platform, backend string
		vendor, device          uint32
		kind                    gpu_types.PhysicalDeviceType
		vertex                  bool
	}{
		{"Iris Xe", "windows", BackendVulkan, 0x8086, 0x46aa, integrated, false},
		{"other Intel", "windows", BackendVulkan, 0x8086, 0x46ab, integrated, true},
		{"other vendor", "windows", BackendVulkan, 0x1002, 0x46aa, integrated, true},
		{"Radeon", "windows", BackendVulkan, 0x1002, 0x164e, integrated, true},
		{"discrete", "windows", BackendVulkan, 0x10de, 0, gpu_types.PhysicalDeviceTypeDiscreteGpu, false},
		{"other driver stack", "linux", BackendVulkan, 0x8086, 0x46aa, integrated, true},
		{"other backend", "windows", BackendD3D12, 0x8086, 0x46aa, integrated, true},
		{"Android", "android", BackendVulkan, 0, 0, gpu_types.PhysicalDeviceTypeOther, true},
		{"browser", "js", BackendWebGPU, 0, 0, gpu_types.PhysicalDeviceTypeOther, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := GPUPhysicalDeviceProperties{DeviceType: tc.kind, VendorID: tc.vendor, DeviceID: tc.device}
			if got := p.autoVertexProbes(tc.platform, tc.backend); got != tc.vertex {
				t.Fatalf("vertex sampling = %t, want %t", got, tc.vertex)
			}
		})
	}
}

func TestIrisXeProbeReceiverPolicy(t *testing.T) {
	var device GPUDevice
	device.PhysicalDevice.Properties = GPUPhysicalDeviceProperties{
		DeviceType: gpu_types.PhysicalDeviceTypeIntegratedGpu, VendorID: 0x8086, DeviceID: 0x46aa,
	}
	cache := NewMeshCache(&device, nil)
	opts := probeReceiverOptions(t)
	for _, sampling := range []string{"", "auto", "vertex", "pixel"} {
		opts.Lighting.BakedGI.Sampling = sampling
		want := sampling == "vertex" || (runtime.GOOS != "windows" && sampling != "pixel")
		shader := device.UsesVertexProbes(opts.Lighting.BakedGI)
		receiver := cache.VertexProbeSpacing(&opts) > 0
		if shader != want || receiver != want {
			t.Errorf("sampling %q: shader vertex = %t, receiver refinement = %t, want both %t", sampling, shader, receiver, want)
		}
	}
}
