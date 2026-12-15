package spirv

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Normal tests need only the checked-in binaries and their reference interfaces.
// Regenerate with the Vulkan SDK on PATH, from src:
//
//	go test ./rendering/spirv -run '^TestShaderCorpus$' -update-spirv-corpus
var updateCorpus = flag.Bool("update-spirv-corpus", false, "refresh SPIRV-Cross reference interfaces")

func TestShaderCorpus(t *testing.T) {
	const dir = "../../editor/editor_embedded_content/editor_content/renderer/spv"
	const golden = "testdata/corpus.json"
	paths, err := filepath.Glob(dir + "/*.spv")
	if err != nil || len(paths) == 0 {
		t.Fatalf("cannot enumerate %s: %v", dir, err)
	}
	want := make(map[string][]string)
	if *updateCorpus {
		for _, path := range paths {
			want[filepath.Base(path)] = referenceInterface(t, path)
		}
		data, err := json.MarshalIndent(want, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(golden), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, append(data, '\n'), 0644); err != nil {
			t.Fatal(err)
		}
	} else {
		data, err := os.ReadFile(golden)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &want); err != nil {
			t.Fatal(err)
		}
	}
	if len(paths) != len(want) {
		t.Errorf("found %d modules but %d reference interfaces, regenerate %s", len(paths), len(want), golden)
	}
	for _, path := range paths {
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			m, err := Parse(data)
			if err != nil {
				t.Fatal(err)
			}
			entries := m.EntryPoints()
			if len(entries) != 1 {
				t.Fatalf("expected one entry point, got %d", len(entries))
			}
			r, err := m.Reflect(entries[0].Name, entries[0].Model)
			if err != nil {
				t.Fatal(err)
			}
			// Check reproducibility before normalization discards names, IDs,
			// built-ins and ordering.
			again, err := m.Reflect(entries[0].Name, entries[0].Model)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(r, again) {
				t.Fatal("repeated reflection returned a different interface")
			}
			got := corpusInterface(t, r)
			if !slices.Equal(got, want[name]) {
				t.Errorf("interface differs from SPIRV-Cross\ngot:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want[name], "\n"))
			}
		})
	}
}

// Normalize only the overlap between the two APIs. SPIRV-Cross synthesizes
// missing names, omits built-ins and reports only the outermost array stride.
func corpusInterface(t *testing.T, r *Interface) []string {
	mode := map[ExecutionModel]string{
		Vertex: "vert", Fragment: "frag", Compute: "comp", Geometry: "geom",
		RayGeneration: "rgen", AnyHit: "rahit", ClosestHit: "rchit", Miss: "rmiss",
	}[r.EntryPoint.Model]
	size := r.LocalSize
	lines := []string{fmt.Sprintf("%s %s %dx%dx%d", mode, r.EntryPoint.Name, size[0].Value, size[1].Value, size[2].Value)}
	for label, vars := range map[string][]Variable{"in": r.Inputs, "out": r.Outputs} {
		for i, v := range vars {
			if v.BuiltIn != nil {
				continue
			}
			if v.Location == nil {
				t.Fatalf("missing location on variable %d", v.ID)
			}
			if i > 0 && (vars[i-1].Location == nil || *vars[i-1].Location > *v.Location) {
				t.Fatalf("%s variables out of order at location %d", label, *v.Location)
			}
			lines = append(lines, fmt.Sprintf("%s %d+%d %s", label, *v.Location, v.Locations, corpusType(t, v.Type)))
		}
	}
	for i, d := range r.Descriptors {
		if i > 0 {
			prev := r.Descriptors[i-1]
			if prev.Set > d.Set || prev.Set == d.Set && prev.Binding > d.Binding {
				t.Fatalf("descriptors out of order at set %d binding %d", d.Set, d.Binding)
			}
		}
		line := fmt.Sprintf("set %d binding %d %s x%d", d.Set, d.Binding, d.Kind, d.Count)
		for _, dim := range d.Dimensions {
			line += fmt.Sprintf("[%d]", dim.Value)
		}
		switch d.Kind {
		case UniformBuffer, StorageBuffer:
			if d.Kind == StorageBuffer {
				line += fmt.Sprintf(" read=%t write=%t", !d.NonReadable, !d.NonWritable)
			}
			line += " " + corpusBlock(t, d.Block)
		case CombinedImageSampler, InputAttachment:
			if d.Image == nil || d.Image.Arrayed || d.Image.Multisampled {
				t.Fatalf("unexpected image at binding %d: %+v", d.Binding, d.Image)
			}
			line += " " + d.Image.Dim
			if d.InputAttachmentIndex != nil {
				line += fmt.Sprintf(" index=%d", *d.InputAttachmentIndex)
			}
		}
		lines = append(lines, line)
	}
	for _, pc := range r.PushConstants {
		lines = append(lines, "push "+corpusBlock(t, pc.Block))
	}
	slices.Sort(lines)
	return lines
}

