/******************************************************************************/
/* render_frame.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine

import (
	"image"
	"runtime"
	"slices"
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

type RenderFrame struct {
	ID            FrameId
	Window        rendering.RenderingContainer
	PrimaryCamera cameras.Camera
	UICamera      cameras.Camera
	Views         []rendering.RenderViewFrame
	Lights        rendering.LightsForRender
	Runtime       matrix.Float
	Width         int32
	Height        int32
}

type renderWindowSnapshot struct {
	window *windowing.Window
	width  int32
	height int32
}

// A single owner holds the CPU snapshot through command recording. GPU data
// lives separately in the renderer's per-swapchain-frame buffers.
type renderFrameStorage struct {
	surfaceSources *rendering.SurfaceSources
	frame          RenderFrame
	window         renderWindowSnapshot
	primary, ui    cameras.SnapshotCamera
	viewCameras    []cameras.SnapshotCamera
}

func (w renderWindowSnapshot) GetDrawableSize() (int32, int32) { return w.width, w.height }
func (w renderWindowSnapshot) GetInstanceExtensions() []string {
	return w.window.GetInstanceExtensions()
}
func (w renderWindowSnapshot) PlatformWindow() unsafe.Pointer { return w.window.PlatformWindow() }
func (w renderWindowSnapshot) PlatformInstance() unsafe.Pointer {
	return w.window.PlatformInstance()
}

// CaptureRenderFrame gives callers an independent snapshot they can retain.
// The automatic frame loop reuses private storage instead.
func (host *Host) CaptureRenderFrame() RenderFrame {
	slot := &renderFrameStorage{}
	host.prepareRenderFrame(slot)
	return slot.frame
}

func (host *Host) prepareRenderFrame(slot *renderFrameStorage) {
	defer tracing.NewRegion("Host.CaptureRenderFrame").End()
	host.workGroup.Execute(matrix.TransformWorkGroup, &host.threads)
	host.RenderViews.SetDefaultCamera(host.Cameras.Primary.Camera)
	host.Drawings.PreparePending(host.PrimaryCamera().NumCSMCascades())
	host.captureRenderFrame(slot)
	host.Drawings.CaptureFrameData(slot.frame.Lights, slot.frame.Views)
	host.workGroup.Execute(matrix.TransformResetWorkGroup, &host.threads)
}

func (host *Host) captureRenderFrame(slot *renderFrameStorage) {
	width := int32(host.Window.Width())
	height := int32(host.Window.Height())
	slot.window = renderWindowSnapshot{window: host.Window, width: width, height: height}
	slot.primary.Capture(host.Cameras.Primary.Camera)
	slot.ui.Capture(host.Cameras.UI.Camera)
	host.lighting.Update(slot.primary.Position())
	lights := host.captureRenderLights(slot.frame.Lights.Lights)
	views := host.captureRenderViews(slot)
	var world *rendering.SurfaceSources
	for i := range views {
		if views[i].SetSurfaceSources(world) && world == nil {
			if slot.surfaceSources == nil {
				slot.surfaceSources = new(rendering.SurfaceSources)
			}
			world = slot.surfaceSources
			host.lighting.Lights.CaptureSurfaceSources(world)
			views[i].SetSurfaceSources(world)
		}
	}
	slot.frame = RenderFrame{
		ID:            host.Frame(),
		Window:        &slot.window,
		PrimaryCamera: &slot.primary,
		UICamera:      &slot.ui,
		Lights:        lights,
		Views:         views,
		Runtime:       matrix.Float(host.Runtime()),
		Width:         width,
		Height:        height,
	}
}

func (host *Host) captureRenderLights(dst []rendering.Light) rendering.LightsForRender {
	src := host.lighting.Lights.Cache
	if len(src) < len(dst) {
		clear(dst[len(src):])
	}
	lights := rendering.LightsForRender{
		Lights:     append(dst[:0], src...),
		HasChanges: host.lighting.Lights.HasChanges(),
	}
	if host.lighting.Lights.ConsumeFrameDirty() {
		lights.HasChanges = true
	}
	return lights
}

func (host *Host) captureRenderViews(slot *renderFrameStorage) []rendering.RenderViewFrame {
	previous := slot.frame.Views
	views := host.RenderViews.AppendFrameViews(previous[:0])
	if len(views) < len(previous) {
		clear(previous[len(views):])
	}
	slot.viewCameras = slices.Grow(slot.viewCameras[:0], len(views))[:len(views)]
	for i := range views {
		if views[i].Target() == nil && host.Window != nil {
			w := host.Window
			area := w.GameBounds()
			if area.Dx() != w.Width() || area.Dy() != w.Height() {
				views[i].GameArea = area
			}
			if w.IsFullScreen() && w.RequestedResolution().Valid() {
				scene := w.SceneResolution()
				views[i].SceneSize = image.Pt(scene.Width, scene.Height)
			}
		}
		// Reuse the primary snapshot and keep built-in camera types off the
		// dynamic interface assertion path, which can allocate a type cache.
		var camera cameras.Camera
		switch src := views[i].Options.Camera.(type) {
		case nil:
		case *cameras.StandardCamera:
			if src != nil && src != host.Cameras.Primary.Camera {
				camera = src
			}
		case *cameras.TurntableCamera:
			if src != nil && src != host.Cameras.Primary.Camera {
				camera = src
			}
		default:
			var ok bool
			if camera, ok = src.(cameras.Camera); !ok {
				continue
			}
		}
		if camera == nil {
			views[i].Options.Camera = &slot.primary
		} else {
			slot.viewCameras[i].Capture(camera)
			views[i].Options.Camera = &slot.viewCameras[i]
		}
	}
	return views
}

func (host *Host) ProcessPendingRenderResources() {
	defer tracing.NewRegion("Host.ProcessPendingRenderResources").End()
	if !host.hasValidRenderer() {
		return
	}
	gpuDevice := host.Window.GpuInstance.PrimaryDevice()
	host.RenderTargets.ProcessPending(gpuDevice)
	host.RenderViews.ProcessPending(gpuDevice, &host.Drawings)
	host.shaderCache.CreatePending()
	host.textureCache.ProcessPending()
	host.meshCache.ProcessPending()
}

// A successful RunAfterRender callback can retain the snapshot indefinitely.
// Return true when the owner must relinquish it instead of reusing its slot.
func (host *Host) renderCapturedFrame(frame RenderFrame) (published bool) {
	defer tracing.NewRegion("RenderThread.RenderFrame").End()
	if !host.hasValidRenderer() || !host.Drawings.HasDrawings() {
		return
	}
	// Pause while AppKit resizes the CAMetalLayer or while other backends
	// receive a burst of size changes. Rebuild on the next stable frame.
	if host.Window.IsInLiveResize() {
		return
	}
	gpuInstance := host.Window.GpuInstance
	gpuDevice := gpuInstance.PrimaryDevice()
	// Serialize the entire acquire/submit/present span against AppKit's main-thread
	// CAMetalLayer resize (no-op off macOS). The drawable acquired by ReadyFrame
	// must stay valid through present, so the lock spans the whole frame.
	host.Window.RenderLock()
	defer host.Window.RenderUnlock()
	if runtime.GOOS == "android" && !gpuInstance.RefreshWindowSurface(host.Window) {
		return
	}
	if gpuDevice.ReadyFrame(gpuInstance, frame.Window, frame.PrimaryCamera,
		frame.UICamera, frame.Lights, float32(frame.Runtime), frame.Views) {
		host.Drawings.Render(gpuDevice, frame.Lights, frame.Views)
		if host.Window.SwapBuffersWithContainer(frame.Window, frame.Width, frame.Height) {
			return host.runAfterRenderCallbacks(gpuDevice, frame)
		}
	}
	return false
}

func (host *Host) TeardownRenderer() {
	defer tracing.NewRegion("Host.TeardownRenderer").End()
	if !host.hasValidRenderer() {
		return
	}
	gpuDevice := host.Window.GpuInstance.PrimaryDevice()
	gpuDevice.LogicalDevice.WaitForRender(gpuDevice)
	host.RenderViews.DestroyAll(gpuDevice, &host.Drawings)
	host.Drawings.Destroy(gpuDevice)
	host.RenderTargets.DestroyAll(gpuDevice)
	host.textureCache.Destroy()
	host.meshCache.Destroy()
	host.shaderCache.Destroy()
	host.fontCache.Destroy()
	host.materialCache.Destroy()
	host.Window.DestroyGPU()
}

func (host *Host) hasValidRenderer() bool {
	return host.Window != nil &&
		host.Window.GpuInstance != nil &&
		host.Window.GpuInstance.IsValid()
}

func (host *Host) runBeforeRenderCallbacks() {
	defer tracing.NewRegion("Host.RunBeforeRenderCallbacks").End()
	host.renderCallbackMutex.Lock()
	callbacks := append([]func(){}, host.preRenderRunner...)
	clear(host.preRenderRunner)
	host.preRenderRunner = host.preRenderRunner[:0]
	host.renderCallbackMutex.Unlock()
	for i := range callbacks {
		callbacks[i]()
	}
}

func (host *Host) runAfterRenderCallbacks(device *rendering.GPUDevice, frame RenderFrame) bool {
	defer tracing.NewRegion("Host.RunAfterRenderCallbacks").End()
	host.renderCallbackMutex.Lock()
	callbacks := append([]afterRenderRun(nil), host.postRenderRunner...)
	clear(host.postRenderRunner)
	host.postRenderRunner = host.postRenderRunner[:0]
	host.renderCallbackMutex.Unlock()
	for i := range callbacks {
		callbacks[i](device, frame)
	}
	return len(callbacks) != 0
}
