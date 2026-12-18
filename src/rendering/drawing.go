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
	// Order isolates a composited draw from ordinary material batching.
	// Ordered surfaces draw after the ordinary groups in their render pass.
	Order *DrawOrder
	// ViewModel projects an ordered instance for each camera at capture time.
	// It must leave the simulation transform unchanged.
	ViewModel ViewModel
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
	renderPass     *RenderPass
	draws          []ShaderDraw
	layers         RenderLayerMask
	requiredLayers RenderLayerMask // Attachment clears needed even without geometry.
	orderDirty     bool
	dynamicOrder   bool
}

type ViewModel func(matrix.Mat4, any, DrawInstance) matrix.Mat4

// DrawOrder uses a persistent tie breaker. A strict less-depth picking pass
// needs the opposite order since the first fragment wins coincident depths.
type DrawOrder struct {
	Layer, Order     int32
	LayerName, Group string
	GroupOrder       int32
	SortY            bool
	SortOrigin       matrix.Vec2
	Y                matrix.Float
	Entity           string
	Part             int
	FrontFirst       bool
}

func (o DrawOrder) rank() int32 {
	if o.Group != "" {
		return o.GroupOrder
	}
	return o.Order
}

func (o *DrawOrder) UpdateY(world matrix.Mat4) {
	if o.SortY {
		o.Y = world.TransformPoint(o.SortOrigin.AsVec3())[1]
	}
}

// CompareDrawOrder puts whole groups beside individual draws at the same
// rank. Inside each group Order and descending world Y break ties.
func CompareDrawOrder(a, b *DrawOrder) int {
	if a == nil || b == nil {
		if a == b {
			return 0
		}
		if a == nil {
			return -1
		}
		return 1
	}
	if a.FrontFirst != b.FrontFirst {
		if a.FrontFirst {
			return -1
		}
		return 1
	}
	order := cmp.Or(cmp.Compare(a.Layer, b.Layer), cmp.Compare(a.LayerName, b.LayerName),
		cmp.Compare(a.rank(), b.rank()), cmp.Compare(a.Group, b.Group), cmp.Compare(a.Order, b.Order),
		cmp.Compare(b.Y, a.Y), cmp.Compare(a.Entity, b.Entity), cmp.Compare(a.Part, b.Part))
	if a.FrontFirst {
		return -order
	}
	return order
}

func (g *RenderPassGroup) orderDraws() {
	if g.dynamicOrder {
		for i := range g.draws {
			draw := &g.draws[i]
			if draw.order == nil || !draw.order.SortY || len(draw.instanceGroups) == 0 || len(draw.instanceGroups[0].Instances) == 0 {
				continue
			}
			t := draw.instanceGroups[0].Instances[0].Base().Transform()
			if t == nil {
				continue
			}
			before := draw.order.Y
			draw.order.UpdateY(t.WorldMatrix())
			g.orderDirty = g.orderDirty || before != draw.order.Y
		}
	}
	if !g.orderDirty {
		return
	}
	g.orderDirty = false
	// Retire slots once the render thread has destroyed their GPU resources.
	g.draws = slices.DeleteFunc(g.draws, func(d ShaderDraw) bool {
		return d.order != nil && len(d.instanceGroups) == 1 && d.instanceGroups[0].destroyed
	})
	g.dynamicOrder = slices.ContainsFunc(g.draws, func(d ShaderDraw) bool { return d.order != nil && d.order.SortY })
	slices.SortStableFunc(g.draws, func(a, b ShaderDraw) int { return CompareDrawOrder(a.order, b.order) })
}