func corpusBlock(t *testing.T, b *Block) string {
	if b == nil || b.Unresolved {
		t.Fatalf("missing or unresolved block: %+v", b)
	}
	s := fmt.Sprintf("[%d,%d) %s", b.Start, b.End, corpusType(t, b.Type))
	if b.RuntimeStride != 0 {
		s += fmt.Sprintf(" runtime=%d/%d", b.RuntimeOffset, b.RuntimeStride)
	}
	return s
}

func corpusType(t *testing.T, typ *Type) string {
	switch typ.Kind {
	case Int, Uint, Float:
		if typ.Width != 32 {
			t.Fatalf("unexpected %d-bit scalar", typ.Width)
		}
		return string(typ.Kind)
	case Vector:
		prefix := map[string]string{"float": "", "int": "i", "uint": "u"}[corpusType(t, typ.Element)]
		return fmt.Sprintf("%svec%d", prefix, typ.Length.Value)
	case Matrix:
		if typ.Length.Value != 4 || corpusType(t, typ.Element) != "vec4" {
			t.Fatalf("unexpected matrix: %+v", typ)
		}
		return "mat4"
	case Array:
		s := "[]"
		if !typ.Length.Runtime {
			s = fmt.Sprintf("[%d]", typ.Length.Value)
		}
		return s + corpusType(t, typ.Element)
	case Struct:
		var members []string
		for _, m := range typ.Members {
			if m.Offset == nil || m.RowMajor {
				t.Fatalf("unexpected block member: %+v", m)
			}
			s := fmt.Sprintf("%d:%s", *m.Offset, corpusType(t, m.Type))
			if m.Type.ArrayStride != 0 {
				s += fmt.Sprintf("/a%d", m.Type.ArrayStride)
			}
			if m.MatrixStride != 0 {
				s += fmt.Sprintf("/m%d", m.MatrixStride)
			}
			members = append(members, s)
		}
		return "{" + strings.Join(members, " ") + "}"
	}
	t.Fatalf("unexpected corpus type: %+v", typ)
	return ""
}

// Everything below reads SPIRV-Cross JSON without using the reader under test.
type crossItem struct {
	Type                           string
	Array                          []int
	Location, Binding, Set, Offset int
	ReadOnly, WriteOnly            bool
	Index                          int `json:"input_attachment_index"`
	ArrayStride                    int `json:"array_stride"`
	MatrixStride                   int `json:"matrix_stride"`
	BlockSize                      int `json:"block_size"`
}

type crossModule struct {
	Entries []struct {
		Name, Mode string
		Size       [3]int `json:"workgroup_size"`
	} `json:"entryPoints"`
	Types                                  map[string]struct{ Members []crossItem }
	Inputs, Outputs, UBOs, SSBOs, Textures []crossItem
	Attachments                            []crossItem `json:"subpass_inputs"`
	AccelerationStructures                 []crossItem `json:"acceleration_structures"`
	Push                                   []crossItem `json:"push_constants"`
}

