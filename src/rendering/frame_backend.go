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
	"kaijuengine.com/rendering/internal/gpuid"
	"kaijuengine.com/rendering/textures"
)

// Alternate backends consume the same captured draws and cache
// uploads as Vulkan. Keep native objects out of game code and never pretend
// a foreign resource is a valid Vulkan handle.
type frameBackend interface {
	frameDispatcher
	backendName() string
	loadProgram(*Shader, assets.Database) error
	shadowSignature(DescriptorWriteSignature, *DrawInstanceGroup) (DescriptorWriteSignature, bool)
	PrepareParticles(string) error
	AdapterName() string
	AdapterID() (vendor, device uint32)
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

// Only scene materials use the view's filtering preference. Attachments,
// picking, presentation and overlays keep their existing samplers.
func (view *RenderViewFrame) materialAnisotropy(pass *RenderPass, group *DrawInstanceGroup) int {
	limit := view.Options.Lighting.MaxAnisotropy
	if limit == 0 || view.Options.UIIsolation || group.MatchesLayer(RenderLayerUI) || pass.IsShadowPass() {
		return 0
	}
	name := pass.construction.Name
	if name == "ui_css" || name == "gizmo_overlay" || isEditorIDPass(name) {
		return 0
	}
	return limit
}

func isEditorIDPass(name string) bool {
	return name == "editor_pick" || name == "editor_picking" || name == "editor_selection"
}

func (g *GPUDevice) Backend() string {
	if g.LogicalDevice.backend != nil {
		return g.LogicalDevice.backend.backendName()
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
	switch name := configuredBackend(); name {
	case BackendVulkan:
		if err := g.initializeVulkan(window, app, db); err != nil {
			return err
		}
		p := &g.PhysicalDevice().Properties
		id := gpuid.ID{Vendor: p.VendorID, Device: p.DeviceID}
		slog.Info("Initialized Vulkan", "adapter", p.DeviceName, "gpuID", id.String())
		return nil
	case BackendD3D12, BackendWebGPU:
		w, h := window.GetDrawableSize()
		var backend frameBackend
		var err error
		reversed := reversedZRequested()
		warp := os.Getenv("KAIJU_D3D12_WARP") == "1"
		if name == BackendWebGPU {
			backend, err = newWebGPU(window)
		} else {
			backend, err = newD3D12(window, w, h, warp, reversed)
		}
		if err != nil {
			return fmt.Errorf("initializing %s: %w", name, err)
		}
		g.Devices = make([]GPUDevice, 1)
		device := g.PrimaryDevice()
		p := &device.PhysicalDevice.Properties
		p.DeviceName = backend.AdapterName()
		p.VendorID, p.DeviceID = backend.AdapterID()
		device.PhysicalDevice.Features.FillModeNonSolid = name == BackendD3D12
		device.PhysicalDevice.Properties.Limits.MaxColorAttachments = 8
		device.reversedZ = reversed
		device.LogicalDevice.backend = backend
		if _, ok := backend.(framePresenter); ok {
			device.presentation.init(app.InitialPresentMode)
		}
		g.GPUInstance.requestRays(app, backend.DXRSupported)
		device.LogicalDevice.configureDXR(&g.GPUInstance)
		device.LogicalDevice.renderPassCache = make(map[string]*RenderPass)
		device.LogicalDevice.SwapChain.Extent = matrix.Vec2i{w, h}
		if name == BackendD3D12 {
			id := gpuid.ID{Vendor: p.VendorID, Device: p.DeviceID}
			slog.Info("Initialized Direct3D 12", "adapter", p.DeviceName, "gpuID", id.String(), "warp", warp)
		} else {
			slog.Info("Initialized WebGPU", "adapter", backend.AdapterName())
		}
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
