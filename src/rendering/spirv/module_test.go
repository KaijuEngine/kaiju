package spirv

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"
)

// Keep an independent binary example here. Numeric opcodes exercise the
// generated tables as well as the byte decoder.
func decoderWords() []uint32 {
	return []uint32{
		0x07230203, 0x00010300, 0x000d0008, 12, 0,
		2<<16 | 17, 1, // OpCapability Shader
		3<<16 | 14, 0, 1, // OpMemoryModel Logical GLSL450
		6<<16 | 15, 0, 1, 0x6e69616d, 0, 6, // OpEntryPoint Vertex %1 "main" %6
		3<<16 | 5, 6, 0x000078, // OpName %6 "x"
		4<<16 | 6, 7, 0, 0x00a9c3, // OpMemberName %7 0 "é"
		4<<16 | 71, 6, 30, 3, // OpDecorate %6 Location 3
		5<<16 | 72, 7, 0, 35, 16, // OpMemberDecorate %7 0 Offset 16
		2<<16 | 19, 2, // %2 = OpTypeVoid
		3<<16 | 33, 3, 2, // %3 = OpTypeFunction %2
		3<<16 | 22, 4, 32, // %4 = OpTypeFloat 32
		4<<16 | 32, 5, 1, 4, // %5 = OpTypePointer Input %4
		4<<16 | 59, 5, 6, 1, // %6 = OpVariable %5 Input
		3<<16 | 30, 7, 4, // %7 = OpTypeStruct %4
		4<<16 | 32, 8, 7, 4, // %8 = OpTypePointer Function %4
		5<<16 | 54, 2, 1, 0, 3, // %1 = OpFunction %2 None %3
		2<<16 | 248, 9, // %9 = OpLabel
		4<<16 | 59, 8, 10, 7, // %10 = OpVariable %8 Function
		1<<16 | 253, // OpReturn
		1<<16 | 56,  // OpFunctionEnd
	}
}

func decoderBinary(order binary.ByteOrder, words []uint32) []byte {
	b := make([]byte, 4*len(words))
	for n, w := range words {
		order.PutUint32(b[n*4:], w)
	}
	return b
}

func TestDecoderOwnershipAndByteOrder(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		data := decoderBinary(order, decoderWords())
		m, err := Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		clear(data)
		if m.Version != 0x10300 || m.Generator != 0xd0008 || m.Bound != 12 {
			t.Errorf("incorrect header %#v", m)
		}
		if !slices.Equal(m.variables, []uint32{6}) || m.defs[10].op != 0 {
			t.Errorf("unexpected global declarations %v", m.variables)
		}
		key := memberKey{7, 0}
		if m.names[6] != "x" || m.memberNames[key] != "é" || !slices.Equal(m.decorations[6][decorationLocation], []uint32{3}) || !slices.Equal(m.memberDecorations[key][decorationOffset], []uint32{16}) {
			t.Fatalf("incorrect annotations %#v", m)
		}
		entries := m.EntryPoints()
		if len(entries) != 1 || entries[0].ID != 1 || entries[0].Name != "main" || entries[0].Model != Vertex || !slices.Equal(entries[0].Interfaces, []uint32{6}) {
			t.Fatalf("entries: %#v", entries)
		}
		entries[0].Name = "other"
		entries[0].Interfaces[0] = 0
		if e := m.EntryPoints()[0]; e.Name != "main" || e.Interfaces[0] != 6 {
			t.Fatal("returned entries alias module state")
		}
	}
}

func TestDecoderTruncated(t *testing.T) {
	data := decoderBinary(binary.LittleEndian, decoderWords())
	for size := range len(data) {
		if _, err := Parse(data[:size]); err == nil {
			t.Fatalf("accepted truncated module of %d bytes", size)
		}
	}
}

func TestDecoderInvalidHeader(t *testing.T) {
	for _, c := range []struct {
		field int
		word  uint32
	}{
		{0, 0}, {1, 0}, {1, 0x10001}, {1, 0x10700}, {3, 0}, {3, 0xffffffff}, {4, 1},
	} {
		w := decoderWords()
		w[c.field] = c.word
		if _, err := Parse(decoderBinary(binary.LittleEndian, w)); err == nil {
			t.Errorf("accepted header %x", w[:5])
		}
	}
}

