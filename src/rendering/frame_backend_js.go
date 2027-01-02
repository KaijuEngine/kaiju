// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"fmt"
	"log/slog"
	"syscall/js"
	"unsafe"

	"kaijuengine.com/engine/assets"
)

// The canvas and every native resource live on the browser thread.
// JS callbacks never wait for a promise: only the host goroutine does.
type webDict = map[string]any
type webGPU struct {
	reversedZ                           bool
	sky                                 webSkylight
	probes                              webProbes
	locals                              webLocalShadows
	sun                                 webSunShadows
	device, queue, context, encoder     js.Value
	format, name                        string
	width, height                       int
	clear                               [4]float32
	errors                              js.Func
	screen, depth, world, uiDepth, area *webTexture
	opaqueColor                         *webTexture
	filters                             [2]*webTexture
	bloom, bloomSource                  *webTexture
	sceneSampler                        js.Value
	spares                              []webAttachment
	shadows                             [MaxCascades]*webTexture
	emptyShadow                         *webTexture
	comparison                          js.Value
	samplers                            [2]js.Value
	pipelines                           map[webPipelineKey]*webPipeline
	blits                               map[string]js.Value
	arena                               []webUpload
	page                                int
	bindings                            map[webBindingKey]*webBinding
	bindingFrame                        uint64
	primedOpaque                        bool
	opaque, afterTarget                 webOpaqueCache
	offsets                             js.Value
	packed                              []byte
	geometryScratch                     []byte
	draws                               webDrawList
	frameOps                            js.Value
	inFlight                            [2]js.Value
	deform                              deformUploadQueue
}

func webAwait(promise js.Value) (js.Value, error) {
	type result struct {
		value js.Value
		err   error
	}
	c := make(chan result, 1)
	then := js.FuncOf(func(_ js.Value, args []js.Value) any {
		c <- result{value: args[0]}
		return nil
	})
	fail := js.FuncOf(func(_ js.Value, args []js.Value) any {
		c <- result{err: errors.New(js.Global().Get("String").Invoke(args[0]).String())}
		return nil
	})
	defer then.Release()
	defer fail.Release()
	promise.Call("then", then, fail)
	r := <-c
	return r.value, r.err
}

func newWebGPU(window RenderingContainer) (frameBackend, error) {
	canvas, ok := window.(interface{ WebCanvas() js.Value })
	if !ok {
		return nil, errors.New("no browser canvas")
	}
	gpu := js.Global().Get("navigator").Get("gpu")
	if !gpu.Truthy() {
		return nil, errors.New("WebGPU unavailable: use HTTPS or localhost and a supported browser")
	}
	// The browser may still select an integrated GPU. Keep the texture
	// feature probe in the export loader on the same preference.
	adapter, err := webAwait(gpu.Call("requestAdapter", webDict{"powerPreference": "high-performance"}))
	if err != nil || !adapter.Truthy() {
		adapter, err = webAwait(gpu.Call("requestAdapter"))
	}
	if err != nil {
		return nil, err
	}
	if !adapter.Truthy() {
		return nil, errors.New("no WebGPU adapter available")
	}
	ctx := canvas.WebCanvas().Call("getContext", "webgpu")
	if !ctx.Truthy() {
		return nil, errors.New("cannot create WebGPU canvas context")
	}
	opts := webDict{}
	// A 512 MiB resident budget includes both the CPU and GPU copies.
	limit := int(min(256<<20, adapter.Get("limits").Get("maxStorageBufferBindingSize").Float()))
	opts["requiredLimits"] = webDict{"maxStorageBufferBindingSize": limit}
	var required []any
	for _, feature := range []string{"float32-filterable", "texture-compression-bc", "texture-compression-astc"} {
		if adapter.Get("features").Call("has", feature).Bool() {
			required = append(required, feature)
		}
	}
	if len(required) > 0 {
		opts["requiredFeatures"] = required
	}
	device, err := webAwait(adapter.Call("requestDevice", opts))
	if err != nil {
		return nil, err
	}
	b := &webGPU{device: device, queue: device.Get("queue"), context: ctx, format: gpu.Call("getPreferredCanvasFormat").String(),
		name: "WebGPU", pipelines: map[webPipelineKey]*webPipeline{}, blits: map[string]js.Value{}, packed: make([]byte, viewportUniformLayout.size)}
	if info := adapter.Get("info"); info.Truthy() && info.Get("description").Truthy() {
		b.name = info.Get("description").String()
	}
	b.errors = js.FuncOf(func(_ js.Value, args []js.Value) any {
		slog.Error("WebGPU", "error", args[0].Get("error").Get("message").String())
		return nil
	})
	device.Call("addEventListener", "uncapturederror", b.errors)
	if lost := js.Global().Get("kaijuWebDeviceLost"); lost.Type() == js.TypeFunction {
		device.Get("lost").Call("then", lost)
	}
	// Present from a retained texture. Canvas textures expire when the
	// event loop resumes, including while an asynchronous readback waits.
	ctx.Call("configure", webDict{"device": device, "format": b.format, "usage": 0x10 | 0x02, "alphaMode": "opaque"})
	if ops := js.Global().Get("kaijuWebFrameV1"); ops.Type() == js.TypeFunction {
		b.frameOps = ops.Invoke(device, ctx)
	}
	for i, filter := range []string{"nearest", "linear"} {
		b.samplers[i] = device.Call("createSampler", webDict{"minFilter": filter, "magFilter": filter, "mipmapFilter": filter, "addressModeU": "repeat", "addressModeV": "repeat"})
	}
	b.comparison = device.Call("createSampler", webDict{"compare": "less-equal", "magFilter": "linear", "minFilter": "linear"})
	b.sceneSampler = device.Call("createSampler", webDict{"magFilter": "linear", "minFilter": "linear"})
	b.emptyShadow = b.texture(1, 1, 1, "depth32float", 4)
	return b, nil
}

