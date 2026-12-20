package rendering

import (
	"reflect"
	"unsafe"
)

// gpuPackPlan converts a CPU record to a stream of 32-bit shader words.
// Explicit shader padding belongs in the CPU struct (including blank fields).
// Go's implicit padding for 64-bit alignment is intentionally skipped.
// Plans are built once per layout. Consecutive fields of the same storage
// width form one run, including across nested struct and array boundaries.
type gpuPackPlan struct {
	runs []gpuPackRun
	size int
}

type gpuPackRun struct {
	offset uintptr
	count  int
	narrow bool
}

func newGPUPackPlan(t reflect.Type) gpuPackPlan {
	var p gpuPackPlan
	p.appendField(t, 0)
	return p
}

func (p *gpuPackPlan) appendField(t reflect.Type, offset uintptr) {
	count := 1
	for t.Kind() == reflect.Array {
		count *= t.Len()
		t = t.Elem()
	}
	if count == 0 {
		return
	}
	switch t.Kind() {
	case reflect.Struct:
		for i := range count {
			for j := range t.NumField() {
				f := t.Field(j)
				p.appendField(f.Type, offset+uintptr(i)*t.Size()+f.Offset)
			}
		}
		return
	case reflect.Float64, reflect.Float32, reflect.Uint32, reflect.Int32:
	default:
		panic("unsupported GPU field type: " + t.String())
	}
	narrow := t.Kind() == reflect.Float64
	p.size += 4 * count
	if n := len(p.runs); n > 0 {
		last := &p.runs[n-1]
		if last.narrow == narrow && last.offset+uintptr(last.count)*t.Size() == offset {
			last.count += count
			return
		}
	}
	p.runs = append(p.runs, gpuPackRun{offset, count, narrow})
}

// pack writes exactly p.size bytes to a non-overlapping destination.
func (p gpuPackPlan) pack(dst, src unsafe.Pointer) {
	at := 0
	for _, r := range p.runs {
		in, out := unsafe.Add(src, r.offset), unsafe.Add(dst, at)
		if r.narrow {
			d := unsafe.Slice((*float32)(out), r.count)
			for i, f := range unsafe.Slice((*float64)(in), r.count) {
				d[i] = float32(f)
			}
		} else {
			copy(unsafe.Slice((*uint32)(out), r.count), unsafe.Slice((*uint32)(in), r.count))
		}
		at += 4 * r.count
	}
}
