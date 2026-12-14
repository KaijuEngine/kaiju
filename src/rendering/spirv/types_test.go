package spirv

import "testing"

// The same matrix ID is shared by both major orders, including beneath
// two array dimensions. Member decorations determine the occupied range.
func layoutModule() *Module {
	return &Module{
		defs: map[uint32]instruction{
			1:  {op: opTypeFloat, args: []uint32{1, 32}},
			2:  {op: opTypeVector, args: []uint32{2, 1, 3}},
			3:  {op: opTypeMatrix, args: []uint32{3, 2, 2}},
			4:  {op: opTypeInt, args: []uint32{4, 32, 0}},
			5:  {op: opConstant, args: []uint32{4, 5, 2}},
			6:  {op: opTypeArray, args: []uint32{6, 3, 5}},
			7:  {op: opTypeArray, args: []uint32{7, 6, 5}},
			8:  {op: opTypeStruct, args: []uint32{8, 2, 1, 3}},
			9:  {op: opTypeRuntimeArray, args: []uint32{9, 8}},
			10: {op: opTypeStruct, args: []uint32{10, 7, 8, 9}},
		},
		names:       map[uint32]string{8: "Point", 10: "Block"},
		memberNames: map[memberKey]string{{10, 0}: "transforms", {8, 0}: "position"},
		decorations: map[uint32]decorationSet{
			6:  {decorationArrayStride: {48}},
			7:  {decorationArrayStride: {96}},
			9:  {decorationArrayStride: {48}},
			10: {decorationBlock: nil},
		},
		memberDecorations: map[memberKey]decorationSet{
			{8, 0}:  {decorationOffset: {0}},
			{8, 1}:  {decorationOffset: {12}},
			{8, 2}:  {decorationOffset: {16}, decorationColMajor: nil, decorationMatrixStride: {16}},
			{10, 0}: {decorationOffset: {0}, decorationRowMajor: nil, decorationMatrixStride: {16}},
			{10, 1}: {decorationOffset: {192}},
			{10, 2}: {decorationOffset: {240}},
		},
	}
}

func TestBlockLayout(t *testing.T) {
	m := layoutModule()
	r := newResolver(m)
	b, err := r.block(10)
	if err != nil {
		t.Fatal(err)
	}
	if b.Start != 0 || b.End != 240 || b.RuntimeOffset != 240 || b.RuntimeStride != 48 || b.Unresolved {
		t.Fatalf("block range = %+v", b)
	}
	transforms, point, tail := b.Type.Members[0], b.Type.Members[1], b.Type.Members[2]
	if transforms.Name != "transforms" || !transforms.RowMajor || transforms.MatrixStride != 16 || transforms.Type.ArrayStride != 96 || transforms.Type.Element.ArrayStride != 48 {
		t.Fatalf("matrix array = %+v", transforms)
	}
	if !tail.Type.Length.Runtime || tail.Type.Element != point.Type || point.Type.Name != "Point" || point.Type.Members[0].Name != "position" {
		t.Fatalf("runtime array element = %+v", tail.Type)
	}
	// A column-major mat2x3 at byte 16 ends at 16+16+12, before
	// the next point's byte 48. Its vec3 and float share the first 16.
	sub, err := r.block(8)
	if err != nil || sub.End != 44 || *point.Type.Members[1].Offset != 12 {
		t.Fatalf("nested layout = %+v, %v", sub, err)
	}
	// A row-major mat2x3 takes 3 rows of 2 floats. The fourth matrix
	// in the two-dimensional array starts at 96+48 and occupies 40 bytes.
	m.defs[10] = instruction{op: opTypeStruct, args: []uint32{10, 7}}
	arr, err := newResolver(m).block(10)
	if err != nil || arr.End != 184 {
		t.Fatalf("matrix array range = %+v, %v", arr, err)
	}

	// Public offsets belong to the reflection snapshot, not the module.
	*transforms.Offset = 999
	if m.memberDecorations[memberKey{10, 0}][decorationOffset][0] != 0 {
		t.Fatal("offset aliases module data")
	}
}

func TestBlockNonMonotonicOffsets(t *testing.T) {
	m := layoutModule()
	m.defs[10] = instruction{op: opTypeStruct, args: []uint32{10, 2, 1}}
	m.memberDecorations[memberKey{10, 0}] = decorationSet{decorationOffset: {48}}
	m.memberDecorations[memberKey{10, 1}] = decorationSet{decorationOffset: {16}}
	b, err := newResolver(m).block(10)
	if err != nil || b.Start != 16 || b.End != 60 {
		t.Fatalf("range = %+v, %v", b, err)
	}
}

