/******************************************************************************/
/* host.go                                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine

import (
	"log/slog"
	"maps"
	"math"
	"runtime"
	"slices"
	"sync"
	"time"
	"weak"

	"kaijuengine.com/build"
	"kaijuengine.com/debug"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/collision_system"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/engine/lighting"
	"kaijuengine.com/engine/systems/crashreport"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/engine/systems/tweening"
	"kaijuengine.com/klib"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/audio"
	"kaijuengine.com/platform/concurrent"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/plugins"
	"kaijuengine.com/rendering"
	profiles "kaijuengine.com/rendering/lighting"
)

// FrameId is a unique identifier for a frame
type FrameId = uint64

// InvalidFrameId can be used to indicate that a frame id is invalid
const InvalidFrameId = math.MaxUint64

type frameRun struct {
	frame FrameId
	call  func()
}

type timeRun struct {
	end  time.Time
	call func()
}

type afterRenderRun func(*rendering.GPUDevice, RenderFrame)

type hostCameras struct {
	Primary cameras.Container
	UI      cameras.Container
}

func (c *hostCameras) NewFrame() {
	c.Primary.Camera.NewFrame()
	c.UI.Camera.NewFrame()
}

// Host is the mediator to the entire runtime for the game/editor. It is the
// main entry point for the game loop and is responsible for managing all
// entities, the window, and the rendering context. The host can be used to
// create and manage entities, call update functions on the main thread, and
// access various caches and resources.
//
// The host is expected to be passed around quite often throughout the program.
// It is designed to remove things like service locators, singletons, and other
// global state. You can have multiple hosts in a program to isolate things like
// windows and game state.
type Host struct {
	projectPPU        float32
	GameDisplay       *windowing.GameDisplay
	LightingProfiles  profiles.Config
	RayTracingPreview bool
	HiddenWindow      bool
	// InitialPresentMode is read before renderer initialization. During play
	// use SetPresentMode to change the preference.
	InitialPresentMode display.PresentMode
	// Input is optional. Install it on the host thread during launch.
	// Gameplay callbacks share a read-only snapshot for each simulation tick.
	Input *hid.ActionMap
	// AutomaticWindowScaling must be set before Initialize.
	AutomaticWindowScaling      bool
	name                        string
	game                        any
	components                  *componentManager
	inSimulation                bool
	destroyedEntities           []*Entity
	entitiesById                map[EntityId]*Entity
	lighting                    lighting.LightingInformation
	timeRunner                  []timeRun
	frameRunner                 []frameRun
	preRenderRunner             []func()
	afterUIRunner, afterUICalls []func()
	afterUpdate                 concurrent.MessageQueue[func()]
	postRenderRunner            []afterRenderRun
	plugins                     []*plugins.LuaVM
	Window                      *windowing.Window
	LogStream                   *logging.LogStream
	workGroup                   concurrent.WorkGroup
	threads                     concurrent.Threads
	updateThreads               concurrent.Threads
	uiThreads                   concurrent.Threads
	Cameras                     hostCameras
	collisionManager            collision_system.Manager
	audio                       *audio.Audio
	spatialAudioPending         bool
	shaderCache                 rendering.ShaderCache
	textureCache                rendering.TextureCache
	meshCache                   rendering.MeshCache
	fontCache                   rendering.FontCache
	materialCache               rendering.MaterialCache
	Drawings                    rendering.Drawings
	primitives                  primitiveRenderer
	RenderTargets               rendering.RenderTargetManager
	RenderViews                 rendering.RenderViewManager
	Localization                localization.Localization
	Messages                    *localization.Messages
	NormalizeDecimalInput       bool
	frame                       FrameId
	frameTime                   float64
	simulationPaused            bool
	stepRequested               bool
	simulationFrame             FrameId
	simulationTime              float64
	animations                  []*animationUpdate
	poseFollowers               []*animationUpdate
	Closing                     bool
	UIUpdater                   Updater
	UILateUpdater               Updater
	Updater                     Updater
	LateUpdater                 Updater
	assetDatabase               assets.Database
	physics                     StagePhysics
	navigation                  *StageNavigation
	navigationStage             string
	NavigationWindow            NavigationWindow
	// OnFrameEnd runs on the main thread after simulation and before drawing,
	// including on paused frames. Observers must not advance the simulation.
	OnFrameEnd     events.Event
	OnClose        events.Event
	CloseSignal    chan struct{}
	frameRateLimit *time.Ticker
	runnerMutex    sync.Mutex
	// Rendering drains its callback queues concurrently with the next host
	// update. Keep those drains off the lock for frame counters and timers.
	renderCallbackMutex sync.Mutex
	renderConfigMutex   sync.RWMutex
	swapChainClear      matrix.Color
	hasSwapChainClear   bool
	renderThread        *RenderThread
	renderSlot          *renderFrameStorage
}

// NewHost creates a new host with the given name and log stream. The log stream
// is the log handler that is used by the slog package functions. A Host that
// is created through NewHost has no function until [Host.Initialize] is called.
//
// This is primarily called from #host_container/New
func NewHost(name string, logStream *logging.LogStream, assetDb assets.Database) *Host {
	w := float32(DefaultWindowWidth)
	h := float32(DefaultWindowHeight)
	primaryCamera := cameras.NewDefaultCamera(w, h)
	uiCamera := cameras.NewStandardCameraOrthographic(w, h, w, h, matrix.Vec3{0, 0, 250})
	host := &Host{
		name:          name,
		frameTime:     0,
		Closing:       false,
		assetDatabase: assetDb,
		Drawings:      rendering.NewDrawings(),
		RenderTargets: rendering.NewRenderTargetManager(),
		RenderViews: rendering.NewRenderViewManager(rendering.RenderViewOptions{
			Name:      rendering.DefaultRenderViewName,
			Camera:    primaryCamera,
			LayerMask: rendering.RenderLayerAll,
			Clear:     true,
		}),
		lighting:     lighting.NewLightingInformation(rendering.MaxLocalLights),
		Localization: localization.Select(),
		entitiesById: make(map[EntityId]*Entity),
		CloseSignal:  make(chan struct{}, 1),
		LogStream:    logStream,
		Cameras: hostCameras{
			Primary: cameras.NewContainer(primaryCamera),
			UI:      cameras.NewContainer(uiCamera),
		},
	}
	host.workGroup.Init()
	host.workGroup.Owner = weak.Make(host)
	host.threads.Initialize()
	host.updateThreads.Initialize()
	host.uiThreads.Initialize()
	host.Updater = NewConcurrentUpdater(&host.updateThreads)
	host.LateUpdater = NewConcurrentUpdater(&host.updateThreads)
	host.UIUpdater = NewConcurrentUpdater(&host.updateThreads)
	host.UILateUpdater = NewConcurrentUpdater(&host.updateThreads)
	return host
}

// Game will return the primary game mediator for the running application. In
// the editor, this would be *[editor.Editor], in the running game, this will
// be the *game_host.GameHost structure that is generated by the editor and
// filled out by the developer.
func (host *Host) Game() any { return host.game }

// SetGame is to be called by the engine in most cases. It is called by the
// editor when it first starts up to setup the editor game binding. For a game
// generated by the editor, it will be called when the game is bootstrapped
// and provide the *game_host.GameHost structure. You can call this function at
// any time you want, but you really only should need to for special cases.
func (host *Host) SetGame(game any) { host.game = game }

// Initializes the various systems and caches that are mediated through the
// host. This includes the window, the shader cache, the texture cache, the mesh
// cache, and the font cache, and the camera systems.
func (host *Host) Initialize(width, height, x, y int, platformState any) error {
	if width <= 0 {
		width = DefaultWindowWidth
	}
	if height <= 0 {
		height = DefaultWindowHeight
	}
	win, err := windowing.NewWithOptions(host.name, width, height,
		x, y, host.assetDatabase, platformState, windowing.Options{Display: host.GameDisplay, Hidden: host.HiddenWindow, AutomaticScaling: host.AutomaticWindowScaling})
	if err != nil {
		return err
	}
	// Android opens game.dat in PostWindowCreate. Read the project scale
	// only after that succeeds and before creating any sprite controllers.
	if err := host.loadProjectPixelScale(); err != nil {
		win.Destroy()
		return err
	}
	host.Window = win
	width, height = win.GameWidth(), win.GameHeight()
	host.entitiesById = make(map[EntityId]*Entity)
	host.threads.Start()
	host.updateThreads.Start()
	host.uiThreads.Start()
	host.Cameras.Primary.Camera.ViewportChanged(float32(width), float32(height))
	host.Cameras.UI.Camera.ViewportChanged(float32(width), float32(height))
	w := weak.Make(host)
	host.Window.OnResize.Add(func() { w.Value().resized() })
	slog.Info("Host.Initialize", "window count", host.Window.MonitorCount())
	return nil
}

// UIScale provides window-specific font metrics to the renderer.
func (host *Host) UIScale() float32 { return host.Window.UIScale() }

func (host *Host) StartPhysics() {
	if !build.Editor {
		if !host.physics.IsActive() {
			host.physics.Start()
		}
	}
}

func (host *Host) InitializeRenderer() error {
	crashreport.Breadcrumb("Initializing renderer")
	hasProfiles := host.assetDatabase.Exists(profiles.AssetKey)
	if hasProfiles {
		data, err := host.assetDatabase.Read(profiles.AssetKey)
		if err != nil {
			return err
		}
		cfg, err := profiles.Decode(data)
		if err != nil {
			return err
		}
		host.LightingProfiles = cfg
	}
	host.Window.GpuHost.ConfigureRayTracing(host.LightingProfiles, runtime.GOOS, host.RayTracingPreview)
	host.Window.GpuHost.InitialPresentMode = host.InitialPresentMode
	if err := host.Window.InitializeGPU(host.assetDatabase); err != nil {
		slog.Error("failed to initialize the GPU", "error", err)
		return err
	}
	host.applySwapChainClearColorToRenderer()
	gpuDevice := host.Window.GpuInstance.PrimaryDevice()
	crashreport.GPU(gpuDevice.PhysicalDevice.Properties.DeviceName)
	host.Drawings.InitRayTracingApplication(gpuDevice, &host.Window.GpuHost)
	host.shaderCache = rendering.NewShaderCache(gpuDevice, host.assetDatabase)
	host.textureCache = rendering.NewTextureCache(gpuDevice, host.assetDatabase)
	host.meshCache = rendering.NewMeshCache(gpuDevice, host.assetDatabase)
	host.fontCache = rendering.NewFontCache(gpuDevice, host.assetDatabase)
	host.materialCache = rendering.NewMaterialCache(gpuDevice, host.assetDatabase)
	host.materialCache.SetDrawings(&host.Drawings)
	host.meshCache.LoadGeometrySettings()
	if host.renderThread != nil {
		host.materialCache.SetDeviceCall(host.RunOnRenderThread)
	}
	w, h := int32(host.Window.Width()), int32(host.Window.Height())
	if err := host.Window.GpuInstance.SetupCaches(host, w, h); err != nil {
		slog.Error("failed to initialize the renderer", "error", err)
		return err
	}
	if err := host.FontCache().Init(host); err != nil {
		slog.Error("failed to initialize the font cache", "error", err)
		return err
	}
	capacity := rendering.MaxCascades
	if hasProfiles {
		capacity = host.LightingProfiles.CapacityFor(runtime.GOOS)
		host.RenderViews.SetShadowCapacity(capacity)
		host.ApplyStageLighting("")
	}
	if err := rendering.SetupShadowCapacity(host.MaterialCache(), capacity); err != nil {
		slog.Error("failed to setup the light materials", "error", err)
		return err
	}
	if runtime.GOOS == "windows" {
		wHost := weak.Make(host)
		host.Window.OnMove.Add(func() {
			host := wHost.Value()
			if host == nil || host.Closing || host.Window == nil {
				return
			}
			if host.renderThread == nil {
				host.Render()
			}
		})
	}
	return nil
}

func (host *Host) InitializeAudio() error {
	device, err := audio.New()
	if err != nil {
		return err
	}
	host.audio.Close()
	host.audio = device
	return nil
}

// WorkGroup returns the work group for this instance of host
func (host *Host) WorkGroup() *concurrent.WorkGroup { return &host.workGroup }

// Threads returns the long-running threads for this instance of host
func (host *Host) Threads() *concurrent.Threads {
	return &host.threads
}

// Physics returns the stage physics system
func (host *Host) Physics() *StagePhysics { return &host.physics }

// UIThreads returns the long-running threads for the UI
func (host *Host) UIThreads() *concurrent.Threads {
	return &host.uiThreads
}

// Name returns the name of the host
func (host *Host) Name() string { return host.name }

func (host *Host) ApplyStageLighting(id string) {
	if host.LightingProfiles.Default.MemoryMiB == 0 {
		return
	}
	if v, ok := host.RenderViews.Default(); ok {
		profile := host.LightingProfiles.Resolve(id, runtime.GOOS)
		if err := v.SetLighting(profile); err != nil {
			slog.Warn("stage lighting unavailable", "stage", id, "error", err)
			v.SetProbeField(nil)
			return
		}
		var field *profiles.ProbeField
		if id != "" && profile.BakedGI.Enabled {
			var err error
			field, err = host.LightingProfiles.GIFor(id, runtime.GOOS).Load(host.AssetDatabase())
			if err == nil && field != nil && host.HasRenderer() {
				err = host.Window.GpuInstance.PrimaryDevice().CheckProbeCapacity(field)
				if err != nil {
					field = nil
				}
			}
			if err != nil {
				slog.Warn("baked GI unavailable, using live lights", "stage", id, "error", err)
			}
		}
		v.SetProbeField(field)
		v.SetSkyBake(host.LightingProfiles.BakeFor(id, runtime.GOOS))
		v.InvalidateSkylight()
	}
}

func (host *Host) PrimaryCamera() cameras.Camera {
	return host.Cameras.Primary.Camera
}

func (host *Host) UICamera() cameras.Camera {
	return host.Cameras.UI.Camera
}

// CollisionManager returns the collision manager for this host
func (host *Host) CollisionManager() *collision_system.Manager {
	return &host.collisionManager
}

// ShaderCache returns the shader cache for the host
func (host *Host) ShaderCache() *rendering.ShaderCache {
	return &host.shaderCache
}

// TextureCache returns the texture cache for the host
func (host *Host) TextureCache() *rendering.TextureCache {
	return &host.textureCache
}

// MeshCache returns the mesh cache for the host
func (host *Host) MeshCache() *rendering.MeshCache {
	return &host.meshCache
}

// FontCache returns the font cache for the host
func (host *Host) FontCache() *rendering.FontCache {
	return &host.fontCache
}

// MaterialCache returns the font cache for the host
func (host *Host) MaterialCache() *rendering.MaterialCache {
	return &host.materialCache
}

// AssetDatabase returns the asset database for the host
func (host *Host) AssetDatabase() assets.Database {
	return host.assetDatabase
}

// SetSwapChainClearColor sets the background clear color used by the final
// swap-chain presentation path. Games can call this from Launch.
func (host *Host) SetSwapChainClearColor(color matrix.Color) {
	host.renderConfigMutex.Lock()
	host.swapChainClear = color
	host.hasSwapChainClear = true
	host.renderConfigMutex.Unlock()
	host.RunOnRenderThread(func(device *rendering.GPUDevice) {
		device.SetSwapChainClearColor(color)
	})
}

// SwapChainClearColor returns the configured swap-chain clear color or the
// engine default when no override has been set.
func (host *Host) SwapChainClearColor() matrix.Color {
	color, ok := host.swapChainClearColorOverride()
	if ok {
		return color
	}
	return rendering.DefaultSwapChainClearColor()
}

// SetEntityId assigns the given identifier to an entity and registers it for
// host-wide lookup. Duplicate non-empty identifiers are rejected and leave the
// entity's current identifier unchanged.
func (host *Host) SetEntityId(entity *Entity, id EntityId) bool {
	if entity == nil {
		slog.Error("can't assign id to nil entity", "id", id)
		return false
	}
	if entity.isDestroyed {
		slog.Error("can't assign id to destroyed entity", "id", id)
		return false
	}
	if entity.components != nil && entity.idHost.Value() != host {
		slog.Error("cannot transfer live components between hosts", "id", id)
		return false
	}
	if entity.id == id {
		return true
	}
	if id != "" {
		if existing, ok := host.entitiesById[id]; ok && existing != entity {
			slog.Error("duplicate entity id rejected", "id", id)
			return false
		}
	}
	host.unregisterEntityId(entity)
	entity.id = id
	if id != "" {
		host.entitiesById[id] = entity
		entity.idHost = weak.Make(host)
	}
	return true
}

// EntityById returns the entity currently registered with the given identifier.
func (host *Host) EntityById(id EntityId) *Entity {
	if id == "" || host.entitiesById == nil {
		return nil
	}
	return host.entitiesById[id]
}

// EntityIDs returns a stable snapshot of registered IDs on the main thread.
func (host *Host) EntityIDs() []EntityId {
	return slices.Sorted(maps.Keys(host.entitiesById))
}

// Plugins returns all of the loaded plugins for the host
func (host *Host) Plugins() []*plugins.LuaVM {
	return host.plugins
}

// Audio returns the audio system for the host
func (host *Host) Audio() *audio.Audio {
	return host.audio
}

// FollowAudioCamera uses the primary camera as the listener for Stage sources.
// Call on the host thread before playing or moving a spatial voice. The mixer
// recalculates all voices together after the final transforms are sampled.
func (host *Host) FollowAudioCamera() {
	if host.spatialAudioPending || host.audio == nil {
		return
	}
	if cam := host.PrimaryCamera(); cam != nil {
		host.audio.SetListener(cam.Position(), cam.Forward(), cam.Up())
	}
	host.spatialAudioPending = true
}

// Lighting returns a pointer to the internal lighting information
func (host *Host) Lighting() *lighting.LightingInformation {
	return &host.lighting
}

// Update is the main update loop for the host. This will poll the window for
// events, update the entities, and render the scene. This will also check if
// the window has been closed or crashed and set the closing flag accordingly.
//
// Frame callbacks and UI run first. Simulation admits components, runs
// gameplay Update, the manual Updater, fixed ticks and physics, gameplay
// LateUpdate, the manual LateUpdater, collisions and deferred removals.
//
// Any destroyed entities will also be ticked for their cleanup. This will also
// tick the editor entities for cleanup.
func (host *Host) Update(deltaTime float64) {
	defer tracing.NewRegion("Host.Update").End()
	host.Cameras.NewFrame()
	debug.Ensure(deltaTime >= 0)
	host.runnerMutex.Lock()
	host.frame++
	host.frameTime += max(0.0, deltaTime)
	host.runnerMutex.Unlock()
	host.processDestroyedEntities()
	host.Window.Poll()
	host.runFrameCallbacks()
	host.runTimeCallbacks()
	host.Window.PrepareNavigation()
	host.UIUpdater.Update(deltaTime)
	host.UILateUpdater.Update(deltaTime)
	host.flushAfterUI()
	host.updateSimulation(deltaTime)
	if !host.OnFrameEnd.IsEmpty() {
		host.OnFrameEnd.Execute()
	}
	calls := host.afterUpdate.Flush()
	for _, call := range calls {
		call()
	}
	clear(calls)
	host.primitives.flush(host)
	if host.Window.IsClosed() || host.Window.IsCrashed() {
		host.Closing = true
	}
	host.Window.EndUpdate()
}

// AdvanceSimulation runs one simulation frame on a windowless host for
// gameplay tests. It honors pause and single-step. It does not poll input,
// advance wall time, run UI/frame callbacks, or render. Use Update instead
// when the host is already running its normal frame loop.
func (host *Host) AdvanceSimulation(deltaTime float64) {
	if host.inSimulation {
		panic("cannot recursively advance a simulation")
	}
	host.processDestroyedEntities()
	host.updateSimulation(max(0, deltaTime))
	host.primitives.resetTransient()
}

// SetSimulationPaused controls gameplay on the main thread. Host callbacks,
// Runtime, UI, input and rendering run independently of the simulation clock.
func (host *Host) SetSimulationPaused(paused bool) {
	host.simulationPaused = paused
	host.stepRequested = false
}

// StepSimulation requests one fixed timestep in this update, then keeps
// gameplay paused. Call on the main thread before the gameplay updater runs.
func (host *Host) StepSimulation() {
	host.simulationPaused = true
	host.stepRequested = true
}

// SimulationState returns completed gameplay updates and simulated seconds.
// Like the simulation controls it must be called on the main thread.
func (host *Host) SimulationState() (paused bool, frame FrameId, seconds float64) {
	return host.simulationPaused, host.simulationFrame, host.simulationTime
}

type animationUpdate struct{ tick func(float64) }

// AddAnimationUpdate schedules a simulation-time callback before the concurrent
// gameplay updater. Stage initialization registers parents before children, so
// sampling animated hierarchies in registration order avoids transform races.
// Call this and the returned cancellation function on the host thread.
func (host *Host) AddAnimationUpdate(tick func(float64)) func() {
	entry := &animationUpdate{tick: tick}
	host.animations = append(host.animations, entry)
	return func() { entry.tick = nil }
}

// AddPoseFollower samples final transforms on the host thread after animation,
// gameplay and physics have finished for the simulation step. Cancel on that
// same thread. Pausing and single-stepping follow the simulation clock.
func (host *Host) AddPoseFollower(tick func(float64)) func() {
	entry := &animationUpdate{tick: tick}
	host.poseFollowers = append(host.poseFollowers, entry)
	return func() { entry.tick = nil }
}

func runAnimationUpdates(entries *[]*animationUpdate, dt float64) {
	if len(*entries) == 0 {
		return
	}
	// Release cancelled entries while preserving registration order.
	*entries = slices.DeleteFunc(*entries, func(entry *animationUpdate) bool { return entry.tick == nil })
	for _, entry := range *entries {
		if entry.tick != nil {
			entry.tick(dt)
		}
	}
}

func (host *Host) updateSimulation(deltaTime float64) {
	singleStep := host.stepRequested
	if host.simulationPaused && !singleStep {
		return
	}
	if singleStep {
		host.stepRequested = false
		deltaTime = host.FixedClock().FixedTimeStep()
	}
	if host.Input != nil && host.Window != nil {
		host.Input.UpdateWithTouchpad(&host.Window.Keyboard, &host.Window.Gamepad, &host.Window.Touchpad, deltaTime)
	}
	host.beginComponents()
	tweening.Update(deltaTime)
	runAnimationUpdates(&host.animations, deltaTime)
	// Manual updaters finish their worker jobs before returning. Never
	// overlap a generated batch with callbacks that may use the same state.
	dt := matrix.Float(deltaTime)
	host.updateComponents(dt)
	host.Updater.Update(deltaTime)
	host.updateFixed(deltaTime, singleStep)
	host.lateComponents(dt)
	host.LateUpdater.Update(deltaTime)
	host.collisionManager.Update(deltaTime)
	host.endComponents()
	runAnimationUpdates(&host.poseFollowers, deltaTime)
	if host.spatialAudioPending {
		host.audio.Update3D()
		host.spatialAudioPending = false
	}
	host.simulationFrame++
	if build.Ai_driver && host.audio != nil {
		host.audio.PollDirectVoices(host.simulationFrame)
	}
	host.simulationTime += deltaTime
}

// Render will render the scene. This starts by preparing any drawings that are
// pending. It also creates any pending shaders, textures, and meshes before
// the start of the render. The frame is then readied, buffers swapped, and any
// transformations that are dirty on entities are then cleaned.
func (host *Host) Render() {
	defer tracing.NewRegion("Host.Render").End()
	host.workGroup.Execute(matrix.TransformWorkGroup, &host.threads)
	host.runBeforeRenderCallbacks()
	host.RenderViews.SetDefaultCamera(host.Cameras.Primary.Camera)
	host.Drawings.PreparePending(host.PrimaryCamera().NumCSMCascades())
	host.ProcessPendingRenderResources()
	slot := host.renderSlot
	host.renderSlot = nil
	if slot == nil {
		slot = &renderFrameStorage{}
	}
	host.captureRenderFrame(slot)
	host.Drawings.CaptureFrameData(slot.frame.Lights, slot.frame.Views)
	if !host.renderCapturedFrame(slot.frame) {
		host.renderSlot = slot
	}
	if host.frameError() != nil {
		host.Close()
	}
	host.workGroup.Execute(matrix.TransformResetWorkGroup, &host.threads)
}

// Frame will return the current frame id
func (host *Host) Frame() FrameId {
	host.runnerMutex.Lock()
	defer host.runnerMutex.Unlock()
	return host.frame
}

// Runtime will return how long the host has been running in seconds
func (host *Host) Runtime() float64 {
	host.runnerMutex.Lock()
	defer host.runnerMutex.Unlock()
	return host.frameTime
}

// RunAfterFrames will call the given function after the given number of frames
// have passed from the current frame
func (host *Host) RunAfterFrames(wait int, call func()) {
	if call == nil {
		return
	}
	host.runnerMutex.Lock()
	host.frameRunner = append(host.frameRunner, frameRun{
		frame: host.frame + uint64(wait),
		call:  call,
	})
	host.runnerMutex.Unlock()
}

// RunNextFrame will run the given function on the next frame. This is the same
// as calling RunAfterFrames(0, func(){})
func (host *Host) RunNextFrame(call func()) { host.RunAfterFrames(0, call) }

// RunAfterNextUIClean will run the given function on the next frame.
func (host *Host) RunAfterNextUIClean(call func()) {
	// Run after frames happens before the UI update, so doing the same thing
	// as RunNextFrame or RunAfterFrames(0, func(){}) would cause the function
	// to be ran before a UI clean, so we need to effectively wait 2 frames.

	// TODO:  This may change in the future to have something special that runs
	// after the UI update, but this is good enough for now
	host.RunAfterFrames(1, call)
}

func (host *Host) RunBeforeRender(call func()) {
	if call == nil {
		return
	}
	host.renderCallbackMutex.Lock()
	host.preRenderRunner = append(host.preRenderRunner, call)
	host.renderCallbackMutex.Unlock()
}

// RunAfterRender runs call once after the next successfully swapped render
// frame. When render-thread mode is active, call runs on the render thread.
func (host *Host) RunAfterRender(call func(*rendering.GPUDevice, RenderFrame)) {
	if call == nil {
		return
	}
	host.renderCallbackMutex.Lock()
	host.postRenderRunner = append(host.postRenderRunner, call)
	host.renderCallbackMutex.Unlock()
}

func (host *Host) RunOnMainThread(call func()) {
	host.RunAfterFrames(0, call)
}

func (host *Host) RunOnRenderThread(call func(*rendering.GPUDevice)) {
	if call == nil {
		return
	}
	if host.renderThread != nil {
		host.renderThread.Run(call)
		return
	}
	if host.Window != nil && host.Window.GpuInstance != nil && host.Window.GpuInstance.IsValid() {
		call(host.Window.GpuInstance.PrimaryDevice())
	}
}

// RunAfterTime will call the given function after the given number of time
// has passed from the current frame
func (host *Host) RunAfterTime(wait time.Duration, call func()) {
	if wait == 0 {
		call()
		return
	}
	host.runnerMutex.Lock()
	host.timeRunner = append(host.timeRunner, timeRun{
		end:  time.Now().Add(wait),
		call: call,
	})
	host.runnerMutex.Unlock()
}

// Teardown will destroy the host and all of its resources. This will also
// execute the OnClose event. This will also signal the CloseSignal channel.
func (host *Host) Teardown() {
	crashreport.Breadcrumb("Shutting down")
	host.OnClose.Execute()
	host.closeComponents()
	host.processDestroyedEntities()
	host.physics.Destroy()
	host.navigation = nil
	host.UIUpdater.Destroy()
	host.UILateUpdater.Destroy()
	host.Updater.Destroy()
	host.LateUpdater.Destroy()
	if host.renderThread != nil {
		if err := host.renderThread.Stop(); err != nil {
			slog.Error("failed to stop render thread", "error", err)
		}
		host.renderThread = nil
	} else {
		host.TeardownRenderer()
	}
	for i := range host.plugins {
		host.plugins[i].Close()
	}
	host.plugins = nil
	host.audio.Close()
	host.assetDatabase.Close()
	host.Window.Destroy()
	host.threads.Stop()
	host.updateThreads.Stop()
	host.uiThreads.Stop()
	host.CloseSignal <- struct{}{}
	*host = Host{}
	runtime.GC()
}

// WaitForFrameRate will block until the desired frame rate limit is reached
func (h *Host) WaitForFrameRate() {
	defer tracing.NewRegion("Host.WaitForFrameRate").End()
	if h.frameRateLimit != nil {
		<-h.frameRateLimit.C
	}
}

// SetFrameRateLimit will set the frame rate limit for the host. If the frame
// rate is set to 0, then the frame rate limit will be removed.
//
// If a frame rate is set, then the host will block until the desired frame rate
// is reached before continuing the update loop.
func (h *Host) SetFrameRateLimit(fps int64) {
	defer tracing.NewRegion("Host.SetFrameRateLimit").End()
	if h.frameRateLimit != nil {
		h.frameRateLimit.Stop()
		h.frameRateLimit = nil
	}
	if fps > 0 {
		h.frameRateLimit = time.NewTicker(time.Second / time.Duration(fps))
	}
}

// Close will set the closing flag to true and signal the host to clean up
// resources and close the window.
func (host *Host) Close() {
	host.Closing = true
}

// DestroyEntity marks the given entity for destruction. The entity will be
// cleaned up at the beginning of the next frame.
func (host *Host) DestroyEntity(entity *Entity) {
	if entity.isDestroyed {
		return
	}
	entity.destroy(host)
	host.destroyedEntities = append(host.destroyedEntities, entity)
}

// ImportPlugins will read all of the plugins that are in the specified folder
// and prepare them for execution.
func (host *Host) ImportPlugins(path string) error {
	defer tracing.NewRegion("Host.ImportPlugins").End()
	plugs, err := plugins.LaunchPlugins(host.AssetDatabase(), path)
	if err != nil {
		return err
	}
	host.plugins = append(host.plugins, plugs...)
	return nil
}

func (host *Host) resized() {
	w, h := float32(host.Window.GameWidth()), float32(host.Window.GameHeight())
	host.Cameras.Primary.Camera.ViewportChanged(w, h)
	host.Cameras.UI.Camera.ViewportChanged(w, h)
	host.RenderTargets.ResizeMatchingWindow(int(w), int(h))
}

func (host *Host) processDestroyedEntities() {
	for i := 0; i < len(host.destroyedEntities); i++ {
		host.destroyedEntities[i].ForceCleanup()
	}
	host.destroyedEntities = klib.WipeSlice(host.destroyedEntities)
}

func (host *Host) runFrameCallbacks() {
	host.runnerMutex.Lock()
	calls := make([]func(), 0)
	for i := 0; i < len(host.frameRunner); i++ {
		if host.frameRunner[i].frame <= host.frame {
			if host.frameRunner[i].call != nil {
				calls = append(calls, host.frameRunner[i].call)
			}
			host.frameRunner = klib.RemoveUnordered(host.frameRunner, i)
			i--
		}
	}
	host.runnerMutex.Unlock()
	for i := range calls {
		calls[i]()
	}
}

func (host *Host) runTimeCallbacks() {
	host.runnerMutex.Lock()
	if len(host.timeRunner) == 0 {
		host.runnerMutex.Unlock()
		return
	}
	now := time.Now()
	calls := make([]func(), 0)
	for i := 0; i < len(host.timeRunner); i++ {
		if host.timeRunner[i].end.Before(now) {
			if host.timeRunner[i].call != nil {
				calls = append(calls, host.timeRunner[i].call)
			}
			host.timeRunner = klib.RemoveUnordered(host.timeRunner, i)
			i--
		}
	}
	host.runnerMutex.Unlock()
	for i := range calls {
		calls[i]()
	}
}

func (host *Host) unregisterEntityId(entity *Entity) {
	if entity == nil || entity.id == "" || host.entitiesById == nil {
		return
	}
	if host.entitiesById[entity.id] == entity {
		delete(host.entitiesById, entity.id)
	}
	entity.id = ""
}

func (host *Host) swapChainClearColorOverride() (matrix.Color, bool) {
	host.renderConfigMutex.RLock()
	defer host.renderConfigMutex.RUnlock()
	return host.swapChainClear, host.hasSwapChainClear
}

func (host *Host) applySwapChainClearColorToRenderer() {
	color, ok := host.swapChainClearColorOverride()
	if !ok || !host.hasValidRenderer() {
		return
	}
	host.Window.GpuInstance.PrimaryDevice().SetSwapChainClearColor(color)
}

// RunAfterUpdate schedules a one-shot callback on the host thread after
// simulation and OnFrameEnd, before either rendering path captures drawings.
// Unlike RunBeforeRender, it also runs before capture in render-thread mode.
func (host *Host) RunAfterUpdate(call func()) {
	if call != nil {
		host.afterUpdate.Enqueue(call)
	}
}

func (host *Host) RunAfterUI(call func()) {
	if call == nil {
		return
	}
	host.runnerMutex.Lock()
	host.afterUIRunner = append(host.afterUIRunner, call)
	host.runnerMutex.Unlock()
}

func (host *Host) flushAfterUI() {
	host.runnerMutex.Lock()
	host.afterUICalls, host.afterUIRunner = host.afterUIRunner, host.afterUICalls[:0]
	host.runnerMutex.Unlock()
	for _, call := range host.afterUICalls {
		call()
	}
	clear(host.afterUICalls)
	host.afterUICalls = host.afterUICalls[:0]
}

// HasRenderer reports whether the host has initialized its GPU resources.
func (host *Host) HasRenderer() bool {
	return host != nil && host.Window != nil && host.Window.GpuInstance != nil && host.Window.GpuInstance.IsValid()
}
