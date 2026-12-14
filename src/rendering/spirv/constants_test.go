package spirv

import "testing"

func TestSpecializationConstants(t *testing.T) {
	m := layoutModule()
	m.defs[5] = instruction{op: opSpecConstant, args: []uint32{4, 5, 2}}
	m.names[5] = "COUNT"
	m.decorations[5] = decorationSet{decorationSpecId: {0}}
	m.defs[11] = instruction{op: opTypeFloat, args: []uint32{11, 64}}
	m.defs[12] = instruction{op: opSpecConstant, args: []uint32{11, 12, 0x12345678, 0x7ff00000}}
	m.decorations[12] = decorationSet{decorationSpecId: {7}}
	m.defs[13] = instruction{op: opTypeInt, args: []uint32{13, 16, 1}}
	m.defs[14] = instruction{op: opSpecConstant, args: []uint32{13, 14, 0xfffffffd}}
	m.decorations[14] = decorationSet{decorationSpecId: {4}}
	m.defs[15] = instruction{op: opTypeBool, args: []uint32{15}}
	m.defs[16] = instruction{op: opSpecConstantTrue, args: []uint32{15, 16}}
	m.decorations[16] = decorationSet{decorationSpecId: {2}}
	m.defs[17] = instruction{op: opSpecConstantFalse, args: []uint32{15, 17}}
	m.decorations[17] = decorationSet{decorationSpecId: {1}}
	r := newResolver(m)
	constants, err := r.specializations()
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		spec uint32
		kind TypeKind
		bits uint64
	}{
		{0, Uint, 2}, {1, Bool, 0}, {2, Bool, 1}, {4, Int, 0xfffd}, {7, Float, 0x7ff0000012345678},
	}
	if len(constants) != len(want) || constants[0].Name != "COUNT" {
		t.Fatalf("specializations: %+v", constants)
	}
	for n, c := range constants {
		if c.SpecID != want[n].spec || c.Type.Kind != want[n].kind || c.DefaultBits != want[n].bits {
			t.Errorf("specialization %d: %+v", n, c)
		}
	}
	b, err := r.block(10)
	if err != nil || b.Unresolved {
		t.Fatalf("default layout: %+v, %v", b, err)
	}
	d := b.Type.Members[0].Type.Length
	if d.ID != 5 || d.SpecID == nil || *d.SpecID != 0 || d.Value != 2 || d.Unresolved {
		t.Fatalf("dimension: %+v", d)
	}
	*d.SpecID = 1
	if m.decorations[5][decorationSpecId][0] != 0 {
		t.Fatal("SpecID aliases module data")
	}
}

func TestUnresolvedArrayLength(t *testing.T) {
	m := layoutModule()
	m.defs[11] = instruction{op: opSpecConstantOp, args: []uint32{4, 11, 128, 5, 5}} // IAdd
	m.defs[6].args[2] = 11
	m.defs[10] = instruction{op: opTypeStruct, args: []uint32{10, 6}}
	b, err := newResolver(m).block(10)
	if err != nil || !b.Unresolved || b.End != 40 {
		t.Fatalf("block = %+v, %v", b, err)
	}
	if d := b.Type.Members[0].Type.Length; d != (Dimension{ID: 11, Unresolved: true}) {
		t.Fatalf("dimension = %+v", d)
	}
}

func TestInvalidDimensions(t *testing.T) {
	for _, tc := range []struct {
		name          string
		typ, constant instruction
	}{
		{"negative", instruction{op: opTypeInt, args: []uint32{4, 32, 1}}, instruction{op: opConstant, args: []uint32{4, 5, 0xffffffff}}},
		{"zero", instruction{op: opTypeInt, args: []uint32{4, 32, 0}}, instruction{op: opConstant, args: []uint32{4, 5, 0}}},
		{"too large", instruction{op: opTypeInt, args: []uint32{4, 64, 0}}, instruction{op: opConstant, args: []uint32{4, 5, 1, 1}}},
		{"short literal", instruction{op: opTypeInt, args: []uint32{4, 64, 0}}, instruction{op: opConstant, args: []uint32{4, 5, 1}}},
		{"float", instruction{op: opTypeFloat, args: []uint32{4, 32}}, instruction{op: opConstant, args: []uint32{4, 5, 1}}},
		{"recursive", instruction{op: opTypeArray, args: []uint32{4, 1, 5}}, instruction{op: opConstant, args: []uint32{4, 5, 1}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := layoutModule()
			m.defs[4], m.defs[5] = tc.typ, tc.constant
			if _, err := newResolver(m).dimension(5); err == nil {
				t.Fatal("invalid dimension accepted")
			}
		})
	}
}
