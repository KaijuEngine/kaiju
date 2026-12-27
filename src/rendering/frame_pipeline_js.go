// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"fmt"
	"strings"
	"syscall/js"
	"unsafe"

	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/textures"
)

type webPipelineKey struct {
	shader             *Shader
	pass, format       string
	textures           int
	storage            uint32
	raster             ShaderPipelinePipelineRasterizationCompiled
	topology           gpu_enums.PrimitiveTopology
	compare            gpu_enums.CompareOp
	test, write, blend bool
	geometryDebug      bool
	src, dst           string
	alphaSrc, alphaDst string
}
type webPipeline struct {
	pipeline, layout js.Value
	err              error
	localLighting    bool
}

func webVertexLayout() webDict {
	var v gpuVertex
	offsets := [...]uintptr{
		unsafe.Offsetof(v.Position), unsafe.Offsetof(v.Normal), unsafe.Offsetof(v.Tangent), unsafe.Offsetof(v.UV0),
		unsafe.Offsetof(v.Color), unsafe.Offsetof(v.JointIds), unsafe.Offsetof(v.JointWeights), unsafe.Offsetof(v.MorphTarget),
	}
	formats := [...]string{"float32x3", "float32x3", "float32x4", "float32x2", "float32x4", "sint32x4", "float32x4", "float32x3"}
	inputs := make([]any, len(offsets))
	for i, off := range offsets {
		inputs[i] = webDict{"shaderLocation": i, "offset": int(off), "format": formats[i]}
	}
	return webDict{"arrayStride": int(unsafe.Sizeof(v)), "attributes": inputs}
}

func (b *webGPU) pipeline(key webPipelineKey) (*webPipeline, error) {
	if p := b.pipelines[key]; p != nil {
		return p, p.err
	}
	p := new(webPipeline)
	b.pipelines[key] = p
	code, err := webShader(key.shader, key.pass, key.textures)
	if err != nil {
		p.err = err
		return nil, err
	}

	bindings := []any{}
	bind := func(i int, kind string, desc webDict) {
		bindings = append(bindings, webDict{"binding": i, "visibility": 3, kind: desc})
	}
	bind(0, "buffer", webDict{"hasDynamicOffset": true})
	bind(1, "buffer", webDict{"type": "read-only-storage", "hasDynamicOffset": true})
	bind(2, "buffer", webDict{"hasDynamicOffset": true})
	for i := range key.textures {
		bind(3+i, "texture", webDict{})
		bind(11+i, "sampler", webDict{})
	}
	shadow := key.pass == "shadow"
	p.localLighting = !shadow && strings.Contains(code, webLightGridBinding)
	if !shadow {
		for i := range MaxCascades {
			bind(19+i, "texture", webDict{"sampleType": "depth"})
		}
		bind(22, "sampler", webDict{"type": "comparison"})
		// Sky probes are fragment-only. This leaves room for vertex-stage
		// particle light selection alongside all six deformation slots.
		bindings = append(bindings, webDict{"binding": 26, "visibility": 2, "buffer": webDict{"type": "read-only-storage"}})
		if p.localLighting {
			bind(27, "buffer", webDict{"type": "read-only-storage", "hasDynamicOffset": true})
			bindings = append(bindings, webDict{"binding": 28, "visibility": 2, "texture": webDict{"sampleType": "depth"}})
		}
		if isVFXVertex(key.shader.data.Vertex) || key.shader.data.samplesScene {
			bind(23, "texture", webDict{"sampleType": "depth"})
		}
		if key.shader.data.samplesScene {
			bind(24, "texture", webDict{})
			bind(25, "sampler", webDict{})
		}
	}
	for i := 0; i < 32; i++ {
		if key.storage&(1<<i) != 0 {
			// Linked lit meshes use extra storage only for vertex deformation.
			// Keep all six slots without exceeding eight buffers per stage.
			stages := 3
			if p.localLighting {
				stages = 1
			}
			bindings = append(bindings, webDict{"binding": 32 + i, "visibility": stages, "buffer": webDict{"type": "read-only-storage"}})
		}
	}
	p.layout = b.device.Call("createBindGroupLayout", webDict{"entries": bindings})
	layout := b.device.Call("createPipelineLayout", webDict{"bindGroupLayouts": []any{p.layout}})
	fragment := "fsMain"
	if key.geometryDebug {
		// Keep the material's vertex displacement and instance layout.
		code += "\n@fragment fn fsGeometry() -> @location(0) vec4f { return pushData[0]; }\n"
		fragment = "fsGeometry"
	}
	label := key.shader.data.Name + "/" + key.pass
	module := b.device.Call("createShaderModule", webDict{"label": label, "code": code})
	primitive := webDict{}
	switch key.topology {
	case gpu_enums.PrimitiveTopologyLineList:
		primitive["topology"] = "line-list"
	case gpu_enums.PrimitiveTopologyPointList:
		primitive["topology"] = "point-list"
	case gpu_enums.PrimitiveTopologyTriangleStrip:
		primitive["topology"] = "triangle-strip"
		primitive["stripIndexFormat"] = "uint32"
	}
	if key.raster.FrontFace != gpu_enums.FrontFaceCounterClockwise {
		primitive["frontFace"] = "cw"
	}
	switch key.raster.CullMode {
	case gpu_enums.CullModeFrontBit:
		primitive["cullMode"] = "front"
	case gpu_enums.CullModeBackBit:
		primitive["cullMode"] = "back"
	}
	depth := webDict{"format": "depth32float", "depthWriteEnabled": key.test && key.write, "depthCompare": "always"}
	if shadow {
		depth["format"] = "depth16unorm"
		if key.format != "" {
			depth["format"] = key.format
		}
	}
	if key.test {
		depth["depthCompare"] = [...]string{"never", "less", "equal", "less-equal", "greater", "not-equal", "greater-equal", "always"}[key.compare]
	}
	if key.raster.DepthBiasEnable {
		depth["depthBias"] = int(key.raster.DepthBiasConstantFactor)
		depth["depthBiasSlopeScale"] = key.raster.DepthBiasSlopeFactor
	}
	targets := []any{}
	if !shadow {
		target := webDict{"format": key.format}
		if key.blend {
			alphaSrc, alphaDst := key.alphaSrc, key.alphaDst
			if alphaSrc == "" {
				alphaSrc = "one"
			}
			if alphaDst == "" {
				alphaDst = "one-minus-src-alpha"
			}
			target["blend"] = webDict{
				"color": webDict{"srcFactor": key.src, "dstFactor": key.dst},
				"alpha": webDict{"srcFactor": alphaSrc, "dstFactor": alphaDst},
			}
		}
		targets = append(targets, target)
	}
	p.pipeline = b.device.Call("createRenderPipeline", webDict{"label": label, "layout": layout,
		"vertex":    webDict{"module": module, "entryPoint": "vsMain", "buffers": []any{webVertexLayout()}},
		"fragment":  webDict{"module": module, "entryPoint": fragment, "targets": targets},
		"primitive": primitive, "depthStencil": depth})
	return p, nil
}

