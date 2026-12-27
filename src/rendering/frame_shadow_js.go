// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"syscall/js"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// The same scratch attachment can serve multiple views. Only the most
// recent writer may reuse it. Differently sized portal and camera textures
// retain their own histories while they alternate in the attachment pool.
type webSunShadows struct {
	cache     map[*webTexture]*webSunEntry
	clear     js.Value
	secondary [MaxCascades]*webTexture
}

type webSunEntry struct {
	history   localShadowAtlas
	matrix    matrix.Mat4
	coverage  shadowUpdate
	settings  vg.Settings
	frame     uint64
	evictions uint64
}

// An offscreen camera can require exactly the same size attachment as
// the canvas every frame. Keep one independent set for low-cost secondary
// views so neither camera overwrites the other's cache. Limit the extra
// storage to 2 MiB per cascade, regardless of the number of targets.
func (b *webGPU) swapSunTargets() {
	b.shadows, b.sun.secondary = b.sun.secondary, b.shadows
}

func (s *webSunShadows) begin() {
	for tex := range s.cache {
		if !tex.handle.Truthy() {
			delete(s.cache, tex)
		}
	}
}

// Match map resolution to the authored shadow geometry detail. The
// comparison bias uses textureDimensions(cascade0), so all cascades of
// one view must use the same limit. Local shadow tiles are independent.
func webShadowLimit(detail matrix.Float) int {
	switch {
	case detail > 0 && detail <= .25:
		return lightDepthMapWidth / 4
	case detail > 0 && detail <= .5:
		return lightDepthMapWidth / 2
	default:
		return lightDepthMapWidth
	}
}

// Receiver UVs increase with light-space X and Y (the WebGPU vertex
// shader flips Y before viewport conversion). Never cull the upstream
// depth interval. A mismatched lens or a custom target keeps the full map.
func webSunCoverage(view RenderViewFrame, lights *viewLights, cascade int, m matrix.Mat4, screen *webTexture) shadowUpdate {
	if view.Options.shadowReceivers && !view.Options.disableShadowScroll && view.Target() == nil &&
		screen != nil && lights != nil && lights.receiverLensMatches(cascade) {
		size := matrix.Vec2{matrix.Float(screen.width), matrix.Float(screen.height)}
		if slice, ok := receiverSlice(&lights.camera, cascade, m, size); ok {
			// coverage includes two logical texels on each edge. This
			// covers the half-texel linear comparison footprint at 1024.
			return slice.coverage()
		}
	}
	return shadowUpdate{w: lightDepthMapWidth, h: lightDepthMapHeight}
}

func webSunOverlap(a, b shadowUpdate) shadowUpdate {
	x, y := max(a.x, b.x), max(a.y, b.y)
	right, bottom := min(a.x+a.w, b.x+b.w), min(a.y+a.h, b.y+b.h)
	if x >= right || y >= bottom {
		return shadowUpdate{}
	}
	return shadowUpdate{x: x, y: y, w: right - x, h: bottom - y}
}

// Hold one extra page around the receiver slice to absorb small camera
// motions. Damage outside retained coverage can be ignored because any
// view that samples there triggers a rebuild before using the texture.
func (e *webSunEntry) crop(needed shadowUpdate, hit bool, area shadowUpdate) (bool, shadowUpdate) {
	if (hit || area.w != 0) && webSunOverlap(e.coverage, needed) == needed {
		area = webSunOverlap(e.coverage, area)
		return area.w == 0, area
	}
	x, y := max(0, needed.x-shadowPageSize), max(0, needed.y-shadowPageSize)
	right := min(lightDepthMapWidth, needed.x+needed.w+shadowPageSize)
	bottom := min(lightDepthMapHeight, needed.y+needed.h+shadowPageSize)
	e.coverage = shadowUpdate{x: x, y: y, w: right - x, h: bottom - y}
	return false, shadowUpdate{}
}

// Return true for a complete hit. A zero rectangle on a miss means clear
// and rebuild the whole map. Shadow damage and culling use the original
// 4096-wide logical grid throughout, even at reduced texture resolution.
func (e *webSunEntry) plan(pool *geometryPool, view RenderViewFrame, pass *RenderPassGroup, m matrix.Mat4) (bool, shadowUpdate) {
	old := e.frame
	e.frame = 0
	v := view.Key()
	if v == nil {
		return false, shadowUpdate{}
	}
	v.mutex.RLock()
	enabled := v.geometry.staticShadows && !v.geometry.frozen && v.geometry.mode == GeometryShaded
	v.mutex.RUnlock()
	if !enabled || pool.uploaded != 0 || pool.streaming.FlushedPages != 0 || len(pool.reads) != 0 || len(pool.queue) != 0 {
		return false, shadowUpdate{}
	}
	// Reuse the local shadow journal: model and mask edits, deformation,
	// instance membership, shader animation and explicit invalidations
	// all follow the same rules as point and spot shadows.
	damage := e.history.damage(view, pass)
	full := damage.all || old == 0 || old+1 != pool.frame || e.matrix != m ||
		e.settings != pool.settings || e.evictions != pool.evictions
	e.frame, e.matrix, e.settings, e.evictions = pool.frame, m, pool.settings, pool.evictions
	if full {
		return false, shadowUpdate{}
	}
	var area shadowUpdate
	for _, box := range damage.boxes {
		if !area.includeShadowBox(m, box) {
			return false, shadowUpdate{}
		}
	}
	return area.w == 0, area
}

