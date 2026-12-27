// Copyright (c) 2015-present Brent Farris. MIT License.

package spirv

import (
	"encoding/binary"
	"os"
	"testing"
)

// The branch before the output reconverges at %19. Its target, the
// store and the literal can be independently varied in the negative cases.
func fragmentWords(bits uint32, prefix, writes, suffix []uint32) []byte {
	w := []uint32{
		0x07230203, 0x00010000, 0, 32, 0,
		2<<16 | 17, 1, // Shader
		3<<16 | 14, 0, 1, // Logical GLSL450
		6<<16 | 15, 4, 1, 0x6e69616d, 0, 14, // Fragment %1 "main" %14
		3<<16 | 16, 1, 7, // OriginUpperLeft
		4<<16 | 71, 14, 30, 1, // Location 1
		4<<16 | 71, 13, 1, 0, // SpecId 0
		2<<16 | 19, 2, // void
		3<<16 | 33, 3, 2, // function type
		3<<16 | 22, 4, 32, // float
		4<<16 | 23, 5, 4, 4, // vec4
		4<<16 | 32, 6, 3, 5, // pointer to vec4 Output
		4<<16 | 43, 4, 7, bits, // float constant
		2<<16 | 20, 8, // bool
		3<<16 | 41, 8, 9, // true
		4<<16 | 21, 10, 32, 0, // uint
		4<<16 | 43, 10, 11, 3, // index of W
		4<<16 | 32, 12, 3, 4, // pointer to float Output
		4<<16 | 50, 4, 13, bits, // specialization literal
		4<<16 | 59, 6, 14, 3, // out vec4
		5<<16 | 54, 2, 1, 0, 3, // function
		2<<16 | 248, 15,
	}
	w = append(w, prefix...)
	w = append(w, writes...)
	w = append(w, suffix...)
	w = append(w, 1<<16|253, 1<<16|56)
	return decoderBinary(binary.LittleEndian, w)
}

func TestFragmentOutputWMemberOffset(t *testing.T) {
	// The Studio shader assigned the position output ID 384, also a
	// byte offset in the global uniform block. Only one is an ID.
	const plain = 0x40000000
	writes := []uint32{7<<16 | 80, 5, 20, 7, 7, 7, 7, 3<<16 | 62, 24, 20}
	b := fragmentWords(plain, nil, writes, nil)
	words := make([]uint32, len(b)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(b[4*i:])
	}
	// Use a smaller ID to keep the synthetic module dense.
	for i := 5; i < len(words); i += int(words[i] >> 16) {
		switch words[i] & 0xffff {
		case opEntryPoint:
			words[i+5] = 24
		case opDecorate:
			if words[i+1] == 14 {
				words[i+1] = 24
			}
		case opVariable:
			words[i+2] = 24
		}
	}
	for _, target := range []uint32{21, 24} {
		decl := []uint32{5<<16 | opMemberDecorate, target, 0, decorationOffset, 24}
		module := append([]uint32{}, words[:27]...)
		module = append(module, decl...)
		module = append(module, words[27:35]...)
		module = append(module, 3<<16|opTypeStruct, 21, 4)
		module = append(module, words[35:]...)
		got, ok := FragmentOutputW(decoderBinary(binary.LittleEndian, module), 1)
		if ok != (target == 21) || ok && got != plain {
			t.Fatalf("target %d: %#x, %t", target, got, ok)
		}
	}
}

