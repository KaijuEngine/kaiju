//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering_test

import (
	"os"
	"runtime"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func TestRejectedShaderReloadVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 to test shader recovery on a real driver")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t.Setenv("KAIJU_RENDERER", rendering.BackendVulkan)
	db, err := assets.NewFileDatabase("../editor/editor_embedded_content/editor_content/renderer")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	swapchain, err := db.Read("passes/swapchain.renderpass")
	if err != nil {
		t.Fatal(err)
	}
	db.Cache("swapchain.renderpass", swapchain)
	w, err := windowing.NewWithOptions("Shader reload", 128, 128, 0, 0, db, nil, windowing.Options{Hidden: true})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	if err := w.InitializeGPU(db); err != nil {
		t.Fatal(err)
	}
	rendering.CheckRejectedShaderReload(t, w.GpuInstance.PrimaryDevice(), db, shader_data_registry.Create("editor_pick"))
}
