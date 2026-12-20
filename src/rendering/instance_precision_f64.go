//go:build F64

package rendering

import (
	"reflect"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
)

type gpuMat4 [16]float32

func packMat4(m matrix.Mat4) (out gpuMat4) {
	for i, x := range m {
		out[i] = float32(x)
	}
	return
}

func (m gpuMat4) unpack() (out matrix.Mat4) {
	for i, x := range m {
		out[i] = matrix.Float(x)
	}
	return
}

func readMat4(src []byte) matrix.Mat4 {
	var packed gpuMat4
	copy(unsafe.Slice((*byte)(unsafe.Pointer(&packed)), mat4Size), src)
	return packed.unpack()
}

func packMatrices(dst []gpuMat4, src []matrix.Mat4) int {
	for i, m := range src {
		dst[i] = packMat4(m)
	}
	return len(src)
}

func appendMatrices(dst []matrix.Mat4, src []gpuMat4) []matrix.Mat4 {
	dst = slices.Grow(dst, len(src))
	for _, m := range src {
		dst = append(dst, m.unpack())
	}
	return dst
}

type skinUpload struct{ matrices []gpuMat4 }

func (u *skinUpload) pointer(src []matrix.Mat4) unsafe.Pointer {
	u.matrices = slices.Grow(u.matrices[:0], len(src))[:len(src)]
	packMatrices(u.matrices, src)
	return unsafe.Pointer(unsafe.SliceData(u.matrices))
}

// Scratch belongs to one capture view. Never rewrite the source model or
// expose the CPU's alignment padding as an extra vertex attribute.
type instancePacker struct {
	typ   reflect.Type
	plan  gpuPackPlan
	words []uint32
}

func (p *instancePacker) pointer(d DrawInstance, size int) unsafe.Pointer {
	src := d.DataPointer()
	if size < mat4Size || src != unsafe.Pointer(d.Base().ModelPtr()) {
		// Dynamic material and picking records are already GPU words.
		return src
	}
	if pass, ok := d.(*skinnedPassInstance); ok {
		d = pass.DrawInstance
	}
	t := reflect.TypeOf(d).Elem()
	if p.typ != t || p.plan.size != size {
		p.plan = instancePlan(t, size)
		p.typ = t
		p.words = slices.Grow(p.words[:0], size/4)[:size/4]
	}
	dst := unsafe.Pointer(unsafe.SliceData(p.words))
	p.plan.pack(dst, src)
	return dst
}

// ShaderDataBase ends in model. The GPU payload continues with the fields
// following the embedded base, up to Size(). Ordered UI may wrap that record
// in a second struct with additional CPU-only fields.
func instancePlan(t reflect.Type, size int) gpuPackPlan {
	p := newGPUPackPlan(reflect.TypeFor[matrix.Mat4]())
	if size == p.size {
		return p
	}
	base, ok := t.FieldByName("ShaderDataBase")
	if !ok || base.Type != reflect.TypeFor[ShaderDataBase]() {
		panic("draw instance has no embedded ShaderDataBase: " + t.String())
	}
	for _, i := range base.Index[:len(base.Index)-1] {
		t = t.Field(i).Type
	}
	i := base.Index[len(base.Index)-1]
	model := t.Field(i).Offset + unsafe.Offsetof(ShaderDataBase{}.model)
	for j := i + 1; j < t.NumField() && p.size < size; j++ {
		field := t.Field(j)
		p.appendField(field.Type, field.Offset-model)
	}
	if p.size != size {
		panic("draw instance size disagrees with packed GPU fields: " + t.String())
	}
	return p
}
