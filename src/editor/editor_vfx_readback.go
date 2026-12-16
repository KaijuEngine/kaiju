package editor

import (
	"context"
	"errors"
	"image"

	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace/vfx_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gpu_types"
)

var errVFXViewportUnavailable = errors.New("preview viewport has no completed opaque frame")

// Read the active workspace's preview target independently of the UI composite.
func (l *liveAdapter) capturePreviewViewport(ctx context.Context, settle int) (*image.RGBA, error) {
	return l.capturePreviewView(ctx, settle, func() *rendering.RenderView {
		if w, ok := l.ed.currentWorkspace.(*vfx_workspace.Workspace); ok {
			return w.PreviewRenderView()
		}
		return l.ed.stageView.ViewportRenderView(editor_stage_view.StageViewportPerspective)
	})
}

// resolve runs on the main thread after settling. Only the chosen target
// is read on the render thread, never the UI or another workspace's view.
func (l *liveAdapter) capturePreviewView(ctx context.Context, settle int, resolve func() *rendering.RenderView) (*image.RGBA, error) {
	type result struct {
		img *image.RGBA
		err error
	}
	done := make(chan result, 1)
	host := l.ed.host
	host.RunAfterFrames(settle, func() {
		if ctx.Err() != nil {
			return
		}
		view := resolve()
		if view == nil {
			done <- result{err: errVFXViewportUnavailable}
			return
		}
		// With a render thread the previous update can still be presenting
		// when this callback is installed, including when settle is zero.
		minFrame := host.Frame()
		retries := 2
		var read func(*rendering.GPUDevice, engine.RenderFrame)
		read = func(device *rendering.GPUDevice, frame engine.RenderFrame) {
			if ctx.Err() != nil {
				return
			}
			if frame.ID < minFrame {
				host.RunAfterRender(read)
				return
			}
			img, err := readVFXViewport(device, frame, view)
			if retries > 0 && (errors.Is(err, errVFXViewportUnavailable) || errors.Is(err, rendering.ErrRenderTargetNotRealized)) {
				retries--
				host.RunAfterRender(read)
				return
			}
			done <- result{img, err}
		}
		host.RunAfterRender(read)
	})
	select {
	case r := <-done:
		return r.img, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func readVFXViewport(device *rendering.GPUDevice, frame engine.RenderFrame, view *rendering.RenderView) (*image.RGBA, error) {
	for _, v := range frame.Views {
		if v.Key() != view || !v.IsEnabled() || v.Target() == nil || v.Target().ResizeDirty() {
			continue
		}
		color, err := v.Target().Texture(rendering.RenderTargetOutputColor)
		if err != nil {
			return nil, err
		}
		// TextureRead uses four bytes per pixel. Check the actual format
		// before asking Vulkan to copy into its staging buffer.
		var bgra bool
		switch color.Format {
		case gpu_types.FormatB8g8r8a8Unorm, gpu_types.FormatB8g8r8a8Srgb:
			bgra = true
		case gpu_types.FormatR8g8b8a8Unorm, gpu_types.FormatR8g8b8a8Srgb:
		default:
			return nil, errors.New("unsupported preview viewport color format")
		}
		pixels, err := device.TextureRead(color)
		if err != nil {
			return nil, err
		}
		// Resize marks the target on the main thread. The texture itself
		// remains owned by this render thread until pending work runs.
		if v.Target().ResizeDirty() {
			return nil, errVFXViewportUnavailable
		}
		return vfxViewportImage(pixels, color.Width, color.Height, bgra)
	}
	return nil, errVFXViewportUnavailable
}

// A black studio with no births is valid. Even that frame has an opaque
// backdrop, so test alpha on the target before adding contact-sheet padding.
func vfxViewportImage(pixels []byte, w, h int, bgra bool) (*image.RGBA, error) {
	if w <= 0 || h <= 0 || len(pixels) != 4*w*h {
		return nil, errors.New("invalid preview viewport readback size")
	}
	if bgra {
		for i := 0; i < len(pixels); i += 4 {
			pixels[i], pixels[i+2] = pixels[i+2], pixels[i]
		}
	}
	for i := 3; i < len(pixels); i += 4 {
		if pixels[i] != 0 {
			return &image.RGBA{Pix: pixels, Stride: 4 * w, Rect: image.Rect(0, 0, w, h)}, nil
		}
	}
	return nil, errVFXViewportUnavailable
}