func (*webGPU) backendName() string         { return BackendWebGPU }
func (b *webGPU) AdapterName() string       { return b.name }
func (*webGPU) AdapterID() (uint32, uint32) { return 0, 0 }
func (*webGPU) DXRSupported() bool          { return false }
func (*webGPU) EnableDXR() error            { return errors.New("WebGPU requires raster lighting") }
func (*webGPU) PrepareParticles(string) error {
	return errors.New("use CPU particle simulation on WebGPU")
}
func (*webGPU) shadowSignature(sig DescriptorWriteSignature, _ *DrawInstanceGroup) (DescriptorWriteSignature, bool) {
	return sig, false
}

func (*webGPU) loadProgram(s *Shader, db assets.Database) error {
	sd := &s.data
	if err := sd.validateInterface(); err != nil {
		return err
	}
	if sd.IsCompute() {
		code, err := webCompute(s, db)
		if err != nil {
			return err
		}
		s.frameProgram = &frameProgram{compute: code}
		return nil
	}
	if sd.Geometry != "" || sd.TessellationControl != "" || sd.TessellationEvaluation != "" {
		return fmt.Errorf("WebGPU: unsupported graphics stages for %s", sd.Name)
	}
	s.DriverData.setup(sd)
	s.frameProgram = &frameProgram{}
	return nil
}

func (b *webGPU) Begin(width, height int, clear [4]float32, _ *gpuTimer) error {
	b.draws.begin()
	b.sky.begin()
	b.probes.begin()
	b.locals.begin()
	b.sun.begin()
	if b.width != width || b.height != height {
		b.screen.Close()
		b.screen = b.texture(width, height, 1, b.format, 4)
		b.width, b.height = width, height
	}
	b.clear = clear
	b.page = 0
	b.bindingFrame++
	b.encoder = b.device.Call("createCommandEncoder")
	return nil
}

func (b *webGPU) End() error {
	// Keep one frame of slack for alternating visibility. Drop old texture,
	// target and buffer references once they leave the working set.
	for key, binding := range b.bindings {
		if b.bindingFrame-binding.used > 1 {
			delete(b.bindings, key)
		}
	}
	for i := range b.arena {
		p := &b.arena[i]
		if len(p.data) == 0 {
			continue
		}
		// writeBuffer snapshots the source on the content timeline. Keep
		// the staging array, instead of allocating megabytes of JS garbage.
		js.CopyBytesToJS(p.staging, p.data)
		b.queue.Call("writeBuffer", p.buffer, 0, p.staging, 0, len(p.data))
		p.data = p.data[:0]
	}
	// Bound the backlog on slower GPUs. Once Chromium's command buffer
	// fills, even a small synchronous write can otherwise block input and
	// audio for hundreds of milliseconds. A promise yields to the browser
	// and lets the mixer run while the GPU catches up. Never wait on the
	// current frame or serialize individual passes.
	var oldest js.Value
	if b.frameOps.Truthy() {
		oldest = b.frameOps.Call("submit", b.encoder, b.screen.handle, b.width, b.height)
	} else {
		canvas := b.context.Call("getCurrentTexture")
		b.encoder.Call("copyTextureToTexture", webDict{"texture": b.screen.handle}, webDict{"texture": canvas}, []any{b.width, b.height, 1})
		b.queue.Call("submit", []any{b.encoder.Call("finish")})
		oldest = b.inFlight[0]
		b.inFlight[0], b.inFlight[1] = b.inFlight[1], b.queue.Call("onSubmittedWorkDone")
	}
	b.encoder = js.Undefined()
	b.opaque.retire(b.bindingFrame)
	b.afterTarget.retire(b.bindingFrame)
	keep := b.spares[:0]
	for _, a := range b.spares {
		if a.frame == b.bindingFrame {
			keep = append(keep, a)
		} else {
			a.texture.Close()
		}
	}
	clear(b.spares[len(keep):])
	b.spares = keep
	if oldest.Truthy() {
		_, err := webAwait(oldest)
		return err
	}
	return nil
}