func TestFragmentOutputW(t *testing.T) {
	prefix := []uint32{
		3<<16 | 247, 19, 0,
		4<<16 | 250, 9, 16, 19,
		2<<16 | 248, 16,
		2<<16 | 249, 19,
		2<<16 | 248, 19,
	}
	writes := []uint32{7<<16 | 80, 5, 20, 7, 7, 7, 7, 3<<16 | 62, 14, 20}
	const plain = 0x40000000
	// The caller must be able to distinguish a literal selection flag.
	for _, bits := range []uint32{0, plain, plain | 1, plain | 0x400101} {
		b := fragmentWords(bits, prefix, writes, nil)
		if got, ok := FragmentOutputW(b, 1); !ok || got != bits {
			t.Fatalf("literal %#x: got %#x, %t", bits, got, ok)
		}
		if _, ok := FragmentOutputW(b, 0); ok {
			t.Fatal("accepted missing location")
		}
	}
	bypass := []uint32{3<<16 | 247, 21, 0, 4<<16 | 250, 9, 16, 21, 2<<16 | 248, 16}
	switchBypass := []uint32{3<<16 | 247, 21, 0, 5<<16 | 251, 11, 16, 3, 21, 2<<16 | 248, 16}
	merge := []uint32{2<<16 | 249, 21, 2<<16 | 248, 21}
	alias := []uint32{5<<16 | 65, 12, 25, 14, 11, 3<<16 | 62, 25, 13}
	for name, data := range map[string][]byte{
		"absent":         fragmentWords(plain, prefix, nil, nil),
		"bypass":         fragmentWords(plain, bypass, writes, merge),
		"switch bypass":  fragmentWords(plain, switchBypass, writes, merge),
		"repeated":       fragmentWords(plain, prefix, writes, writes[7:]),
		"alias":          fragmentWords(plain, prefix, writes, alias),
		"back edge":      fragmentWords(plain, prefix, writes, []uint32{2<<16 | 249, 19, 2<<16 | 248, 21}),
		"missing target": fragmentWords(plain, prefix, writes, []uint32{2<<16 | 249, 26, 2<<16 | 248, 21}),
		"unknown":        fragmentWords(plain, []uint32{1<<16 | 64000}, writes, nil),
		"return early":   fragmentWords(plain, []uint32{1<<16 | 253, 2<<16 | 248, 16}, writes, nil),
		"wrong type":     fragmentWords(plain, prefix, []uint32{7<<16 | 80, 5, 20, 7, 7, 7, 9, 3<<16 | 62, 14, 20}, nil),
		"specialized":    fragmentWords(plain, prefix, []uint32{7<<16 | 80, 5, 20, 7, 7, 7, 13, 3<<16 | 62, 14, 20}, nil),
		"NaN":            fragmentWords(0x7fc00000, prefix, writes, nil),
		"Inf":            fragmentWords(0x7f800000, prefix, writes, nil),
	} {
		if _, ok := FragmentOutputW(data, 1); ok {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestSurvivingFragmentOutputW(t *testing.T) {
	const occupied = 0x40000000
	writes := []uint32{7<<16 | 80, 5, 20, 7, 7, 7, 7, 3<<16 | 62, 14, 20}
	cutout := []uint32{
		5<<16 | 179, 8, 17, 11, 11, // SLessThanEqual
		3<<16 | 247, 19, 0, 4<<16 | 250, 17, 16, 19,
		2<<16 | 248, 16, 1<<16 | 252, 2<<16 | 248, 19,
	}
	for _, literal := range []uint32{occupied, occupied | 1, occupied | 0x400101} {
		shader := fragmentWords(literal, cutout, writes, nil)
		if _, ok := FragmentOutputW(shader, 1); ok {
			t.Fatal("a discard is not an unconditional output")
		}
		if got, ok := SurvivingFragmentOutputW(shader, 1); !ok || got != literal {
			t.Fatalf("surviving flags %#x became %#x, proven %t", literal, got, ok)
		}
	}
	for label, end := range map[string][]uint32{
		"early return": {1<<16 | 253},
		"invalid kill": {2<<16 | 252, 7},
		"unterminated": nil,
		"unsupported":  {1<<16 | 255},
	} {
		prefix := append([]uint32{}, cutout[:len(cutout)-3]...)
		prefix = append(prefix, end...)
		prefix = append(prefix, 2<<16|248, 19)
		if _, ok := SurvivingFragmentOutputW(fragmentWords(occupied, prefix, writes, nil), 1); ok {
			t.Errorf("accepted %s", label)
		}
	}
	for label, shader := range map[string][]byte{
		"no write":       fragmentWords(occupied, cutout, nil, nil),
		"second write":   fragmentWords(occupied, cutout, writes, []uint32{3<<16 | 62, 14, 20}),
		"alias":          fragmentWords(occupied, cutout, writes, []uint32{5<<16 | 65, 12, 22, 14, 11}),
		"undefined ID":   fragmentWords(occupied, []uint32{5<<16 | 179, 8, 17, 11, 26}, writes, nil),
		"bad comparison": fragmentWords(occupied, []uint32{4<<16 | 179, 8, 17, 11}, writes, nil),
	} {
		if _, ok := SurvivingFragmentOutputW(shader, 1); ok {
			t.Errorf("accepted %s", label)
		}
	}
}

func TestFragmentOutputWIsNan(t *testing.T) {
	// OpIsNan only tests a value. Its result cannot supply the output
	// literal, and the literal itself must still be finite.
	const plain = 0x40000000
	writes := []uint32{7<<16 | 80, 5, 20, 7, 7, 7, 7, 3<<16 | 62, 14, 20}
	check := []uint32{4<<16 | 156, 8, 16, 7}
	if bits, ok := FragmentOutputW(fragmentWords(plain, check, writes, nil), 1); !ok || bits != plain {
		t.Fatalf("NaN check lost constant flag: %#x, %t", bits, ok)
	}
	for name, body := range map[string][]uint32{
		"short":     {3<<16 | 156, 8, 16},
		"long":      {5<<16 | 156, 8, 16, 7, 7},
		"undefined": {4<<16 | 156, 8, 16, 17},
		"output":    {4<<16 | 156, 8, 16, 14},
		"redefine":  {4<<16 | 156, 8, 7, 13},
	} {
		if _, ok := FragmentOutputW(fragmentWords(plain, body, writes, nil), 1); ok {
			t.Errorf("accepted %s OpIsNan", name)
		}
	}
	if _, ok := FragmentOutputW(fragmentWords(0x7fc00000, check, writes, nil), 1); ok {
		t.Fatal("NaN check allowed a nonfinite flag")
	}
}

func TestFragmentOutputWUnsignedBounds(t *testing.T) {
	// The inlined shader checks an unsigned range after writing its flag.
	// These operations only produce data. All operands must still be IDs.
	const plain = 0x40000000
	writes := []uint32{7<<16 | 80, 5, 20, 7, 7, 7, 7, 3<<16 | 62, 14, 20}
	check := []uint32{
		5<<16 | 134, 10, 23, 11, 11, // OpUDiv for the receiver buffer bounds
		5<<16 | 172, 8, 16, 11, 23, // OpUGreaterThan
		5<<16 | 176, 8, 17, 11, 11, // OpULessThan
		5<<16 | 167, 8, 18, 16, 17, // OpLogicalAnd
		5<<16 | 174, 8, 21, 11, 11, // OpUGreaterThanEqual
		5<<16 | 178, 8, 22, 11, 11, // OpULessThanEqual
	}
	if bits, ok := FragmentOutputW(fragmentWords(plain, nil, writes, check), 1); !ok || bits != plain {
		t.Fatalf("range check lost constant flag: %#x, %t", bits, ok)
	}
	for _, op := range []uint32{134, 167, 172, 174, 176, 178} {
		for name, body := range map[string][]uint32{
			"short":     {4<<16 | op, 8, 16, 11},
			"long":      {6<<16 | op, 8, 16, 11, 11, 11},
			"undefined": {5<<16 | op, 8, 16, 11, 17},
			"output":    {5<<16 | op, 8, 16, 11, 14},
			"redefine":  {5<<16 | op, 8, 20, 11, 11},
		} {
			if _, ok := FragmentOutputW(fragmentWords(plain, nil, writes, body), 1); ok {
				t.Errorf("accepted %s for opcode %d", name, op)
			}
		}
	}
}

func TestFragmentOutputWMalformed(t *testing.T) {
	const plain = 0x40000000
	writes := []uint32{7<<16 | 80, 5, 20, 7, 7, 7, 7, 3<<16 | 62, 14, 20}
	b := fragmentWords(plain, nil, writes, nil)
	if bits, ok := FragmentOutputW(b, 1); !ok || bits != plain {
		t.Fatal("invalid control")
	}
	for i := range b {
		if _, ok := FragmentOutputW(b[:i], 1); ok {
			t.Fatalf("accepted truncation at byte %d", i)
		}
	}
	// Parse skips the function body. Substitute an invalid ID in each
	// position, including both matching IDs of the vector and its store.
	for _, bad := range []uint32{0, 32, ^uint32(0)} {
		for _, i := range []int{1, 2, 3, 4, 5, 6, 8, 9} {
			mutated := append([]uint32(nil), writes...)
			mutated[i] = bad
			if i == 2 {
				mutated[9] = bad
			}
			if _, ok := FragmentOutputW(fragmentWords(plain, nil, mutated, nil), 1); ok {
				t.Errorf("accepted ID %d in body word %d", bad, i)
			}
		}
	}
	for _, malformed := range [][]uint32{
		{1<<16 | 61},                       // missing load operands
		{1<<16 | 247},                      // missing merge operands
		{4<<16 | 61, 4, 7, 12},             // redefinition of the constant ID
		{2<<16 | 249, 32, 2<<16 | 248, 32}, // target outside ID bound
	} {
		if _, ok := FragmentOutputW(fragmentWords(plain, malformed, writes, nil), 1); ok {
			t.Errorf("accepted malformed instruction %v", malformed)
		}
	}
}

func TestFragmentOutputWNativeSelection(t *testing.T) {
	// The native PBR shader can set selection flags per instance.
	data, err := os.ReadFile("../../editor/editor_embedded_content/editor_content/renderer/spv/pbr_opaque.frag.spv")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := FragmentOutputW(data, 1); ok {
		t.Fatal("mistook a dynamic flag for a literal")
	}
}

func TestFragmentOutputWImageFetch(t *testing.T) {
	testFragmentOutputWLod(t, 95)
}

func TestFragmentOutputWImageSampleExplicitLod(t *testing.T) {
	testFragmentOutputWLod(t, 88)
}

func testFragmentOutputWLod(t *testing.T, op uint32) {
	t.Helper()
	const plain = 0x40000000
	writes := []uint32{7<<16 | 80, 5, 20, 7, 7, 7, 7, 3<<16 | 62, 14, 20}
	// Operand provenance test only. The proof assumes type-valid SPIR-V.
	fetch := []uint32{7<<16 | op, 5, 16, 11, 11, 2, 11}
	if bits, ok := FragmentOutputW(fragmentWords(plain, nil, writes, fetch), 1); !ok || bits != plain {
		t.Fatalf("fetch lost constant flag: %#x, %t", bits, ok)
	}
	for name, body := range map[string][]uint32{
		"missing level": {6<<16 | op, 5, 16, 11, 11, 2},
		"extra word":    {8<<16 | op, 5, 16, 11, 11, 2, 11, 11},
		"wrong mask":    {7<<16 | op, 5, 16, 11, 11, 1, 11},
		"undefined":     {7<<16 | op, 5, 16, 11, 11, 2, 17},
		"alias":         {7<<16 | op, 5, 16, 11, 11, 2, 14},
		"image alias":   {7<<16 | op, 5, 16, 14, 11, 2, 11},
		"redefinition":  {7<<16 | op, 5, 20, 11, 11, 2, 11},
	} {
		if _, ok := FragmentOutputW(fragmentWords(plain, nil, writes, body), 1); ok {
			t.Errorf("accepted %s", name)
		}
	}
}
