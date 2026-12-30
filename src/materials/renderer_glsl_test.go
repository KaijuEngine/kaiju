package materials

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

func TestTransparentSunVariant(t *testing.T) {
	graph := compileOK(t, meshFixture())
	for _, b := range []RendererGLSL{
		{PBR: true, Blend: "transparent"},
		{PBR: true, Blend: "transparent", Skinned: true},
		{PBR: true, Blend: "additive"},
		{Blend: "transparent"},
	} {
		src, err := graph.Emit(b)
		if err != nil {
			t.Fatal(err)
		}
		code := src[1].Code
		want := b.PBR && !b.Skinned && b.Blend == "transparent"
		for _, feature := range []string{"#define KAIJU_SPECIALIZE_SUN", "layout(early_fragment_tests)", "if (materialValue.a < 0.001) discard;"} {
			if strings.Contains(code, feature) != want {
				t.Fatalf("unexpected %s for %+v", feature, b)
			}
		}
		if want && (strings.Index(code, "if (materialValue.a") < strings.LastIndex(code, "dFdy(") ||
			strings.Index(code, "if (materialValue.a") > strings.Index(code, "#include \"pbr_shade.glsl\"")) {
			t.Fatal("transparent cutoff must follow derivatives and precede lighting")
		}
	}
}

func meshFixture() Document {
	d := New("Surface", DomainSurface)
	d.Parameters = []Parameter{
		{ID: "color.data", Type: ColorTexture, Asset: "albedo"},
		{ID: "linear", Type: Sampler},
		{ID: "nearest", Type: Sampler, Asset: "Nearest"},
		{ID: "transform", Type: Mat3, Default: []matrix.Float{1, 2, 3, 4, 5, 6, 7, 8, 9}},
		{ID: "move", Type: Vec3},
		{ID: "lit", Type: Bool, Default: []matrix.Float{1}},
		{ID: "albedo", Type: Color, Default: []matrix.Float{0.2, 0.3, 0.4}},
	}
	for _, p := range d.Parameters {
		d.Nodes = append(d.Nodes, Node{ID: p.ID, Op: "param", Ref: p.ID})
	}
	d.Nodes = append(d.Nodes,
		Apply("pos", "position"), Apply("moved", "add", "pos", "move"),
		Apply("uv", "uv"), Apply("time", "time"), Apply("rot", "rotate_uv", "uv", "time"),
		Apply("s", "sample", "color.data", "nearest", "uv"),
		Constant("lod", Float, 0),
		Apply("v", "sample_level", "color.data", "linear", "uv", "lod"),
		Apply("pass", "interpolate", "v"),
		Apply("t", "sample", "color.data", "linear", "rot"),
		Apply("w", "mul", "pass", "t"), Apply("tint", "mul", "albedo", "w"),
		Apply("v3", "xyz", "s"), Apply("paint", "mul", "transform", "v3"), Apply("colour", "rgb", "paint"),
		Apply("base", "select", "lit", "colour", "tint"),
		Apply("n1", "noise", "uv"), Apply("n2", "noise", "rot"), Apply("opacity", "mul", "n1", "n2"),
	)
	d.Outputs = map[string]string{"position": "moved", "color": "base", "opacity": "opacity"}
	return d
}

