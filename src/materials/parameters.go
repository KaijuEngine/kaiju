package materials

import (
	"encoding/binary"
	"math"

	"kaijuengine.com/matrix"
)

// Both backends align each field and each matrix column to a 16-byte slot.
func uniformSize(t Type) int {
	switch numericWidth(t) {
	case 0:
		return 0
	case 9:
		return 48
	case 16:
		return 64
	default:
		return 16
	}
}

// Pack creates the group 0 uniform block at r.UniformBinding. Overrides
// are keyed by reflected parameter ID. Missing defaults and padding are zero.
// Matrices use contiguous column-major input with no caller-provided padding.
// Resources and parameters eliminated by the compiler cannot be overridden.
func (r Reflection) Pack(overrides map[string][]matrix.Float) ([]byte, error) {
	// Validate the reflected layout before allocating or taking byte slices.
	fields := make(map[string]bool, len(r.Fields))
	size := 0
	for _, f := range r.Fields {
		if f.Name == "" || fields[f.Name] || f.Offset != size || f.Size <= 0 || f.Size != uniformSize(f.Type) {
			return nil, problem("parameters/"+f.Name, "invalid reflected uniform field")
		}
		fields[f.Name] = true
		size += f.Size
	}
	if size != r.UniformSize {
		return nil, problem("parameters", "uniform block size %d does not match layout size %d", r.UniformSize, size)
	}
	// Keep errors deterministic even for multiple invalid overrides.
	var unknown string
	found := false
	for id := range overrides {
		if !fields[id] && (!found || id < unknown) {
			unknown, found = id, true
		}
	}
	if found {
		return nil, problem("parameters/"+unknown, "unknown uniform")
	}
	block := make([]byte, size)
	for _, f := range r.Fields {
		values, ok := overrides[f.Name]
		if !ok {
			values = f.Default
			if len(values) == 0 {
				continue
			}
		}
		if err := checkValue("parameters/"+f.Name, f.Type, values); err != nil {
			return nil, err
		}
		for i, v := range values {
			offset := f.Offset + i*4
			bits := math.Float32bits(float32(v))
			switch f.Type {
			case Bool, Int:
				bits = uint32(int32(v))
			case Mat3:
				offset += (i / 3) * 4 // one padding word per column
			}
			binary.LittleEndian.PutUint32(block[offset:], bits)
		}
	}
	return block, nil
}
