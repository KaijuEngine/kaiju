// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"fmt"
	"syscall/js"
	"unsafe"

	"kaijuengine.com/matrix"
)

// Sequential offscreen and canvas views alternate sizes every frame.
// Keep displaced attachments until the next submission. Match by slot
// so a sampled input can never alias another pass's render target.
type webAttachment struct {
	slot    **webTexture
	texture *webTexture
	frame   uint64
}

func (b *webGPU) resize(slot **webTexture, w, h int, format string, bpp int) *webTexture {
	if t := *slot; t != nil {
		if t.width == w && t.height == h && t.format == format {
			return t
		}
		old := webAttachment{slot, t, b.bindingFrame}
		for i, a := range b.spares {
			if a.slot == slot && a.texture.width == w && a.texture.height == h && a.texture.format == format {
				*slot, b.spares[i] = a.texture, old
				return *slot
			}
		}
		b.spares = append(b.spares, old)
	}
	*slot = b.texture(w, h, 1, format, bpp)
	return *slot
}

func (b *webGPU) beginPass(color, depth *webTexture, globals webRange, cascade int, bg [4]float32, load bool) webPass {
	p := webPass{b: b, globals: globals, cascade: cascade, color: color, depth: depth}
	var dst, z js.Value
	if color != nil {
		dst, p.format = color.view, color.format
	}
	if depth != nil {
		z = depth.view
		p.width, p.height = depth.width, depth.height
	}
	if cascade >= 0 {
		binary.LittleEndian.PutUint32(p.push[:], uint32(cascade))
	}
	clearDepth := cameraClearDepth(b.reversedZ && cascade < 0)
	if b.frameOps.Truthy() {
		b.frameOps.Call("beginPass", b.encoder, dst, z, bg[0], bg[1], bg[2], bg[3], load, clearDepth)
		p.encoder = b.frameOps
		return p
	}
	colors := []any{}
	if color != nil {
		op := "clear"
		if load {
			op = "load"
		}
		colors = append(colors, webDict{"view": color.view, "loadOp": op, "storeOp": "store", "clearValue": []any{bg[0], bg[1], bg[2], bg[3]}})
	}
	desc := webDict{"colorAttachments": colors}
	if depth != nil {
		desc["depthStencilAttachment"] = webDict{"view": depth.view, "depthLoadOp": "clear", "depthStoreOp": "store", "depthClearValue": clearDepth}
	}
	p.encoder = b.encoder.Call("beginRenderPass", desc)
	return p
}

func (b *webGPU) loadDepth(view js.Value) js.Value {
	if b.frameOps.Truthy() {
		b.frameOps.Call("loadDepth", b.encoder, view)
		return b.frameOps
	}
	return b.encoder.Call("beginRenderPass", webDict{
		"colorAttachments":       []any{},
		"depthStencilAttachment": webDict{"view": view, "depthLoadOp": "load", "depthStoreOp": "store"},
	})
}

func (b *webGPU) render(d *Drawings, device *GPUDevice, views []RenderViewFrame) error {
	b.reversedZ = device.reversedZ
	b.beginGeometry(device, device.Painter.caches.MeshCache().GeometrySettings())
	for _, view := range views {
		state := device.globalUniformsForView(view.Key())
		if state == nil {
			continue
		}
		device.passes.geometry = GeometryStats{ShadowFrame: device.geometry.frame}
		view.updateGeometryProjection()
		if err := b.renderView(d, device, view, state); err != nil {
			return fmt.Errorf("%s: %w", view.Name(), err)
		}
		if v := view.Key(); v != nil {
			v.mutex.Lock()
			v.geometry.stats = device.passes.geometry
			v.geometry.shadows.add(&device.passes.geometry)
			v.mutex.Unlock()
		}
	}
	return nil
}