func TestRendererLayout(t *testing.T) {
	d := meshFixture()
	p := compileOK(t, d)
	r, err := p.RendererLayout()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Attributes) != 6 || len(r.Samplers) != 2 {
		t.Fatalf("unexpected layout: %+v", r)
	}
	for i, id := range []string{"albedo", "lit", "move", "transform[0]", "transform[1]", "transform[2]"} {
		a := r.Attributes[i]
		if a.Name != id || a.Location != uint32(i+12) || a.Color != (i == 0) || a.Boolean != (i == 1) || a.Type != []string{"vec3", "uint", "vec3", "vec3", "vec3", "vec3"}[i] {
			t.Fatalf("attribute %d: %+v", i, a)
		}
	}
	if !slices.Equal(r.Attributes[4].Default, []matrix.Float{4, 5, 6}) || !slices.Equal(r.Attributes[2].Default, []matrix.Float{0, 0, 0}) {
		t.Fatal(r.Attributes)
	}
	if r.Samplers[0].Sampler.Name != "linear" || r.Samplers[1].Sampler.Asset != "Nearest" || r.Samplers[1].Texture.Asset != "albedo" {
		t.Fatal(r.Samplers)
	}
	src, err := p.Emit(RendererGLSL{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(src[0].Code, "flatAttr2") || !strings.Contains(src[0].Code, "textureLod(textures[0]") ||
		!strings.Contains(src[1].Code, "decodeColor(texture(textures[1]") ||
		!strings.Contains(src[1].Code, "mat3(flatAttr3, flatAttr4, flatAttr5)") ||
		!strings.Contains(src[1].Code, "flatAttr1 != 0u") || strings.Count(src[1].Code, "float kaijuNoise(") != 1 {
		t.Fatalf("wrong shader inputs:\n%s\n%s", src[0].Code, src[1].Code)
	}
	slices.Reverse(d.Nodes)
	slices.Reverse(d.Parameters)
	next := compileOK(t, d)
	nextLayout, err := next.RendererLayout()
	if err != nil || !reflect.DeepEqual(r, nextLayout) {
		t.Fatalf("unstable layout: %+v %v", nextLayout, err)
	}
	r.Attributes[4].Default[0] = 44
	if p.Reflection.Fields[3].Default[3] != 4 {
		t.Fatal("matrix defaults alias IR")
	}
	d.Parameters[0].Default[0] = 1
	src2, err := compileOK(t, d).Emit(RendererGLSL{})
	if err != nil || !reflect.DeepEqual(src, src2) {
		t.Fatalf("default edit changed code: %v", err)
	}
}

func TestRendererDiagnostics(t *testing.T) {
	for _, target := range []RendererGLSL{{Motion: true, Shadow: true}, {Motion: true, Picking: true}, {Motion: true, DepthOnly: true}, {Motion: true, Blend: "transparent"}, {Motion: true, DiagnosticOutput: &DiagnosticOutput{}}} {
		if _, err := compileOK(t, meshFixture()).Emit(target); err == nil {
			t.Fatalf("accepted incompatible motion pass: %+v", target)
		}
	}
	for _, target := range []RendererGLSL{{ReceiverPlane: true}, {ReceiverPlane: true, PBR: true, Blend: "masked"}, {ReceiverPlane: true, PBR: true, Blend: "transparent"}} {
		if _, err := compileOK(t, StockPBR()).Emit(target); err == nil {
			t.Fatalf("accepted receiver plane outside opaque PBR: %+v", target)
		}
	}
	d := meshFixture()
	d.Outputs["roughness"] = "opacity"
	for _, target := range []Backend{RendererGLSL{}, GLSL{}, WGSL{}} {
		if _, err := compileOK(t, d).Emit(target); err == nil || !strings.Contains(err.Error(), "surface_lighting") {
			t.Fatalf("unsupported lighting was lost: %v", err)
		}
	}
	d.Outputs["normal"] = "colour"
	if _, err := Compile(d); err == nil || !strings.Contains(err.Error(), "outputs/normal") {
		t.Fatalf("invalid lighting input: %v", err)
	}
	d = meshFixture()
	d.Nodes = append(d.Nodes, Apply("read", "scene_color", "uv"))
	d.Outputs["color"] = "read"
	_, err := compileOK(t, d).Emit(RendererGLSL{})
	var diag *Diagnostic
	if !errors.As(err, &diag) || diag.Path != "nodes/read" || diag.Stage != Fragment {
		t.Fatalf("lost capability diagnostic: %v", err)
	}
	d = meshFixture()
	d.Domain = DomainUnlit
	for _, bad := range []RendererGLSL{{AlphaCutoff: 1.5}, {Blend: "modulate"}, {Blend: "transparent", Shadow: true}, {PBR: true}} {
		if _, err := compileOK(t, d).Emit(bad); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	d.Domain = DomainDecal
	if _, err := compileOK(t, d).Emit(RendererGLSL{}); err == nil {
		t.Fatal("decal material accepted as a mesh")
	}
}

func TestRendererVertexMotion(t *testing.T) {
	d := meshFixture()
	// Time is reachable from the fragment and UV paths only.
	if ok, clock, view := compileOK(t, d).VertexMotion(); !ok || clock || view {
		t.Fatal("fragment inputs reached position dependencies")
	}
	d.Nodes = append(d.Nodes,
		Apply("eye", "view"), Apply("normal", "normal"), Apply("facing", "dot", "eye", "normal"),
		Apply("wave", "sin", "time"), Apply("amount", "mul", "wave", "facing"),
		Apply("texel", "xyz", "v"), Apply("dir", "mul", "transform", "texel"),
		Apply("offset", "mul", "dir", "amount"), Apply("bend", "select", "lit", "offset", "move"),
		Apply("newPos", "add", "pos", "bend"),
	)
	d.Outputs["position"] = "newPos"
	p := compileOK(t, d)
	if ok, clock, view := p.VertexMotion(); !ok || !clock || !view {
		t.Fatal("lost clock or camera dependency")
	}
	for _, skinned := range []bool{false, true} {
		sources, err := p.Emit(RendererGLSL{Blend: "masked", Motion: true, Skinned: skinned})
		if err != nil {
			t.Fatal(err)
		}
		src := sources[0].Code
		for _, active := range []string{"eyeTime.xyz", "eyeTime.w", "recordBase + 5u].x != 0u", "textureLod(textures[0]", "mat3(uintBitsToFloat(", "vec4 motionPoint(", "#include \"motion_vertex.glsl\""} {
			if !strings.Contains(src, active) {
				t.Fatalf("missing %q in motion stage:\n%s", active, src)
			}
		}
		if strings.Contains(src, "skinMatrix(joints)") != skinned || strings.Contains(src, "kaijuNoise(") || strings.Contains(src, "in vec3 attr") {
			t.Fatalf("incorrect motion inputs:\n%s", src)
		}
		for _, s := range sources {
			validateRendererModule(t, s)
		}
	}
	d.Nodes = append(d.Nodes, Apply("light", "light"), Apply("illumination", "light_intensity", "light"), Apply("shift", "xyz", "illumination"), Apply("byLight", "add", "pos", "shift"))
	d.Outputs["position"] = "byLight"
	p = compileOK(t, d)
	if ok, clock, view, light := p.VertexMotionInputs(); !ok || clock || view || !light {
		t.Fatal("incorrect light-only displacement dependencies")
	}
	for _, skinned := range []bool{false, true} {
		sources, err := p.Emit(RendererGLSL{Motion: true, Skinned: skinned})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(sources[0].Code, "motionLight(recordBase, uint(i))") {
			t.Fatal("lighting displacement did not select the lights for each pose")
		}
		for _, s := range sources {
			validateRendererModule(t, s)
		}
	}
}

func TestRendererRejectsInvalidIR(t *testing.T) {
	for _, mutate := range []func(*Program){
		func(p *Program) { p.Modules[1].Outputs["color"] = -1 },
		func(p *Program) { p.Modules[1].Outputs["surface"] = 0 },
		func(p *Program) { p.Modules[1].Instructions[0].Args = []int{5} },
		func(p *Program) { p.Reflection.Resources = nil },
		func(p *Program) { p.Reflection.Fields[0].Default = []matrix.Float{1, 2} },
		func(p *Program) { p.Modules[1].Instructions[0].Op = "sample" },
		func(p *Program) { p.Modules = p.Modules[:1] },
	} {
		p := compileOK(t, meshFixture())
		mutate(&p)
		if src, err := p.Emit(RendererGLSL{Blend: "masked", Shadow: true}); err == nil || len(src) > 0 {
			t.Fatal("depth specialization accepted malformed input")
		}
	}
}

func TestRendererSceneInputs(t *testing.T) {
	d := New("Scene", DomainUnlit)
	d.Nodes = []Node{Apply("uv", "uv"), Apply("color", "scene_color", "uv"), Apply("depth", "scene_depth", "uv")}
	d.Outputs["color"], d.Outputs["opacity"] = "color", "depth"
	p := compileOK(t, d)
	for _, mode := range []string{"opaque", "masked"} {
		if _, err := p.Emit(RendererGLSL{Blend: mode}); err == nil {
			t.Fatalf("%s pass allowed scene feedback", mode)
		}
	}
	src, err := p.Emit(RendererGLSL{Blend: "transparent"})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"binding = 10) uniform sampler2D sceneColor", "binding = 11) uniform sampler2D sceneDepth", "textureLod(sceneColor,", "textureLod(sceneDepth,"} {
		if strings.Contains(src[0].Code, s) || !strings.Contains(src[1].Code, s) {
			t.Fatalf("scene binding %q missing or in wrong stage", s)
		}
	}
	validateRendererModule(t, src[1])
}

func TestStockDocuments(t *testing.T) {
	for _, factory := range []func() Document{StockUnlit, StockPBR} {
		d := factory()
		p := compileOK(t, d)
		data, err := Encode(d)
		if err != nil {
			t.Fatal(err)
		}
		restored, err := Decode(data)
		if err != nil || !reflect.DeepEqual(compileOK(t, restored), p) {
			t.Fatalf("stock document lost properties: %v", err)
		}
		d.Parameters[2].Default[0] = 0
		if !reflect.DeepEqual(compileOK(t, factory()), p) {
			t.Fatal("stock documents share mutable state")
		}
		layout, err := p.RendererLayout()
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"baseMap": "square.png"}
		if p.Domain == DomainSurface {
			want["normalMap"] = "pbr_default_normal.png"
			want["ormMap"] = "pbr_default_metallic_roughness.png"
			want["emissiveMap"] = "blank_square.png"
		}
		for _, s := range layout.Samplers {
			if s.Texture.Asset != want[s.Texture.Name] || s.Sampler.Asset != "Linear" {
				t.Fatalf("texture mismatch: %+v", s)
			}
			delete(want, s.Texture.Name)
		}
		if len(want) > 0 {
			t.Fatalf("missing stock slots: %v", want)
		}
		if p.Domain == DomainUnlit {
			for _, target := range []Backend{GLSL{}, WGSL{}} {
				sources, err := p.Emit(target)
				if err != nil {
					t.Fatal(err)
				}
				for _, s := range sources {
					validateModule(t, target.Name(), s.Stage, s.Code)
				}
			}
		}
	}
}