type webPass struct {
	b             *webGPU
	device        *GPUDevice
	view          *RenderViewFrame
	lights        LightsForRender
	encoder       js.Value
	format        string
	globals       webRange
	lightGrid     webRange
	localDepth    *webTexture
	localFaces    []webLocalFace
	cascade       int
	width, height int
	push          [128]byte
	active        *webPipeline
	mesh          *webMesh
	color, depth  *webTexture
	readOnly      bool
}

// WebGPU permits sampling the pass depth attachment only in read-only mode.
// Preserve draw order when switching between regular meshes and soft particles.
func (p *webPass) depthMode(readOnly bool) {
	if p.readOnly == readOnly {
		return
	}
	p.encoder.Call("end")
	p.resume(readOnly)
}

func (p *webPass) resume(readOnly bool) {
	p.readOnly = readOnly
	depth := webDict{"view": p.depth.view, "depthReadOnly": readOnly}
	if !readOnly {
		depth["depthLoadOp"] = "load"
		depth["depthStoreOp"] = "store"
	}
	p.encoder = p.b.encoder.Call("beginRenderPass", webDict{
		"colorAttachments":       []any{webDict{"view": p.color.view, "loadOp": "load", "storeOp": "store"}},
		"depthStencilAttachment": depth,
	})
	p.active, p.mesh = nil, nil
}

func (p *webPass) pipelineKey(mat *Material, debug bool) webPipelineKey {
	pipe := &mat.pipelineInfo
	key := webPipelineKey{shader: mat.Shader, pass: mat.renderPass.construction.Name, format: p.format, textures: len(mat.Textures),
		geometryDebug: debug,
		raster:        pipe.Rasterization, topology: pipe.InputAssembly.Topology, compare: pipe.DepthStencil.DepthCompareOp,
		test: pipe.DepthStencil.DepthTestEnable, write: pipe.DepthStencil.DepthWriteEnable,
		src: "src-alpha", dst: "one-minus-src-alpha", alphaSrc: "one", alphaDst: "one-minus-src-alpha"}
	switch {
	case p.cascade >= 0:
		key.pass = "shadow"
	case key.pass == "ui_css":
		key.blend = true
		if len(pipe.ColorBlendAttachments) == 1 {
			a := pipe.ColorBlendAttachments[0]
			if a.DstColorBlendFactor == gpu_enums.BlendFactorOne {
				key.dst = "one"
			}
			if a.SrcColorBlendFactor == gpu_enums.BlendFactorDstColor {
				key.src = "dst"
			}
			if a.SrcAlphaBlendFactor == gpu_enums.BlendFactorZero {
				key.alphaSrc = "zero"
			}
			if a.DstAlphaBlendFactor == gpu_enums.BlendFactorOne {
				key.alphaDst = "one"
			}
		}
	case key.pass == "vfx_additive":
		key.blend = true
		key.dst = "one"
		key.alphaSrc = "zero"
		key.alphaDst = "one"
	default:
		key.blend = mat.IsTransparent() || key.pass == "transparent" || key.pass == "ui_transparent" || key.pass == "vfx_reduced" || key.pass == "gizmo_overlay" || key.pass == "vfx_transparent"
	}
	return key
}