func TestInvalidBlockLayout(t *testing.T) {
	for _, tc := range []struct {
		name  string
		alter func(*Module)
	}{
		{"missing offset", func(m *Module) { delete(m.memberDecorations, memberKey{8, 1}) }},
		{"missing stride", func(m *Module) { delete(m.decorations, 6) }},
		{"small array stride", func(m *Module) { m.decorations[6][decorationArrayStride][0] = 32 }},
		{"zero array stride", func(m *Module) { m.decorations[7][decorationArrayStride][0] = 0 }},
		{"missing major order", func(m *Module) { delete(m.memberDecorations[memberKey{8, 2}], decorationColMajor) }},
		{"two major orders", func(m *Module) { m.memberDecorations[memberKey{8, 2}][decorationRowMajor] = nil }},
		{"missing matrix stride", func(m *Module) { delete(m.memberDecorations[memberKey{8, 2}], decorationMatrixStride) }},
		{"small matrix stride", func(m *Module) { m.memberDecorations[memberKey{10, 0}][decorationMatrixStride][0] = 4 }},
		{"runtime first", func(m *Module) { m.defs[10].args[1] = 9 }},
		{"runtime overlap", func(m *Module) { m.memberDecorations[memberKey{10, 2}][decorationOffset][0] = 224 }},
		{"nested runtime", func(m *Module) { m.defs[8].args[2] = 9; m.defs[9].args[1] = 1 }},
		{"boolean size", func(m *Module) {
			m.defs[4] = instruction{op: opTypeBool, args: []uint32{4}}
			m.defs[10] = instruction{op: opTypeStruct, args: []uint32{10, 4}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := layoutModule()
			tc.alter(m)
			if _, err := newResolver(m).block(10); err == nil {
				t.Fatal("accepted invalid block")
			}
		})
	}
}

func TestTypeLimits(t *testing.T) {
	m := layoutModule()
	m.defs[8].args[1] = 10
	if _, err := newResolver(m).resolve(10); err == nil {
		t.Fatal("cycle accepted")
	}
	// Two references per node force exponential expansion unless bounded.
	for id := uint32(11); id <= 27; id++ {
		child := id - 1
		if id == 11 {
			child = 1
		}
		m.defs[id] = instruction{op: opTypeStruct, args: []uint32{id, child, child}}
	}
	if _, err := newResolver(m).resolve(27); err == nil {
		t.Fatal("unbounded expansion")
	}
	for id := uint32(11); id <= 11+maxTypeDepth; id++ {
		child := id - 1
		if id == 11 {
			child = 1
		}
		m.defs[id] = instruction{op: opTypeArray, args: []uint32{id, child, 5}}
	}
	if _, err := newResolver(m).resolve(11 + maxTypeDepth); err == nil {
		t.Fatal("unbounded recursion")
	}
	r := newResolver(m)
	for id := uint32(11); id < 10+maxTypeDepth; id++ {
		if _, err := r.resolve(id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.resolve(10 + maxTypeDepth); err == nil {
		t.Fatal("depth limit bypassed via cached types")
	}
}

func TestBlockOverflow(t *testing.T) {
	m := layoutModule()
	// A single huge array fits in uint64. Several enclosing struct
	// offsets would wrap its end unless the addition is checked.
	m.defs[5].args[2] = ^uint32(0)
	m.defs[6].args[1] = 1
	m.decorations[6][decorationArrayStride][0] = ^uint32(0)
	m.defs[10] = instruction{op: opTypeStruct, args: []uint32{10, 6}}
	for id := uint32(11); id <= 14; id++ {
		m.defs[id] = instruction{op: opTypeStruct, args: []uint32{id, id - 1}}
		m.memberDecorations[memberKey{id, 0}] = decorationSet{decorationOffset: {^uint32(0)}}
	}
	r := newResolver(m)
	b, err := r.block(10)
	if err != nil || b.End != uint64(0xfffffffe)*0xffffffff+4 {
		t.Fatalf("large array = %+v, %v", b, err)
	}
	if _, err := r.block(14); err == nil {
		t.Fatal("overflow accepted")
	}
}