func TestStudioRayBindings(t *testing.T) {
	doc := StockPBR()
	surface := func(target RendererGLSL) *RaySurface {
		t.Helper()
		p := compileOK(t, doc)
		layout, err := p.RendererLayout()
		if err != nil {
			t.Fatal(err)
		}
		return p.RaySurface(layout, target)
	}
	target := RendererGLSL{PBR: true, Blend: "masked", TwoSided: true, AlphaCutoff: .5}
	r := surface(target)
	if r == nil || r.Mask == nil || r.Mask.Texture != r.Base.Texture || !r.Mask.Vertex || r.Mask.Scale == 0 {
		t.Fatalf("missing base map alpha, mesh opacity or instance opacity on stock mask: %+v", r)
	}
	target.AlphaCutoff = .2
	if surface(target) != nil {
		t.Fatal("binary coverage accepted a nonstandard cutoff")
	}
	target = RendererGLSL{PBR: true}
	doc.Nodes = append(doc.Nodes, Constant("hot", Color, 2, 3, 5), Apply("intensity", "mul", "emissive", "hot"))
	doc.Outputs["emission"] = "intensity"
	doc.Outputs["color"] = "tint"
	r = surface(target)
	if r == nil || r.Emission.Texture != 0 || r.Emission.Scale == 0 || r.Emission.Factor != [3]matrix.Float{2, 3, 5} ||
		r.Base.Vertex || r.Base.Texture != 0 || r.Base.Tint == 0 {
		t.Fatalf("stale texture or vertex color after rewiring: %+v", r)
	}
	doc.Nodes = append(doc.Nodes, Apply("mixed", "add", "intensity", "baseColor"))
	doc.Outputs["color"] = "mixed"
	if surface(target) != nil {
		t.Fatal("unsupported expression must not use an unrelated fallback texture")
	}
}

