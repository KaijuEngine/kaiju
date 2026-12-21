// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"strings"
	"testing"
)

func TestUnknownRendererFailsBeforeDeviceCreation(t *testing.T) {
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
