// Copyright (c) 2015-present Brent Farris. MIT License.

package spirv

import (
	"encoding/binary"
	"slices"
)

// OpaqueAlphaOne proves that the shader writes a literal 1.0 to HDR alpha.
// ReuseBindings restricts this to a single inlined, well-defined graphics
// entry point and checks output initialization across branches and loops.
// As there, assume valid SPIR-V. Only the cooked terminal store is supported.
func OpaqueAlphaOne(data []byte) bool {
	if _, ok := ReuseBindings(data, Fragment); !ok {
		if _, ok := TileBindings(data); !ok {
			return false
		}
	}
	m, err := Parse(data)
	if err != nil {
		return false
	}
	iface, err := m.Reflect("main", Fragment)
	if err != nil || len(iface.Outputs) != 3 {
		return false
	}
	var outputs [3]Variable
	for _, v := range iface.Outputs {
		t := v.Type
		if v.Location == nil || *v.Location >= 3 || v.Locations != 1 || v.Index != 0 ||
			v.Component != 0 || v.MemberIndex != nil || outputs[*v.Location].ID != 0 ||
			t == nil || t.Kind != Vector || t.Length.Value != 4 || t.Element.Kind != Float || t.Element.Width != 32 {
			return false
		}
		outputs[*v.Location] = v
	}
	out := outputs[0]
	if len(m.decorations[out.ID]) != 1 || len(m.defs[out.ID].args) != 3 {
		return false
	}
	words := make([]uint32, len(data)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(data[4*i:])
	}
	start := m.defs[iface.EntryPoint.ID].offset
	body := words[start+int(words[start]>>16):]
	// Require one return, with the sole use of this output immediately
	// before it. This also excludes component writes through access chains.
	for len(body) > 12 {
		n := int(body[0] >> 16)
		if n > len(body)-12 || body[0]&0xffff == 253 || slices.Contains(body[1:n], out.ID) {
			return false
		}
		body = body[n:]
	}
	// OpCompositeConstruct vec4(x,y,z,w), OpStore, OpReturn, OpFunctionEnd.
	if len(body) != 12 || body[0] != 7<<16|80 || body[1] != out.Type.ID ||
		body[7] != 3<<16|62 || body[8] != out.ID || body[9] != body[2] ||
		body[10] != 1<<16|253 || body[11] != 1<<16|opFunctionEnd {
		return false
	}
	w := m.defs[body[6]]
	return w.op == opConstant && len(w.args) == 3 && w.args[0] == out.Type.Element.ID && w.args[2] == 0x3f800000
}