func TestRendererModules(t *testing.T) {
	d := meshFixture()
	d.Outputs["metallic"] = "n1"
	d.Outputs["roughness"] = "n2"
	d.Outputs["occlusion"] = "opacity"
	d.Outputs["emission"] = "albedo"
	d.Nodes = append(d.Nodes, Apply("normal", "normal"))
	d.Outputs["normal"] = "normal"
	masked := compileOK(t, d)
	d.Outputs["transmission"] = "n1"
	for _, tt := range []struct {
		name       string
		p          Program
		opts       RendererGLSL
		vert, frag string
	}{
		{"glass", compileOK(t, glass(t)), RendererGLSL{Blend: "transparent"}, "mat4 world = model", "processFinalColor("},
		{"rigid", compileOK(t, meshFixture()), RendererGLSL{}, "projection * view * point", "processGBuffer("},
		{"skinned", masked, RendererGLSL{PBR: true, Skinned: true}, "skinMatrix()", "pbr_shade.glsl"},
		{"translucent", masked, RendererGLSL{PBR: true, Blend: "transparent"}, "fragPos", "#define OIT"},
		{"cutout", compileOK(t, d), RendererGLSL{PBR: true, Blend: "masked", AlphaCutoff: 0.25}, "fragPos", ".a < 0.25) discard;"},
		{"stock-unlit", compileOK(t, StockUnlit()), RendererGLSL{Blend: "transparent"}, "meshColor = Color", "meshTint"},
		{"stock-pbr", compileOK(t, StockPBR()), RendererGLSL{PBR: true}, "meshColor = Color", "pbr_tangent_frame.glsl"},
		{"stock-opaque", compileOK(t, StockPBR()), RendererGLSL{PBR: true, ReceiverPlane: true}, "meshColor = Color", "setShadowReceiverPlane("},
		{"stock-masked", compileOK(t, StockPBR()), RendererGLSL{PBR: true, Blend: "masked", Skinned: true}, "skinMatrix()", "materialNormal("},
		{"stock-shadow", compileOK(t, StockPBR()), RendererGLSL{PBR: true, Blend: "masked", Shadow: true}, "CascadeIndex", "discard;"},
		{"stock-picking", compileOK(t, StockPBR()), RendererGLSL{PBR: true, Blend: "masked", Skinned: true, Picking: true}, "layout(location = 19) in uint pickID;", "texture(textures[0]"},
		{"camera", masked, RendererGLSL{PBR: true, Blend: "masked", DepthOnly: true}, "projection * view * point", " < 0.5) discard;"},
		{"cascade", masked, RendererGLSL{PBR: true, Blend: "masked", Skinned: true, Shadow: true}, "matrix[CascadeIndex] * point", " < 0.5) discard;"},
		{"solid-shadow", compileOK(t, meshFixture()), RendererGLSL{Shadow: true}, "matrix[CascadeIndex] * point", "#define KAIJU_GLOBALS_ONLY"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src, err := tt.p.Emit(tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(src[0].Code, tt.vert) || !strings.Contains(src[1].Code, tt.frag) {
				t.Fatalf("unexpected variant:\n%s\n%s", src[0].Code, src[1].Code)
			}
			if strings.Contains(src[0].Code, "fragLightIds") || strings.Contains(src[0].Code, "lightInfos") && tt.opts.PBR && !tt.opts.coverageOnly() {
				t.Fatal("mesh vertex stage selected lights per vertex")
			}
			if got := strings.Contains(src[1].Code, "#include \"pbr_lighting.glsl\""); got != (tt.opts.PBR && !tt.opts.coverageOnly()) {
				t.Fatal("unexpected view lighting variant")
			}
			receiver := tt.opts.PBR && !tt.opts.coverageOnly() && !IsBlended(tt.opts.Blend)
			if got := strings.Contains(src[1].Code, "#define KAIJU_RAY_SHADOWS"); got != receiver {
				t.Fatal("unexpected ray receiver variant")
			}
			early := tt.opts.ReceiverPlane || tt.name == "translucent"
			if got := strings.Contains(src[1].Code, "layout(early_fragment_tests)"); got != early {
				t.Fatal("unexpected early fragment tests for this pipeline")
			}
			// The stock PBR preset carries an opacity output, so it normally
			// uses the single-gather path without early depth testing. This
			// path still needs a geometric receiver plane to avoid acne.
			wantsPlane := tt.opts.PBR && !tt.opts.coverageOnly()
			plane := strings.Index(src[1].Code, "setShadowReceiverPlane(dFdx(fragPos), dFdy(fragPos))")
			if (plane >= 0) != wantsPlane || strings.Contains(src[1].Code, "#define KAIJU_RECEIVER_PLANE") != wantsPlane {
				t.Fatal("receiver correction must follow PBR shading independently of early depth")
			}
			if discard := strings.Index(src[1].Code, "discard;"); discard >= 0 && plane > discard {
				t.Fatal("receiver derivatives must precede divergent alpha rejection")
			}
			if tt.name == "glass" {
				found := false
				for line, paths := range src[1].Lines {
					if slices.Contains(paths, "nodes/spec/glint/stroke/ink/band") {
						found = strings.Contains(strings.Split(src[1].Code, "\n")[line-1], "step(")
					}
				}
				if !found {
					t.Fatal("incorrect source map after helper emission")
				}
			}
			for _, s := range src {
				validateRendererModule(t, s)
			}
		})
	}
}

