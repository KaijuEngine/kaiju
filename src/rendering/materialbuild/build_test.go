package materialbuild

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"unsafe"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	shaders "kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

const renderer = "../../editor/editor_embedded_content/editor_content/renderer"

func readAsset(t *testing.T, name string, target any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(renderer, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, target); err != nil {
		t.Fatal(err)
	}
}

func verifyModule(t *testing.T, m rendering.MaterialModule, pass, pipeline string) {
	t.Helper()
	var rp rendering.RenderPassData
	var sp rendering.ShaderPipelineData
	readAsset(t, "passes/"+pass, &rp)
	readAsset(t, "pipelines/"+pipeline, &sp)
	sd := m.Shader.Compile()
	if err := sd.ValidatePipeline(&sp, &rp); err != nil {
		t.Fatal(err)
	}
	if path, err := exec.LookPath("spirv-val"); err == nil {
		for _, code := range [][]byte{m.Vertex, m.Fragment} {
			cmd := exec.Command(path, "-")
			cmd.Stdin = bytes.NewReader(code)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("spirv-val: %v: %s", err, out)
			}
		}
	}
}

func testSurface() materials.Document {
	d := materials.New("Fabric", materials.DomainSurface)
	d.Parameters = []materials.Parameter{
		{ID: "tint", Type: materials.Color, Default: []matrix.Float{1, .2, .5}},
		{ID: "fabric.roughness", Type: materials.Float, Default: []matrix.Float{.7}, Label: "Roughness"},
		{ID: "albedo", Type: materials.Texture2D, Asset: "square.png"},
		{ID: "filter", Type: materials.Sampler},
	}
	for _, p := range d.Parameters {
		d.Nodes = append(d.Nodes, materials.Node{ID: p.ID, Op: "param", Ref: p.ID})
	}
	d.Nodes = append(d.Nodes, materials.Apply("uv", "uv"), materials.Apply("sample", "sample", "albedo", "filter", "uv"),
		materials.Apply("albedoRGB", "rgb", "sample"), materials.Apply("color", "mul", "albedoRGB", "tint"), materials.Apply("alpha", "w", "sample"))
	d.Outputs = map[string]string{"color": "color", "opacity": "alpha", "roughness": "fabric.roughness"}
	return d
}

