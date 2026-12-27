//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"strings"
	"testing"
	"unsafe"
)

func TestAdapterDescriptionLayout(t *testing.T) {
	var desc adapterDesc
	if unsafe.Sizeof(desc) != 312 || unsafe.Offsetof(desc.id) != 256 ||
		unsafe.Offsetof(desc.id.Device) != 4 || unsafe.Offsetof(desc.video) != 272 ||
		unsafe.Offsetof(desc.flags) != 304 {
		t.Fatal("adapter description does not match DXGI_ADAPTER_DESC1 on Windows x64")
	}
}

func TestGPUSelectionWARPConflict(t *testing.T) {
	t.Setenv("KAIJU_GPU_ID", "1:2")
	if _, _, err := selectAdapter(0, true); err == nil || !strings.Contains(err.Error(), "KAIJU_D3D12_WARP") {
		t.Fatalf("expected WARP conflict before accessing DXGI, got %v", err)
	}
}