func TestDepthVariantLiveness(t *testing.T) {
	d := meshFixture()
	d.Nodes = append(d.Nodes, Apply("u", "x", "uv"), Apply("coverage", "interpolate", "u"), Apply("surface", "surface", "base", "coverage"))
	d.Outputs = map[string]string{"surface": "surface", "position": "moved"}
	p := compileOK(t, d)
	before, err := p.Emit(RendererGLSL{})
	if err != nil {
		t.Fatal(err)
	}
	for _, blend := range []string{"opaque", "masked"} {
		src, err := p.Emit(RendererGLSL{Blend: blend, Shadow: true})
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range src {
			for _, dead := range []string{"textureLod(", "texture(", "worldNormal", "fragPos", "flatAttr", "io4"} {
				if strings.Contains(s.Code, dead) {
					t.Fatalf("%s survived in %s depth pass: %s", dead, blend, s.Code)
				}
			}
			if strings.Contains(s.Code, "io3") != (blend == "masked") {
				t.Fatalf("coverage varying incorrect: %s", s.Code)
			}
			validateRendererModule(t, s)
		}
		if !strings.Contains(src[0].Code, " = attr2;") {
			t.Fatalf("lost deformation: %s", src[0].Code)
		}
	}
	after, err := p.Emit(RendererGLSL{})
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("depth compilation mutated surface: %v", err)
	}
}