func TestSharedStageCompilation(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	cache := new(StageCache)
	opt := Options{ID: "first", IncludeDir: renderer + "/src", PBR: true, Picking: true, StageCache: cache, IncludeDigest: [32]byte{1}}
	a, err := Build(t.Context(), testSurface(), opt)
	if err != nil {
		t.Fatal(err)
	}
	n := len(cache.code)
	if n == 0 {
		t.Fatal("compiled no stages")
	}
	// Emulate a caller mutating the returned bytes. A later build must
	// still receive the original SPIR-V with its own shader identity.
	a.Program.Surface.Vertex[0] ^= 255
	opt.ID = "second"
	b, err := Build(t.Context(), testSurface(), opt)
	if err != nil || len(cache.code) != n || a.Program.Surface.Shader.Name == b.Program.Surface.Shader.Name ||
		bytes.Equal(a.Program.Surface.Vertex, b.Program.Surface.Vertex) {
		t.Fatalf("cached build shared material data or recompiled stages: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Build(ctx, testSurface(), opt); err == nil {
		t.Fatal("cache hit ignored cancellation")
	}
	opt.IncludeDigest[0]++
	if _, err := Build(t.Context(), testSurface(), opt); err != nil || len(cache.code) != 2*n {
		t.Fatalf("changed headers did not invalidate compiled stages: %v", err)
	}
}

func TestCookedMotion(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	doc := testSurface()
	doc.Nodes = append(doc.Nodes,
		materials.Apply("base", "position"), materials.Apply("time", "time"), materials.Apply("view", "view"),
		materials.Apply("facing", "z", "view"), materials.Apply("phase", "add", "time", "facing"),
		materials.Apply("wave", "sin", "phase"), materials.Apply("amplitude", "mul", "wave", "fabric.roughness"),
		materials.Constant("zero", materials.Float, 0),
		materials.Apply("heightmap", "sample_level", "albedo", "filter", "uv", "zero"),
		materials.Apply("direction", "xyz", "heightmap"), materials.Apply("offset", "mul", "direction", "amplitude"),
		materials.Apply("displace", "add", "base", "offset"),
		materials.Apply("light", "light"), materials.Apply("illumination", "light_intensity", "light"),
		materials.Apply("shift", "xyz", "illumination"), materials.Apply("byLight", "add", "displace", "shift"),
	)
	doc.Outputs["position"] = "byLight"
	for _, blend := range []string{"opaque", "masked", "transparent", "additive"} {
		opt := Options{ID: "fabric", IncludeDir: renderer + "/src", Blend: blend, PBR: true, Skinned: blend == "masked", Picking: true}
		data, err := Build(t.Context(), doc, opt)
		if err != nil {
			t.Fatal(err)
		}
		p := data.Program
		if p.RaySurface != nil {
			t.Fatal("displaced vertex positions cannot use unmodified ray geometry")
		}
		if materials.IsBlended(blend) {
			if p.Motion != nil || p.MotionTime || p.MotionView || p.MotionLight {
				t.Fatal("transparent surface acquired a motion pass")
			}
			continue
		}
		if p.Motion == nil || !p.MotionTime || !p.MotionView || !p.MotionLight || p.Motion.Shader.Name != p.Surface.Shader.Name+"/motion" ||
			!reflect.DeepEqual(p.Motion.Shader.InstanceLayout, p.Surface.Shader.InstanceLayout) {
			t.Fatalf("wrong %s motion variant", blend)
		}
		verifyModule(t, *p.Motion, "rigid_motion.renderpass", "rigid_motion.shaderpipeline")
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		var restored rendering.MaterialData
		if err := json.Unmarshal(raw, &restored); err != nil {
			t.Fatal(err)
		}
		if err := restored.ValidateProgram(); err != nil {
			t.Fatal(err)
		}
		m := restored.Program.Motion
		if m == nil || !restored.Program.MotionTime || !restored.Program.MotionView || !restored.Program.MotionLight {
			t.Fatal("motion data lost during serialization")
		}
		m.Shader.Name += "/other"
		if err := restored.ValidateProgram(); err == nil {
			t.Fatal("accepted mismatched motion module")
		}
		m.Shader.Name = p.Motion.Shader.Name
		m.Vertex[0] ^= 1
		if err := restored.ValidateProgram(); err == nil {
			t.Fatal("accepted corrupt motion module")
		}
		restored.Program.Motion = nil
		restored.Program.MotionTime, restored.Program.MotionView = false, false
		if err := restored.ValidateProgram(); err == nil {
			t.Fatal("accepted motion inputs without a motion module")
		}
	}
}

func TestCookedMeshVariants(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	for _, blend := range []string{"opaque", "masked", "transparent", "additive"} {
		for _, skinned := range []bool{false, true} {
			name := blend
			if skinned {
				name += "/skin"
			}
			t.Run(name, func(t *testing.T) {
				opt := Options{ID: "cloth", IncludeDir: renderer + "/src", Blend: blend, Skinned: skinned, PBR: true, Picking: true, CastShadows: !materials.IsBlended(blend), TwoSided: skinned,
					Textures: map[string]string{"albedo": "fabric.png"}, Filters: map[string]string{"filter": "Nearest"}}
				d, err := Build(t.Context(), testSurface(), opt)
				if err != nil {
					t.Fatal(err)
				}
				raw, err := json.Marshal(d)
				if err != nil {
					t.Fatal(err)
				}
				var saved rendering.MaterialData
				if err := json.Unmarshal(raw, &saved); err != nil {
					t.Fatal(err)
				}
				if err := saved.ValidateProgram(); err != nil {
					t.Fatal(err)
				}
				r := saved.Program.RaySurface
				if (r != nil) != (blend == "opaque" || blend == "masked" && !skinned) {
					t.Fatal("unexpected ray material for", blend)
				}
				if r != nil && (r.Mask != nil) != (blend == "masked") {
					t.Fatal("unexpected ray coverage for", blend)
				}
				if r != nil && (r.Base.Texture != 1 || !r.Base.Linear || r.Base.Vertex ||
					saved.Program.Surface.Shader.Properties[r.Base.Tint-1].ID != "tint" ||
					saved.Program.Surface.Shader.Properties[r.Roughness.Scale-1].ID != "fabric.roughness") {
					t.Fatalf("incorrect raw texture or parameter bindings %+v", r)
				}
				if got := saved.Textures; len(got) != 1 || got[0].Texture != "fabric.png" || got[0].Filter != "Nearest" || got[0].Label != "albedo" {
					t.Fatalf("texture slots %+v", got)
				}
				if saved.TwoSided != opt.TwoSided {
					t.Fatal("lost back-face setting")
				}
				if blend == "additive" && (saved.RenderPass != "vfx_additive.renderpass" || saved.ShaderPipeline != "vfx_additive.shaderpipeline") {
					t.Fatal("additive requires direct One, One blending")
				}
				m := saved.Program.Surface
				if saved.Program.Motion != nil {
					t.Fatal("surface with no vertex position override acquired motion program")
				}
				verifyModule(t, *saved.Program.Picking, "editor_pick.renderpass", "editor_pick.shaderpipeline")
				verifyModule(t, m, saved.RenderPass, saved.ShaderPipeline)
				s := rendering.NewShader(m.Shader.Compile())
				inst := s.NewPropertyDrawInstance()
				if inst == nil || (inst.SkinningHeader() != nil) != skinned {
					t.Fatal("incorrect draw schema")
				}
				if !m.Shader.InstanceLayout.ReceiverFlags || len(m.Shader.Properties) != 2 {
					t.Fatal("private receiver flags leaked into the editable material controls")
				}
				shaders.StandardShaderDataFlagsSet(inst, shaders.ShaderDataStandardFlagNoBakedGI)
				flags := func() uint32 { return *(*uint32)(unsafe.Add(inst.DataPointer(), inst.Size()-4)) }
				if flags()&shaders.ShaderDataStandardFlagNoBakedGI == 0 {
					t.Fatal("receiver disabled state missing from Studio instance")
				}
				shaders.StandardShaderDataFlagsClear(inst, shaders.ShaderDataStandardFlagNoBakedGI)
				if flags() != 0 {
					t.Fatal("receiver opt-in failed")
				}
				if value, ok := inst.Property("fabric.roughness"); !ok || value != float32(.7) {
					t.Fatalf("roughness=%v", value)
				}
				if err := inst.SetColor("tint", matrix.ColorGreen()); err != nil {
					t.Fatal(err)
				}
				shadow := saved.Program.Shadow
				if (shadow != nil) != opt.CastShadows {
					t.Fatal("wrong shadow permutation")
				}
				if shadow != nil {
					if !reflect.DeepEqual(m.Shader.InstanceLayout, shadow.Shader.InstanceLayout) {
						t.Fatal("different shadow ABI")
					}
					verifyModule(t, *shadow, "light_depth.renderpass", "light_depth_masked.shaderpipeline")
				}
				m.Vertex[0] ^= 1
				if err := saved.ValidateProgram(); err == nil {
					t.Fatal("accepted damaged asset")
				}
			})
		}
	}
}

func TestReceiverPlanePBR(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	opt := Options{ID: "opaque", IncludeDir: renderer + "/src", ReceiverPlane: true,
		PBR: true, CastShadows: true, Picking: true}
	data, err := Build(t.Context(), materials.StockPBR(), opt)
	if err != nil {
		t.Fatal(err)
	}
	if data.ShaderPipeline != "pbr_opaque.shaderpipeline" || data.Program.Shadow == nil || data.Program.Picking == nil {
		t.Fatal("missing unblended surface or auxiliary pass")
	}
	verifyModule(t, data.Program.Surface, data.RenderPass, data.ShaderPipeline)
	r := data.Program.RaySurface
	if r == nil || r.Base.Texture != 1 || r.Emission.Texture != 2 || r.NormalMap != 3 ||
		r.Roughness.Texture != 4 || r.Metallic.Texture != 4 || r.Occlusion.Texture != 4 ||
		r.Base.Linear || !r.Base.Vertex || r.Emission.Linear || r.Emission.Vertex {
		t.Fatalf("incorrect stock PBR hit surface %+v", r)
	}
	properties := data.Program.Surface.Shader.Properties
	for slot, id := range map[int]string{r.Base.Tint: "tint", r.Emission.Scale: "emissive",
		r.Roughness.Scale: "roughness", r.Metallic.Scale: "metallic", r.Occlusion.Scale: "occlusion"} {
		if slot < 1 || slot > len(properties) || properties[slot-1].ID != id {
			t.Fatalf("wrong binding for %s: %+v", id, r)
		}
	}
	r.Emission.Scale = r.Base.Tint
	if data.ValidateProgram() == nil {
		t.Fatal("accepted color in scalar slot")
	}
	data.Program.RaySurface = nil
	if err := data.ValidateProgram(); err != nil {
		t.Fatal("legacy PBR program without ray bindings rejected", err)
	}
}

func TestCookToonGlass(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	b, err := os.ReadFile("../../../docs/examples/materials/toon_glass.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := materials.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{ID: "glass", IncludeDir: renderer + "/src", Blend: "transparent"}
	d, err := Build(t.Context(), doc, opts)
	if err != nil {
		t.Fatal(err)
	}
	verifyModule(t, d.Program.Surface, d.RenderPass, d.ShaderPipeline)
	inst, err := rendering.NewPropertyDrawInstance(d.Program.Surface.Shader.Compile())
	if err != nil {
		t.Fatal(err)
	}
	power, err := inst.FloatParameter("rim.power")
	if err != nil {
		t.Fatal(err)
	}
	if err := power.Set(5); err != nil {
		t.Fatal(err)
	}
	if value, _ := inst.Property("rim.power"); value != float32(5) {
		t.Fatal(value)
	}
	doc.Name = "Display label"
	next, err := Build(t.Context(), doc, opts)
	if err != nil || !reflect.DeepEqual(d, next) {
		t.Fatalf("display edit changed program: %v", err)
	}
}

func TestRejectInvalidBuild(t *testing.T) {
	for _, opt := range []Options{{}, {ID: "a", IncludeDir: ".", Blend: "transparent", CastShadows: true}, {ID: "a", IncludeDir: ".", Blend: "additive", CastShadows: true}, {ID: "a", IncludeDir: ".", Textures: map[string]string{"albedo": ""}}, {ID: "a", IncludeDir: ".", Filters: map[string]string{"filter": "typo"}}} {
		if d, err := Build(t.Context(), testSurface(), opt); err == nil || d.Program != nil {
			t.Fatalf("unexpected partial program: %+v, %v", opt, err)
		}
	}
}
