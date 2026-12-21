// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"fmt"
	"log/slog"
	"os"

	"kaijuengine.com/build"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/textures"
)

// The first alternate backend consumes the same captured draws and cache
// uploads as Vulkan. Keep native objects out of game code and never pretend
// a foreign resource is a valid Vulkan handle.
type frameBackend interface {
	frameDispatcher
	shadowSignature(DescriptorWriteSignature, *DrawInstanceGroup) (DescriptorWriteSignature, bool)
	PrepareParticles(string) error
	AdapterName() string
	DXRSupported() bool
	EnableDXR() error
	Begin(width, height int, clear [4]float32, timer *gpuTimer) error
	WaitIdle() error
	render(*Drawings, *GPUDevice, []RenderViewFrame) error
	newTarget(width, height int, depth bool) (backendResource, error)
	End() error
	ScreenshotRGBA() ([]byte, int, int, error)
	uploadMesh(*Mesh, []Vertex, []uint32) error
	uploadTexture(*Texture, *textures.TextureData) error
	regenerateMips(*TextureId) error
	readTexture(texture *Texture, rect matrix.Vec4i) ([]byte, error)
	writeTexture(texture *Texture, requests []GPUImageWriteRequest) error
	Close()
}

type backendResource interface{ Close() }

func isEditorIDPass(name string) bool {
	return name == "editor_pick" || name == "editor_picking" || name == "editor_selection"
}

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
func (g *GPUDevice) SupportsUI() bool { return true }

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
		device.PhysicalDevice.Features.FillModeNonSolid = true
		device.PhysicalDevice.Properties.Limits.MaxColorAttachments = 8
		device.LogicalDevice.backend = backend
		g.GPUInstance.requestRays(app, backend.DXRSupported)
		device.LogicalDevice.configureDXR(&g.GPUInstance)
		device.LogicalDevice.renderPassCache = make(map[string]*RenderPass)
		device.LogicalDevice.SwapChain.Extent = matrix.Vec2i{w, h}
		slog.Info("Initialized Direct3D 12", "adapter", backend.AdapterName(), "warp", warp)
		return nil
	default:
		return fmt.Errorf("unknown KAIJU_RENDERER %q (expected vulkan or d3d12)", name)
	}
}

// Preserve the reflected SPIR-V host layout on Shader.data. Only the
// executable modules are target-specific. PSOs belong to the native device.
type frameProgram struct {
	vertex, fragment, compute []byte
	inputs                    frameInputs
}

func (s *Shader) loadFrameProgram(db assets.Database) error {
	sd := &s.data
	if sd.IsCompute() {
		return s.loadComputeProgram(db)
	}
	if sd.Geometry != "" || sd.TessellationControl != "" || sd.TessellationEvaluation != "" {
		return fmt.Errorf("D3D12: unsupported graphics stages for %s", sd.Name)
	}
	if err := sd.validateInterface(); err != nil {
		return err
	}
	vs, err := sd.readStage(db, "Vertex", sd.Vertex)
	if err != nil {
		return err
	}
	fs, err := sd.readStage(db, "Fragment", sd.Fragment)
	if err != nil {
		return err
	}
	// Live editor graphs and external .shader files may have no packaged
	// companion. Only compile after validating both reflected modules.
	s.DriverData.setup(sd)
	if build.Editor && sd.modules != nil {
		return s.loadStudioDXIL(vs, fs)
	}
	v, err := ReadDXIL(db, vs)
	if err != nil {
		if build.Editor {
			return s.loadStudioDXIL(vs, fs)
		}
		return fmt.Errorf("%s vertex: %w", sd.Name, err)
	}
	f, err := ReadDXIL(db, fs, vs)
	if err != nil {
		if build.Editor {
			return s.loadStudioDXIL(vs, fs)
		}
		return fmt.Errorf("%s fragment: %w", sd.Name, err)
	}
	return s.setFrameProgram(v, f)
}
