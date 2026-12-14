package spirv

import (
	"math"
	"strings"
	"testing"
)

// Change a single relationship in a decoded, validated fixture. These errors
// require type and decoration resolution beyond the decoder's framing checks.
func TestRejectIncompleteReflection(t *testing.T) {
	for _, tc := range []struct {
		name, shader, diagnostic string
		alter                    func(*Module, *Interface)
	}{
		{"missing binding", "layout", "Binding", func(m *Module, f *Interface) {
			delete(m.decorations[f.Descriptors[0].ID], decorationBinding)
		}},
		{"missing block decoration", "layout", "buffer type", func(m *Module, f *Interface) {
			delete(m.decorations[f.Descriptors[0].Block.Type.ID], decorationBlock)
		}},
		{"push block", "layout", "push constant", func(m *Module, f *Interface) {
			delete(m.decorations[f.PushConstants[0].Block.Type.ID], decorationBlock)
		}},
		{"unknown pointer", "layout", "pointer type", func(m *Module, f *Interface) {
			m.defs[f.Inputs[0].ID].args[0] = f.EntryPoint.ID
		}},
		{"missing location", "layout", "decorations", func(m *Module, f *Interface) {
			delete(m.decorations[f.Inputs[0].ID], decorationLocation)
		}},
		{"location overflow", "layout", "overflow", func(m *Module, f *Interface) {
			m.decorations[f.Inputs[2].ID][decorationLocation][0] = math.MaxUint32
		}},
		{"image class", "resources", "image operands", func(m *Module, f *Interface) {
			ptr := m.defs[f.Descriptors[0].ID].args[0]
			image := m.defs[ptr].args[2]
			m.defs[image].args[6] = 0
		}},
		{"missing workgroup", "localsizeid", "lacks workgroup", func(m *Module, f *Interface) {
			delete(m.modes, f.EntryPoint.ID)
		}},
		{"bad workgroup dimension", "localsizeid", "integer constant", func(m *Module, f *Interface) {
			m.modes[f.EntryPoint.ID][0].args[2] = f.EntryPoint.ID
		}},
		{"duplicate local size", "localsizeid", "duplicate", func(m *Module, f *Interface) {
			modes := m.modes[f.EntryPoint.ID]
			m.modes[f.EntryPoint.ID] = append(modes, modes[0])
		}},
		{"invalid specialization target", "workgroup", "SpecId", func(m *Module, f *Interface) {
			m.decorations[f.EntryPoint.ID] = decorationSet{decorationSpecId: {9}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := fixture(t, tc.shader)
			model := m.EntryPoints()[0].Model
			tc.alter(m, mainInterface(t, m, model))
			f, err := m.Reflect("main", model)
			if f != nil || err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
				t.Fatalf("got interface %v, error %v, want no interface and diagnostic containing %q", f, err, tc.diagnostic)
			}
		})
	}
}

func TestLocationLimits(t *testing.T) {
	scalar := &Type{Kind: Float, Width: 32}
	array := &Type{Kind: Array, Element: scalar, Length: Dimension{Value: math.MaxUint32}}
	for _, typ := range []*Type{
		{Kind: Array, Element: array, Length: Dimension{Value: 2}},
		{Kind: Struct, Members: []Member{{Type: array}, {Type: scalar}}},
		{Kind: Array, Element: scalar, Length: Dimension{Unresolved: true}},
		{Kind: SamplerType},
	} {
		if _, err := locationSpan(typ); err == nil {
			t.Errorf("accepted invalid interface shape %+v", typ)
		}
	}
}

func TestDescriptorCountOverflow(t *testing.T) {
	m := fixture(t, "entries")
	id := m.EntryPoints()[0].Interfaces[0]
	typ := &Type{Kind: SamplerType}
	for range 2 {
		typ = &Type{Kind: Array, Element: typ, Length: Dimension{Value: 65536}}
	}
	if _, err := m.descriptor(newResolver(m), id, storageClassUniformConstant, typ); err == nil || !strings.Contains(err.Error(), "overflows") {
		t.Fatalf("expected descriptor count overflow, got %v", err)
	}
}
