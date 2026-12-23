package motion

import (
	"context"
	"errors"
	"fmt"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Output renders a canvas into its own transparent GPU texture. It owns the
// view, target and batches, so a canvas can also draw to the screen or another
// output in the same frame. Use on the host thread and Close before shutdown.
type Output struct {
	host      *engine.Host
	target    *rendering.RenderTarget
	view      *rendering.RenderView
	camera    *cameras.StandardCamera
	gpu       gpuRenderer
	texture   *rendering.Texture
	listeners []func(*rendering.Texture)
	dirty     bool
}

var errClosedOutput = errors.New("motion: output is closed")

// ValidateOutputSize limits each color attachment to 16 megapixels.
func ValidateOutputSize(width, height int) error {
	if width < 1 || width > 8192 || height < 1 || height > 8192 || width*height > 16<<20 {
		return fmt.Errorf("motion: invalid output %dx%d, expected 1..8192 per axis and at most 16 megapixels", width, height)
	}
	return nil
}

// NewOutput creates an isolated UI view before world and ordinary UI views.
// The renderer realizes the texture asynchronously. Call Refresh on each
// update, including while paused, to receive the initial and resized textures.
func NewOutput(h *engine.Host, width, height int) (*Output, error) {
	if err := ValidateOutputSize(width, height); err != nil {
		return nil, err
	}
	if h == nil {
		return nil, errors.New("motion: output requires a host")
	}
	name := fmt.Sprintf("motion-output-%d", canvasSequence.Add(1))
	target, err := h.RenderTargets.Create(rendering.RenderTargetOptions{Name: name, Width: width, Height: height})
	if err != nil {
		return nil, err
	}
	w, ht := float32(width), float32(height)
	camera := cameras.NewStandardCameraOrthographic(w, ht, w, ht, matrix.Vec3{0, 0, 250})
	view, err := h.RenderViews.Create(rendering.RenderViewOptions{
		Name: name, Target: target, Camera: camera, LayerMask: rendering.RenderLayerUI,
		UIIsolation: true, NativeUI: true, Clear: true, Sort: -200000,
	})
	if err != nil {
		h.RenderTargets.Destroy(name)
		return nil, err
	}
	o := &Output{host: h, target: target, view: view, camera: camera, dirty: true}
	if h.HasRenderer() {
		// Even a composition whose first frame is empty needs the transparent clear.
		mat, err := h.MaterialCache().Material(assets.MaterialDefinitionMotion)
		if err != nil {
			o.Close()
			return nil, err
		}
		h.Drawings.RequireWorldPassForLayer(mat, rendering.RenderLayerUI)
	}
	return o, nil
}

// Texture returns the last published color attachment, nil before realization,
// during resize and after Close. Never retain a retired texture.
func (o *Output) Texture() *rendering.Texture { return o.texture }

// OnTextureChanged registers a binding for the lifetime of this output.
// An existing texture is delivered immediately. Nil detaches the binding.
func (o *Output) OnTextureChanged(fn func(*rendering.Texture)) {
	if fn == nil || o.host == nil {
		return
	}
	o.listeners = append(o.listeners, fn)
	if o.texture != nil {
		fn(o.texture)
	}
}

func (o *Output) publish(tex *rendering.Texture) {
	if tex == o.texture {
		return
	}
	o.texture = tex
	for _, fn := range o.listeners {
		fn(tex)
		if tex != o.texture {
			break
		}
	}
}

// Refresh publishes attachment replacements. True requests a DrawAt even if
// the clock hasn't moved since the previous frame.
func (o *Output) Refresh() (bool, error) {
	if o.host == nil {
		return false, errClosedOutput
	}
	if o.texture == nil && !o.target.ResizeDirty() {
		tex, err := o.target.Texture(rendering.RenderTargetOutputColor)
		if err != nil && !errors.Is(err, rendering.ErrRenderTargetNotRealized) {
			return false, err
		}
		o.publish(tex)
	}
	return o.dirty, nil
}

// Resize changes the physical dimensions without changing the logical canvas.
func (o *Output) Resize(width, height int) error {
	if o.host == nil {
		return errClosedOutput
	}
	if err := ValidateOutputSize(width, height); err != nil {
		return err
	}
	if o.target.Resize(width, height) {
		o.camera.ViewportChanged(float32(width), float32(height))
		o.dirty = true
		o.Hide()
		o.publish(nil)
	}
	return nil
}

// DrawAt samples absolute time without modifying the canvas's screen drawing.
func (o *Output) DrawAt(c *Canvas, t float64) error {
	if o.host == nil {
		return errClosedOutput
	}
	if c == nil || !o.host.HasRenderer() {
		return errors.New("motion: output needs a canvas and rendering host")
	}
	w, h := o.target.Size()
	if err := c.compileAt(context.Background(), o.host, w, h, t); err != nil {
		return err
	}
	if err := o.gpu.drawTo(o.host, o.view, w, h, c.tris); err != nil {
		return err
	}
	o.dirty = false
	o.view.InvalidateUI()
	return nil
}

// Hide clears the output on the next render, retaining its texture and buffers.
func (o *Output) Hide() {
	if o.host == nil {
		return
	}
	o.view.InvalidateUI()
	for i := range o.gpu.batches {
		o.gpu.batches[i].instance.Deactivate()
	}
}

// Close detaches consumers before the renderer retires the attachment.
func (o *Output) Close() {
	if o == nil || o.host == nil {
		return
	}
	h := o.host
	o.host = nil
	o.publish(nil)
	o.listeners = nil
	o.gpu.close()
	h.RenderViews.Destroy(o.target.Name())
	h.RenderTargets.Destroy(o.target.Name())
}