func (b *webGPU) renderView(d *Drawings, device *GPUDevice, view RenderViewFrame, state *globalUniformBufferSet) error {
	color := b.screen
	var depth *webTexture
	if target := view.Target(); target != nil {
		if view.Options.shadowReceivers && webShadowLimit(view.Options.Lighting.Detail) == 1024 {
			b.swapSunTargets()
			defer b.swapSunTargets()
		}
		if err := device.PrepareRenderTarget(target); err != nil {
			return err
		}
		target.mutex.RLock()
		color = target.outputs[RenderTargetOutputColor].native.(*webTexture)
		if t := target.outputs[RenderTargetOutputDepth]; t != nil {
			depth = t.native.(*webTexture)
		} else {
			depth = target.privateDepth.(*webTexture)
		}
		target.mutex.RUnlock()
		color.renderTarget(b.bindingFrame)
		depth.renderTarget(b.bindingFrame)
	} else {
		if r := view.GameArea; !r.Empty() && (r.Dx() != b.width || r.Dy() != b.height) {
			color = b.resize(&b.area, r.Dx(), r.Dy(), b.format, 4)
		}
		w, h := color.width, color.height
		if scale := view.Options.webWorldScale; !view.Options.NativeUI && scale > 0 && scale < 1 {
			w = max(1, int(float64(w)*float64(scale)+.5))
			h = max(1, int(float64(h)*float64(scale)+.5))
		}
		depth = b.resize(&b.depth, w, h, "depth32float", 4)
	}
	u := (*GlobalShaderData)(state.mapped[0])
	b.sky.prepare(b, view, u)
	b.probes.prepare(b, device, view, u, state.localSources)
	if view.Options.NativeUI {
		viewportUniformLayout.pack(unsafe.Pointer(&b.packed[0]), state.mapped[0])
		globals := b.upload(b.packed)
		bg := [4]float32(view.Options.WorldBackground)
		uiDepth := b.resize(&b.uiDepth, color.width, color.height, "depth32float", 4)
		ui := b.beginPass(color, uiDepth, globals, -1, bg, !view.Clear())
		ui.device, ui.view = device, &view
		var first error
		for _, step := range d.plan {
			if step.shadow {
				continue
			}
			group := &d.renderPassGroups[step.group]
			if !group.activeForView(&view) || !webUIGroup(group) {
				continue
			}
			var err error
			if group.renderPass.construction.Name == "ui_css" {
				err = ui.ui(device, group, view)
			} else {
				err = ui.groups(group, view)
			}
			if err != nil && first == nil {
				first = err
			}
		}
		ui.encoder.Call("end")
		view.finishUI()
		return first
	}
	lights := LightsForRender{Lights: state.lights.values[:state.lights.count]}
	n := 0
	if lights.directionalShadowLightIndex() >= 0 {
		for _, step := range d.plan {
			if !step.shadow || step.cascade != n || n >= min(view.shadowCascadeCount(), MaxCascades) {
				continue
			}
			if d.renderPassGroups[step.group].activeForView(&view) {
				n++
			}
		}
	}
	u.CascadeCount = min(u.CascadeCount, int32(n))
	nativeSize := u.ScreenSize
	scaled := depth.width != color.width || depth.height != color.height
	if scaled {
		u.ScreenSize[0], u.ScreenSize[1] = matrix.Float(depth.width), matrix.Float(depth.height)
		defer func() { u.ScreenSize = nativeSize }()
	}
	viewportUniformLayout.pack(unsafe.Pointer(&b.packed[0]), state.mapped[0])
	globals := b.upload(b.packed)
	localDepth, err := b.locals.prepare(b, state, view, d.localShadowCasters(view), u, globals)
	if err != nil {
		return err
	}
	for _, step := range d.plan {
		if !step.shadow || step.cascade < 0 || step.cascade >= int(u.CascadeCount) {
			continue
		}
		group := &d.renderPassGroups[step.group]
		if !group.activeForView(&view) {
			continue
		}
		if err := b.drawSun(device, view, lights, &state.lights, step.cascade, globals, group); err != nil {
			return err
		}
	}
	bg := b.clear
	if view.Target() != nil || view.Options.WorldBackground[3] > 0 {
		bg = [4]float32(view.Options.WorldBackground)
	}
	if u.SceneSky[3] > 0 {
		bg = [4]float32{}
	}
	world := b.resize(&b.world, depth.width, depth.height, "rgba16float", 8)
	p := b.beginPass(world, depth, globals, -1, bg, false)
	p.device, p.view, p.lights = device, &view, lights
	p.vertexOnlyGI = webVertexOnlyGI(u)
	p.lightGrid = b.upload(webBytes(state.localGrid.Words))
	p.localDepth = localDepth
	var first error
	initial := true
	for _, step := range d.plan {
		if step.shadow {
			continue
		}
		group := &d.renderPassGroups[step.group]
		if !group.activeForView(&view) || webUIGroup(group) {
			continue
		}
		if initial {
			initial = false
			if view.Target() == nil && group.renderPass.construction.Name == "opaque" {
				p.beginOpaque(bg)
			}
		}
		if err := p.groups(group, view); err != nil && first == nil {
			first = err
		}
	}
	p.encoder.Call("end")
	b.display(world, color, u, &state.camera)
	if scaled {
		u.ScreenSize = nativeSize
		viewportUniformLayout.pack(unsafe.Pointer(&b.packed[0]), state.mapped[0])
		globals = b.upload(b.packed)
	}
	// UI has its own depth buffer. Do not invalidate a sampled scene depth target.
	var ui *webPass
	for _, step := range d.plan {
		if step.shadow {
			continue
		}
		group := &d.renderPassGroups[step.group]
		if !group.activeForView(&view) || !webUIGroup(group) {
			continue
		}
		if ui == nil {
			uiDepth := b.resize(&b.uiDepth, color.width, color.height, "depth32float", 4)
			overlay := b.beginPass(color, uiDepth, globals, -1, bg, true)
			overlay.device, overlay.view = device, &view
			ui = &overlay
		}
		var err error
		if group.renderPass.construction.Name == "ui_css" {
			err = ui.ui(device, group, view)
		} else {
			err = ui.groups(group, view)
		}
		if err != nil && first == nil {
			first = err
		}
	}
	if ui != nil {
		ui.encoder.Call("end")
	}
	if color == b.area {
		r := view.GameArea
		clear := b.beginPass(b.screen, nil, webRange{}, -1, [4]float32{0, 0, 0, 1}, false)
		clear.encoder.Call("end")
		b.encoder.Call("copyTextureToTexture", webDict{"texture": color.handle}, webDict{"texture": b.screen.handle, "origin": []any{r.Min.X, r.Min.Y, 0}}, []any{r.Dx(), r.Dy(), 1})
	}
	return first
}

