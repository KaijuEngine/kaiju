package spirv

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) *Module {
	t.Helper()
	m, err := Parse(readBinary(t, "testdata/"+name+".spv"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func mainInterface(t *testing.T, m *Module, stage ExecutionModel) *Interface {
	t.Helper()
	iface, err := m.Reflect("main", stage)
	if err != nil {
		t.Fatal(err)
	}
	return iface
}

func TestResourceShapes(t *testing.T) {
	f := mainInterface(t, fixture(t, "resources"), Fragment)
	// Set/binding order intentionally differs from declaration order.
	want := []struct {
		set, binding, count uint32
		kind                DescriptorKind
	}{
		{0, 5, 1, StorageImage}, {1, 2, 1, UniformTexelBuffer}, {1, 3, 1, StorageTexelBuffer},
		{1, 4, 1, CombinedImageSampler}, {2, 0, 1, Sampler}, {2, 5, 3, SampledTexture}, {3, 0, 0, CombinedImageSampler},
	}
	d := f.Descriptors
	if len(d) != len(want) {
		t.Fatalf("got %d descriptors", len(d))
	}
	for j, w := range want {
		got := d[j]
		if got.Set != w.set || got.Binding != w.binding || got.Count != w.count || got.Kind != w.kind {
			t.Errorf("%d: got %+v, want %+v", j, got, w)
		}
	}
	if !d[0].NonReadable || d[0].Image.Format != imageFormatRgba32f || d[0].Image.Sampled != 2 ||
		!d[2].NonWritable || d[2].Image.Scalar.Kind != Uint || !d[3].Image.Multisampled || d[4].Image != nil {
		t.Errorf("wrong image properties: %+v", d)
	}
	if a := d[5]; a.Name != "layers" || !a.Image.Arrayed || a.Image.Dim != "2D" || len(a.Dimensions) != 1 || a.Dimensions[0].Value != 3 {
		t.Errorf("expected three distinct array textures, got %+v", a)
	}
	if sky := d[6]; !sky.Dimensions[0].Runtime || sky.Image.Dim != "Cube" || sky.Image.Arrayed {
		t.Errorf("expected runtime cube descriptor array, got %+v", sky)
	}
	if len(f.Inputs) != 3 || !f.Inputs[0].Flat || f.Inputs[0].Component != 2 ||
		!f.Inputs[1].NoPerspective || !f.Inputs[1].Centroid || f.Inputs[2].BuiltIn == nil ||
		*f.Inputs[2].BuiltIn != builtInFragCoord || f.Outputs[0].Index != 1 {
		t.Fatalf("unexpected fragment interface %+v -> %+v", f.Inputs, f.Outputs)
	}
}

func TestCompiledLayouts(t *testing.T) {
	for _, name := range []string{"layout", "debug", "optimized"} {
		t.Run(name, func(t *testing.T) {
			f := mainInterface(t, fixture(t, name), Vertex)
			var locations, spans []uint32
			for _, v := range f.Inputs {
				locations = append(locations, *v.Location)
				spans = append(spans, v.Locations)
			}
			if name != "optimized" {
				if !slices.Equal(locations, []uint32{0, 2, 8, 16}) || !slices.Equal(spans, []uint32{1, 2, 8, 1}) || f.Inputs[2].Name != "model" {
					t.Errorf("dvec3 and mat4[2] spans: %+v", f.Inputs)
				}
			} else if !slices.Equal(locations, []uint32{0, 8, 16}) || !slices.Equal(spans, []uint32{1, 8, 1}) || f.Inputs[1].Name != "" {
				t.Errorf("optimized interface: %+v", f.Inputs)
			}
			b := f.Descriptors[0].Block
			fields := b.Type.Members
			if b.Start != 0 || b.End != 112 || len(fields) != 3 || !fields[0].RowMajor || fields[0].MatrixStride != 16 ||
				fields[0].Type.ArrayStride != 48 || fields[0].Extent != 88 || fields[1].Extent != 12 ||
				*fields[1].Offset != 96 || *fields[2].Offset != 108 {
				t.Fatalf("row-major matrix array or packed vec3 layout changed: %+v %+v", b, fields)
			}
			if pc := f.PushConstants[0].Block; pc.Start != 16 || pc.End != 28 {
				t.Errorf("push range: %+v", pc)
			}
			if len(f.Outputs) < 2 || f.Outputs[1].BuiltIn == nil || *f.Outputs[1].BuiltIn != builtInPosition ||
				f.Outputs[1].MemberIndex == nil || *f.Outputs[1].MemberIndex != 0 || f.Outputs[1].Location != nil {
				t.Errorf("missing Position block member: %+v", f.Outputs)
			}
		})
	}
}

func TestTessellationLocations(t *testing.T) {
	control := mainInterface(t, fixture(t, "control"), TessellationControl)
	evaluation := mainInterface(t, fixture(t, "evaluation"), TessellationEvaluation)
	for _, vars := range [][]Variable{control.Outputs, evaluation.Inputs} {
		if len(vars) != 2 || vars[0].Type.Kind != Array || vars[0].Patch || vars[0].Locations != 1 ||
			!vars[1].Patch || vars[1].Locations != 2 {
			t.Fatalf("per-vertex and patch array spans: %+v", vars)
		}
	}
}

func TestEntrySelection(t *testing.T) {
	m := fixture(t, "entries")
	if len(m.EntryPoints()) != 2 {
		t.Fatal("expected two entry points")
	}
	for set, model := range []ExecutionModel{Vertex, Fragment} {
		f := mainInterface(t, m, model)
		if len(f.Descriptors) != 1 || f.Descriptors[0].Set != uint32(set) || len(f.ExecutionModes) != set {
			t.Fatalf("wrong resources or modes for %d: %+v", model, f)
		}
	}
	if _, err := m.Reflect("other", Vertex); err == nil {
		t.Error("accepted wrong name")
	}
	for _, model := range []ExecutionModel{Compute, 999} {
		if _, err := m.Reflect("main", model); err == nil {
			t.Errorf("accepted model %d", model)
		}
	}
	// Simulate the pre-1.4 entry list, which cannot identify the resources.
	m.Version = 0x10300
	for j := range m.entries {
		m.entries[j].Interfaces = nil
	}
	if _, err := m.Reflect("main", Vertex); err == nil || !strings.Contains(err.Error(), "1.4") {
		t.Errorf("ambiguous resources: %v", err)
	}
}

func TestComputeSpecialization(t *testing.T) {
	for _, name := range []string{"workgroup", "localsizeid"} {
		t.Run(name, func(t *testing.T) {
			f := mainInterface(t, fixture(t, name), Compute)
			local := f.LocalSize
			if local[0].Value != 8 || local[0].SpecID == nil || *local[0].SpecID != 7 || local[1].Value != 4 || local[2].Value != 1 ||
				f.ExecutionModes[0].IDs != (name == "localsizeid") {
				t.Fatalf("workgroup dimensions: %+v", local)
			}
			d := f.Descriptors[0]
			if d.Kind != StorageBuffer || d.Count != 4 || d.Dimensions[0].SpecID == nil || *d.Dimensions[0].SpecID != 0 ||
				!d.Block.Unresolved || !d.Block.Type.Members[0].Type.Length.Unresolved {
				t.Errorf("lost specialization dependencies: %+v", d)
			}
			if len(f.SpecializationConstants) < 2 || f.SpecializationConstants[0].DefaultBits != 4 {
				t.Errorf("specialization defaults: %+v", f.SpecializationConstants)
			}
		})
	}
}

func TestConcurrentIndependentSnapshots(t *testing.T) {
	m := fixture(t, "layout")
	want := mainInterface(t, m, Vertex)
	for i := range 8 {
		t.Run(string(rune('A'+i)), func(t *testing.T) {
			t.Parallel()
			got := mainInterface(t, m, Vertex)
			if !reflect.DeepEqual(got, want) {
				t.Fatal("result changed between calls")
			}
			*got.Inputs[0].Location = 17
			*got.Descriptors[0].Block.Type.Members[0].Offset = 44
			got.EntryPoint.Interfaces[0] = 0
			got.Outputs[0].Type.Kind = Int
			if !reflect.DeepEqual(mainInterface(t, m, Vertex), want) {
				t.Fatal("snapshot aliases the module")
			}
		})
	}
}
