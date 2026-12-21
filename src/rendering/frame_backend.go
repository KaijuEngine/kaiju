// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"fmt"
	"log/slog"
	"os"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/textures"
)

// The first alternate backend consumes the same captured draws and cache
// uploads as Vulkan. Keep native objects out of game code and never pretend
// a foreign resource is a valid Vulkan handle.
type frameBackend interface {
	AdapterName() string
	Begin(width, height int, clear [4]float32) error
	draw(group *DrawInstanceGroup, view RenderViewFrame, vp matrix.Mat4) error
	End() error
	ScreenshotRGBA() ([]byte, int, int, error)
	uploadMesh(*Mesh, []Vertex, []uint32) error
	uploadTexture(*Texture, *textures.TextureData) error
	Close()
}

type backendResource interface{ Close() }

// Backend names are also accepted by KAIJU_RENDERER. D3D12 is opt-in and
// deliberately fails startup on unsupported platforms or driver errors.
const (
	BackendVulkan = "vulkan"
	BackendD3D12  = "d3d12"
)

func (g *GPUDevice) Backend() string {
	if g.LogicalDevice.backend != nil {
		return BackendD3D12
	}
	return BackendVulkan
}

// SupportsUI includes the font and panel pipelines used by the debug console.
func (g *GPUDevice) SupportsUI() bool { return g.LogicalDevice.backend == nil }

func (g *GPUApplicationInstance) IsValid() bool {
	return g.GPUInstance.IsValid() || (len(g.Devices) > 0 && g.PrimaryDevice().LogicalDevice.backend != nil)
}

func (g *GPUApplicationInstance) Initialize(window RenderingContainer, app *GPUApplication, db assets.Database) error {
	defer tracing.NewRegion("GPUApplicationInstance.Initialize").End()
	switch name := os.Getenv("KAIJU_RENDERER"); name {
	case "", BackendVulkan:
		return g.initializeVulkan(window, app, db)
	case BackendD3D12:
		w, h := window.GetDrawableSize()
		warp := os.Getenv("KAIJU_D3D12_WARP") == "1"
		backend, err := newD3D12(window, w, h, warp)
		if err != nil {
			return fmt.Errorf("initializing D3D12: %w", err)
		}
		g.Devices = make([]GPUDevice, 1)
		device := g.PrimaryDevice()
		device.PhysicalDevice.Properties.DeviceName = backend.AdapterName()
		device.LogicalDevice.backend = backend
		device.LogicalDevice.SwapChain.Extent = matrix.Vec2i{w, h}
		slog.Info("Initialized Direct3D 12", "adapter", backend.AdapterName(), "warp", warp)
		return nil
	default:
		return fmt.Errorf("unknown KAIJU_RENDERER %q (expected vulkan or d3d12)", name)
	}
}

func (d *Drawings) renderCaptured(backend frameBackend, views []RenderViewFrame) {
	for _, view := range views {
		if view.Target() != nil {
			continue
		}
		camera, ok := view.Camera().(cameras.Camera)
		if !ok {
			continue
		}
		vp := matrix.Mat4Multiply(camera.View(), camera.Projection())
		for _, step := range d.plan {
			pass := &d.renderPassGroups[step.group]
			if step.shadow || !pass.activeForView(&view) {
				continue
			}
			for i := range pass.draws {
				groups := pass.draws[i].instanceGroups
				for j := range groups {
					group := &groups[j]
					if group.destroyed || !group.MatchesLayer(view.LayerMask()) {
						continue
					}
					if err := backend.draw(group, view, vp); err != nil {
						slog.Error("Failed to render instance group", "error", err)
					}
				}
			}
		}
	}
}