func TestRendererPicking(t *testing.T) {
	for _, blend := range []string{"opaque", "masked", "transparent"} {
		t.Run(blend, func(t *testing.T) {
			d := meshFixture()
			d.Outputs["opacity"] = "n1"
			d.Outputs["roughness"] = "n2"
			if blend == "transparent" {
				d.Nodes = append(d.Nodes, Apply("refracted", "scene_color", "uv"))
				d.Outputs["color"] = "refracted"
			}
			p := compileOK(t, d)
			r, err := p.RendererLayout()
			if err != nil {
				t.Fatal(err)
			}
			opts := RendererGLSL{Picking: true, Blend: blend, AlphaCutoff: 0.125, PBR: true, Skinned: blend == "masked"}
			src, err := p.Emit(opts)
			if err != nil {
				t.Fatal(err)
			}
			vertex, frag := src[0].Code, src[1].Code
			// The ID follows the full mesh record including the private
			// PBR receiver flags and inactive attributes.
			idInput := fmt.Sprintf("layout(location = %d) in uint pickID;", 13+len(r.Attributes))
			for _, part := range []string{idInput, "flat FRAG_INOUT uint fragPickID;", "fragPickID = pickID;", "projection * view * point", " + n"} {
				if !strings.Contains(vertex, part) {
					t.Fatalf("missing %s in %s", part, vertex)
				}
			}
			for _, part := range []string{"layout(location = 0) out uint outPickID;", "outPickID = fragPickID;", "flat FRAG_INOUT uint fragPickID;"} {
				if !strings.Contains(frag, part) {
					t.Fatalf("missing %s in %s", part, frag)
				}
			}
			if strings.Contains(vertex, "skinMatrix()") != opts.Skinned || strings.Contains(frag, " < 0.125) discard;") != (blend == "masked") {
				t.Fatalf("incorrect coverage or deformation: %s\n%s", vertex, frag)
			}
			for _, dead := range []string{"pbr_shade.glsl", "sceneColor", "processFinalColor(", "CascadeIndex", "#define OIT"} {
				if strings.Contains(vertex+frag, dead) {
					t.Fatalf("unexpected %s in picking variant", dead)
				}
			}
			for _, s := range src {
				validateRendererModule(t, s)
			}
		})
	}
	for _, opts := range []RendererGLSL{{Picking: true, DepthOnly: true}, {Picking: true, Shadow: true}} {
		if _, err := compileOK(t, StockUnlit()).Emit(opts); err == nil {
			t.Fatalf("accepted ambiguous picking variant: %+v", opts)
		}
	}
}