func (d *RenderPassGroup) MatchesLayer(mask RenderLayerMask) bool {
	return (d.layers|d.requiredLayers)&mask != 0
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

// Avoid clearing and sampling an optional pass when no instances survived
// capture. Retire destroyed batches even when the draw is skipped.
func (d *RenderPassGroup) hasVisibleSprites(view RenderViewFrame, device *GPUDevice) bool {
	for i := range d.draws {
		groups := d.draws[i].instanceGroups
		for j := range groups {
			g := &groups[j]
			if !g.MatchesLayer(view.LayerMask()) {
				continue
			}
			if g.IsEmpty() {
				g.retireEmptyStatic(device.LogicalDevice.destroyGroupViewState)
				continue
			}
			// Direct draws may defer capture until UpdateDataForView.
			if state := g.viewStates[view.Key()]; state == nil || !state.frameData.ready || state.frameData.visibleCount > 0 {
				return true
			}
		}
	}
	return false
}

func (view RenderViewFrame) shadowCascadeCount() int {
	if p := view.Options.Lighting; p.MemoryMiB != 0 {
		return p.Cascades()
	}
	if camera := renderViewCameraForGlobals(view, nil); camera != nil {
		return int(camera.NumCSMCascades())
	}
	return MaxCascades
}

type Drawings struct {
	omitNext         *matrix.Transform
	rays             *rayRenderer
	renderPassGroups []RenderPassGroup
	plan             []passStep
	// captureViews is reused by every capture so it does not allocate. The
	// render thread keeps its own list (passScratch.views).
	captureViews []RenderViewFrame
	// backDraws holds the drawings added since the last PreparePending,
	// guarded by pendingMu alone, so adding a drawing never waits for a
	// render, which holds mutex throughout. spareDraws is the list
	// PreparePending last took, kept for reuse.
	backDraws      []Drawing
	spareDraws     []Drawing
	pendingMu      sync.Mutex
	retiredShadows []*DrawInstanceViewState
	mutex          sync.RWMutex
	uiNodes        UINodeTable
}

// UINodes returns the scroll nodes that ordered UI instances are placed by
// (see ui_nodes.go).
func (d *Drawings) UINodes() *UINodeTable { return &d.uiNodes }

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
	shadowDepth         shadowDepthVolume
	shadowCoverage      shadowUpdate
	shadowUpdate        shadowUpdate
	shadowFullSelection bool
	shadowPatches       shadowPatches
	shadowRing          bool
	shadowEye           matrix.Vec3
	shadowEyeOverride   bool
	shadowCache         [MaxCascades]staticShadowEntry
	shadowFailed        bool
	geometry            GeometryStats
	views               []RenderViewFrame
	drawn               []*RenderPass
	shadows             [MaxLocalLights]TextureId
}

func NewDrawings() Drawings {
	return Drawings{
		renderPassGroups: make([]RenderPassGroup, 0),
		backDraws:        make([]Drawing, 0),
		mutex:            sync.RWMutex{},
	}
}

func (d *Drawings) HasDrawings() bool { return len(d.renderPassGroups) > 0 }

// RequireWorldPass schedules the attachment producer even in a scene with
// only transparent effects. An empty shader draw runs the pass clears without
// submitting any geometry. Later opaque drawings join the same pass.
func (d *Drawings) RequireWorldPass(material *Material) {
	d.RequireWorldPassForLayer(material, RenderLayerWorld)
}

// RequireWorldPassForLayer supplies color and depth to isolated views without
// making the world's opaque drawings visible in those views.
func (d *Drawings) RequireWorldPassForLayer(material *Material, layer RenderLayerMask) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	layer = normalizeRenderLayerMask(layer)
	if g, ok := d.findRenderPassGroup(material.renderPass); ok {
		g.requiredLayers |= layer
		return
	}
	d.renderPassGroups = append(d.renderPassGroups, RenderPassGroup{
		renderPass: material.renderPass, requiredLayers: layer,
		draws: []ShaderDraw{NewShaderDraw(material)},
	})
	d.compilePasses()
}