// Convert once at the raster boundary. All valid page edges are exact
// multiples of each supported texel scale.
func (s *webSunShadows) patch(b *webGPU, depth *webTexture, area shadowUpdate, globals webRange, cascade int) webPass {
	if !s.clear.Truthy() {
		module := b.device.Call("createShaderModule", webDict{"label": "clear sun shadow region", "code": webClearShadowTile})
		s.clear = b.device.Call("createRenderPipeline", webDict{
			"layout":       "auto",
			"vertex":       webDict{"module": module, "entryPoint": "vsMain"},
			"depthStencil": webDict{"format": depth.format, "depthWriteEnabled": true, "depthCompare": "always"},
		})
	}
	encoder := b.encoder.Call("beginRenderPass", webDict{
		"colorAttachments":       []any{},
		"depthStencilAttachment": webDict{"view": depth.view, "depthLoadOp": "load", "depthStoreOp": "store"},
	})
	scale := lightDepthMapWidth / depth.width
	encoder.Call("setScissorRect", area.x/scale, area.y/scale, area.w/scale, area.h/scale)
	encoder.Call("setPipeline", s.clear)
	encoder.Call("draw", 3)
	return webPass{b: b, encoder: encoder, globals: globals, cascade: cascade, depth: depth, width: depth.width, height: depth.height}
}

func (b *webGPU) drawSun(device *GPUDevice, view RenderViewFrame, lights LightsForRender, capture *viewLights, cascade int, globals webRange, pass *RenderPassGroup) error {
	rp := &pass.renderPass.construction
	limit := webShadowLimit(view.Options.Lighting.Detail)
	w, h := min(rp.Width, limit), min(rp.Height, limit)
	depth := b.resize(&b.shadows[cascade], w, h, "depth16unorm", 2)
	if b.sun.cache == nil {
		b.sun.cache = make(map[*webTexture]*webSunEntry)
	}
	entry := b.sun.cache[depth]
	if entry == nil {
		entry = new(webSunEntry)
		b.sun.cache[depth] = entry
	}
	m := lights.Lights[lights.directionalShadowLightIndex()].lightSpaceMatrix[cascade]
	hit, area := entry.plan(&device.geometry, view, pass, m)
	if w != limit || h != limit {
		capture = nil
	}
	hit, area = entry.crop(webSunCoverage(view, capture, cascade, m, b.depth), hit, area)
	stats := &device.passes.geometry
	if hit {
		stats.CachedCascades++
		stats.ShadowPagesReused += shadowPages
		return nil
	}
	var p webPass
	if area.w != 0 && w == limit && h == limit {
		p = b.sun.patch(b, depth, area, globals, cascade)
		device.passes.shadowUpdate = area
		stats.LocalCascades++
		stats.ShadowPagesUpdated += area.pages()
		stats.ShadowPagesReused += shadowPages - area.pages()
	} else {
		p = b.beginPass(nil, depth, globals, cascade, [4]float32{}, false)
		if r := entry.coverage; r.w > 0 && r.pages() < shadowPages {
			scale := lightDepthMapWidth / depth.width
			p.encoder.Call("setScissorRect", r.x/scale, r.y/scale, r.w/scale, r.h/scale)
			device.passes.shadowUpdate = r
		}
		stats.FullCascades++
		stats.ShadowPagesUpdated += shadowPages
	}
	p.device, p.view, p.lights = device, &view, lights
	// Use the existing explicit projection path, as for local shadow faces.
	// This avoids a per-vertex light search for a CPU-selected cascade.
	binary.LittleEndian.PutUint32(p.push[:], ^uint32(cascade))
	projection := packMat4(m)
	copy(p.push[16:], webBytes(projection[:]))
	err := p.groups(pass, view)
	p.encoder.Call("end")
	device.passes.shadowUpdate = shadowUpdate{}
	if err != nil {
		entry.frame = 0
	}
	return err
}
