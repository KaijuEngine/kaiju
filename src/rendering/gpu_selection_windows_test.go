//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering_test

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/internal/gpuid"
)

// Exercise both backends on the requested model using the stock swap chain.
func TestGPUSelectionDriver(t *testing.T) {
	if os.Getenv("KAIJU_TEST_GPU_SELECTION") != "1" {
		t.Skip("set KAIJU_TEST_GPU_SELECTION=1 to test desktop GPU selection")
	}
	requested, err := gpuid.Requested()
	if err != nil {
		t.Fatal(err)
	}
	db, err := assets.NewFileDatabase("../editor/editor_embedded_content/editor_content/renderer/passes")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	t.Setenv("KAIJU_D3D12_WARP", "0")
	for _, backend := range []string{rendering.BackendVulkan, rendering.BackendD3D12} {
		t.Run(backend, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			t.Setenv("KAIJU_RENDERER", backend)
			w, err := windowing.NewWithOptions("GPU selection", 128, 128, 0, 0, db, nil, windowing.Options{Hidden: true})
			if err != nil {
				t.Fatal(err)
			}
			defer w.Destroy()
			value := os.Getenv("KAIJU_GPU_ID")
			for _, invalid := range []string{"invalid", "ffffffff:ffffffff"} {
				t.Setenv("KAIJU_GPU_ID", invalid)
				if err := w.InitializeGPU(db); err == nil || !strings.Contains(err.Error(), "KAIJU_GPU_ID") || w.GpuHost.IsValid() {
					t.Fatalf("failed selection %q returned %v, valid=%v", invalid, err, w.GpuHost.IsValid())
				}
			}
			t.Setenv("KAIJU_GPU_ID", value)
			if err := w.InitializeGPU(db); err != nil {
				t.Fatal(err)
			}
			device := w.GpuInstance.PrimaryDevice()
			p := &device.PhysicalDevice.Properties
			id := gpuid.ID{Vendor: p.VendorID, Device: p.DeviceID}
			t.Log(device.Backend(), p.DeviceName, id)
			if device.Backend() != backend || p.DeviceName == "" || id == (gpuid.ID{}) || (requested != nil && id != *requested) {
				t.Fatal("unexpected active adapter")
			}
		})
	}
}
