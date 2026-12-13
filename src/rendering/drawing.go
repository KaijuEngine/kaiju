/******************************************************************************/
/* drawing.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"cmp"
	"log/slog"
	"slices"
	"sync"

	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
)

// Drawing represents a renderable entity in the engine. It bundles together
// the material, mesh, shader instance data, transform, sorting order, and an
// optional view culler used during rendering.
type Drawing struct {
	// Static supplies immutable world matrices in place of Transform. Each
	// static draw has one shader template and its own visibility stream.
	Static *StaticInstances
	// SkipShadows omits this caster from every cascade without changing its shared material.
	SkipShadows bool
	// Material defines the visual appearance and render pass for the drawing.
	Material *Material
	// Mesh contains the geometry to be rendered.
	Mesh *Mesh
	// ShaderData holds per‑instance data for the shader (e.g., uniforms).
	ShaderData DrawInstance
	// Transform specifies the transform this drawing follows.
	Transform *matrix.Transform
	// Sort determines the draw order within a render pass.
	Sort int
	// Layer controls which render views include this drawing. Zero maps to world.
	Layer RenderLayerMask
	// ViewCuller optionally culls the drawing based on the view frustum.
	ViewCuller ViewCuller
}

// IsValid reports whether the Drawing is properly configured for rendering.
// A Drawing is considered valid if it has a non-nil Material. This check is
// used before submitting the drawing to the render pipeline.
func (d *Drawing) IsValid() bool {
	return d.Material != nil
}

func (d *Drawing) EffectiveLayer() RenderLayerMask {
	return normalizeRenderLayerMask(d.Layer)
}

func (d *Drawing) MatchesLayer(mask RenderLayerMask) bool {
	return d.EffectiveLayer()&mask != 0
}

type RenderPassGroup struct {
	renderPass *RenderPass
	draws      []ShaderDraw
	layers     RenderLayerMask
}

func (d *RenderPassGroup) MatchesLayer(mask RenderLayerMask) bool {
	return d.layers&mask != 0
}

// A group can acquire new layer bindings without changing its pass order.
// Rebuild the union only when recycling a slot removes a previous layer.
func (d *RenderPassGroup) rebuildLayers() {
	d.layers = 0
	for i := range d.draws {
		for j := range d.draws[i].instanceGroups {
			d.layers |= d.draws[i].instanceGroups[j].EffectiveLayer()
		}
	}
}

func (d *RenderPassGroup) activeForView(view *RenderViewFrame) bool {
	return d.MatchesLayer(view.LayerMask()) && (!view.Options.UIIsolation || d.renderPass.construction.Name == "ui_css")
}

type Drawings struct {
	renderPassGroups []RenderPassGroup
	plan             []passStep
	captureViews     []RenderViewFrame
	backDraws        []Drawing
	mutex            sync.RWMutex
}

// Compile the stable part of the schedule on topology changes. One group
// per pass is guaranteed by PreparePending. Keep indices instead of pointers
// into groups so their backing array can grow.
type passStep struct {
	group   int
	shadow  bool
	cascade int
}

func (d *Drawings) compilePasses() {
	d.plan = d.plan[:0]
	for i := range d.renderPassGroups {
		rp := d.renderPassGroups[i].renderPass
		cascade, ok := shadowCascadeIndex(rp.construction.Name)
		if !ok {
			cascade = -1
		}
		d.plan = append(d.plan, passStep{i, rp.IsShadowPass(), cascade})
	}
	slices.SortStableFunc(d.plan, func(a, b passStep) int {
		return cmp.Compare(d.renderPassGroups[a.group].renderPass.construction.Sort, d.renderPassGroups[b.group].renderPass.construction.Sort)
	})
	if err := orderPassDependencies(d.plan, d.renderPassGroups); err != nil {
		slog.Error("invalid render pass dependencies", "error", err)
	}
}

// Owned by the device's render thread, separate from update-side capture.
type passScratch struct {
	shadowUpdate      shadowUpdate
	shadowEye         matrix.Vec3
	shadowEyeOverride bool
	shadowCache       [MaxCascades]staticShadowEntry
	shadowFailed      bool
	geometry          GeometryStats
	views             []RenderViewFrame
	drawn             []*RenderPass
	shadows           [MaxLocalLights]TextureId
}

func NewDrawings() Drawings {
	return Drawings{
		renderPassGroups: make([]RenderPassGroup, 0),
		backDraws:        make([]Drawing, 0),
		mutex:            sync.RWMutex{},
	}
}

func (d *Drawings) HasDrawings() bool { return len(d.renderPassGroups) > 0 }

func (d *Drawings) matchGroup(sd *ShaderDraw, dg *Drawing) int {
	defer tracing.NewRegion("Drawings.matchGroup").End()
	idx := -1
	if dg.Static != nil {
		for i := range sd.instanceGroups {
			if sd.instanceGroups[i].destroyed {
				return i
			}
		}
		return idx
	}
	for i := 0; i < len(sd.instanceGroups) && idx < 0; i++ {
		g := &sd.instanceGroups[i]
		if g.static == nil && g.Mesh == dg.Mesh &&
			g.EffectiveLayer() == dg.EffectiveLayer() &&
			(g.MaterialInstance == dg.Material || g.MaterialInstance.Root.Value() == dg.Material) {
			idx = i
		}
	}
	return idx
}

func (d *RenderPassGroup) findShaderDraw(material *Material) (*ShaderDraw, bool) {
	defer tracing.NewRegion("Drawings.RenderPassGroup").End()
	rootMat := material
	if rootMat.Root.Value() != nil {
		rootMat = rootMat.Root.Value()
	}
	for i := range d.draws {
		mat := d.draws[i].material
		if mat.Root.Value() != nil {
			mat = mat.Root.Value()
		}
		if mat == rootMat {
			return &d.draws[i], true
		}
	}
	return nil, false
}

func (d *Drawings) findRenderPassGroup(renderPass *RenderPass) (*RenderPassGroup, bool) {
	defer tracing.NewRegion("Drawings.findRenderPassGroup").End()
	for i := range d.renderPassGroups {
		if d.renderPassGroups[i].renderPass == renderPass {
			return &d.renderPassGroups[i], true
		}
	}
	return nil, false
}

func (d *Drawings) addToRenderPassGroup(drawing *Drawing, rpGroup *RenderPassGroup) bool {
	defer tracing.NewRegion("Drawings.addToRenderPassGroup").End()
	draw, ok := rpGroup.findShaderDraw(drawing.Material)
	if !ok {
		newDraw := NewShaderDraw(drawing.Material)
		rpGroup.draws = append(rpGroup.draws, newDraw)
		draw = &rpGroup.draws[len(rpGroup.draws)-1]
	}
	if drawing.Static != nil && (drawing.Static.mesh != drawing.Mesh || drawing.Transform != nil || drawing.ShaderData.InstanceBoundDataSize() != 0 || drawing.EffectiveLayer() == RenderLayerUI || drawing.Material.HasTransparentSuffix()) {
		panic("static instances require their original mesh and an opaque or masked world drawing with no transform or per-instance bound data")
	}
	drawing.ShaderData.setTransform(drawing.Transform)
	idx := d.matchGroup(draw, drawing)
	if idx >= 0 && !draw.instanceGroups[idx].destroyed {
		draw.instanceGroups[idx].AddInstance(drawing.ShaderData)
	} else {
		group := NewDrawInstanceGroup(drawing.Mesh, drawing.ShaderData.Size(), drawing.ViewCuller)
		group.static = drawing.Static
		group.Layer = drawing.EffectiveLayer()
		group.MaterialInstance = drawing.Material
		group.AddInstance(drawing.ShaderData)
		group.MaterialInstance.Textures = drawing.Material.Textures
		group.sort = drawing.Sort
		rpGroup.layers |= group.Layer
		if idx >= 0 {
			oldLayers := draw.instanceGroups[idx].EffectiveLayer()
			draw.instanceGroups[idx] = group
			if oldLayers&^group.Layer != 0 {
				rpGroup.rebuildLayers()
			}
		} else {
			draw.AddInstanceGroup(group)
		}
	}
	return !ok
}

func (d *Drawings) PreparePending(shadowCascades uint8) {
	defer tracing.NewRegion("Drawings.PreparePending").End()
	d.mutex.Lock()
	defer d.mutex.Unlock()
	recompile := false
	for i := 0; i < len(d.backDraws); i++ {
		drawing := &d.backDraws[i]
		rpGroup, ok := d.findRenderPassGroup(drawing.Material.renderPass)
		if !ok {
			d.renderPassGroups = append(d.renderPassGroups, RenderPassGroup{
				renderPass: drawing.Material.renderPass,
			})
			rpGroup = &d.renderPassGroups[len(d.renderPassGroups)-1]
		}
		if d.addToRenderPassGroup(drawing, rpGroup) {
			recompile = true
		}
		if drawing.Material.CastsShadows && !drawing.SkipShadows {
			for i := range min(shadowCascades, MaxCascades) {
				d.backDraws = append(d.backDraws, lightTransformDrawingToDepth(drawing, i))
			}
		}
	}
	d.backDraws = klib.WipeSlice(d.backDraws)
	if recompile || len(d.plan) != len(d.renderPassGroups) {
		d.compilePasses()
	}
}

func (d *Drawings) CaptureFrameData(lights LightsForRender, views []RenderViewFrame) {
	defer tracing.NewRegion("Drawings.CaptureFrameData").End()
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.captureViews = appendDrawViews(d.captureViews[:0], views)
	views = d.captureViews
	defer clear(views)
	shadowLightIndex := lights.directionalShadowLightIndex()
	for i := range views {
		layerMask := views[i].LayerMask()
		for _, step := range d.plan {
			if step.shadow && shadowLightIndex < 0 {
				continue
			}
			rpGroup := &d.renderPassGroups[step.group]
			if !rpGroup.activeForView(&views[i]) {
				continue
			}
			for k := range rpGroup.draws {
				draw := &rpGroup.draws[k]
				for g := range draw.instanceGroups {
					if draw.instanceGroups[g].MatchesLayer(layerMask) {
						draw.instanceGroups[g].CaptureDataForView(lights, views[i])
					}
				}
			}
		}
	}
}

func (d *Drawings) AddDrawing(drawing Drawing) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	drawing.Layer = drawing.EffectiveLayer()
	if p := drawing.Material.PrepassMaterial.Value(); p != nil {
		cpy := drawing
		cpy.Material = p
		d.backDraws = append(d.backDraws, cpy)
	}
	d.backDraws = append(d.backDraws, drawing)
	if drawing.Mesh == nil || drawing.Material == nil {
		panic("no")
	}
}

func (d *Drawings) AddDrawings(drawings []Drawing) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	normalized := make([]Drawing, len(drawings))
	for i := range drawings {
		normalized[i] = drawings[i]
		normalized[i].Layer = normalized[i].EffectiveLayer()
		if p := normalized[i].Material.PrepassMaterial.Value(); p != nil {
			cpy := normalized[i]
			cpy.Material = p
			d.backDraws = append(d.backDraws, cpy)
		}
	}
	d.backDraws = append(d.backDraws, normalized...)
	for i := range normalized {
		if normalized[i].Mesh == nil || normalized[i].Material == nil {
			panic("no")
		}
	}
}

func (d *Drawings) Render(device *GPUDevice, lights LightsForRender, views []RenderViewFrame) {
	defer tracing.NewRegion("Drawings.Render").End()
	d.mutex.RLock()
	defer d.mutex.RUnlock()
	if len(d.renderPassGroups) == 0 {
		return
	}
	scratch := &device.passes
	scratch.views = appendDrawViews(scratch.views[:0], views)
	views = scratch.views
	defer clear(views)
	shadows := scratch.shadows[:]
	clear(shadows)
	shadowLightIndex := lights.directionalShadowLightIndex()
	for _, step := range d.plan {
		rp := d.renderPassGroups[step.group].renderPass
		if step.shadow && shadowLightIndex < 0 {
			continue
		}
		if !rp.Buffer.IsValid() {
			if step.shadow {
				clear(scratch.shadowCache[:])
			}
			if err := rp.Recontstruct(device); err != nil {
				slog.Error("failed to reconstruct render pass", "renderPass", rp.construction.Name, "error", err)
				continue
			}
		}
		if !rp.Buffer.IsValid() {
			slog.Error("skipping render pass with invalid framebuffer", "renderPass", rp.construction.Name)
			continue
		}
		if step.cascade >= 0 && step.cascade < len(shadows) {
			shadows[step.cascade] = rp.textures[0].TextureId
		}
	}
	for _, view := range views {
		scratch.geometry = GeometryStats{}
		device.collectShadowFeedback(view.Key(), &scratch.geometry)
		viewLights := lights
		if state := device.globalUniformsForView(view.Key()); state != nil {
			viewLights.Lights = state.lights.values[:state.lights.count]
		}
		if v := view.Key(); v != nil {
			projection := view.geometryProjection()
			v.mutex.Lock()
			if !v.geometry.frozen || v.geometry.projection.pixelScale == 0 {
				v.geometry.projection = projection
			}
			v.mutex.Unlock()
		}
		target := view.Target()
		if target != nil {
			if err := device.PrepareRenderTarget(target); err != nil {
				slog.Error("failed to prepare render target", "target", target.Name(), "error", err)
				continue
			}
		}
		drawnPasses := scratch.drawn[:0]
		layerMask := view.LayerMask()
		for _, step := range d.plan {
			rpGroup := &d.renderPassGroups[step.group]
			rp := rpGroup.renderPass
			if !rp.Buffer.IsValid() || (step.shadow && shadowLightIndex < 0) {
				continue
			}
			if !rpGroup.activeForView(&view) {
				continue
			}
			if step.shadow && step.cascade >= 0 && step.cascade < MaxCascades {
				// Keep the stored depth descriptor in shadows. A cache hit
				// records no render pass, clear, or compute dispatch.
				if device.drawShadow(view, rpGroup, viewLights, shadowLightIndex, step.cascade) {
					scratch.geometry.CachedCascades++
					continue
				}
			} else {
				device.DrawView(rp, rpGroup.draws, viewLights, shadows, view, layerMask)
			}
			drawnPasses = append(drawnPasses, rp)
		}
		// Publish once per view. The update thread may read the previous
		// frame while this thread is still recording a partial selection.
		if v := view.Key(); v != nil {
			v.mutex.Lock()
			v.geometry.stats = scratch.geometry
			v.geometry.shadows.add(&scratch.geometry)
			v.mutex.Unlock()
		}
		if len(drawnPasses) == 0 {
			continue
		}
		if target != nil {
			device.BlitTargetsToRenderTarget(drawnPasses, target, view)
		} else {
			device.BlitTargets(drawnPasses)
		}
		clear(drawnPasses)
		scratch.drawn = drawnPasses[:0]
	}
}

func renderViewsForDraw(views []RenderViewFrame) []RenderViewFrame {
	return appendDrawViews(nil, views)
}

func appendDrawViews(targetViews, views []RenderViewFrame) []RenderViewFrame {
	var defaultView RenderViewFrame
	var firstSwapchainView RenderViewFrame
	hasLiveViews := false
	for i := range views {
		if views[i].IsDestroyed() {
			continue
		}
		hasLiveViews = true
		if !views[i].IsEnabled() {
			continue
		}
		if views[i].Target() != nil {
			targetViews = append(targetViews, views[i])
			continue
		}
		if views[i].Name() == DefaultRenderViewName {
			defaultView = views[i]
		} else if firstSwapchainView.View == nil {
			firstSwapchainView = views[i]
		}
	}
	swapchainView := defaultView
	if swapchainView.View == nil {
		swapchainView = firstSwapchainView
	}
	if swapchainView.View == nil {
		if hasLiveViews {
			return targetViews
		}
		view := newRenderView(RenderViewOptions{
			Name:      DefaultRenderViewName,
			LayerMask: RenderLayerAll,
			Clear:     true,
		}, 0)
		swapchainView = newRenderViewFrame(view)
	}
	return append(targetViews, swapchainView)
}

func (d *Drawings) Destroy(device *GPUDevice) {
	defer tracing.NewRegion("Drawings.Destroy").End()
	for i := range d.renderPassGroups {
		for j := range d.renderPassGroups[i].draws {
			d.renderPassGroups[i].draws[j].Destroy(device)
		}
	}
	d.backDraws = klib.WipeSlice(d.backDraws)
	d.renderPassGroups = klib.WipeSlice(d.renderPassGroups)
	d.plan = nil
	d.captureViews = nil
}

func (d *Drawings) DestroyViewState(device *GPUDevice, view *RenderView) {
	defer tracing.NewRegion("Drawings.DestroyViewState").End()
	if view == nil {
		return
	}
	d.mutex.Lock()
	defer d.mutex.Unlock()
	for i := range d.renderPassGroups {
		for j := range d.renderPassGroups[i].draws {
			draw := &d.renderPassGroups[i].draws[j]
			for k := range draw.instanceGroups {
				draw.instanceGroups[k].DestroyViewState(device, view)
			}
		}
	}
}

func (d *Drawings) Clear() {
	defer tracing.NewRegion("Drawings.Clear").End()
	for i := range d.renderPassGroups {
		for j := range d.renderPassGroups[i].draws {
			d.renderPassGroups[i].draws[j].Clear()
		}
	}
}
