package materials

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

// Keep the toolchain checks separate so the compiler's unit tests also run
// on machines without a Vulkan SDK or Naga installed.
func validateModule(t *testing.T, target string, stage Stage, source string, fields ...Field) {
	t.Helper()
	t.Run(target+"/"+string(stage), func(t *testing.T) {
		dir := t.TempDir()
		run := func(name string, args ...string) string {
			t.Helper()
			path, err := exec.LookPath(name)
			if err != nil {
				if os.Getenv("KAIJU_REQUIRE_SHADER_TOOLS") == "1" {
					t.Fatalf("external validation requires %s: %v", name, err)
				}
				t.Skipf("external validation requires %s", name)
			}
			cmd := exec.Command(path, args...)
			cmd.Dir = dir
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%s: %v\n%s\n%s", name, err, output, source)
			}
			return string(output)
		}
		var file string
		switch target {
		case "glsl":
			file = "main." + map[Stage]string{Vertex: "vert", Fragment: "frag", Compute: "comp"}[stage]
		case "wgsl":
			file = "main.wgsl"
		default:
			t.Fatalf("unknown target %q", target)
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		if target == "wgsl" {
			if script := os.Getenv("NAGA_WASI"); script != "" {
				run("node", script, file, "main.spv")
			} else {
				run("naga", file, "main.spv")
			}
		} else {
			run("glslc", "-Werror", file, "-o", "main.spv")
		}
		run("spirv-val", "--target-env", "vulkan1.0", "main.spv")
		if len(fields) > 0 {
			// IDs and symbol names differ across SPIR-V producers. Find the
			// complete expected member layout in one reflected structure.
			offsets := map[string]map[int]int{}
			for line := range strings.SplitSeq(run("spirv-dis", "main.spv"), "\n") {
				var id string
				var member, offset int
				if n, _ := fmt.Sscanf(strings.TrimSpace(line), "OpMemberDecorate %s %d Offset %d", &id, &member, &offset); n != 3 {
					continue
				}
				if offsets[id] == nil {
					offsets[id] = map[int]int{}
				}
				offsets[id][member] = offset
			}
			for _, layout := range offsets {
				if len(layout) != len(fields) {
					continue
				}
				for i, f := range fields {
					if got, ok := layout[i]; !ok || got != f.Offset {
						t.Fatalf("%s: SPIR-V offset %d, reflected %d", f.Name, got, f.Offset)
					}
				}
				return
			}
			t.Fatalf("uniform layout missing from SPIR-V: %v", offsets)
		}
	})
}

