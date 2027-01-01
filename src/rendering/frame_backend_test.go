// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"runtime"
	"strings"
	"testing"
)

func TestConfiguredBackend(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Setenv("KAIJU_RENDERER", BackendD3D12)
		if ConfiguredBackend() != BackendWebGPU {
			t.Fatal("web builds must always use WebGPU")
		}
		return
	}
	t.Setenv("KAIJU_RENDERER", "")
	if ConfiguredBackend() != BackendVulkan {
		t.Fatal("the default renderer must be Vulkan")
	}
	original := defaultBackend
	t.Cleanup(func() { defaultBackend = original })
	SetDefaultBackend(BackendD3D12)
	if ConfiguredBackend() != BackendD3D12 {
		t.Fatal("ignored the renderer embedded in the game")
	}
	t.Setenv("KAIJU_RENDERER", BackendVulkan)
	if ConfiguredBackend() != BackendVulkan {
		t.Fatal("ignored the runtime override")
	}
}

func TestUnknownRendererFailsBeforeDeviceCreation(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("web uses an implicit renderer")
	}
	t.Setenv("KAIJU_RENDERER", "unknown")
	var app GPUApplication
	if _, err := app.CreateInstance(nil, nil); err == nil || !strings.Contains(err.Error(), "KAIJU_RENDERER") {
		t.Fatalf("expected backend selection error, got %v", err)
	}
	if app.IsValid() {
		t.Fatal("retained failed renderer")
	}
}

func TestDefaultDeviceUsesVulkan(t *testing.T) {
	var device GPUDevice
	if device.Backend() != BackendVulkan || !device.SupportsUI() {
		t.Fatal("the standard device must retain the Vulkan UI pipelines")
	}
}
