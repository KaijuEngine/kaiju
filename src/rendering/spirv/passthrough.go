package spirv

import "encoding/binary"

// TrianglePassthrough makes a geometry stage for a material vertex module.
// Emit the original three vertices in order, including the provoking vertex.
// Cooked materials have different interfaces and run without a shader compiler.
// Only position and ordinary scalar/vector varyings are supported. Return nil
// for unsupported layouts or if the device cannot carry the entire interface.
func (m *Module) TrianglePassthrough(maxComponents uint32) []byte {
	vertex, err := m.Reflect("main", Vertex)
	if err != nil {
		return nil
	}
	const (
		opLoad         = 61
		opStore        = 62
		opAccessChain  = 65
		opEmitVertex   = 218
		opEndPrimitive = 219
		opLabel        = 248
		opReturn       = 253
	)
	var header, decorations, types, body instructions
	var bound uint32
	id := func() uint32 { bound++; return bound }
	main, void, signature, uintType := id(), id(), id(), id()
	types.emit(opTypeVoid, void)
	types.emit(opTypeFunction, signature, void)
	types.emit(opTypeInt, uintType, 32, 0)
	var indices [4]uint32
	for i := range indices {
		indices[i] = id()
		types.emit(opConstant, uintType, indices[i], uint32(i))
	}

	// SPIR-V requires unique scalar and vector type declarations. Share the
	// corresponding input array and pointer types between matching locations.
	type channel struct{ value, elementPtr, inputPtr, outputPtr uint32 }
	type varying struct {
		channel
		input, output uint32
	}
	scalars := map[TypeKind]uint32{Uint: uintType}
	channels := make(map[uint32]channel)
	var fields []varying
	entry := []uint32{executionModelGeometry, main, 0x6e69616d, 0} // "main"
	position, flat := false, false
	for _, v := range vertex.Outputs {
		if v.BuiltIn != nil {
			switch *v.BuiltIn {
			case builtInPosition:
				position = true
			case builtInPointSize, builtInClipDistance, builtInCullDistance:
				// Unused members of gl_PerVertex in Studio triangle shaders.
				continue
			default:
				return nil
			}
		} else if v.MemberIndex != nil || v.Component != 0 || v.Index != 0 || v.Patch ||
			v.NoPerspective || v.Centroid || v.Sample || *v.Location >= maxComponents/4 {
			return nil
		}
		t, n := v.Type, uint32(1)
		if t.Kind == Vector {
			t, n = t.Element, t.Length.Value
		}
		if t.Width != 32 || (t.Kind != Float && t.Kind != Int && t.Kind != Uint) {
			return nil
		}
		c, ok := channels[v.Type.ID]
		if !ok {
			base := scalars[t.Kind]
			if base == 0 {
				base = id()
				scalars[t.Kind] = base
				if t.Kind == Float {
					types.emit(opTypeFloat, base, 32)
				} else {
					types.emit(opTypeInt, base, 32, 1)
				}
			}
			c.value = base
			if n > 1 {
				c.value = id()
				types.emit(opTypeVector, c.value, base, n)
			}
			array := id()
			types.emit(opTypeArray, array, c.value, indices[3])
			c.elementPtr, c.inputPtr, c.outputPtr = id(), id(), id()
			types.emit(opTypePointer, c.elementPtr, storageClassInput, c.value)
			types.emit(opTypePointer, c.inputPtr, storageClassInput, array)
			types.emit(opTypePointer, c.outputPtr, storageClassOutput, c.value)
			channels[v.Type.ID] = c
		}
		in, out := id(), id()
		types.emit(opVariable, c.inputPtr, in, storageClassInput)
		types.emit(opVariable, c.outputPtr, out, storageClassOutput)
		for _, variable := range []uint32{in, out} {
			if v.BuiltIn != nil {
				decorations.emit(opDecorate, variable, decorationBuiltIn, builtInPosition)
			} else {
				decorations.emit(opDecorate, variable, decorationLocation, *v.Location)
				if v.Flat {
					flat = true
					decorations.emit(opDecorate, variable, decorationFlat)
				}
			}
		}
		entry = append(entry, in, out)
		fields = append(fields, varying{c, in, out})
	}
	if !position || !flat {
		return nil
	}
	header.emit(opCapability, 2)     // Geometry
	header.emit(opMemoryModel, 0, 1) // Logical, GLSL450
	header.emit(opEntryPoint, entry...)
	header.emit(opExecutionMode, main, executionModeTriangles)
	header.emit(opExecutionMode, main, executionModeInvocations, 1)
	header.emit(opExecutionMode, main, executionModeOutputTriangleStrip)
	header.emit(opExecutionMode, main, executionModeOutputVertices, 3)
	body.emit(opFunction, void, main, 0, signature)
	body.emit(opLabel, id())
	for _, index := range indices[:3] {
		for _, f := range fields {
			ptr, value := id(), id()
			body.emit(opAccessChain, f.elementPtr, ptr, f.input, index)
			body.emit(opLoad, f.value, value, ptr)
			body.emit(opStore, f.output, value)
		}
		body.emit(opEmitVertex)
	}
	body.emit(opEndPrimitive)
	body.emit(opReturn)
	body.emit(opFunctionEnd)
	var code []byte
	for _, section := range []instructions{{magicNumber, 0x10000, 0, bound + 1, 0}, header, decorations, types, body} {
		for _, word := range section {
			code = binary.LittleEndian.AppendUint32(code, word)
		}
	}
	return code
}

type instructions []uint32

func (s *instructions) emit(op uint32, operands ...uint32) {
	*s = append(*s, uint32(len(operands)+1)<<16|op)
	*s = append(*s, operands...)
}