func referenceInterface(t *testing.T, path string) []string {
	target := "vulkan1.1"
	if name := filepath.Base(path); name == "ray_effects.comp.spv" || name == "ray_skin.comp.spv" || strings.HasPrefix(name, "ray_indirect.") {
		target = "vulkan1.2"
	}
	if data, err := exec.Command("spirv-val", "--target-env", target, path).CombinedOutput(); err != nil {
		t.Fatalf("validating %s: %v %s", path, err, data)
	}
	data, err := exec.Command("spirv-cross", path, "--reflect").CombinedOutput()
	if err != nil {
		t.Fatalf("reflecting %s: %v %s", path, err, data)
	}
	var m crossModule
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	if len(m.Entries) != 1 {
		t.Fatalf("%s: expected one entry point", path)
	}
	e := m.Entries[0]
	lines := []string{fmt.Sprintf("%s %s %dx%dx%d", e.Mode, e.Name, e.Size[0], e.Size[1], e.Size[2])}
	for label, vars := range map[string][]crossItem{"in": m.Inputs, "out": m.Outputs} {
		for _, v := range vars {
			members := m.Types[v.Type].Members
			if members == nil {
				members = []crossItem{{Type: v.Type}}
			}
			loc := v.Location
			for _, member := range members {
				width := 1
				if member.Type == "mat4" {
					width = 4
				}
				if label != "in" || e.Mode != "geom" {
					width *= v.count()
				}
				lines = append(lines, fmt.Sprintf("%s %d+%d %s%s", label, loc, width, v.shape(), member.Type))
				loc += width
			}
		}
	}
	for kind, descriptors := range map[string][]crossItem{
		"uniform buffer": m.UBOs, "storage buffer": m.SSBOs,
		"combined image sampler": m.Textures, "input attachment": m.Attachments,
		"acceleration structure": m.AccelerationStructures,
	} {
		for _, d := range descriptors {
			line := fmt.Sprintf("set %d binding %d %s x%d%s", d.Set, d.Binding, kind, d.count(), d.shape())
			switch kind {
			case "acceleration structure":
				// Opaque handle, no block or image layout.
			case "combined image sampler":
				line += " " + strings.TrimPrefix(d.Type, "sampler")
			case "input attachment":
				line += fmt.Sprintf(" SubpassData index=%d", d.Index)
			default:
				if kind == "storage buffer" {
					line += fmt.Sprintf(" read=%t write=%t", !d.WriteOnly, !d.ReadOnly)
				}
				line += " " + m.block(t, d)
			}
			lines = append(lines, line)
		}
	}
	for _, pc := range m.Push {
		lines = append(lines, "push "+m.block(t, pc))
	}
	slices.Sort(lines)
	return lines
}

func (x crossItem) count() int {
	n := 1
	for _, dim := range x.Array {
		n *= dim
	}
	return n
}

func (x crossItem) shape() string {
	s := ""
	// SPIRV-Cross returns array dimensions innermost first.
	for _, n := range x.Array {
		if n == 0 {
			s = "[]" + s
		} else {
			s = fmt.Sprintf("[%d]", n) + s
		}
	}
	return s
}

func (m crossModule) block(t *testing.T, d crossItem) string {
	layout, end := m.layout(t, d.Type)
	if d.BlockSize != 0 && end > d.BlockSize {
		t.Fatalf("computed extent %d exceeds SPIRV-Cross block size %d", end, d.BlockSize)
	}
	members := m.Types[d.Type].Members
	s := fmt.Sprintf("[%d,%d) %s", members[0].Offset, end, layout)
	last := members[len(members)-1]
	if last.count() == 0 {
		s += fmt.Sprintf(" runtime=%d/%d", last.Offset, last.ArrayStride)
	}
	return s
}

// SPIRV-Cross's block_size includes trailing array padding. Compute the last
// occupied byte independently from the member types, offsets and strides.
func (m crossModule) layout(t *testing.T, id string) (string, int) {
	var members []string
	end := 0
	for _, x := range m.Types[id].Members {
		typ := x.Type
		size := 0
		switch typ {
		case "float", "int", "uint":
			size = 4
		case "vec2", "uvec2":
			size = 8
		case "vec3":
			size = 12
		case "vec4", "uvec4":
			size = 16
		case "mat4":
			size = 3*x.MatrixStride + 16
		default:
			typ, size = m.layout(t, typ)
		}
		field := fmt.Sprintf("%d:%s%s", x.Offset, x.shape(), typ)
		if x.ArrayStride != 0 {
			field += fmt.Sprintf("/a%d", x.ArrayStride)
			if x.count() == 0 {
				size = 0
			} else if len(x.Array) == 1 {
				size += (x.Array[0] - 1) * x.ArrayStride
			} else {
				t.Fatalf("unknown inner stride of %s", field)
			}
		}
		if x.MatrixStride != 0 {
			field += fmt.Sprintf("/m%d", x.MatrixStride)
		}
		members = append(members, field)
		end = max(end, x.Offset+size)
	}
	if len(members) == 0 {
		t.Fatalf("unsupported reference type %s", id)
	}
	return "{" + strings.Join(members, " ") + "}", end
}
