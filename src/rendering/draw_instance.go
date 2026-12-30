/******************************************************************************/
/* draw_instance.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"bytes"
	"log/slog"
	"reflect"
	"slices"
	"sync/atomic"
	"unsafe"

	"kaijuengine.com/build"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
)

// drawDiag gates logging of the instance-buffer write guard. The guard itself
// (skip a write that would run past the mapped buffer) is always on so a sizing
// bug degrades to a missed draw instead of a SIGBUS/SIGSEGV. TEMP diagnostic.
var drawDiag = build.Debug
var drawDiagCount atomic.Int64

type ViewCuller interface {
	IsInView(box geometry.AABB) bool
	ViewChanged() bool
}

type renderViewFrustumCamera interface {
	Frustum() geometry.Frustum
	IsDirty() bool
}

type renderViewCameraCuller struct {
	extra   ViewCuller
	version uint64
	frustum geometry.Frustum
	valid   bool
	changed bool
}

func (c *renderViewCameraCuller) IsInView(box geometry.AABB) bool {
	return box.IntersectsFrustum(c.frustum) && (c.extra == nil || c.extra.IsInView(box))
}

func (c *renderViewCameraCuller) ViewChanged() bool {
	return c.changed
}

func (c *renderViewCameraCuller) forView(o *RenderViewOptions, fallback ViewCuller) ViewCuller {
	changed := c.version != o.visibilityVersion || (o.worldVisibility != nil && o.worldVisibility.ViewChanged())
	c.extra, c.version = o.worldVisibility, o.visibilityVersion
	test := c.forCamera(o.Camera, fallback)
	c.changed = c.changed || changed
	return test
}

func (c *renderViewCameraCuller) forCamera(camera any, fallback ViewCuller) ViewCuller {
	// Keep the usual path free of interface-to-interface type assertions.
	if snapshot, ok := camera.(*cameras.SnapshotCamera); ok {
		return c.forFrustum(snapshot.Frustum())
	}
	if culler, ok := camera.(ViewCuller); ok {
		c.valid = false
		return culler
	}
	if camera, ok := camera.(renderViewFrustumCamera); ok {
		return c.forFrustum(camera.Frustum())
	}
	c.valid = false
	return fallback
}

func (c *renderViewCameraCuller) forFrustum(f geometry.Frustum) ViewCuller {
	// The snapshot object can be reused or reordered between frames.
	// Compare the planes actually consumed by this group, once per view.
	c.changed = !c.valid || f != c.frustum
	c.frustum, c.valid = f, true
	return c
}

type DrawInstance interface {
	Base() *ShaderDataBase
	SkinningHeader() *SkinnedShaderDataHeader
	Destroy()
	IsDestroyed() bool
	Activate()
	Deactivate()
	IsInView() bool
	Size() int
	SetModel(model matrix.Mat4)
	UpdateModel(viewCuller ViewCuller, container geometry.AABB)
	DataPointer() unsafe.Pointer
	// UpdateBoundData prepares the data at BoundDataPointer and reports
	// whether the renderer should copy it for this draw. The renderer may
	// call this method multiple times per frame, including for shadow
	// cascades and picking passes before the surface draws. Repeated calls
	// with unchanged inputs must produce the same pose. Advance animation
	// time in the game update loop.
	UpdateBoundData() bool
	BoundDataPointer() unsafe.Pointer
	InstanceBoundDataSize() int
	setTransform(transform *matrix.Transform)
	SelectLights(lights LightsForRender)
	addShadow(shadow DrawInstance)
	renderBounds() geometry.AABB
}

func ReflectDuplicateDrawInstance(target DrawInstance) DrawInstance {
	val := reflect.ValueOf(target)
	if !val.IsValid() {
		return nil
	}
	newVal := reflect.New(val.Elem().Type()).Elem()
	newVal.Set(val.Elem())
	dupe := newVal.Addr().Interface().(DrawInstance)
	if dynamic, ok := dupe.(*PropertyDrawInstance); ok {
		dynamic.record = slices.Clone(dynamic.record)
		dynamic.selection = nil
		if dynamic.skin != nil {
			dynamic.skin = &SkinnedShaderDataHeader{}
		}
	}
	// Native records embed the header, property records own it by pointer.
	// Preserve the pose until the receiving mesh installs its own hierarchy.
	if dst, src := dupe.SkinningHeader(), target.SkinningHeader(); dst != nil && dst != src {
		*dst = SkinnedShaderDataHeader{jointTransforms: slices.Clone(src.jointTransforms)}
	}
	base := dupe.Base()
	// The receiving entity will supply its own activity and linked passes.
	base.entityInactive = false
	base.rvtHidden = 0
	base.shadows = nil
	base.viewCullStates = nil
	// The copy reports to the group it is added to, not the original's.
	base.journal, base.owner, base.dataChanged = nil, nil, false
	return dupe
}

func LinkDrawInstanceLifecycle(owner, follower DrawInstance) {
	if owner == nil || follower == nil {
		return
	}
	if owner.IsDestroyed() {
		follower.Destroy()
		return
	}
	owner.addShadow(follower)
}

// ShaderBaseDataSize is the packed mat4 prefix, independent of CPU precision.
const ShaderBaseDataSize = uintptr(mat4Size)

type ShaderDataBase struct {
	aabb            geometry.AABB
	destroyed       bool
	deactivated     bool
	entityInactive  bool
	rvtHidden       int // One suppression per virtual texture writer binding.
	viewCulled      bool
	sprite          bool
	uiPaintReplaced bool // The ordered UI pass owns the visible copy.
	dataChanged     bool // See MarkDataChanged.
	viewCullStates  map[*RenderView]bool
	shadows         []DrawInstance
	transform       *matrix.Transform
	// journal and owner are set while the instance belongs to a group, so it
	// can report changes to it; see draw_instance_retained.go.
	journal *captureJournal
	owner   DrawInstance
	// model must stay the last field: DataPointer points at it, and the
	// fields of the type embedding ShaderDataBase follow it in the data.
	InitModel matrix.Mat4
	model     matrix.Mat4
}

type ShaderDataCombine struct {
	ShaderDataBase
	Color matrix.Color
}

func (t ShaderDataCombine) Size() int {
	return int(ShaderBaseDataSize +
		unsafe.Sizeof(ShaderDataCombine{}.Color))
}

func NewShaderDataBase() ShaderDataBase {
	sdb := ShaderDataBase{}
	sdb.Setup()
	return sdb
}

func (s *ShaderDataBase) Setup() {
	s.SetModel(matrix.Mat4Identity())
}

func (s *ShaderDataBase) SelectLights(lights LightsForRender) {}
func (s *ShaderDataBase) Transform() *matrix.Transform        { return s.transform }

func (s *ShaderDataBase) Base() *ShaderDataBase                    { return s }
func (s *ShaderDataBase) SkinningHeader() *SkinnedShaderDataHeader { return nil }
func (s *ShaderDataBase) IsDestroyed() bool                        { return s.destroyed }

func (s *ShaderDataBase) CancelDestroy() {
	if s.destroyed {
		s.destroyed = false
		s.noteMembershipChange()
	}
}

func (s *ShaderDataBase) isActive() bool {
	return !s.deactivated && !s.entityInactive && s.rvtHidden == 0
}
func (s *ShaderDataBase) IsInView() bool { return s.isActive() && !s.viewCulled }
func (s *ShaderDataBase) IsInViewForView(view *RenderView) bool {
	if s.viewCullStates != nil {
		if culled, ok := s.viewCullStates[view]; ok {
			return s.isActive() && !culled
		}
	}
	return s.IsInView()
}

// SetSprite opts into per-view pixel snapping without modifying the transform.
func (s *ShaderDataBase) SetSprite(enabled bool) { s.sprite = enabled }

func (s *ShaderDataBase) Model() matrix.Mat4     { return s.model }
func (s *ShaderDataBase) ModelPtr() *matrix.Mat4 { return &s.model }

// MarkDataChanged records that the instance's shader data or UI paint
// placement changed since the renderer last captured it. The renderer may
// keep its copy of an ordered UI instance, one with a UIPaintPlacement, until
// this is called, so code that writes those instances must call it after
// every change, before the frame is captured.
func (s *ShaderDataBase) MarkDataChanged() {
	if s.journal != nil {
		s.journal.markChanged(s)
		return
	}
	s.dataChanged = true
}

// DataChanged reports whether MarkDataChanged was called since the last
// ClearDataChanged.
func (s *ShaderDataBase) DataChanged() bool { return s.dataChanged }

// ClearDataChanged forgets earlier MarkDataChanged calls, once the renderer
// has captured the instance's data.
func (s *ShaderDataBase) ClearDataChanged() { s.dataChanged = false }

func (s *ShaderDataBase) Destroy() {
	if !s.destroyed {
		s.destroyed = true
		s.noteMembershipChange()
	}
	for i := range s.shadows {
		s.shadows[i].Destroy()
	}
}

func (s *ShaderDataBase) Activate() {
	if s.deactivated {
		s.deactivated = false
		s.noteMembershipChange()
	}
	for i := range s.shadows {
		s.shadows[i].Activate()
	}
}

func (s *ShaderDataBase) Deactivate() {
	if !s.deactivated {
		s.deactivated = true
		s.noteMembershipChange()
	}
	for i := range s.shadows {
		s.shadows[i].Deactivate()
	}
}

// SetEntityActive gates this draw and linked passes independently of the
// draw's own Activate and Deactivate calls.
func (s *ShaderDataBase) SetEntityActive(active bool) {
	inactive := !active
	if s.entityInactive == inactive {
		return
	}
	s.entityInactive = inactive
	s.noteMembershipChange()
	for _, shadow := range s.shadows {
		shadow.Base().SetEntityActive(active)
	}
}

// HiddenForVirtualTexture reports a suppression requested by any live writer.
func (s *ShaderDataBase) HiddenForVirtualTexture() bool { return s.rvtHidden > 0 }

// HideForVirtualTexture suppresses this drawing and its linked passes
// independently of entity activity and spatial drawing admission. Each
// writer releases only its own suppression when its projection changes.
func (s *ShaderDataBase) HideForVirtualTexture() func() {
	s.changeRVTVisibility(1)
	held := true
	return func() {
		if held {
			held = false
			s.changeRVTVisibility(-1)
		}
	}
}

func (s *ShaderDataBase) changeRVTVisibility(delta int) {
	s.rvtHidden += delta
	s.noteMembershipChange()
	for _, shadow := range s.shadows {
		shadow.Base().changeRVTVisibility(delta)
	}
}

// noteMembershipChange tells a group retaining this instance that the
// instances it draws may have changed.
func (s *ShaderDataBase) noteMembershipChange() {
	if s.journal != nil {
		s.journal.noteMembership()
	}
}

func (s *ShaderDataBase) setTransform(transform *matrix.Transform) {
	s.transform = transform
	s.forceUpdateTransformModel()
	if s.transform != nil {
		s.transform.SetDirty()
	}
}

func (s *ShaderDataBase) addShadow(shadow DrawInstance) {
	s.shadows = append(s.shadows, shadow)
	if s.rvtHidden > 0 {
		shadow.Base().changeRVTVisibility(s.rvtHidden)
	}
	shadow.Base().SetEntityActive(!s.entityInactive)
	if s.deactivated {
		shadow.Deactivate()
	}
}

func (s *ShaderDataBase) SetModel(model matrix.Mat4) {
	s.InitModel = model
	if s.transform == nil {
		s.model = model
	}
}

func (s *ShaderDataBase) forceUpdateTransformModel() {
	if s.transform == nil {
		return
	}
	s.model = matrix.Mat4Multiply(s.InitModel, s.transform.WorldMatrix())
}

func (s *ShaderDataBase) UpdateModel(viewCuller ViewCuller, container geometry.AABB) {
	s.UpdateModelForView(nil, viewCuller, container)
}

func (s *ShaderDataBase) updateModelBounds(container geometry.AABB) bool {
	recalcCulling := false
	if s.transform != nil && (s.transform.IsDirty() || s.viewCullStates == nil) {
		s.forceUpdateTransformModel()
		bounds := container.Transform(s.model)
		if bounds != s.aabb {
			// A different view may have been hidden while the model moved.
			clear(s.viewCullStates)
			s.aabb = bounds
		}
		recalcCulling = true
	} else if s.transform == nil {
		// A directly written model has no transform dirty flag. Recompute
		// its world bounds every frame so culling follows the model.
		// Static placement groups use an identity template for the main
		// pass and each shadow cascade. Their bounds are already in place.
		s.aabb = container
		if s.model != matrix.Mat4Identity() {
			s.aabb = container.Transform(s.model)
		}
		recalcCulling = true
	}
	if s.viewCullStates == nil {
		s.viewCullStates = make(map[*RenderView]bool)
	}
	return recalcCulling
}

func (s *ShaderDataBase) UpdateModelForView(view *RenderView, viewCuller ViewCuller, container geometry.AABB) bool {
	recalcCulling := s.updateModelBounds(container)
	previous, known := s.viewCullStates[view]
	culled := previous
	if viewCuller == nil {
		culled = false
	} else if recalcCulling || !known || viewCuller.ViewChanged() {
		culled = !viewCuller.IsInView(s.aabb)
	}
	if !known || previous != culled {
		s.viewCullStates[view] = culled
	}
	if view == nil {
		s.viewCulled = culled
	}
	return s.isActive() && !culled
}

func (s *ShaderDataBase) renderBounds() geometry.AABB { return s.aabb }

func (s *ShaderDataBase) DataPointer() unsafe.Pointer {
	return unsafe.Pointer(&s.model[0])
}

func (s *ShaderDataBase) UpdateBoundData() bool { return false }

func (s *ShaderDataBase) BoundDataPointer() unsafe.Pointer { return nil }

func (s *ShaderDataBase) InstanceBoundDataSize() int { return 0 }

type InstanceCopyData struct {
	byteMapping [maxFramesInFlight]unsafe.Pointer
	padding     int
	length      int
}

func InstanceCopyDataNew(padding int) InstanceCopyData {
	return InstanceCopyData{
		padding: padding,
	}
}

type DrawInstanceViewState struct {
	// Static and virtual shadow casters use a separate visibility stream for
	// the local atlas. Their sun-cropped stream may be in use by the same frame.
	localCaster *DrawInstanceViewState
	localBounds localCasterBounds
	localPoses  []localShadowPose
	packer      instancePacker
	InstanceDriverData
	vfx               *vfxView
	litSurface        *VFXSurface
	static            *staticInstanceView
	culler            renderViewCameraCuller
	rawData           InstanceCopyData
	boundInstanceData []InstanceCopyData
	visible           []DrawInstance
	visibleAt         []int32 // where each visible instance was in the group's Instances when collected
	geometry          geometryDrawState
	visibleCount      int
	frameData         DrawInstanceFrameData
	lastInstanceCount uintptr
	retained          retainedCapture
	paint             paintOrder
	upload            uploadTracker
}

type DrawInstanceFrameData struct {
	uiOrder []UIPaintPlacement
	// uiOrderGen changes whenever uiOrder's contents may have changed. It
	// comes from uiOrderGenerations, so it is unique across view states.
	uiOrderGen uint64
	// uiMoved lists the uiOrder indexes whose Bounds changed since the
	// ordered UI pass last read them, and uiMovedAll is set when it would
	// list too many, or uiOrder was captured again. The pass of the
	// state's view empties both under Drawings' lock, which captures also
	// take: it is the only reader.
	uiMoved    []uint32
	uiMovedAll bool
	// revision changes whenever raw does, and damage covers the last
	// change for shadow caches (see shadowDamage).
	revision uint64
	damage   shadowDamage
	// raw holds the captured instances packed, instanceSize bytes each,
	// independent of Vulkan's aligned instance stride. The render thread
	// lays them out at the GPU's stride as it uploads them (see
	// uploadTracker).
	raw          []byte
	bound        [][]byte
	models       []matrix.Mat4
	visibleCount int
	ready        bool
}

func NewDrawInstanceViewState(dataSize int) DrawInstanceViewState {
	return DrawInstanceViewState{
		rawData:           InstanceCopyDataNew(dataSize % 16),
		boundInstanceData: make([]InstanceCopyData, 0),
	}
}

type DrawInstanceGroup struct {
	Mesh *Mesh
	InstanceDriverData
	static            *StaticInstances
	MaterialInstance  *Material
	Layer             RenderLayerMask
	viewCuller        ViewCuller
	Instances         []DrawInstance
	rawData           InstanceCopyData
	boundInstanceData []InstanceCopyData
	viewStates        map[*RenderView]*DrawInstanceViewState
	instanceSize      int
	visibleCount      int
	sort              int
	destroyed         bool
	hasOrderedUI      bool
	shadowCaster      bool
	skipShadows       bool
	pixelSprites      bool
	spriteBatch       bool
	spriteSurface     *VFXSurface
	spriteLighting    *VFXLighting
	spriteMotion      *Material
	spriteResolution  VFXResolution
	gpuSprites        bool
	spriteCapacity    int
	// journal collects changes reported by the group's instances, and round
	// is the capture in progress; see draw_instance_retained.go.
	journal *captureJournal
	round   captureRound
}

func NewDrawInstanceGroup(mesh *Mesh, dataSize int, viewCuller ViewCuller) DrawInstanceGroup {
	return DrawInstanceGroup{
		Mesh:              mesh,
		Instances:         make([]DrawInstance, 0),
		rawData:           InstanceCopyDataNew(dataSize % 16),
		boundInstanceData: make([]InstanceCopyData, 0),
		viewStates:        make(map[*RenderView]*DrawInstanceViewState),
		instanceSize:      dataSize,
		destroyed:         false,
		viewCuller:        viewCuller,
	}
}

func (d *DrawInstanceGroup) AlterPadding(blockSize int) {
	newPadding := 0
	remainder := d.instanceSize % blockSize
	if remainder != 0 {
		newPadding = blockSize - remainder
	}
	if d.rawData.padding != newPadding {
		d.rawData.padding = newPadding
		d.rawData.length = d.TotalSize()
	}
}

func (d *DrawInstanceGroup) IsEmpty() bool {
	return len(d.Instances) == 0
}

func (d *DrawInstanceGroup) EffectiveLayer() RenderLayerMask {
	return normalizeRenderLayerMask(d.Layer)
}

func (d *DrawInstanceGroup) MatchesLayer(mask RenderLayerMask) bool {
	return d.EffectiveLayer()&mask != 0
}

func (d *DrawInstanceGroup) IsReady() bool {
	// TODO:  Check if textures are ready?
	return d.Mesh.IsReady() && !d.IsEmpty()
}

func (d *DrawInstanceGroup) TotalSize() int {
	return len(d.Instances) * (d.instanceSize + d.rawData.padding)
}

func (d *DrawInstanceGroup) viewStateForView(view *RenderView) *DrawInstanceViewState {
	if d.viewStates == nil {
		d.viewStates = make(map[*RenderView]*DrawInstanceViewState)
	}
	if state, ok := d.viewStates[view]; ok {
		return state
	}
	state := NewDrawInstanceViewState(d.instanceSize)
	state.rawData.length = d.rawData.length
	state.rawData.padding = d.rawData.padding
	state.boundInstanceData = make([]InstanceCopyData, len(d.boundInstanceData))
	for i := range d.boundInstanceData {
		state.boundInstanceData[i].padding = d.boundInstanceData[i].padding
		state.boundInstanceData[i].length = d.boundInstanceData[i].length
	}
	d.viewStates[view] = &state
	return &state
}

func (d *DrawInstanceGroup) syncViewStateTemplates() {
	for _, state := range d.viewStates {
		state.rawData.padding = d.rawData.padding
		state.rawData.length = d.rawData.length
		if len(state.boundInstanceData) < len(d.boundInstanceData) {
			state.boundInstanceData = klib.SliceSetLen(state.boundInstanceData, len(d.boundInstanceData))
		}
		for i := range d.boundInstanceData {
			state.boundInstanceData[i].padding = d.boundInstanceData[i].padding
			state.boundInstanceData[i].length = d.boundInstanceData[i].length
		}
	}
}

func (d *DrawInstanceGroup) AddInstance(instance DrawInstance) {
	d.pixelSprites = d.pixelSprites || instance.Base().sprite
	if batch, ok := instance.(*SpriteBatch); ok {
		d.spriteBatch = true
		d.spriteSurface = batch.Surface
		d.spriteLighting = batch.Lighting
		d.spriteMotion = batch.Motion
		d.spriteResolution = batch.Resolution
		d.gpuSprites = batch.GPU != nil
		d.spriteCapacity += cap(batch.Sprites)
	}
	// Determine the optional paint capability at registration. The 3D
	// path avoids probing every instance in every cascade and camera.
	if !d.hasOrderedUI {
		_, d.hasOrderedUI = instance.(orderedUIInstance)
	}
	// Only the built-in depth records have a known, rigid vertex transform.
	switch instance.(type) {
	case *LightShadowShaderData, *maskedShadowShaderData:
		d.shadowCaster = (len(d.Instances) == 0 || d.shadowCaster) && d.instanceSize == instance.Size()
	default:
		d.shadowCaster = false
	}
	d.Instances = append(d.Instances, instance)
	d.rawData.length = d.TotalSize()
	d.trackInstance(instance)
	for _, b := range d.MaterialInstance.drawBuffers() {
		if len(d.boundInstanceData) <= b.Binding {
			d.boundInstanceData = klib.SliceSetLen(d.boundInstanceData, b.Binding+1)
		}
		d.boundInstanceData[b.Binding].length = b.Stride()
	}
	d.syncViewStateTemplates()
}

func (d *DrawInstanceGroup) AnyVisible() bool  { return d.visibleCount > 0 }
func (d *DrawInstanceGroup) VisibleCount() int { return d.visibleCount }
func (d *DrawInstanceGroup) AnyVisibleForView(view *RenderView) bool {
	return d.viewStateForView(view).visibleCount > 0
}
func (d *DrawInstanceGroup) VisibleCountForView(view *RenderView) int {
	return d.viewStateForView(view).visibleCount
}

func (d *DrawInstanceGroup) VisibleSize() int {
	return d.visibleCount * (d.instanceSize + d.rawData.padding)
}

// Bound buffers are sparse by descriptor binding. Only the declared binding
// has a stride. Never read beyond the CPU payload or write a vacant slot.
func (d *DrawInstanceGroup) updateBoundData(state *DrawInstanceViewState, index, binding int, instance DrawInstance, frame int) {
	nb := &state.boundBuffers[binding]
	if nb.stride == 0 || packedJoints(binding, nb.stride) || index >= nb.capacity || instance.InstanceBoundDataSize() != nb.stride {
		return
	}
	base := state.boundInstanceData[binding].byteMapping[frame]
	if base != nil && instance.UpdateBoundData() {
		if ptr := instance.BoundDataPointer(); ptr != nil {
			klib.Memcpy(unsafe.Add(base, nb.stride*index), ptr, uint64(nb.stride))
		}
	}
}

// collectVisibleInstancesForView lists the instances that draw in view, and
// where each is in the group's Instances, and removes destroyed instances
// from the group. The others keep their order, which an ordered UI group
// keeps close to paint order (see sortPaintOrder). It reports whether every
// remaining instance can be retained (see instanceRetainable).
func (d *DrawInstanceGroup) collectVisibleInstancesForView(state *DrawInstanceViewState,
	view *RenderView, isolated bool, viewCuller ViewCuller, lights LightsForRender) bool {
	clear(state.visible)
	state.visible = state.visible[:0]
	state.visibleAt = state.visibleAt[:0]
	retainable := true
	count := 0
	for _, instance := range d.Instances {
		instanceBase := instance.Base()
		if instanceBase.IsDestroyed() {
			d.untrackInstance(instanceBase)
			continue
		}
		d.Instances[count] = instance
		count++
		retainable = retainable && d.instanceRetainable(instance)
		if !d.visibleInView(instance, view, isolated, viewCuller) {
			continue
		}
		instance.SelectLights(lights)
		state.visible = append(state.visible, instance)
		state.visibleAt = append(state.visibleAt, int32(count-1))
	}
	if count < len(d.Instances) {
		d.rawData.length = count * (d.instanceSize + d.rawData.padding)
		clear(d.Instances[count:])
		d.Instances = d.Instances[:count]
		d.syncViewStateTemplates()
	}
	return retainable
}

// visibleInView reports whether instance draws in view, updating its culling
// state for the view. A native instance the UI paint replaced draws nothing.
// Only a group that registered an ordered UI instance probes for one, so
// the 3D path does not pay for it in every cascade and camera.
func (d *DrawInstanceGroup) visibleInView(instance DrawInstance, view *RenderView, isolated bool, viewCuller ViewCuller) bool {
	base := instance.Base()
	if base.destroyed || base.uiPaintReplaced {
		return false
	}
	if d.hasOrderedUI {
		if paint, ok := instance.(orderedUIInstance); ok {
			if !uiPaintDrawsInView(paint.UIPaintPlacement().View, view, isolated) {
				return false
			}
		}
	}
	// A shadow pass shares its instance with the camera. It needs every
	// active caster, even outside the camera, but must never publish that
	// answer as camera visibility for the next stationary frame.
	if mat := d.MaterialInstance; viewCuller == nil && mat != nil && mat.renderPass != nil && mat.renderPass.IsShadowPass() {
		base.updateModelBounds(d.Mesh.Bounds())
		return base.isActive()
	}
	return base.UpdateModelForView(view, viewCuller, d.Mesh.Bounds())
}

// uiPaintDrawsInView reports whether an ordered UI instance owned by owner
// draws in view. An owned instance draws only in its isolated view; an
// unowned one draws in every view that is not isolated.
func uiPaintDrawsInView(owner, view *RenderView, isolated bool) bool {
	if owner != nil {
		return owner == view
	}
	return !isolated
}

func (d *DrawInstanceGroup) UpdateData(device *GPUDevice, frame int, lights LightsForRender) {
	d.UpdateDataForView(device, frame, lights, nil)
}

// GPU placement culling and light-space caster selection both require
// candidates that may lie outside the camera's own frustum.
func (d *DrawInstanceGroup) bypassCameraCulling() bool {
	mat := d.MaterialInstance
	// A marker expands in clip space. Its world-space mesh bounds can be
	// outside a pane while part of the icon is still visible.
	return d.static != nil || (mat != nil && (mat.shaderInfo.DrawInstanceData == "world_marker" ||
		(mat.renderPass != nil && mat.renderPass.IsShadowPass())))
}

func (d *DrawInstanceGroup) UpdateDataForView(device *GPUDevice, frame int, lights LightsForRender, view *RenderView) {
	defer tracing.NewRegion("DrawInstanceGroup.UpdateData").End()
	state := d.viewStateForView(view)
	if d.spriteBatch && !state.frameData.ready {
		var camera any
		if view != nil {
			camera = view.Camera()
		}
		d.captureSprites(state, camera)
	}
	if state.frameData.ready {
		if d.gpuSprites {
			// The GPU computes visibility and writes the instance data. Only
			// the candidate count is known without a readback.
			state.visibleCount = state.frameData.visibleCount
			return
		}
		d.applyCapturedDataForView(device, frame, state)
		return
	}
	base := state.rawData.byteMapping[frame]
	offset := uintptr(0)
	state.visibleCount = 0
	state.geometry.models = state.geometry.models[:0]
	instanceIndex := 0
	viewCuller := d.viewCuller
	if d.bypassCameraCulling() {
		viewCuller = nil
	} else if view != nil && d.EffectiveLayer() != RenderLayerUI {
		opts := view.Options()
		viewCuller = state.culler.forView(&opts, d.viewCuller)
	}
	// The mapped buffers no longer match a captured copy.
	state.upload.invalidate()
	isolated := d.hasOrderedUI && view != nil && view.Options().UIIsolation
	d.collectVisibleInstancesForView(state, view, isolated, viewCuller, lights)
	if state.generatedSets && len(state.boundBuffers) > jointBinding {
		b := &state.boundBuffers[jointBinding]
		if b.stride == jointHeaderSize {
			base := state.boundInstanceData[jointBinding].byteMapping[frame]
			if base == nil || !packJointBuffer(unsafe.Slice((*byte)(base), b.size), state.visible) {
				d.visibleCount = 0
				return
			}
		}
	}
	for _, instance := range state.visible {
		instanceBase := instance.Base()
		if state.generatedSets {
			for binding := range state.boundBuffers {
				d.updateBoundData(state, instanceIndex, binding, instance, frame)
			}
		}
		if drawDiag {
			// Guard against writing past the mapped instance buffer. The buffer
			// was allocated for state.lastInstanceCount instances of
			// state.instanceBuffer.size bytes each; base is its frame mapping. A
			// nil base or an offset past capacity means the buffer geometry
			// disagrees with what we're about to write (e.g. a shader whose
			// reflected instance stride is smaller than the instance data) — skip
			// this write rather than fault. Use continue (NOT break) so the loop
			// keeps scanning and the destroyed-instance compaction above still
			// runs for the remaining instances; breaking here orphaned destroyed
			// instances, leaking them into the group every frame.
			// capBytes is only known when the buffer was sized via resizeBuffers
			// (size>0); guard the overrun check on it so manually-mapped buffers
			// (e.g. tests) aren't falsely skipped. A nil base always skips.
			capBytes := state.instanceBuffer.size * uintptr(state.lastInstanceCount)
			if base == nil || (capBytes > 0 && offset+uintptr(d.instanceSize) > capBytes) {
				if drawDiagCount.Add(1)%120 == 1 {
					slog.Warn("DrawInstanceGroup.UpdateDataForView: skipping out-of-bounds instance write (shader/instance stride mismatch?)",
						"frame", frame, "baseNil", base == nil,
						"offset", uint64(offset), "instanceSize", d.instanceSize,
						"padding", state.rawData.padding, "stride", d.instanceSize+state.rawData.padding,
						"capBytes", uint64(capBytes), "iSize", uint64(state.instanceBuffer.size),
						"lastInstanceCount", state.lastInstanceCount,
						"writtenSoFar", instanceIndex, "instances", len(d.Instances),
						"layer", int(d.EffectiveLayer()), "hasView", view != nil)
				}
				continue
			}
		}
		to := unsafe.Pointer(uintptr(base) + offset)
		klib.Memcpy(to, state.packer.pointer(instance, d.instanceSize), uint64(d.instanceSize))
		offset += uintptr(d.instanceSize + state.rawData.padding)
		state.visibleCount++
		instanceIndex++
		if d.Mesh.virtual != nil {
			state.geometry.models = append(state.geometry.models, instanceBase.model)
		}
	}
	d.visibleCount = state.visibleCount
	d.bindInstanceDriverData(state)
	if len(d.Instances) == 0 {
		device.LogicalDevice.DestroyGroup(d)
		d.destroyed = true
	}
}

// CaptureDataForView copies the data of the instances that draw in view, for
// the render thread to upload. A retained group (see
// draw_instance_retained.go) copies only what changed since its last capture.
func (d *DrawInstanceGroup) CaptureDataForView(lights LightsForRender, view RenderViewFrame) {
	if d.destroyed {
		return
	}
	defer tracing.NewRegion("DrawInstanceGroup.CaptureData").End()
	state := d.viewStateForView(view.Key())
	d.syncCapturePadding(state)
	if d.spriteBatch {
		d.captureSprites(state, view.Camera())
		return
	}
	// UI groups cull with their own culler, and shadow and static groups
	// with none (see bypassCameraCulling). The camera's culler is kept in the
	// view state, so selecting it does not allocate.
	viewCuller := d.viewCuller
	if d.bypassCameraCulling() {
		viewCuller = nil
	} else if d.EffectiveLayer() != RenderLayerUI {
		viewCuller = state.culler.forView(&view.Options, d.viewCuller)
	}
	isolated := d.hasOrderedUI && view.Key() != nil && view.Options.UIIsolation
	var pixels cameras.PixelLayout
	var cam cameras.Camera
	if !d.shadowCaster && d.EffectiveLayer() != RenderLayerUI && d.pixelSprites {
		cam, _ = view.Camera().(cameras.Camera)
		pixels = cameras.LayoutOf(cam)
	}
	if pixels.Active() || !d.captureRetainedChanges(state, view.Key(), isolated, viewCuller, lights) {
		d.captureAll(state, view.Key(), isolated, viewCuller, lights, cam, pixels)
	}
	d.visibleCount = state.visibleCount
}

// captureAll copies the data of every instance that draws in view. It
// compares each instance's bytes with its captured copy, since gameplay can
// write them directly even when neither the transform nor the camera
// changed. A capture that changed nothing leaves the frame slots as they
// are; any change has every slot rewritten whole (see uploadTracker).
func (d *DrawInstanceGroup) captureAll(state *DrawInstanceViewState, view *RenderView,
	isolated bool, viewCuller ViewCuller, lights LightsForRender, cam cameras.Camera, pixels cameras.PixelLayout) {
	size := d.instanceSize
	state.frameData.uiOrder = state.frameData.uiOrder[:0]
	state.frameData.uiMoved = state.frameData.uiMoved[:0]
	state.frameData.uiMovedAll = true
	state.frameData.models = state.frameData.models[:0]
	state.visibleCount = 0
	retainable := d.collectVisibleInstancesForView(state, view, isolated, viewCuller, lights)
	if len(state.frameData.bound) < len(state.boundInstanceData) {
		state.frameData.bound = make([][]byte, len(state.boundInstanceData))
	}
	for i := range state.boundInstanceData {
		stride := state.boundInstanceData[i].length
		if packedJoints(i, stride) {
			need := jointBufferBytes(state.visible)
			if need < 0 {
				slog.Error("invalid joint palette size")
				state.frameData.visibleCount, state.frameData.ready = 0, true
				return
			}
			buf := state.frameData.bound[i]
			if cap(buf) < need {
				buf = make([]byte, need)
			}
			state.frameData.bound[i] = buf[:need]
			if !packJointBuffer(buf[:need], state.visible) {
				slog.Error("joint palette size changed during capture")
				state.frameData.visibleCount, state.frameData.ready = 0, true
				return
			}
			continue
		}
		need := len(state.visible) * stride
		if cap(state.frameData.bound[i]) < need {
			state.frameData.bound[i] = make([]byte, 0, need)
		}
		state.frameData.bound[i] = state.frameData.bound[i][:0]
	}
	need := len(state.visible) * size
	previous := state.frameData.raw
	changed := len(previous) != need
	// Studio depth passes reuse surface instances, so their Go types alone
	// cannot identify them as rigid casters. Check the compiled variant.
	rigid := d.shadowCaster || (d.MaterialInstance != nil && d.MaterialInstance.Shader.clipsShadowDepth())
	track := rigid && state.frameData.ready && d.static == nil &&
		d.Mesh != nil && !d.Mesh.dynamic && len(state.frameData.bound) == 0
	damage := shadowDamage{from: state.frameData.revision, regions: state.frameData.damage.regions}
	if damage.regions != nil {
		damage.regions.count = 0
	}
	// No extra per-instance work in a view with only a sun.
	damage.split = track && len(lights.Lights) != 0 && (len(lights.Lights) > 1 || lights.Lights[0].Type() != LightTypeDirectional)
	// Capture the removed tail before resizing. A removal may also have
	// moved another instance into the middle of the packed records.
	for at := need; track && at < len(previous); at += size {
		track = damage.include(d.Mesh.bounds, previous[at:])
	}
	if cap(state.frameData.raw) < need {
		// The new copy starts as the old one, so the comparisons below
		// (and the shadow damage they skip) still see the last capture.
		state.frameData.raw = append(make([]byte, 0, need), previous...)
	}
	state.frameData.raw = state.frameData.raw[:need]
	for _, instance := range state.visible {
		if d.hasOrderedUI {
			if ordered, ok := instance.(orderedUIInstance); ok {
				state.frameData.uiOrder = append(state.frameData.uiOrder, ordered.UIPaintPlacement())
			}
		}
		if len(state.boundInstanceData) > 0 {
			for binding := range state.boundInstanceData {
				d.captureBoundData(state, binding, instance)
			}
		}
		start := state.visibleCount * size
		dst := state.frameData.raw[start : start+size]
		base := instance.Base()
		snap := base.sprite && pixels.Active()
		var saved matrix.Mat4
		if snap {
			// Only the captured model is offset, never the transform or culling bounds.
			bounds := d.Mesh.Bounds()
			anchor := base.model.TransformPoint(bounds.Min())
			saved = base.model
			base.model.Translate(pixels.SpriteOffset(cam, anchor))
		}
		src := unsafe.Slice((*byte)(state.packer.pointer(instance, size)), size)
		// Past the previous capture, the bytes are left from an older one.
		if start >= len(previous) || !bytes.Equal(dst, src) {
			if track {
				track = damage.compare(d.Mesh.bounds, previous, start, src)
			}
			copy(dst, src)
			changed = true
		}
		if snap {
			base.model = saved
		}
		state.visibleCount++
		if d.Mesh.virtual != nil {
			state.frameData.models = append(state.frameData.models, base.model)
		}
	}
	// Sorting moves records the comparisons above did not see move.
	if lo, hi := d.sortPaintOrder(state); lo < hi {
		changed, track = true, false
	}
	damage.valid = damage.valid && track
	state.frameData.damage = damage
	if changed {
		// A whole capture may move any instance, so every slot is rewritten
		// whole; only a retained capture uploads single instances.
		state.frameData.revision++
		state.upload.invalidate()
	}
	state.frameData.visibleCount = state.visibleCount
	state.frameData.ready = true
	if d.journal != nil {
		state.frameData.uiOrderGen = uiOrderGenerations.Add(1)
	}
	d.retainCapture(state, !pixels.Active() && retainable && len(state.boundInstanceData) == 0, isolated)
}

func (d *DrawInstanceGroup) syncCapturePadding(state *DrawInstanceViewState) {
	state.rawData.padding = d.rawData.padding
	state.rawData.length = d.rawData.length
	if len(state.boundInstanceData) < len(d.boundInstanceData) {
		state.boundInstanceData = klib.SliceSetLen(state.boundInstanceData, len(d.boundInstanceData))
	}
	for i := range d.boundInstanceData {
		state.boundInstanceData[i].padding = d.boundInstanceData[i].padding
		state.boundInstanceData[i].length = d.boundInstanceData[i].length
	}
}

func (d *DrawInstanceGroup) captureBoundData(state *DrawInstanceViewState, binding int, instance DrawInstance) {
	size := state.boundInstanceData[binding].length
	if size == 0 || packedJoints(binding, size) {
		return
	}
	// Preserve instance order even if a draw cannot supply its record.
	start := len(state.frameData.bound[binding])
	state.frameData.bound[binding] = append(state.frameData.bound[binding], make([]byte, size)...)
	if size == instance.InstanceBoundDataSize() && instance.UpdateBoundData() {
		if ptr := instance.BoundDataPointer(); ptr != nil {
			copyFromPointer(state.frameData.bound[binding][start:], ptr, size)
		}
	}
}

func (d *DrawInstanceGroup) applyCapturedDataForView(device *GPUDevice, frame int, state *DrawInstanceViewState) {
	if state.generatedSets {
		if !d.uploadCapturedInstances(frame, state) {
			state.visibleCount, d.visibleCount = 0, 0
			return
		}
		for binding := range state.boundBuffers {
			b := &state.boundBuffers[binding]
			if b.stride == 0 {
				continue
			}
			if binding >= len(state.frameData.bound) || state.frameData.visibleCount > b.capacity {
				state.visibleCount, d.visibleCount = 0, 0
				return
			}
			payload := state.frameData.bound[binding]
			minimum := b.stride * state.frameData.visibleCount
			base := state.boundInstanceData[binding].byteMapping[frame]
			if base == nil || uintptr(len(payload)) > b.size || len(payload) < minimum ||
				(len(payload) != minimum && !packedJoints(binding, b.stride)) {
				state.visibleCount, d.visibleCount = 0, 0
				return
			}
			copyToPointer(base, payload)
		}
	}
	state.visibleCount = state.frameData.visibleCount
	// The capture barrier protects both slices through command recording.
	state.geometry.models = state.frameData.models
	d.visibleCount = state.visibleCount
	d.bindInstanceDriverData(state)
	if len(d.Instances) == 0 {
		device.LogicalDevice.DestroyGroup(d)
		d.destroyed = true
	}
}

// uploadCapturedInstances copies into frame slot's mapped instance buffer
// the captured instances the slot lacks (see uploadTracker), laid out at the
// GPU's instance stride. It reports false when the slot's buffer cannot hold
// the capture: the slot draws nothing this frame, and is rewritten whole
// once it can.
func (d *DrawInstanceGroup) uploadCapturedInstances(frame int, state *DrawInstanceViewState) bool {
	if !state.upload.needs(frame) {
		return true
	}
	// The first resize may run after capture. Use the actual GPU layout here,
	// including on the first submission and after a shader layout change.
	base := state.rawData.byteMapping[frame]
	stride := int(state.instanceBuffer.size)
	count := state.frameData.visibleCount
	if count > 0 && (base == nil || stride < d.instanceSize || count > state.instanceCapacity.Capacity()) {
		state.upload.drop(frame)
		return false
	}
	state.upload.apply(frame, base, state.frameData.raw, d.instanceSize, stride)
	return true
}

// copyInstances copies the packed instances [first, end) of src, size bytes
// each, into dst, where they lie stride bytes apart. The padding between
// them is left as it is.
func copyInstances(dst unsafe.Pointer, src []byte, first, end, size, stride int) {
	if first >= end {
		return
	}
	if stride == size {
		copyToPointer(unsafe.Add(dst, first*size), src[first*size:end*size])
		return
	}
	out := unsafe.Slice((*byte)(unsafe.Add(dst, first*stride)), (end-first-1)*stride+size)
	for i := first; i < end; i++ {
		copy(out[(i-first)*stride:], src[i*size:(i+1)*size])
	}
}

func copyFromPointer(dst []byte, src unsafe.Pointer, size int) {
	if src == nil || size <= 0 {
		return
	}
	copy(dst, unsafe.Slice((*byte)(src), size))
}

func copyToPointer(dst unsafe.Pointer, src []byte) {
	if dst == nil || len(src) == 0 {
		return
	}
	copy(unsafe.Slice((*byte)(dst), len(src)), src)
}

func (d *DrawInstanceGroup) Clear() {
	if d.destroyed {
		return
	}
	for i := range d.Instances {
		d.Instances[i].Destroy()
	}
}

func (d *DrawInstanceGroup) DestroyViewState(device *GPUDevice, view *RenderView) {
	if d.viewStates != nil {
		if state, ok := d.viewStates[view]; ok {
			if device != nil {
				device.LogicalDevice.destroyGroupViewState(state)
			}
			delete(d.viewStates, view)
		}
	}
	for i := range d.Instances {
		base := d.Instances[i].Base()
		if base.viewCullStates != nil {
			delete(base.viewCullStates, view)
		}
	}
}

func (d *DrawInstanceGroup) Destroy(device *GPUDevice) {
	if d.destroyed {
		return
	}
	d.Clear()
	d.Instances = klib.WipeSlice(d.Instances)
	d.Mesh = nil
	d.MaterialInstance = nil
	device.LogicalDevice.DestroyGroup(d)
	d.viewStates = nil
}

// SetUIPaintReplaced transfers painting of a native UI instance to its CSS pass.
func (s *ShaderDataBase) SetUIPaintReplaced(replaced bool) {
	if s.uiPaintReplaced != replaced {
		s.uiPaintReplaced = replaced
		s.noteMembershipChange()
	}
}

// UIPaintPlacement is snapshotted alongside instance bytes. View identifies an
// isolated compositing target. A nil View participates in ordinary UI views.
type UIPaintPlacement struct {
	View           *RenderView
	RootZ          float32
	Manager, Order uint64
	// Node is the scroll node whose content space the instance's data is
	// in (see ui_nodes.go).
	Node      uint32
	Axes      [UIPaintAxes]matrix.Vec4
	ExtraAxes []matrix.Vec4 // immutable clip planes beyond the shader push-constant budget
	// Bounds holds what the instance can draw on, in its node's content
	// space: min x, min y, max x, max y. The ordered UI pass leaves out
	// instances that their node clips away entirely (see ui_visible.go),
	// and draws instances whose bounds are apart in either order (see
	// ui_batch.go), so Bounds must hold every pixel the instance can touch,
	// with a margin for the GPU's rounding. A zero Bounds is unknown and
	// left out only by a clip that holds nothing. An instance whose Bounds
	// is unknown, empty or not finite is always drawn in paint order.
	Bounds matrix.Vec4
}
type orderedUIInstance interface{ UIPaintPlacement() UIPaintPlacement }