func TestDecoderMalformedInstruction(t *testing.T) {
	for _, c := range []struct {
		name  string
		extra []uint32
		want  string
	}{
		{"zero count", []uint32{0}, "word count"},
		{"truncated", []uint32{65535<<16 | opNop}, "word count"},
		{"short instruction", []uint32{2<<16 | opTypePointer, 11}, "operand count"},
		{"missing acceleration structure ID", []uint32{1<<16 | opTypeAccelerationStructureKHR}, "operand count"},
		{"invalid acceleration structure ID", []uint32{2<<16 | opTypeAccelerationStructureKHR, 0}, "ID 0"},
		{"long instruction", []uint32{2<<16 | opNop, 0}, "operand count"},
		{"ID zero", []uint32{2<<16 | opTypeBool, 0}, "ID 0"},
		{"ID bound", []uint32{2<<16 | opTypeBool, 12}, "ID 12"},
		{"reused ID", []uint32{2<<16 | opTypeBool, 6}, "already defined"},
		{"invalid variadic ID", []uint32{3<<16 | opTypeStruct, 11, 12}, "ID 12"},
		{"name encoding", []uint32{3<<16 | opName, 6, 0xff}, "literal string"},
		{"name padding", []uint32{3<<16 | opName, 6, 0x100}, "literal string"},
		{"name trailing data", []uint32{4<<16 | opName, 6, 0, 0}, "after name"},
		{"bad debug string", []uint32{3<<16 | opString, 11, 0x01010101}, "unterminated"},
		{"bad source string", []uint32{5<<16 | opSource, 2, 460, 11, 0xff}, "literal string"},
		{"bad extension", []uint32{2<<16 | opExtension, 0xff}, "literal string"},
		{"bad linkage", []uint32{4<<16 | opDecorate, 1, decorationLinkageAttributes, 0}, "linkage"},
		{"bad decoration ID", []uint32{4<<16 | opDecorateId, 6, decorationAlignmentId, 12}, "decoration ID"},
		{"untyped variable", []uint32{4<<16 | opUntypedVariableKHR, 5, 11, 1}, "unsupported interface"},
		{"missing NUL", []uint32{4<<16 | opEntryPoint, 0, 1, 0x6e69616d}, "unterminated"},
		{"wrong function", []uint32{4<<16 | opEntryPoint, 0, 6, 0x78}, "entry ID"},
		{"bad target", []uint32{5<<16 | opEntryPoint, 0, 1, 0x78, 10}, "global variable"},
		{"duplicate entry", []uint32{5<<16 | opEntryPoint, 0, 1, 0x6e69616d, 0}, "duplicate entry"},
		{"wrong member", []uint32{4<<16 | opMemberName, 7, 1, 0}, "member 1"},
		{"unknown struct", []uint32{5<<16 | opMemberDecorate, 11, 0, decorationOffset, 0}, "member 0"},
		{"missing offset", []uint32{4<<16 | opMemberDecorate, 7, 0, decorationOffset}, "operand count"},
		{"missing stride", []uint32{3<<16 | opDecorate, 7, decorationArrayStride}, "operand count"},
		{"extra operand", []uint32{4<<16 | opDecorate, 7, decorationBlock, 2}, "operand count"},
		{"conflicting location", []uint32{4<<16 | opDecorate, 6, decorationLocation, 1}, "conflicting decoration"},
		{"short mode", []uint32{4<<16 | opExecutionMode, 1, executionModeLocalSize, 3}, "operand count"},
		{"mode on variable", []uint32{3<<16 | opExecutionMode, 6, executionModeOriginUpperLeft}, "mode target"},
		{"invalid mode ID", []uint32{6<<16 | opExecutionModeId, 1, executionModeLocalSizeId, 1, 2, 0}, "mode ID"},
		{"group", []uint32{2<<16 | opDecorationGroup, 11}, "unsupported"},
		{"local variable", []uint32{4<<16 | opVariable, 8, 11, storageClassFunction}, "outside function"},
		{"function end", []uint32{1<<16 | opFunctionEnd}, "unexpected function"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse(decoderBinary(binary.LittleEndian, append(decoderWords(), c.extra...)))
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "word ") {
				t.Fatalf("got %v, want word offset and %q", err, c.want)
			}
		})
	}
}

func TestDecoderInterfaceVersion(t *testing.T) {
	for _, c := range []struct {
		version, storage uint32
		repeat, valid    bool
	}{
		{0x10300, storageClassInput, true, true},
		{0x10400, storageClassInput, true, false},
		{0x10300, storageClassUniform, false, false},
		{0x10400, storageClassUniform, false, true},
	} {
		w := decoderWords()
		w[1] = c.version
		w = append(w, 4<<16|opVariable, 5, 11, c.storage)
		w = append(w, 5<<16|opEntryPoint, 4, 1, 0x78, 11)
		if c.repeat {
			w[len(w)-5] += 1 << 16
			w = append(w, 11)
		}
		_, err := Parse(decoderBinary(binary.LittleEndian, w))
		if (err == nil) != c.valid {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

func TestDecoderUnknownInstruction(t *testing.T) {
	w := decoderWords()
	w = slices.Insert(w, 5, 3<<16|65535, 0, 0xffffffff)
	if _, err := Parse(decoderBinary(binary.LittleEndian, w)); err != nil {
		t.Fatal(err)
	}
}