func (d *Drawings) matchGroup(sd *ShaderDraw, dg *Drawing) int {
	defer tracing.NewRegion("Drawings.matchGroup").End()
	idx := -1
	// Each GPU stream owns independent history, state and indirect output.
	batch, sprites := dg.ShaderData.(*SpriteBatch)
	if dg.Static != nil || (sprites && batch.GPU != nil) {
		for i := range sd.instanceGroups {
			if sd.instanceGroups[i].destroyed {
				return i
			}
		}
		return idx
	}
	// Capture copies the group's fixed byte count from every instance.
	size := dg.ShaderData.Size()
	for i := 0; i < len(sd.instanceGroups) && idx < 0; i++ {
		g := &sd.instanceGroups[i]
		if !g.gpuSprites && g.spriteBatch == sprites && g.static == nil && g.Mesh == dg.Mesh &&
			(g.destroyed || g.instanceSize == size) &&
			(!sprites || g.spriteResolution == batch.Resolution && g.spriteMotion == batch.Motion &&
				g.spriteLighting == batch.Lighting && g.spriteSurface.matches(batch.Surface)) &&
			g.EffectiveLayer() == dg.EffectiveLayer() &&
			g.skipShadows == dg.SkipShadows &&
			g.MaterialInstance == dg.Material {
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
		if d.draws[i].order != nil {
			continue
		}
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
	var draw *ShaderDraw
	var ok bool
	if drawing.Order == nil {
		draw, ok = rpGroup.findShaderDraw(drawing.Material)
	}
	if !ok {
		newDraw := NewShaderDraw(drawing.Material)
		newDraw.order = drawing.Order
		if drawing.Order != nil || len(rpGroup.draws) > 0 && rpGroup.draws[len(rpGroup.draws)-1].order != nil {
			rpGroup.orderDirty = true
		}
		rpGroup.draws = append(rpGroup.draws, newDraw)
		draw = &rpGroup.draws[len(rpGroup.draws)-1]
	}
	if drawing.Static != nil && (drawing.Static.mesh != drawing.Mesh || drawing.Transform != nil || drawing.ShaderData.SkinningHeader() != nil || drawing.ShaderData.InstanceBoundDataSize() != 0 || drawing.EffectiveLayer() == RenderLayerUI || drawing.Material.IsTransparent()) {
		panic("static instances require their original mesh and an opaque or masked world drawing with no transform or per-instance bound data")
	}
	drawing.ShaderData.setTransform(drawing.Transform)
	idx := d.matchGroup(draw, drawing)
	if idx >= 0 && !draw.instanceGroups[idx].destroyed {
		draw.instanceGroups[idx].AddInstance(drawing.ShaderData)
	} else {
		group := NewDrawInstanceGroup(drawing.Mesh, drawing.ShaderData.Size(), drawing.ViewCuller)
		group.static = drawing.Static
		group.viewModel = drawing.ViewModel
		group.skipShadows = drawing.SkipShadows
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
	d.pendingMu.Lock()
	pending := d.backDraws
	d.backDraws = d.spareDraws
	d.pendingMu.Unlock()
	recompile := false
	for i := 0; i < len(pending); i++ {
		drawing := &pending[i]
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
		if shadowCascades > 0 && drawing.Material.CastsShadows && !drawing.SkipShadows {
			// The primary camera can change or another view can request more
			// splits. Register all passes against one caster record. The split
			// index is a push constant and each group owns its own view streams.
			var depth Drawing
			for i := range uint8(MaxCascades) {
				if lightDepthMaterial[i].Value() == nil {
					break
				}
				depth = lightTransformDrawingToDepth(drawing, i, depth.ShaderData)
				pending = append(pending, depth)
			}
		}
	}
	d.spareDraws = klib.WipeSlice(pending)
	for i := range d.renderPassGroups {
		d.renderPassGroups[i].orderDraws()
	}
	if recompile || len(d.plan) != len(d.renderPassGroups) {
		d.compilePasses()
	}
}

// CaptureFrameData copies what every view will draw, for the render thread.
// It runs once per frame, as one capture round for every group (see
// draw_instance_retained.go).
func (d *Drawings) CaptureFrameData(lights LightsForRender, views []RenderViewFrame) {
	defer tracing.NewRegion("Drawings.CaptureFrameData").End()
	d.mutex.Lock()
	defer d.mutex.Unlock()
	if d.omitNext != nil {
		defer d.omitForCapture()()
	}
	d.captureViews = appendDrawViews(d.captureViews[:0], views)
	views = d.captureViews
	defer clear(views)
	d.setCaptureRounds(true)
	defer d.setCaptureRounds(false)
	d.uiNodes.capture()
	retireShadows := false
	for i := range views {
		viewLights := views[i].Options.localLights(lights)
		shadowLightIndex := viewLights.directionalShadowLightIndex()
		layerMask := views[i].LayerMask()
		cascades := views[i].shadowCascadeCount()
		var scene *skyScene
		if s := views[i].Options.Lighting.Skylight; s.Active() && s.Mode != "baked" && views[i].Key() != nil {
			scene = &views[i].Key().skyScene
			scene.begin()
		} else if v := views[i].Key(); v != nil && (len(v.skyScene.objects) != 0 || len(v.skyScene.fields) != 0) {
			v.skyScene = skyScene{}
		}
		for _, step := range d.plan {
			if step.shadow && (shadowLightIndex < 0 || step.cascade >= cascades) {
				continue
			}
			rpGroup := &d.renderPassGroups[step.group]
			if !rpGroup.activeForView(&views[i]) {
				continue
			}
			for k := range rpGroup.draws {
				draw := &rpGroup.draws[k]
				for g := range draw.instanceGroups {
					group := &draw.instanceGroups[g]
					if group.MatchesLayer(layerMask) {
						before := len(group.Instances)
						group.CaptureDataForView(viewLights, views[i])
						if scene != nil && !step.shadow {
							scene.add(group)
						}
						if step.cascade == 0 && len(group.Instances) < before {
							retireShadows = true
						}
					}
				}
			}
		}
	}
	if retireShadows {
		d.retireShadowCasters()
	}
	// Keep all ray-specific work out of the per-group capture loop.
	if d.rays != nil {
		d.rays.capture(d, views)
	}
}

// Inactive splits miss normal capture compaction. Sweep only after the
// first split actually lost a caster. Read mutable instances on the capture
// thread and leave disposal of their GPU streams to the render thread.
func (d *Drawings) retireShadowCasters() {
	for _, step := range d.plan {
		if step.cascade <= 0 {
			continue
		}
		p := &d.renderPassGroups[step.group]
		for i := range p.draws {
			groups := p.draws[i].instanceGroups
			for j := range groups {
				g := &groups[j]
				if !g.shadowCaster || g.destroyed {
					continue
				}
				for _, s := range g.viewStates {
					clear(s.visible)
					s.visible = s.visible[:0]
				}
				before := len(g.Instances)
				g.Instances = slices.DeleteFunc(g.Instances, func(s DrawInstance) bool {
					if !s.IsDestroyed() {
						return false
					}
					g.untrackInstance(s.Base())
					return true
				})
				if len(g.Instances) != before {
					g.rawData.length = g.TotalSize()
					g.syncViewStateTemplates()
				}
				g.retireEmptyStatic(func(s *DrawInstanceViewState) {
					d.retiredShadows = append(d.retiredShadows, s)
				})
			}
		}
	}
}

func (d *Drawings) releaseRetiredShadows(device *GPUDevice) {
	for _, s := range d.retiredShadows {
		device.LogicalDevice.destroyGroupViewState(s)
	}
	clear(d.retiredShadows)
	d.retiredShadows = d.retiredShadows[:0]
}

// setCaptureRounds begins or ends a capture round in every group.
func (d *Drawings) setCaptureRounds(begin bool) {
	for i := range d.renderPassGroups {
		for j := range d.renderPassGroups[i].draws {
			groups := d.renderPassGroups[i].draws[j].instanceGroups
			for k := range groups {
				if begin {
					groups[k].beginCaptureRound()
				} else {
					groups[k].endCaptureRound()
				}
			}
		}
	}
}

func (drawing *Drawing) validateRegistration() {
	if drawing.Material == nil {
		panic("drawing requires a material")
	}
	if drawing.Mesh == nil {
		panic("drawing requires a mesh")
	}
}

// A program replacement cannot migrate a draw that hasn't been submitted yet.
// Never register such an old record against the replacement GPU layout. Check
// under pendingMu so a swap cannot intervene between validation and enqueue.
func (drawing *Drawing) prepareRegistration() bool {
	switch v := drawing.ShaderData.(type) {
	case *PropertyDrawInstance:
		if shader := drawing.Material.Shader; shader != nil && v.source != shader.properties && drawing.Material.SelectRoot().programConfig != nil {
			slog.Error("Skipping stale material instance, create it from the current program", "material", drawing.Material.Id)
			return false
		}
	case *materialPickingInstance:
		if v.material() != drawing.Material {
			slog.Error("Skipping stale picking instance, recreate it from the current surface", "material", drawing.Material.Id)
			return false
		}
	}
	drawing.bindPicking()
	drawing.Layer = drawing.EffectiveLayer()
	return true
}

func (d *Drawings) AddDrawing(drawing Drawing) {
	drawing.validateRegistration()
	d.pendingMu.Lock()
	defer d.pendingMu.Unlock()
	if !drawing.prepareRegistration() {
		return
	}
	if p := drawing.Material.PrepassMaterial.Value(); p != nil {
		cpy := drawing
		cpy.Material = p
		d.backDraws = append(d.backDraws, cpy)
	}
	d.backDraws = append(d.backDraws, drawing)
}

func (d *Drawings) AddDrawings(drawings []Drawing) {
	// Check the whole batch before queuing any prepasses.
	for i := range drawings {
		drawings[i].validateRegistration()
	}
	d.pendingMu.Lock()
	defer d.pendingMu.Unlock()
	normalized := make([]Drawing, len(drawings))
	n := 0
	for i := range drawings {
		normalized[n] = drawings[i]
		drawing := &normalized[n]
		if !drawing.prepareRegistration() {
			continue
		}
		n++
		if p := drawing.Material.PrepassMaterial.Value(); p != nil {
			cpy := *drawing
			cpy.Material = p
			d.backDraws = append(d.backDraws, cpy)
		}
	}
	normalized = normalized[:n]
	d.backDraws = append(d.backDraws, normalized...)
}

func (d *Drawings) Render(device *GPUDevice, lights LightsForRender, views []RenderViewFrame) {
	defer tracing.NewRegion("Drawings.Render").End()
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.releaseRetiredShadows(device)
	if len(d.renderPassGroups) == 0 {
		return
	}
	device.uiNodes = d.uiNodes.captured
	scratch := &device.passes
	scratch.views = appendDrawViews(scratch.views[:0], views)
	views = scratch.views
	defer clear(views)
	shadows := scratch.shadows[:]
	// The scene key is shared across normal views. An isolated preview
	// can also need the shadow pass when the scene has no caster.
	sceneShadow := lights.directionalShadowLightIndex()
	hasShadows := sceneShadow >= 0
	if !hasShadows {
		for i := range views {
			o := &views[i].Options
			if o.SkyLightOnly && o.skyKey != nil && views[i].shadowCascadeCount() > 0 {
				hasShadows = true
				break
			}
		}
	}
	for _, step := range d.plan {
		rp := d.renderPassGroups[step.group].renderPass
		if step.shadow && !hasShadows {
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
	}
	for _, view := range views {
		// The pass plan orders shadow writers before receivers. A view
		// that excludes a writer must not sample a previous view's depth.
		clear(shadows)
		scratch.geometry = GeometryStats{}
		device.collectShadowFeedback(view.Key(), &scratch.geometry)
		viewLights, shadowLightIndex := lights, sceneShadow
		if view.Options.SkyLightOnly {
			viewLights = view.Options.localLights(lights)
			shadowLightIndex = viewLights.directionalShadowLightIndex()
		}
		if state := device.globalUniformsForView(view.Key()); state != nil {
			viewLights.Lights = state.lights.values[:state.lights.count]
			device.prepareSkylight(state, view)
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
		cascades := view.shadowCascadeCount()
		for _, step := range d.plan {
			rpGroup := &d.renderPassGroups[step.group]
			rp := rpGroup.renderPass
			if !rp.Buffer.IsValid() || (step.shadow && (shadowLightIndex < 0 || step.cascade >= cascades)) {
				continue
			}
			if !rpGroup.activeForView(&view) {
				continue
			}
			if (rp.construction.Name == distortionPass || rp.construction.Name == reducedPass || rp.construction.Name == "gizmo_overlay" || rp.construction.Name == "editor_selection") && !rpGroup.hasVisibleSprites(view, device) {
				continue
			}
			if step.shadow && step.cascade >= 0 && step.cascade < MaxCascades {
				// Keep the stored depth descriptor even when only the
				// hierarchy feedback runs and no depth pass is needed.
				shadows[step.cascade] = rp.textures[0].TextureId
				if device.drawShadow(view, rpGroup, viewLights, shadowLightIndex, step.cascade) {
					scratch.geometry.CachedCascades++
					continue
				}
			} else {
				device.finishShadowClassification()
				device.DrawView(rp, rpGroup.draws, viewLights, shadows, view, layerMask)
			}
			drawnPasses = append(drawnPasses, rp)
		}
		device.finishShadowClassification()
		// Publish once per view. The update thread may read the previous
		// frame while this thread is still recording a partial selection.
		if t := device.timing.Load(); t != nil && t.active != nil {
			t.active.full += scratch.geometry.FullCascades
			t.active.pages += scratch.geometry.ShadowPagesUpdated
			t.active.dispatches += scratch.geometry.ShadowStaticDispatches
		}
		if v := view.Key(); v != nil {
			v.mutex.Lock()
			v.geometry.stats = scratch.geometry
			v.geometry.shadows.add(&scratch.geometry)
			v.geometry.occlusion.add(&scratch.geometry.Static)
			v.mutex.Unlock()
		}
		scratch.drawn = drawnPasses
		if len(drawnPasses) == 0 {
			continue
		}
		// Capture exactly the attachments offered to this view's receivers.
		// Shadow caches and layer masks can omit passes from drawnPasses.
		if view.Options.Lighting.Atmosphere.ShaftsActive() {
			if state := device.globalUniformsForView(view.Key()); state != nil {
				copy(state.lights.atmosphere.shadows[:], shadows)
			}
		}
		if target != nil {
			device.BlitTargetsToRenderTarget(drawnPasses, target, view)
		} else {
			// Presentation also depends on the active camera in game windows.
			device.blitViewTargets(drawnPasses, view)
		}
		clear(drawnPasses)
		scratch.drawn = drawnPasses[:0]
	}
}

// renderViewsForDraw returns the enabled views that render to targets, then
// the one view that renders to the swap chain.
func renderViewsForDraw(views []RenderViewFrame) []RenderViewFrame {
	return appendDrawViews(nil, views)
}

// appendDrawViews is renderViewsForDraw appending to targetViews, so callers
// can reuse a list between frames.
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
	d.releaseRetiredShadows(device)
	for i := range d.renderPassGroups {
		for j := range d.renderPassGroups[i].draws {
			d.renderPassGroups[i].draws[j].Destroy(device)
		}
	}
	d.pendingMu.Lock()
	d.backDraws = klib.WipeSlice(d.backDraws)
	d.pendingMu.Unlock()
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
	if device != nil {
		d.releaseRetiredShadows(device)
	}
	for i := range d.renderPassGroups {
		for j := range d.renderPassGroups[i].draws {
			draw := &d.renderPassGroups[i].draws[j]
			for k := range draw.instanceGroups {
				draw.instanceGroups[k].DestroyViewState(device, view)
			}
		}
	}
	// Views are destroyed on the render thread, which owns the device's
	// kept ordered UI passes.
	device.forgetOrderedUI(view)
}

func (d *Drawings) Clear() {
	defer tracing.NewRegion("Drawings.Clear").End()
	for i := range d.renderPassGroups {
		for j := range d.renderPassGroups[i].draws {
			d.renderPassGroups[i].draws[j].Clear()
		}
	}
}
