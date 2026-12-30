package rendering

import (
	"reflect"
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
)

// The validation layer can replace an image view with a unique ID that
// happens to be inside the Go heap. No copy of that ID may be a GC root.
func TestVulkanHandleStorage(t *testing.T) {
	var chain GPUSwapChain
	for _, typ := range []reflect.Type{
		reflect.TypeFor[vk.ImageView](), reflect.TypeFor[vk.DescriptorSet](),
		reflect.TypeFor[vk.AccelerationStructureKHR](), reflect.TypeFor[vk.Surface](),
		reflect.TypeOf(chain.Depth.View.Handle), reflect.TypeOf(chain.Handle),
	} {
		if typ.Kind() != reflect.Uint64 {
			t.Errorf("non-dispatchable handle %v has kind %v, want uint64", typ, typ.Kind())
		}
	}
	if reflect.TypeFor[vk.Queue]().Kind() != reflect.UnsafePointer ||
		reflect.TypeOf(gpu_types.Queue{}.Handle).Kind() != reflect.UnsafePointer {
		t.Error("queue must retain its native dispatch pointer")
	}
	if t.Failed() {
		return
	}
	view := &chain.Depth.View
	if unsafe.Sizeof(*view) != 8 || view.IsValid() {
		t.Fatal("expected an empty 64-bit image view")
	}
	const id = 0x3c000000003c
	*(*uint64)(view.HandleAddr()) = id
	if !view.IsValid() || reflect.ValueOf(view.Handle).Uint() != id {
		t.Fatal("image view did not preserve the full native handle")
	}
	view.Reset()
	if view.IsValid() {
		t.Fatal("reset left a live image view")
	}
}
