package materialbuild

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/spirv"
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

func TestSurfaceGICookedGraph(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	opt := Options{ID: "stone", IncludeDir: renderer + "/src", PBR: true, UniformMaps: true,
		Textures: map[string]string{"baseMap": "stone.png"}}
	cook := func(doc materials.Document, want bool) string {
		t.Helper()
		data, err := Build(t.Context(), doc, opt)
		if err != nil {
			t.Fatal(err)
		}
		if !data.IsLit || !data.ReceivesShadows {
			t.Fatal("lost ordinary PBR lighting")
		}
		if (data.Program.UniformSurface != nil) != want {
			t.Fatal("uniform map variant does not match stock graph eligibility")
		}
		verifyModule(t, data.Program.Surface, data.RenderPass, data.ShaderPipeline)
		s := data.Program.Surface.Shader
		for _, group := range s.LayoutGroups {
			found := false
			for _, slot := range group.Layouts {
				if slot.Set == 0 && slot.Binding == 12 && slot.Source == "buffer" {
					found = true
				}
			}
			if found != want {
				t.Fatalf("%s %s GI binding=%v, want %v", s.Name, group.Type, found, want)
			}
		}
		return s.Name
	}
	d := materials.StockPBR()
	stock := cook(d, true)
	d.Nodes = append(d.Nodes, materials.Apply("boost", "mul", "radiance", "roughness"))
	d.Outputs["emission"] = "boost"
	if cook(d, false) == stock {
		t.Fatal("stock and custom graphs reused the same live material")
	}
	opt.Filters = map[string]string{"linear": "Nearest"}
	cook(materials.StockPBR(), false)
}

func TestPrimaryDirectionalSelectionFlags(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	for _, blend := range []string{"opaque", "masked"} {
		for _, primary := range []bool{false, true} {
			opt := Options{ID: "flags", IncludeDir: renderer + "/src", PBR: true, Blend: blend, PrimaryDirectional: primary}
			data, err := Build(t.Context(), materials.StockPBR(), opt)
			if err != nil {
				t.Fatal(err)
			}
			code := data.Program.Surface.Fragment
			if bits, ok := spirv.SurvivingFragmentOutputW(code, 1); !ok || bits != 0x40000000 {
				t.Fatalf("%s primary=%t flags=%#x proven=%t", blend, primary, bits, ok)
			}
			if _, ok := spirv.FragmentOutputW(code, 1); ok != (blend == "opaque") {
				t.Fatalf("incorrect unconditional store for %s primary=%t", blend, primary)
			}
		}
	}
}

func TestUniformMapCook(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	opt := Options{ID: "stock", IncludeDir: renderer + "/src", PBR: true, CastShadows: true, Picking: true}
	plain, err := Build(t.Context(), materials.StockPBR(), opt)
	if err != nil {
		t.Fatal(err)
	}
	opt.UniformMaps = true
	data, err := Build(t.Context(), materials.StockPBR(), opt)
	if err != nil {
		t.Fatal(err)
	}
	v := data.Program.UniformSurface
	if plain.Program.UniformSurface != nil || v == nil {
		t.Fatal("uniform maps must be an explicit alternate surface")
	}
	data.Program.UniformSurface = nil
	if !reflect.DeepEqual(plain, data) {
		t.Fatal("alternate cook changed the portable program or coverage passes")
	}
	data.Program.UniformSurface = v
	s := data.Program.Surface
	for name, fragment := range map[string][]byte{"surface": s.Fragment, "uniform": v.Fragment} {
		if bits, ok := spirv.FragmentOutputW(fragment, 1); !ok || bits != 0x40000000 {
			t.Fatalf("%s position.w = %#x (proven %t), expected unselected occupancy", name, bits, ok)
		}
	}
	if s.Shader.Name != v.Shader.Name || !bytes.Equal(s.Vertex, v.Vertex) || bytes.Equal(s.Fragment, v.Fragment) ||
		!reflect.DeepEqual(s.Shader.Properties, v.Shader.Properties) || !reflect.DeepEqual(s.Shader.InstanceLayout, v.Shader.InstanceLayout) ||
		!reflect.DeepEqual(s.Shader.SamplerLabels, v.Shader.SamplerLabels) {
		t.Fatal("expected a fragment-only alternative with identical property and texture slots")
	}
	sd := v.Shader.Compile()
	push := sd.SelectLayout("Fragment").PushConstant
	if sd.SelectLayout("Vertex").PushConstant != nil || push == nil || push.Start != 0 || push.End != 20 {
		t.Fatal("expected a 20-byte fragment push range")
	}
	var rp rendering.RenderPassData
	var sp rendering.ShaderPipelineData
	readAsset(t, "passes/"+data.RenderPass, &rp)
	readAsset(t, "pipelines/"+data.ShaderPipeline, &sp)
	sp.PushConstant = rendering.ShaderPipelinePushConstant{Size: 20, StageFlags: []string{"FragmentBit"}}
	if err := sd.ValidatePipeline(&sp, &rp); err != nil {
		t.Fatal(err)
	}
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
	if restored.Program.UniformSurface == nil {
		t.Fatal("lost alternate surface on disk")
	}
	alt := &restored.Program.UniformSurface.Shader
	test := alt.Compile()
	block := test.SelectLayout("Fragment").PushConstant
	block.End = 24
	if restored.ValidateProgram() == nil {
		t.Fatal("accepted an oversized uniform block")
	}
	block.End = 20
	mask := &block.Type.Members[1]
	mask.Unresolved = true
	if restored.ValidateProgram() == nil {
		t.Fatal("accepted an unresolved mask")
	}
	mask.Unresolved = false
	alt.SamplerLabels[0], alt.SamplerLabels[1] = alt.SamplerLabels[1], alt.SamplerLabels[0]
	if restored.ValidateProgram() == nil {
		t.Fatal("accepted changed uniform slots")
	}
	alt.SamplerLabels[0], alt.SamplerLabels[1] = alt.SamplerLabels[1], alt.SamplerLabels[0]
	if err := restored.ValidateProgram(); err != nil {
		t.Fatal(err)
	}
	restored.Program.UniformSurface.Fragment[0] ^= 1
	if restored.ValidateProgram() == nil {
		t.Fatal("accepted corrupt alternate fragment")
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
