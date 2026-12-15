package spirv

import (
	"cmp"
	"fmt"
	"slices"
)

const (
	storageRayPayloadKHR         = 5338
	storageHitAttributeKHR       = 5339
	storageIncomingRayPayloadKHR = 5342
)

// Reflect returns an independent snapshot of the selected shader interface.
// It is safe to call concurrently. Prior to SPIR-V 1.4, OpEntryPoint lists
// only inputs and outputs. In that case a single entry receives all declared
// resources. Multiple entries require static use analysis and are rejected.
func (m *Module) Reflect(name string, model ExecutionModel) (*Interface, error) {
	if model > Compute && model != RayGeneration && model != AnyHit && model != ClosestHit && model != Miss {
		return nil, fmt.Errorf("spirv: unsupported execution model %d", model)
	}
	idx := slices.IndexFunc(m.entries, func(e EntryPoint) bool { return e.Model == model && e.Name == name })
	if idx < 0 {
		return nil, fmt.Errorf("spirv: no entry point %q for execution model %d", name, model)
	}
	if len(m.entries) > 1 && m.Version < 0x10400 {
		return nil, fmt.Errorf("spirv: multiple entry points before SPIR-V 1.4 require static resource analysis")
	}
	entry := m.entries[idx]
	entry.Interfaces = slices.Clone(entry.Interfaces)
	out := &Interface{EntryPoint: entry}
	r := newResolver(m)
	var err error
	if out.SpecializationConstants, err = r.specializations(); err != nil {
		return nil, err
	}
	if err := m.executionModes(r, out); err != nil {
		return nil, err
	}

	listed := make(map[uint32]bool, len(entry.Interfaces))
	budget := maxTypeNodes
	for _, id := range entry.Interfaces {
		listed[id] = true
	}
	for _, id := range m.variables {
		inst := m.defs[id]
		sc := inst.args[2]
		io := sc == storageClassInput || sc == storageClassOutput
		if !listed[id] && (io || m.Version >= 0x10400) {
			continue
		}
		switch sc {
		case storageClassPrivate, storageClassWorkgroup:
			continue
		case storageRayPayloadKHR, storageIncomingRayPayloadKHR, storageHitAttributeKHR:
			// Inter-stage payloads and hit attributes have no location,
			// descriptor or host binding. Only accept them in ray stages.
			if model <= Compute {
				return nil, instructionError(inst, "unexpected ray storage class %d on variable %d", sc, id)
			}
			continue
		case storageClassInput, storageClassOutput, storageClassUniform, storageClassStorageBuffer, storageClassUniformConstant, storageClassPushConstant:
		default:
			return nil, instructionError(inst, "unsupported storage class %d on variable %d", sc, id)
		}
		ptr := m.defs[inst.args[0]]
		if ptr.op != opTypePointer || ptr.args[1] != sc {
			return nil, instructionError(inst, "variable %d needs a matching pointer type (ID %d)", id, inst.args[0])
		}
		t, err := r.resolve(ptr.args[2])
		if err != nil {
			return nil, fmt.Errorf("variable %d: %w", id, err)
		}
		// Repeated references to one large interface block must not amplify a
		// small module into an unbounded number of reflected fields.
		budget -= r.types[t.ID].nodes
		if budget < 0 {
			return nil, instructionError(inst, "interface expansion limit exceeded at ID %d", id)
		}
		switch sc {
		case storageClassInput, storageClassOutput:
			if err := m.addIO(out, id, t, sc == storageClassInput); err != nil {
				return nil, err
			}
		case storageClassPushConstant:
			if !hasDecoration(m.decorations[t.ID], decorationBlock) || t.Kind != Struct {
				return nil, instructionError(inst, "push constant %d must point to a Block struct", id)
			}
			block, err := r.block(t.ID)
			if err != nil {
				return nil, err
			}
			if block.RuntimeStride != 0 {
				return nil, instructionError(inst, "runtime-sized push constant %d", id)
			}
			out.PushConstants = append(out.PushConstants, PushConstant{ID: id, Name: m.names[id], Block: block})
		default:
			d, err := m.descriptor(r, id, sc, t)
			if err != nil {
				return nil, err
			}
			out.Descriptors = append(out.Descriptors, d)
		}
	}
	slices.SortStableFunc(out.Inputs, compareVariables)
	slices.SortStableFunc(out.Outputs, compareVariables)
	slices.SortFunc(out.Descriptors, func(a, b Descriptor) int {
		return cmp.Or(cmp.Compare(a.Set, b.Set), cmp.Compare(a.Binding, b.Binding), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

func hasDecoration(d decorationSet, k uint32) bool {
	_, ok := d[k]
	return ok
}

// Copy the value so callers can modify the returned interface independently.
func decorationValue(d decorationSet, k uint32) *uint32 {
	if a := d[k]; len(a) > 0 {
		return new(a[0])
	}
	return nil
}

func (m *Module) executionModes(r *resolver, out *Interface) error {
	var sizeInst instruction
	var values []uint32
	var ids bool
	for _, i := range m.modes[out.EntryPoint.ID] {
		mode := ExecutionMode{Mode: i.args[1], Operands: slices.Clone(i.args[2:]), IDs: i.op == opExecutionModeId}
		out.ExecutionModes = append(out.ExecutionModes, mode)
		if mode.Mode == executionModeLocalSize || mode.Mode == executionModeLocalSizeId {
			if values != nil || len(mode.Operands) != 3 || mode.IDs != (mode.Mode == executionModeLocalSizeId) {
				return instructionError(i, "invalid or duplicate workgroup size")
			}
			sizeInst, values, ids = i, mode.Operands, mode.IDs
		}
	}
	if out.EntryPoint.Model != Compute {
		return nil
	}
	// A WorkgroupSize built-in overrides LocalSize and LocalSizeId. glslc
	// emits this form for shaders with specialized workgroup dimensions.
	var builtin uint32
	for id, d := range m.decorations {
		if a := d[decorationBuiltIn]; len(a) == 1 && a[0] == builtInWorkgroupSize {
			if builtin != 0 {
				return fmt.Errorf("spirv: ambiguous WorkgroupSize built-ins")
			}
			builtin = id
		}
	}
	if builtin != 0 {
		i := m.defs[builtin]
		if (i.op != opConstantComposite && i.op != opSpecConstantComposite) || len(i.args) != 5 {
			return instructionError(i, "unsupported WorkgroupSize constant %d", builtin)
		}
		t, err := r.resolve(i.args[0])
		if err != nil {
			return err
		}
		if t.Kind != Vector || t.Length.Value != 3 || t.Element.Width != 32 || (t.Element.Kind != Int && t.Element.Kind != Uint) {
			return instructionError(i, "invalid WorkgroupSize type for ID %d", builtin)
		}
		sizeInst, values, ids = i, i.args[2:], true
	}
	if values == nil {
		return fmt.Errorf("spirv: compute entry %q lacks workgroup size", out.EntryPoint.Name)
	}
	for axis, value := range values {
		if ids {
			dim, err := r.dimension(value)
			if err != nil {
				return fmt.Errorf("workgroup axis %d: %w", axis, err)
			}
			out.LocalSize[axis] = dim
		} else {
			if value == 0 {
				return instructionError(sizeInst, "zero workgroup size on axis %d", axis)
			}
			out.LocalSize[axis] = Dimension{Value: value}
		}
	}
	return nil
}