// Exercise every declared overload in every supported stage, even those
// normally removed before emission by constant folding or dead code removal.
func TestEmitOperationLibrary(t *testing.T) {
	for _, stage := range []Stage{Vertex, Fragment, Compute} {
		m := Module{Stage: stage, Outputs: map[string]int{}}
		var r Reflection
		if stage == Compute {
			r.UniformBinding = 1
		}
		refs := map[Type]int{}
		add := func(ins Instruction) int {
			m.Instructions = append(m.Instructions, ins)
			return len(m.Instructions) - 1
		}
		for _, typ := range []Type{Float, Bool, Int, Vec2, Vec3, Vec4, UV, Mat3, Mat4, Color, WorldNormal, ObjectNormal, TangentNormal, WorldDirection, ObjectPosition, WorldPosition, Sampler, Texture2D, ColorTexture} {
			name := "01.invalid-id." + string(typ)
			if resourceType(typ) {
				r.Resources = append(r.Resources, Resource{Type: typ, Name: name, Binding: r.UniformBinding + 1 + len(r.Resources)})
			} else {
				size := uniformSize(typ)
				r.Fields = append(r.Fields, Field{Type: typ, Name: name, Offset: r.UniformSize, Size: size})
				r.UniformSize += size
				values := make([]matrix.Float, numericWidth(typ))
				if typ == Int {
					values[0] = -2147483648
				}
				if typ == Vec2 {
					values[0], values[1] = math.MaxFloat32, math.SmallestNonzeroFloat32
				}
				add(Instruction{Op: "const", Type: typ, Value: values})
			}
			refs[typ] = add(Instruction{Op: "param", Type: typ, Name: name, Origins: []string{"nodes/" + name}})
		}
		refs[Light] = add(Instruction{Op: "light", Type: Light})
		if stage != Compute {
			for i, typ := range []Type{Int, Bool, Color} {
				name := fmt.Sprintf("v%d", i)
				r.Varyings = append(r.Varyings, Varying{Name: name, Type: typ, Location: i + 3})
				if stage == Vertex {
					m.Outputs[name] = refs[typ]
				} else {
					add(Instruction{Op: "varying", Name: name, Type: typ})
				}
			}
		}
		for _, op := range Operations() {
			if op.Domain != "" || !slices.Contains(op.Stages, stage) {
				continue
			}
			for _, sig := range op.Signatures {
				ins := Instruction{Op: op.Name, Type: sig.Output, Origins: []string{"nodes/" + op.Name}}
				for _, typ := range sig.Inputs {
					idx, ok := refs[typ]
					if !ok {
						t.Fatalf("missing input %s for %s", typ, op.Name)
					}
					ins.Args = append(ins.Args, idx)
				}
				add(ins)
			}
		}
		switch stage {
		case Vertex:
			m.Outputs["position"] = refs[ObjectPosition]
		case Fragment:
			m.Outputs["color"] = refs[Color]
			m.Outputs["opacity"] = refs[Float]
		case Compute:
			m.Outputs["value"] = refs[Vec4]
		}
		p := Program{Modules: []Module{m}, Reflection: r}
		for _, target := range []Backend{GLSL{}, WGSL{}} {
			sources, err := p.Emit(target)
			if err != nil {
				t.Fatal(err)
			}
			src := sources[0]
			if strings.Contains(src.Code, "invalid-id") {
				t.Fatal("parameter ID emitted as code")
			}
			lines := strings.Split(src.Code, "\n")
			mapped := map[string]bool{}
			for line, origins := range src.Lines {
				for _, path := range origins {
					mapped[path] = true
				}
				if len(origins) > 0 && origins[0] == "nodes/sin" && !strings.Contains(lines[line-1], "sin(") {
					t.Fatalf("incorrect source map at line %d: %s", line, lines[line-1])
				}
			}
			for _, ins := range m.Instructions {
				for _, path := range ins.Origins {
					if !mapped[path] {
						t.Fatalf("missing source map for %s", path)
					}
				}
			}
			validateModule(t, target.Name(), stage, src.Code, r.Fields...)
		}
	}
}

func TestEmitInvalidIR(t *testing.T) {
	invalid := []Module{
		{Stage: "other"},
		{Stage: Vertex, Outputs: map[string]int{"position": 0}},
		{Stage: Fragment},
		{Stage: Compute},
	}
	for _, ins := range []Instruction{
		{Op: "add", Type: Float},
		{Op: "sin", Type: Float, Args: []int{0}},
		{Op: "param", Name: "missing", Type: Color},
		{Op: "varying", Name: "missing", Type: Color},
		{Op: "const", Type: Vec3, Value: []matrix.Float{1, 2}},
		{Op: "unsupported", Type: Vec3},
	} {
		invalid = append(invalid, Module{Stage: Vertex, Instructions: []Instruction{ins}})
	}
	for _, m := range invalid {
		p := Program{Modules: []Module{{Stage: Vertex}, m}}
		for _, target := range []Backend{GLSL{}, WGSL{}} {
			if sources, err := p.Emit(target); err == nil || len(sources) != 0 {
				t.Errorf("%s emitted invalid or partial shader for %+v", target.Name(), m)
			}
		}
	}
}