func webUIGroup(p *RenderPassGroup) bool {
	return p.layers&RenderLayerUI != 0 && p.layers&^RenderLayerUI == 0 || p.renderPass.construction.Name == "ui_css"
}

func (p *webPass) groups(pass *RenderPassGroup, view RenderViewFrame) error {
	// A browser can defer shader compilation until submission and stall
	// presentation for hundreds of milliseconds on the first visible draw.
	// Prime the initial scene's ordinary opaque pipelines together, including
	// materials outside the starting frustum. Deformation bindings need the
	// captured instance stream and are still resolved at draw time.
	if !p.b.primedOpaque && p.cascade < 0 && pass.renderPass.construction.Name == "opaque" && len(pass.draws) > 0 {
		for i := range pass.draws {
			groups := pass.draws[i].instanceGroups
			for j := range groups {
				g := &groups[j]
				m := g.MaterialInstance
				if g.destroyed || m == nil || m.Shader == nil || len(g.boundInstanceData) != 0 ||
					m.Shader.data.samplesScene || isVFXVertex(m.Shader.data.Vertex) {
					continue
				}
				// Cache any compilation error for the draw that needs it.
				key := p.pipelineKey(m, false)
				key.compact = g.Mesh != nil && g.Mesh.virtual != nil
				_, _ = p.b.pipeline(key)
			}
		}
		p.b.primedOpaque = true
	}
	// Capture the opaque result once, before the first transparent draw.
	// Reading from the current color attachment would create a feedback loop.
	if pass.renderPass.construction.Name == "transparent" {
		for i := range pass.draws {
			m := pass.draws[i].material
			if m == nil || m.Shader == nil || !m.Shader.data.samplesScene {
				continue
			}
			b := p.b
			copy := b.resize(&b.opaqueColor, p.width, p.height, p.color.format, p.color.bpp)
			p.encoder.Call("end")
			b.encoder.Call("copyTextureToTexture", webDict{"texture": p.color.handle}, webDict{"texture": copy.handle}, []any{p.width, p.height, 1})
			p.resume(true)
			break
		}
	}
	p.startBatch()
	defer p.finishBatch()
	if p.cache != nil {
		defer p.finishOpaque()
	}
	sun := p.cascade >= 0 && p.device != nil && len(p.localFaces) == 0
	var frusta casterFrusta
	if sun {
		if i := p.lights.directionalShadowLightIndex(); i >= 0 {
			frusta.shadowFrusta(p.lights.Lights[i].lightSpaceMatrix[p.cascade], p.device.passes.shadowUpdate)
		} else {
			sun = false
		}
	}
	for i := range pass.draws {
		groups := pass.draws[i].instanceGroups
		for j := range groups {
			group := &groups[j]
			if group.destroyed || !group.MatchesLayer(view.LayerMask()) {
				continue
			}
			state := group.viewStates[view.Key()]
			if state == nil || state.frameData.visibleCount == 0 {
				continue
			}
			if sun && !state.localShadowVisible(group, frusta.frustum) {
				continue
			}
			if surface := group.spriteSurface; surface != nil {
				if state.litSurface != nil {
					surface = state.litSurface
				}
				vfxSurfaceLayout.pack(unsafe.Pointer(&p.push[0]), unsafe.Pointer(surface))
			}
			if err := p.draw(group, state, 0, state.frameData.visibleCount); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *webPass) ui(device *GPUDevice, pass *RenderPassGroup, view RenderViewFrame) error {
	active := make([]bool, len(pass.draws))
	for i := range active {
		active[i] = true
	}
	runs := device.planUI(pass.draws, active, view.Key(), view.LayerMask(), uint32(p.width), uint32(p.height))
	for i := range runs {
		run := &runs[i]
		if run.spanCount == 0 || run.state.frameData.visibleCount == 0 {
			continue
		}
		group := &pass.draws[run.draw].instanceGroups[run.group]
		if group.destroyed {
			continue
		}
		c := newUIPaintConstants(capturedUINode(device.uiNodes, run.node), &run.axes)
		uiPushLayout.pack(unsafe.Pointer(&p.push[0]), unsafe.Pointer(&c))
		draw := func() error {
			for _, span := range run.drawnSpans() {
				if err := p.draw(group, run.state, int(span.first), int(span.count)); err != nil {
					return err
				}
			}
			return nil
		}
		if len(run.extraAxes) == 0 {
			if err := draw(); err != nil {
				return err
			}
			continue
		}
		for _, s := range run.scissors {
			p.encoder.Call("setScissorRect", s.Offset.X, s.Offset.Y, s.Extent.Width, s.Extent.Height)
			if err := draw(); err != nil {
				return err
			}
		}
		p.encoder.Call("setScissorRect", 0, 0, p.width, p.height)
	}
	return nil
}
