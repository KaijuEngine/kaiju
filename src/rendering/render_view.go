/******************************************************************************/
/* render_view.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"slices"
	"sort"
	"sync"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/lighting"
)

const DefaultRenderViewName = "default"

type RenderViewMode int

const (
	RenderViewModeNormal RenderViewMode = iota
	RenderViewModeWireframe
	RenderViewModeUnlit
	RenderViewModeProfile

	RenderViewModeDefault = RenderViewModeNormal
)

// IndirectLighting controls screen-space diffuse lighting on HDR views.
// Radius is in world units. Zero radius disables the pass.
type IndirectLighting struct {
	Radius, Strength, Bounce matrix.Float
}

// SetWorldVisibility installs an optional extra bounds test for normal
// camera draws. Publish changes before capture. A nil culler removes it.
// Shadow candidates, sprites, UI and indirect placements are unaffected.
func (v *RenderView) SetWorldVisibility(test ViewCuller) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.options.worldVisibility = test
	v.options.visibilityVersion++
}

type RenderViewOptions struct {
	worldVisibility       ViewCuller
	visibilityVersion     uint64
	viewport              *viewportState
	skyBake               *lighting.Bake
	probeField            *lighting.ProbeField
	probeSamplingDisabled bool
	skyVersion            uint64
	Lighting              lighting.Profile
	UIIsolation           bool // Render only CSS instances owned by this offscreen view.
	// NativeUI uses the view's camera for UI and rasterizes directly at
	// target resolution on creation and after each InvalidateUI call.
	// Ordinary isolation layers use the window UI camera every frame.
	NativeUI  bool
	Name      string
	Target    *RenderTarget
	Camera    any
	LayerMask RenderLayerMask
	Clear     bool
	Sort      int
	ViewMode  RenderViewMode
	// WorldBackground overrides the opaque pass clear color for views without
	// a sky. Zero alpha preserves the render pass default.
	WorldBackground matrix.Color
	Sky             SkyEnvironment
	// SkyLightOnly replaces the scene lights with one directional
	// key matching Sky. Intended for isolated, non-clustered preview views.
	SkyLightOnly     bool
	skyKey           *[1]Light // Immutable per-view key shared by capture and render.
	IndirectLighting IndirectLighting
	// Deprecated: the renderer selects the light list automatically.
	ClusteredLighting   bool
	TemporalAA          bool
	TemporalAAPaused    bool
	TemporalScale       matrix.Float // Per-axis raster scale for TAA. Zero uses native resolution.
	webWorldScale       matrix.Float
	ShaderTime          matrix.Float
	OverrideShaderTime  bool
	temporalRevision    uint64
	incrementalShadows  bool
	shadowRing          bool
	shadowReceivers     bool
	disableShadowScroll bool
}

type RenderView struct {
	localShadowStats       LocalShadowStats
	uiRevision, uiRendered uint64
	skyScene               skyScene
	skyStats               SkylightStats
	probeStats             ProbeStats
	shadowLimit            *int // Immutable depth allocation for packaged games.
	geometry               geometryViewState
	options                RenderViewOptions
	order                  uint64
	enabled                bool
	destroyed              bool
	mutex                  sync.RWMutex
}

type RenderViewFrame struct {
	uiRevision uint64
	// Only the game output can be fitted. Offscreen views keep their own extents.
	GameArea             image.Rectangle
	SceneSize            image.Point
	shadowBoundsRevision uint64
	View                 *RenderView
	Options              RenderViewOptions
	Order                uint64
	Enabled              bool
	Destroyed            bool
}

func newRenderView(options RenderViewOptions, order uint64) *RenderView {
	options.LayerMask = normalizeRenderLayerMask(options.LayerMask)
	v := &RenderView{
		uiRevision: 1,
		options:    options,
		order:      order,
		enabled:    true,
	}
	if options.Lighting.MemoryMiB != 0 {
		v.options.Lighting = lighting.Profile{}
		v.SetLighting(options.Lighting)
	}
	return v
}

func newRenderViewFrame(view *RenderView) RenderViewFrame {
	if view == nil {
		return RenderViewFrame{}
	}
	view.mutex.RLock()
	defer view.mutex.RUnlock()
	frame := RenderViewFrame{
		uiRevision:           view.uiRevision,
		shadowBoundsRevision: view.geometry.shadowBounds.revision,
		View:                 view,
		Options:              view.options,
		Order:                view.order,
		Enabled:              view.enabled && (!view.options.NativeUI || view.uiRendered != view.uiRevision),
		Destroyed:            view.destroyed,
	}
	// Capture and rendering must agree on the number of shadow passes.
	// Keep the saved profile and all other views intact. Camera movement
	// can otherwise force expensive cascade rebuilds on a slow GPU.
	if d := frame.Options.viewportDisplay(); d != nil && d.reduced && frame.ViewMode() == RenderViewModeNormal &&
		view.geometry.mode == GeometryShaded && !view.geometry.frozen {
		frame.Options.Lighting.Enabled = false
	}
	return frame
}

func (v RenderViewFrame) Name() string {
	if v.Options.Name == "" {
		return DefaultRenderViewName
	}
	return v.Options.Name
}

func (v RenderViewFrame) Target() *RenderTarget { return v.Options.Target }
func (v RenderViewFrame) Camera() any           { return v.Options.Camera }
func (v RenderViewFrame) LayerMask() RenderLayerMask {
	mask := normalizeRenderLayerMask(v.Options.LayerMask)
	if s := v.Options.viewportDisplay(); s != nil && s.hideHelpers {
		mask &^= RenderLayerEditor | RenderLayerEditorCollision | RenderLayerEditorNavigation
	}
	return mask
}
func (v RenderViewFrame) Clear() bool              { return v.Options.Clear }
func (v RenderViewFrame) Sort() int                { return v.Options.Sort }
func (v RenderViewFrame) ViewMode() RenderViewMode { return v.Options.ViewMode }
func (v RenderViewFrame) IsDestroyed() bool        { return v.Destroyed || v.View == nil }
func (v RenderViewFrame) IsEnabled() bool {
	// An offscreen target may have been retired by ProcessPending between
	// frame capture and submission. Never rebuild resources for that frame.
	return v.Enabled && !v.IsDestroyed() && (v.Target() == nil || !v.Target().Destroyed())
}
func (v RenderViewFrame) Key() *RenderView { return v.View }

func (v RenderViewFrame) hasSky() bool {
	p := &v.Options.Lighting
	return (v.Options.Sky.Exposure > 0 || p.Atmosphere.Enabled || p.Reflections.Enabled || p.Post.Enabled) && v.ViewMode() == RenderViewModeNormal && !v.Options.UIIsolation
}

func (v *RenderView) Name() string {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.options.Name
}

func (v *RenderView) Options() RenderViewOptions {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.options
}

func (v *RenderView) Target() *RenderTarget {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.options.Target
}

func (v *RenderView) Camera() any {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.options.Camera
}

func (v *RenderView) SetCamera(camera any) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.options.Camera = camera
}

// SetShaderTime freezes this view's shader clock without pausing simulation.
func (v *RenderView) SetShaderTime(seconds matrix.Float) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.options.ShaderTime, v.options.OverrideShaderTime = seconds, true
}

func (v *RenderView) ClearShaderTime() {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.options.ShaderTime, v.options.OverrideShaderTime = 0, false
}

// SetSkyEnvironment enables linear PBR shading and sky composition for this
// view when Exposure is positive. A zero value restores legacy output.
func (v *RenderView) SetSkyEnvironment(env SkyEnvironment) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.options.Sky = env
	v.options.skyKey = nil
}

// SetIsolatedSky supplies a local directional light without adding it to
// the scene. Snapshots retain their own key as the artist rotates the sun.
func (v *RenderView) SetIsolatedSky(device *GPUDevice, env SkyEnvironment) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	o := &v.options
	o.SkyLightOnly = true
	o.Sky = env
	if env.SunDirection.LengthSquared() == 0 || device == nil {
		o.skyKey = nil
		return
	}
	dir := env.SunDirection.Normal().Negative()
	if o.skyKey != nil && o.skyKey[0].direction == dir && o.skyKey[0].diffuse == env.SunRadiance && o.skyKey[0].device == device {
		return
	}
	var key Light
	if o.skyKey != nil && o.skyKey[0].device == device {
		key = o.skyKey[0]
	} else {
		key = NewLight(device, nil, nil, LightTypeDirectional)
	}
	key.direction, key.ambient = dir, matrix.Vec3Zero()
	key.diffuse, key.specular = env.SunRadiance, env.SunRadiance
	key.castsShadows = true
	o.skyKey = &[1]Light{key}
}

func (v *RenderViewOptions) localLights(scene LightsForRender) LightsForRender {
	if !v.SkyLightOnly {
		if v.ActiveProbeField() != nil && scene.HasBaked {
			scene.Lights = scene.Live
		} else {
			scene.BakedSun = SkyEnvironment{}
		}
		return scene
	}
	if v.skyKey == nil {
		return LightsForRender{}
	}
	return LightsForRender{Lights: v.skyKey[:], HasChanges: true}
}

func (v *RenderView) SetSkyLightOnly(enabled bool) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.options.SkyLightOnly = enabled
}

func (v *RenderView) SetIndirectLighting(lighting IndirectLighting) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.options.IndirectLighting = lighting
}

// Preserve the global uniform layout for older shaders and ray effects.
func (o *RenderViewOptions) clusteredLighting() bool {
	return !o.SkyLightOnly
}

// Deprecated: light selection is automatic for every scene view.
func (v *RenderView) SetClusteredLighting(enabled bool) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.options.ClusteredLighting = enabled
}

// SetTemporalAA enables camera reprojection on a perspective HDR view.
// Each enabled target accumulates its own history at the opaque pass resolution.
func (v *RenderView) SetTemporalAA(enabled bool) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	if v.options.TemporalAA != enabled {
		v.options.TemporalAA = enabled
		v.options.temporalRevision++
	}
}

// SetWebWorldScale changes WebGPU's window scene resolution without
// resampling the HUD, game area or offscreen render targets. Zero resets
// to native pixels. The range is 0.25 to 1 for large browser windows on
// low-power adapters. Other backends ignore this setting.
func (v *RenderView) SetWebWorldScale(scale matrix.Float) error {
	if scale != 0 && !(scale >= .25 && scale <= 1) {
		return errors.New("web world scale must be zero or between 0.25 and 1")
	}
	v.mutex.Lock()
	v.options.webWorldScale = scale
	v.mutex.Unlock()
	return nil
}

// SetTemporalScale chooses an internal resolution for temporal reconstruction.
// Scales from 0.5 through 1 are supported. Zero restores the native default.
// The setting only affects eligible views with temporal AA enabled.
func (v *RenderView) SetTemporalScale(scale matrix.Float) error {
	if err := validateTemporalScale(scale); err != nil {
		return err
	}
	v.mutex.Lock()
	defer v.mutex.Unlock()
	if v.options.TemporalScale != scale {
		v.options.TemporalScale = scale
		v.options.temporalRevision++
	}
	return nil
}

func validateTemporalScale(scale matrix.Float) error {
	if scale != 0 && !(scale >= .5 && scale <= 1) {
		return errors.New("temporal scale must be zero or between 0.5 and 1")
	}
	return nil
}

// SetTemporalAAPaused temporarily renders the current sample without jitter
// or history. Keep the configured AA mode and its buffers for a clean restart.
func (v *RenderView) SetTemporalAAPaused(paused bool) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	if v.options.TemporalAAPaused != paused {
		v.options.TemporalAAPaused = paused
		v.options.temporalRevision++
	}
}

// ResetTemporalHistory discards accumulated color and restarts adaptive
// occlusion sampling on a camera cut or scene change, even with TAA off.
func (v *RenderView) ResetTemporalHistory() {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.options.temporalRevision++
}

func (v *RenderView) LayerMask() RenderLayerMask {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return normalizeRenderLayerMask(v.options.LayerMask)
}

func (v *RenderView) SetLayerMask(mask RenderLayerMask) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.options.LayerMask = normalizeRenderLayerMask(mask)
}

func (v *RenderView) Clear() bool {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.options.Clear
}

func (v *RenderView) Sort() int {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.options.Sort
}

func (v *RenderView) ViewMode() RenderViewMode {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.options.ViewMode
}

func (v *RenderView) Enabled() bool {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.enabled && !v.destroyed
}

func (v *RenderView) SetEnabled(enabled bool) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.enabled = enabled
}

// InvalidateUI schedules a native UI target for redraw. A render-thread
// completion for an older snapshot must not swallow the next update.
func (v *RenderView) InvalidateUI() {
	v.mutex.Lock()
	v.uiRevision++
	v.mutex.Unlock()
}

func (f RenderViewFrame) finishUI() {
	v := f.View
	v.mutex.Lock()
	v.uiRendered = f.uiRevision
	v.mutex.Unlock()
}

func (v *RenderView) SetViewMode(mode RenderViewMode) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.options.ViewMode = mode
}

func (v *RenderView) Destroyed() bool {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.destroyed
}

func (v *RenderView) MatchesDrawing(drawing *Drawing) bool {
	if drawing == nil || !v.Enabled() {
		return false
	}
	return drawing.MatchesLayer(v.LayerMask())
}

func (v *RenderView) MatchesGroup(group *DrawInstanceGroup) bool {
	if group == nil || !v.Enabled() {
		return false
	}
	return group.MatchesLayer(v.LayerMask())
}

func (v *RenderView) setOptions(options RenderViewOptions) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	options.LayerMask = normalizeRenderLayerMask(options.LayerMask)
	if options.Lighting.MemoryMiB == 0 {
		options.Lighting = v.options.Lighting
		options.skyBake = v.options.skyBake
		options.probeField = v.options.probeField
		options.probeSamplingDisabled = v.options.probeSamplingDisabled
	}
	v.options = options
	if options.Lighting.MemoryMiB != 0 {
		v.options.Lighting = lighting.Profile{}
		v.applyLightingLocked(options.Lighting)
	}
	v.enabled = true
	v.destroyed = false
}

func (v *RenderView) markDestroyed() {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.destroyed = true
}

type RenderViewManager struct {
	shadowLimit    *int
	views          map[string]*RenderView
	pendingDestroy map[*RenderView]struct{}
	nextOrder      uint64
	mutex          sync.RWMutex
}

func NewRenderViewManager(defaultOptions ...RenderViewOptions) RenderViewManager {
	options := RenderViewOptions{
		Name:      DefaultRenderViewName,
		LayerMask: RenderLayerAll,
		Clear:     true,
	}
	if len(defaultOptions) > 0 {
		options = defaultOptions[0]
		if options.Name == "" {
			options.Name = DefaultRenderViewName
		}
	}
	manager := RenderViewManager{
		views:          make(map[string]*RenderView),
		pendingDestroy: make(map[*RenderView]struct{}),
	}
	view := newRenderView(options, manager.nextOrder)
	manager.nextOrder++
	manager.views[view.Name()] = view
	return manager
}

func (m *RenderViewManager) Create(options RenderViewOptions) (*RenderView, error) {
	defer tracing.NewRegion("RenderViewManager.Create").End()
	if err := validateRenderViewOptions(options); err != nil {
		return nil, err
	}
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.ensureLocked()
	if _, ok := m.views[options.Name]; ok {
		return nil, fmt.Errorf("render view %q already exists", options.Name)
	}
	if err := checkShadowLimit(options.Lighting, m.shadowLimit); err != nil {
		return nil, err
	}
	view := newRenderView(options, m.nextOrder)
	view.shadowLimit = m.shadowLimit
	m.nextOrder++
	m.views[options.Name] = view
	return view, nil
}

func (m *RenderViewManager) View(name string) (*RenderView, bool) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()
	view, ok := m.views[name]
	return view, ok
}

func (m *RenderViewManager) Default() (*RenderView, bool) {
	return m.View(DefaultRenderViewName)
}

func (m *RenderViewManager) SetDefaultCamera(camera any) {
	if view, ok := m.Default(); ok {
		view.SetCamera(camera)
	}
}

func (m *RenderViewManager) ReplaceDefault(options RenderViewOptions) (*RenderView, error) {
	defer tracing.NewRegion("RenderViewManager.ReplaceDefault").End()
	if options.Name == "" {
		options.Name = DefaultRenderViewName
	}
	if options.Name != DefaultRenderViewName {
		return nil, fmt.Errorf("default render view must be named %q", DefaultRenderViewName)
	}
	if err := validateRenderViewOptions(options); err != nil {
		return nil, err
	}
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.ensureLocked()
	if err := checkShadowLimit(options.Lighting, m.shadowLimit); err != nil {
		return nil, err
	}
	view, ok := m.views[DefaultRenderViewName]
	if !ok {
		view = newRenderView(options, m.nextOrder)
		view.shadowLimit = m.shadowLimit
		m.nextOrder++
		m.views[DefaultRenderViewName] = view
	} else {
		view.setOptions(options)
	}
	return view, nil
}

func (m *RenderViewManager) Destroy(name string) error {
	defer tracing.NewRegion("RenderViewManager.Destroy").End()
	if name == DefaultRenderViewName {
		return fmt.Errorf("cannot destroy default render view %q", DefaultRenderViewName)
	}
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.ensureLocked()
	view, ok := m.views[name]
	if !ok {
		return fmt.Errorf("render view %q not found", name)
	}
	view.markDestroyed()
	delete(m.views, name)
	m.pendingDestroy[view] = struct{}{}
	return nil
}

func (m *RenderViewManager) ProcessPending(device *GPUDevice, drawings *Drawings) {
	defer tracing.NewRegion("RenderViewManager.ProcessPending").End()
	m.mutex.Lock()
	m.ensureLocked()
	pending := make([]*RenderView, 0, len(m.pendingDestroy))
	for view := range m.pendingDestroy {
		pending = append(pending, view)
		delete(m.pendingDestroy, view)
	}
	m.mutex.Unlock()
	for i := range pending {
		destroyRenderViewResources(pending[i], device, drawings)
	}
}

func (m *RenderViewManager) DestroyAll(device *GPUDevice, drawings *Drawings) {
	defer tracing.NewRegion("RenderViewManager.DestroyAll").End()
	m.mutex.Lock()
	m.ensureLocked()
	views := make([]*RenderView, 0, len(m.views)+len(m.pendingDestroy))
	seen := make(map[*RenderView]struct{}, len(m.views)+len(m.pendingDestroy))
	for _, view := range m.views {
		view.markDestroyed()
		views = append(views, view)
		seen[view] = struct{}{}
	}
	for view := range m.pendingDestroy {
		if _, ok := seen[view]; !ok {
			views = append(views, view)
		}
	}
	m.views = make(map[string]*RenderView)
	m.pendingDestroy = make(map[*RenderView]struct{})
	m.mutex.Unlock()
	for i := range views {
		destroyRenderViewResources(views[i], device, drawings)
	}
}

func (m *RenderViewManager) Views() []*RenderView {
	defer tracing.NewRegion("RenderViewManager.Views").End()
	m.mutex.RLock()
	defer m.mutex.RUnlock()
	views := make([]*RenderView, 0, len(m.views))
	for _, view := range m.views {
		if view.Destroyed() {
			continue
		}
		views = append(views, view)
	}
	sort.SliceStable(views, func(i, j int) bool {
		left := views[i].Options()
		right := views[j].Options()
		if left.Sort != right.Sort {
			return left.Sort < right.Sort
		}
		if left.Name != right.Name {
			return left.Name < right.Name
		}
		return views[i].order < views[j].order
	})
	return views
}

func (m *RenderViewManager) FrameViews() []RenderViewFrame {
	return m.AppendFrameViews(nil)
}

// AppendFrameViews appends a sorted snapshot to caller-owned storage. Sort
// the copied options so each view is locked and read exactly once.
func (m *RenderViewManager) AppendFrameViews(frames []RenderViewFrame) []RenderViewFrame {
	defer tracing.NewRegion("RenderViewManager.FrameViews").End()
	start := len(frames)
	m.mutex.RLock()
	frames = slices.Grow(frames, len(m.views))
	for _, view := range m.views {
		frame := newRenderViewFrame(view)
		if !frame.Destroyed {
			frames = append(frames, frame)
		}
	}
	m.mutex.RUnlock()
	slices.SortFunc(frames[start:], func(a, b RenderViewFrame) int {
		return cmp.Or(cmp.Compare(a.Options.Sort, b.Options.Sort),
			cmp.Compare(a.Options.Name, b.Options.Name), cmp.Compare(a.Order, b.Order))
	})
	return frames
}

func (m *RenderViewManager) ensureLocked() {
	if m.views == nil {
		m.views = make(map[string]*RenderView)
	}
	if m.pendingDestroy == nil {
		m.pendingDestroy = make(map[*RenderView]struct{})
	}
}

func validateRenderViewOptions(options RenderViewOptions) error {
	if options.NativeUI && (!options.UIIsolation || options.Target == nil || options.Camera == nil || options.Target.Options().ColorFormat != 0) {
		return errors.New("native UI requires an isolated view, a camera and a default-format target")
	}
	if err := validateTemporalScale(options.TemporalScale); err != nil {
		return err
	}
	if options.Lighting.MemoryMiB != 0 {
		if err := options.Lighting.Validate(); err != nil {
			return err
		}
	}
	if options.Name == "" {
		return errors.New("render view name is required")
	}
	if !options.ViewMode.Valid() {
		return fmt.Errorf("render view %q has invalid view mode %d", options.Name, options.ViewMode)
	}
	return nil
}
