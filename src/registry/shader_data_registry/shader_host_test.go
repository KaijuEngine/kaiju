package shader_data_registry

import (
	"reflect"
	"testing"
	"unsafe"

	"kaijuengine.com/rendering"
)

func TestRegisteredShaderHostRecords(t *testing.T) {
	for name, factory := range registry {
		t.Run(name, func(t *testing.T) {
			instance := factory()
			data := rendering.ShaderData{Name: name, LayoutGroups: []rendering.ShaderLayoutGroup{{Type: "Vertex"}}}
			if err := data.ResolveInstanceLayout(); err != nil {
				t.Fatal(err)
			}
			host := data.InstanceLayout
			if host == nil || int(host.Stride) != instance.Size() {
				t.Fatalf("host record %+v disagrees with instance size %d", host, instance.Size())
			}
			// A skinned instance starts with CPU-only state. Compare each
			// GPU field with the start of the actual upload, not the struct.
			v := reflect.ValueOf(instance).Elem()
			base := uintptr(instance.DataPointer()) - v.Addr().Pointer()
			offset := rendering.ShaderBaseDataSize
			next := 4 // the matrix occupies the first four attributes
			for i := 0; i < v.NumField(); i++ {
				f := v.Type().Field(i)
				if f.Anonymous {
					continue
				}
				if unsafe.Sizeof(instance.Base().Model()) == rendering.ShaderBaseDataSize && base+offset != f.Offset {
					t.Fatalf("%s is not contiguous with the model", f.Name)
				}
				width := f.Type.Size()
				elem := f.Type
				for elem.Kind() == reflect.Array {
					elem = elem.Elem()
				}
				if elem.Kind() == reflect.Float64 {
					width /= 2
				}
				end := offset + width
				for offset < end {
					if next >= len(host.Attributes) {
						t.Fatalf("missing host slot for %s", f.Name)
					}
					a := host.Attributes[next]
					if uintptr(a.Offset) != offset {
						t.Fatalf("%s offset %d, want %d", f.Name, a.Offset, offset)
					}
					size := map[string]uintptr{"vec4": 16, "ivec4": 16, "uint": 4, "int": 4}[a.Type]
					if size == 0 || offset+size > end {
						t.Fatalf("invalid slot %+v for %s", a, f.Name)
					}
					offset += size
					next++
				}
			}
			if next != len(host.Attributes) {
				t.Fatalf("unexpected extra attributes %v", host.Attributes[next:])
			}
			if h := instance.SkinningHeader(); h != nil {
				h.CreateBones(make([]int32, 128))
				if h.SkinNamedDataInstanceSize() != int(128*rendering.ShaderBaseDataSize) {
					t.Fatal("incorrect skinned payload size")
				}
				clone := rendering.ReflectDuplicateDrawInstance(instance)
				if clone.BoundDataPointer() == instance.BoundDataPointer() || clone.SkinningHeader().HasBones() {
					t.Fatal("duplicated draw shares palette or live skeleton")
				}
			}
		})
	}
}