func (b *webGPU) WaitIdle() error {
	_, err := webAwait(b.queue.Call("onSubmittedWorkDone"))
	return err
}
func (b *webGPU) Close() {
	b.opaque.close()
	b.afterTarget.close()
	b.sky.close()
	b.probes.close()
	b.locals.close()
	for _, a := range b.spares {
		a.texture.Close()
	}
	b.spares = nil
	b.screen.Close()
	b.depth.Close()
	b.world.Close()
	b.opaqueColor.Close()
	b.bloom.Close()
	b.bloomSource.Close()
	for _, t := range b.filters {
		t.Close()
	}
	b.uiDepth.Close()
	b.area.Close()
	b.emptyShadow.Close()
	for _, s := range b.shadows {
		s.Close()
	}
	for _, s := range b.sun.secondary {
		s.Close()
	}
	for _, p := range b.arena {
		p.buffer.Call("destroy")
	}
	b.context.Call("unconfigure")
	b.device.Call("removeEventListener", "uncapturederror", b.errors)
	b.errors.Release()
	b.device.Call("destroy")
}

func webBytes[T any](a []T) []byte {
	if len(a) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&a[0])), len(a)*int(unsafe.Sizeof(a[0])))
}
func webArray(src []byte) js.Value {
	dst := js.Global().Get("Uint8Array").New(len(src))
	js.CopyBytesToJS(dst, src)
	return dst
}
func (b *webGPU) writeBuffer(buf js.Value, data []byte) {
	b.queue.Call("writeBuffer", buf, 0, webArray(data))
}
func (b *webGPU) buffer(data []byte, usage int) js.Value {
	buf := b.device.Call("createBuffer", webDict{"size": len(data), "usage": usage | 8})
	b.writeBuffer(buf, data)
	return buf
}

// Pack dynamic uniforms, instance streams and bound buffers into a few
// queue writes per frame. Queue ordering protects reuse on the next frame.
type webUpload struct {
	buffer  js.Value
	staging js.Value
	data    []byte
}

type webRange struct{ page, offset, size int }

func (r webRange) resource(b *webGPU) webDict {
	return webDict{"buffer": b.arena[r.page].buffer, "offset": r.offset, "size": r.size}
}

func (b *webGPU) upload(data []byte) webRange {
	size := (len(data) + 3) &^ 3
	for {
		if b.page == len(b.arena) {
			// The grid varies with camera motion. Round large uploads up
			// so growth by a single cell doesn't retain another whole page.
			n := 1 << 20
			for n < size {
				n *= 2
			}
			buf := b.device.Call("createBuffer", webDict{"size": n, "usage": 8 | 64 | 128})
			staging := js.Global().Get("Uint8Array").New(n)
			b.arena = append(b.arena, webUpload{buffer: buf, staging: staging, data: make([]byte, 0, n)})
		}
		p := &b.arena[b.page]
		off := (len(p.data) + 255) &^ 255
		if off+size <= cap(p.data) {
			p.data = p.data[:off+size]
			copy(p.data[off:], data)
			clear(p.data[off+len(data):])
			return webRange{b.page, off, size}
		}
		b.page++
	}
}

type webMesh struct {
	revision          uint64
	vertices, indices js.Value
	ref               webDrawRef
	compact           bool
}

func (m *webMesh) Close() {
	m.vertices.Call("destroy")
	if m.indices.Truthy() {
		m.indices.Call("destroy")
	}
}
func (b *webGPU) uploadMesh(mesh *Mesh, verts []Vertex, indices []uint32) error {
	if len(verts) == 0 {
		return errors.New("WebGPU: empty vertex buffer")
	}
	compact := mesh.virtual != nil
	var data []byte
	if compact {
		data = b.staticVertices(verts, nil, 0)
	} else {
		data = webBytes(b.deform.packVertices(verts))
	}
	old, _ := mesh.MeshId.native.(*webMesh)
	if old != nil && len(indices) == 0 && uint32(len(verts)) == mesh.MeshId.vertexCount {
		old.revision++
		b.writeBuffer(old.vertices, data)
		mesh.captureVertexUpdate(verts)
		return nil
	}
	m := &webMesh{vertices: b.buffer(data, 32), compact: compact}
	if len(indices) > 0 {
		m.indices = b.buffer(webBytes(indices), 16)
	}
	if old != nil {
		old.Close()
		mesh.captureVertexUpdate(verts)
	} else {
		mesh.resetVertexHistory(verts)
	}
	mesh.MeshId = MeshId{native: m, vertexCount: uint32(len(verts)), indexCount: uint32(len(indices))}
	return nil
}
