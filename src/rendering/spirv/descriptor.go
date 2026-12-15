package spirv

import "math"

func (m *Module) descriptor(r *resolver, id, sc uint32, t *Type) (Descriptor, error) {
	inst := m.defs[id]
	dec := m.decorations[id]
	set, binding := decorationValue(dec, decorationDescriptorSet), decorationValue(dec, decorationBinding)
	if set == nil || binding == nil {
		return Descriptor{}, instructionError(inst, "resource %d requires DescriptorSet and Binding", id)
	}
	d := Descriptor{
		ID: id, Name: m.names[id], Set: *set, Binding: *binding, Count: 1,
		NonReadable: hasDecoration(dec, decorationNonReadable), NonWritable: hasDecoration(dec, decorationNonWritable),
		InputAttachmentIndex: decorationValue(dec, decorationInputAttachmentIndex),
	}
	for t.Kind == Array {
		dim := t.Length
		d.Dimensions = append(d.Dimensions, dim)
		if dim.Runtime || dim.Unresolved {
			d.Count = 0
		} else if uint64(d.Count)*uint64(dim.Value) > math.MaxUint32 {
			return d, instructionError(inst, "descriptor count overflows for ID %d", id)
		} else {
			d.Count *= dim.Value
		}
		t = t.Element
	}
	if sc == storageClassUniformConstant {
		if t.Kind == AccelerationStructureType {
			d.Kind = AccelerationStructure
			return d, nil
		}
		if t.Kind == SamplerType {
			d.Kind = Sampler
			return d, nil
		}
		var err error
		d.Kind, d.Image, err = m.image(r, t)
		if err != nil {
			return d, err
		}
		if d.Kind == InputAttachment && d.InputAttachmentIndex == nil {
			return d, instructionError(inst, "input attachment %d has no InputAttachmentIndex", id)
		}
		return d, nil
	}
	dec = m.decorations[t.ID]
	block, legacy := hasDecoration(dec, decorationBlock), hasDecoration(dec, decorationBufferBlock)
	if t.Kind != Struct || block == legacy || (legacy && sc != storageClassUniform) {
		return d, instructionError(inst, "invalid buffer type %d for variable %d", t.ID, id)
	}
	d.Kind = UniformBuffer
	if sc == storageClassStorageBuffer || legacy {
		d.Kind = StorageBuffer
	}
	var err error
	d.Block, err = r.block(t.ID)
	if err != nil {
		return d, err
	}
	// Members can have different access restrictions. Only promote a flag
	// to the whole descriptor when it applies to every member.
	allReadOnly, allWriteOnly := len(t.Members) > 0, len(t.Members) > 0
	for _, field := range t.Members {
		allReadOnly = allReadOnly && field.NonWritable
		allWriteOnly = allWriteOnly && field.NonReadable
	}
	d.NonWritable = d.NonWritable || allReadOnly
	d.NonReadable = d.NonReadable || allWriteOnly
	return d, nil
}

func (m *Module) image(r *resolver, t *Type) (DescriptorKind, *Image, error) {
	i := m.defs[t.ID]
	combined := i.op == opTypeSampledImage
	if combined {
		i = m.defs[i.args[1]]
	}
	if i.op != opTypeImage {
		return "", nil, instructionError(m.defs[t.ID], "expected image or sampler for type %d", t.ID)
	}
	a := i.args
	dims := [...]string{dim1D: "1D", dim2D: "2D", dim3D: "3D", dimCube: "Cube", dimRect: "Rect", dimBuffer: "Buffer", dimSubpassData: "SubpassData"}
	if a[2] >= uint32(len(dims)) || a[3] > 2 || a[4] > 1 || a[5] > 1 || (a[6] != 1 && a[6] != 2) || (combined && a[6] != 1) {
		return "", nil, instructionError(i, "unsupported image operands for type %d", a[0])
	}
	scalar, err := r.resolve(a[1])
	if err != nil {
		return "", nil, err
	}
	if scalar.Kind != Float && scalar.Kind != Int && scalar.Kind != Uint {
		return "", nil, instructionError(i, "invalid image scalar type %d", a[1])
	}
	img := &Image{Dim: dims[a[2]], Scalar: scalar, Depth: a[3], Arrayed: a[4] != 0, Multisampled: a[5] != 0, Sampled: a[6], Format: a[7]}
	switch a[2] {
	case dimSubpassData:
		if img.Sampled != 2 {
			return "", nil, instructionError(i, "invalid subpass image %d", a[0])
		}
		return InputAttachment, img, nil
	case dimBuffer:
		if img.Sampled == 2 {
			return StorageTexelBuffer, img, nil
		}
		return UniformTexelBuffer, img, nil
	}
	if combined {
		return CombinedImageSampler, img, nil
	}
	if img.Sampled == 2 {
		return StorageImage, img, nil
	}
	return SampledTexture, img, nil
}