func TestDirectionalShadowReceiverVariants(t *testing.T) {
	glslc, err := exec.LookPath("glslc")
	if err != nil {
		t.Skip("requires glslc")
	}
	dir := filepath.Join("..", "editor", "editor_embedded_content", "editor_content", "renderer", "src")
	// Test the preprocessed shared filter too. A call to the derivative
	// helper alone is ineffective if the comparison is still opaque-only.
	for _, variant := range []string{"standard", "MASKED", "OIT", "KAIJU_OPAQUE"} {
		args := []string{"-E"}
		if variant != "standard" {
			args = append(args, "-D"+variant)
		}
		out, err := exec.Command(glslc, append(args, filepath.Join(dir, "pbr.frag"))...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", variant, err, out)
		}
		code := strings.Join(strings.Fields(string(out)), "")
		for _, term := range []string{"setShadowReceiverPlane(dpdx,dpdy)", "receiverGradient=", "dz=receiverGradient/size", "dot(weight,dz)", "receiverOffset=", "coords.xy+=receiverOffset/size"} {
			if !strings.Contains(code, term) {
				t.Fatalf("%s: missing shadow plane correction %s", variant, term)
			}
		}
		if strings.Count(code, "textureGather(depthMap,") != 1 || strings.Contains(code, "returncloseCascadePCF(") != (variant == "KAIJU_OPAQUE") {
			t.Fatalf("%s: changes to receiver correction must preserve the filter sample count", variant)
		}
	}
}

func validateRendererModule(t *testing.T, s Source) {
	t.Helper()
	glslc, err := exec.LookPath("glslc")
	if err != nil {
		t.Skip("requires glslc")
	}
	include := filepath.Join("..", "editor", "editor_embedded_content", "editor_content", "renderer", "src")
	path := filepath.Join(t.TempDir(), "shader.spv")
	cmd := exec.Command(glslc, "-O", "-Werror", "-I", include, "-fshader-stage="+string(s.Stage), "-", "-o", path)
	cmd.Stdin = strings.NewReader(s.Code)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("glslc: %v\n%s\n%s", err, out, s.Code)
	}
	val, err := exec.LookPath("spirv-val")
	if err != nil {
		t.Skip("requires spirv-val")
	}
	if out, err := exec.Command(val, "--target-env", "vulkan1.0", path).CombinedOutput(); err != nil {
		t.Fatalf("spirv-val: %v\n%s", err, out)
	}
}
