package rendering

import (
	"errors"
	"slices"
	"testing"
)

type captureComputeBackend struct {
	frameBackend
	inputs []byte
	err    error
}

func (b *captureComputeBackend) Dispatch(code, data []byte, groups [3]uint32) error {
	b.inputs = append(b.inputs, data[0])
	data[0] += code[0] * byte(groups[0])
	return b.err
}

func TestFrameComputeQueue(t *testing.T) {
	var device GPUDevice
	backend := &captureComputeBackend{}
	device.LogicalDevice.backend = backend
	shader := newBuiltinComputeShader("sky_visibility.comp.spv")
	shader.frameProgram = &frameProgram{compute: []byte{2}}
	b := ComputeShaderBuffer{Shader: shader}
	if err := b.Initialize(&device, 4, 0, 0); err != nil {
		t.Fatal(err)
	}
	b.WriteDescriptors(&device)
	if err := b.WriteData(&device, []byte{3, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	groups := [3]uint32{4, 1, 1}
	if err := device.QueueComputeGroups(&b, [3]uint32{}); err == nil {
		t.Fatal("accepted zero group count")
	}
	for range 2 {
		if err := device.QueueComputeGroups(&b, groups); err != nil {
			t.Fatal(err)
		}
	}
	dst := make([]byte, 4)
	if err := b.Readback(&device, dst); err == nil {
		t.Fatal("readback before execution")
	}
	if err := b.WriteData(&device, []byte{10, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	shader.frameProgram = &frameProgram{compute: []byte{1}}
	if err := device.QueueComputeGroups(&b, groups); err != nil {
		t.Fatal(err)
	}
	device.executeFrameCompute()
	if !slices.Equal(backend.inputs, []byte{3, 11, 10}) {
		t.Fatalf("incorrect capture: %v", backend.inputs)
	}
	if err := b.Readback(&device, dst); err != nil || dst[0] != 14 {
		t.Fatalf("readback %v: %v", dst, err)
	}
	backend.err = errors.New("device unavailable")
	device.QueueCompute(&b)
	device.executeFrameCompute()
	if err := b.Readback(&device, dst); !errors.Is(err, backend.err) {
		t.Fatalf("lost dispatch error: %v", err)
	}
}
