// Copyright (c) 2015-present Brent Farris. MIT License.

package spirv

import (
	"encoding/binary"
	"slices"
)

// FixedFragmentLength specializes direct OpArrayLength queries on a readonly
// block containing one runtime array of 32-bit words. The caller must bind
// exactly words*4 bytes for every draw using this variant. As for VisibleSurface,
// the input must be a valid cooked module. No match leaves the caller's
// ordinary pipeline in place.
func FixedFragmentLength(data []byte, binding, words uint32) []byte {
	m, err := Parse(data)
	if err != nil || binary.LittleEndian.Uint32(data) != magicNumber {
		return nil
	}
	iface, err := m.Reflect("main", Fragment)
	if err != nil {
		return nil
	}
	var id uint32
	for _, d := range iface.Descriptors {
		if d.Set != 0 || d.Binding != binding {
			continue
		}
		b := d.Block
		if id != 0 || d.Kind != StorageBuffer || !d.NonWritable || len(d.Dimensions) != 0 ||
			b == nil || b.Unresolved || b.RuntimeOffset != 0 || b.RuntimeStride != 4 ||
			b.Type == nil || len(b.Type.Members) != 1 {
			return nil
		}
		id = d.ID
	}
	if id == 0 {
		return nil
	}
	// Reuse an existing literal of the exact result type. Keep offsets
	// and result IDs stable with OpCopyObject followed by a single OpNop.
	const arrayLength, copyObject = 68, 83
	var result []byte
	order := binary.LittleEndian
	for i := 20; i < len(data); {
		at := i
		header := order.Uint32(data[i:])
		i += 4 * int(header>>16) // Parse already checked instruction framing.
		if header != 5<<16|arrayLength || order.Uint32(data[at+12:]) != id || order.Uint32(data[at+16:]) != 0 {
			continue
		}
		typ := order.Uint32(data[at+4:])
		var literal uint32
		for key, def := range m.defs {
			if def.op == opConstant && len(def.args) == 3 && def.args[0] == typ && def.args[2] == words &&
				(literal == 0 || key < literal) {
				literal = key
			}
		}
		if literal == 0 {
			return nil
		}
		if result == nil {
			result = slices.Clone(data)
		}
		order.PutUint32(result[at:], 4<<16|copyObject)
		order.PutUint32(result[at+12:], literal)
		order.PutUint32(result[at+16:], 1<<16)
	}
	return result
}