func (p *webPass) draw(group *DrawInstanceGroup, state *DrawInstanceViewState, start, count int) error {
	b := p.b
	mesh, _ := group.Mesh.MeshId.native.(*webMesh)
	if mesh == nil || count == 0 {
		return nil
	}
	mat := group.MaterialInstance
	if mat == nil || mat.Shader == nil {
		return errors.New("missing WebGPU shader")
	}
	f := &state.frameData
	stride := group.instanceSize
	if stride <= 0 || start < 0 || count < 0 || (start+count)*stride > len(f.raw) {
		return errors.New("incomplete WebGPU instance stream")
	}
	instances := f.raw[start*stride : (start+count)*stride]
	first, num := uint32(0), group.Mesh.MeshId.indexCount
	var ranges []geometryRange
	// Cached local shadow faces have no camera cut. They draw stable roots
	// independently of the directional cascades that reuse the same capture.
	if p.view != nil && group.static == nil && group.Mesh.virtual != nil {
		s := &state.geometry
		state.visibleCount = count
		s.models = f.models
		p.device.prepareGeometry(group, state, *p.view, p.lights, false)
		if s.culled {
			return nil
		}
		if s.original != nil {
			mesh = s.original.MeshId.native.(*webMesh)
			num = s.original.MeshId.indexCount
		}
		ranges = s.ranges
	}
	if field := group.static; field != nil {
		first, num = field.firstIndex, field.drawIndexCount(group.Mesh)
		count = len(field.models)
		if count == 0 {
			return nil
		}
		records := make([]byte, count*stride)
		for i, model := range field.models {
			record := records[i*stride : (i+1)*stride]
			copy(record, instances[:stride])
			m := packMat4(model)
			copy(record, webBytes(m[:]))
		}
		instances = records
	}
	key := p.pipelineKey(mat, len(ranges) != 0 && state.geometry.debug)
	for i, data := range f.bound {
		if len(data) == 0 {
			continue
		}
		if i >= 32 {
			return fmt.Errorf("WebGPU: buffer binding %d is too high", i)
		}
		key.storage |= 1 << i
	}
	scene := p.cascade < 0 && mat.Shader.data.samplesScene
	sampleDepth := p.cascade < 0 && (scene || isVFXVertex(mat.Shader.data.Vertex))
	if sampleDepth {
		key.write = false
	}
	pipeline, err := b.pipeline(key)
	if err != nil {
		return err
	}
	k := webBindingKey{pipeline: pipeline, globals: p.globals}
	for i, t := range mat.Textures {
		if t == nil {
			return nil
		}
		tex, _ := t.native.(*webTexture)
		if tex == nil {
			return nil
		} // texture cache may defer the upload
		k.textures[i] = tex
		if t.Filter != textures.TextureFilterNearest {
			k.linear |= 1 << i
		}
	}
	k.instances = b.upload(instances)
	if len(p.localFaces) == 0 && !key.geometryDebug {
		k.push = b.upload(p.push[:])
	}
	if p.cascade < 0 {
		k.sky = b.sky.current
		if pipeline.localLighting {
			k.lightGrid, k.localDepth = p.lightGrid, p.localDepth
			if k.lightGrid.size == 0 {
				// UI-only and isolated views can have no scene light storage.
				k.lightGrid = b.upload(make([]byte, 64))
			}
			if k.localDepth == nil || !mat.ReceivesShadows {
				k.localDepth = b.emptyShadow
			}
		}
		for i, t := range b.shadows {
			if t == nil {
				t = b.emptyShadow
			}
			k.shadows[i] = t
		}
		if sampleDepth {
			k.depth = p.depth
		}
		if scene {
			k.scene = b.opaqueColor
		}
	}
	n := 0
	for i, data := range f.bound {
		if len(data) > 0 {
			if n == len(k.extra) {
				return errors.New("WebGPU exceeds the eight storage buffers per shader stage")
			}
			k.extra[n] = webStorage{i, b.upload(data)}
			n++
		}
	}
	p.depthMode(sampleDepth)
	if p.active != pipeline {
		p.encoder.Call("setPipeline", pipeline.pipeline)
		p.active = pipeline
	}
	if len(ranges) != 0 {
		p.drawGeometry(mesh, ranges, k, key.geometryDebug)
		return nil
	}
	p.bindMesh(mesh)
	emit := func() {
		p.setBindings(k)
		if num > 0 {
			p.encoder.Call("drawIndexed", num, count, first)
		} else {
			p.encoder.Call("draw", group.Mesh.MeshId.vertexCount, count)
		}
	}
	if len(p.localFaces) == 0 {
		emit()
	} else {
		// Reuse the instances and any deformation data for the entire
		// update. Only the projection and tile change between faces.
		for i := range p.localFaces {
			face := &p.localFaces[i]
			if !state.localShadowVisible(group, face.frustum) {
				continue
			}
			face.selectTile(p.encoder)
			k.push = face.push
			emit()
		}
	}
	return nil
}

// Converting the same string at every mesh switch allocates a Go finalizer
// per draw in syscall/js. Retain one handle for the life of the WASM module.
var webIndexFormat = js.ValueOf("uint32")

func (p *webPass) bindMesh(mesh *webMesh) {
	if p.mesh != mesh {
		p.encoder.Call("setVertexBuffer", 0, mesh.vertices)
		if mesh.indices.Truthy() {
			p.encoder.Call("setIndexBuffer", mesh.indices, webIndexFormat)
		}
		p.mesh = mesh
	}
}

type webStorage struct {
	binding int
	data    webRange
}
type webBindingKey struct {
	pipeline                 *webPipeline
	globals, instances, push webRange
	lightGrid                webRange
	localDepth               *webTexture
	sky                      *webSkyBuffer
	extra                    [6]webStorage
	textures                 [webMaxTextures]*webTexture
	linear                   uint8
	shadows                  [MaxCascades]*webTexture
	depth, scene             *webTexture
}
type webBinding struct {
	used  uint64
	group js.Value
}

// The upload arena is repacked every frame. Inserting one visible object
// shifts later offsets without changing their GPU resources. Supply those
// offsets in binding-number order, keeping pages and exact sizes in the key.
func (p *webPass) setBindings(k webBindingKey) {
	b := p.b
	if b.bindings == nil {
		b.bindings = make(map[webBindingKey]*webBinding)
		b.offsets = js.Global().Get("Uint32Array").New(4)
	}
	b.offsets.SetIndex(0, k.globals.offset)
	b.offsets.SetIndex(1, k.instances.offset)
	b.offsets.SetIndex(2, k.push.offset)
	n := 3
	if k.localDepth != nil {
		b.offsets.SetIndex(3, k.lightGrid.offset)
		n++
	}
	k.globals.offset, k.instances.offset, k.push.offset, k.lightGrid.offset = 0, 0, 0, 0
	slot := b.bindings[k]
	if slot == nil {
		slot = &webBinding{group: b.createBindings(k)}
		b.bindings[k] = slot
	}
	slot.used = b.bindingFrame
	p.encoder.Call("setBindGroup", 0, slot.group, b.offsets, 0, n)
}

func (b *webGPU) createBindings(k webBindingKey) js.Value {
	entries := []any{webEntry(0, k.globals.resource(b)), webEntry(1, k.instances.resource(b)), webEntry(2, k.push.resource(b))}
	for i, t := range k.textures {
		if t == nil {
			break
		}
		entries = append(entries, webEntry(3+i, t.view), webEntry(11+i, b.samplers[(k.linear>>i)&1]))
	}
	if k.shadows[0] != nil {
		for i, t := range k.shadows {
			entries = append(entries, webEntry(19+i, t.view))
		}
		entries = append(entries, webEntry(22, b.comparison))
		entries = append(entries, webEntry(26, webDict{"buffer": k.sky.field}))
	}
	if k.localDepth != nil {
		entries = append(entries, webEntry(27, k.lightGrid.resource(b)), webEntry(28, k.localDepth.view))
	}
	if k.depth != nil {
		entries = append(entries, webEntry(23, k.depth.view))
	}
	if k.scene != nil {
		entries = append(entries, webEntry(24, k.scene.view), webEntry(25, b.sceneSampler))
	}
	for _, extra := range k.extra {
		if extra.data.size == 0 {
			break
		}
		entries = append(entries, webEntry(32+extra.binding, extra.data.resource(b)))
	}
	return b.device.Call("createBindGroup", webDict{"layout": k.pipeline.layout, "entries": entries})
}
