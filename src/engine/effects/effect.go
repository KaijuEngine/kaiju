// Package effects bridges compiled VFX to Kaiju's asset and drawing systems.
package effects

import (
	"fmt"
	"slices"

	"kaijuengine.com/box3d"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
	"kaijuengine.com/vfx"
)

func Load(host *engine.Host, id string) (*vfx.Plan, error) {
	data, err := host.AssetDatabase().Read(id)
	if err != nil {
		return nil, err
	}
	return vfx.Parse(data)
}

// Pool retains drawing registrations and simulation storage between plays.
// It and its leases belong to the host thread. Close the pool on scene teardown.
type Pool struct {
	players    *vfx.Pool
	slots      []binding
	cancel     func()
	standalone bool
	spatial    bool
	quality    qualityController
	query      vfx.CollisionQuery
}

type binding struct {
	player  vfx.Player
	batches []rendering.SpriteBatch
	lights  []pointLight
	entity  *engine.Entity
	socket  *matrix.Transform
}

// Playback is a lease on one renderer binding. Close returns it to its pool.
type Playback struct {
	player vfx.Player
	pool   *Pool
}

// New is a convenience for one long-lived effect. For repeated plays use Reserve.
func New(host *engine.Host, p *vfx.Plan) (*Playback, error) {
	return NewBudgeted(host, p, Budget{})
}

// NewBudgeted reserves a single long-lived effect with the requested render settings.
func NewBudgeted(host *engine.Host, p *vfx.Plan, budget Budget) (*Playback, error) {
	pool, err := ReserveBudgeted(host, p, 1, budget)
	if err != nil {
		return nil, err
	}
	pool.standalone = true
	b, _ := pool.Acquire()
	return &b, nil
}

// Reserve chooses GPU simulation for large eligible layers when the device
// supports it. Small batches stay on the CPU to avoid compute dispatch overhead.
func Reserve(host *engine.Host, p *vfx.Plan, count int) (*Pool, error) {
	return ReserveBudgeted(host, p, count, Budget{})
}

// ReserveCPU keeps every layer on the CPU, including its original PCG stream.
func ReserveCPU(host *engine.Host, p *vfx.Plan, count int) (*Pool, error) {
	return reserve(host, p, count, 0, Budget{})
}

// ReserveGPU also considers small layers. Unsupported layers and devices
// fall back to CPU playback. Use GPULayer to inspect the chosen path.
func ReserveGPU(host *engine.Host, p *vfx.Plan, count int) (*Pool, error) {
	return reserve(host, p, count, 1, Budget{})
}

func reserve(host *engine.Host, p *vfx.Plan, count, gpuMinCapacity int, budget Budget) (*Pool, error) {
	return reserveDraws(host, p, count, gpuMinCapacity, budget, nil)
}

func reserveDraws(host *engine.Host, p *vfx.Plan, count, gpuMinCapacity int, budget Budget, ordered *orderedSource) (*Pool, error) {
	if p == nil || p.RenderCapacity() == 0 || count <= 0 || count > vfx.MaxParticles/p.RenderCapacity() {
		return nil, fmt.Errorf("invalid effect or pool capacity exceeds %d sprites", vfx.MaxParticles)
	}
	// VFX passes rely on the opaque scene attachments.
	base, err := host.MaterialCache().Material(assets.MaterialDefinitionBasic)
	if err != nil {
		return nil, err
	}
	draws := make([]rendering.Drawing, count*p.Layers())
	var surfaces []*rendering.VFXSurface
	var motion *rendering.Material
	var lightLayers []int
	for i := range p.Layers() {
		if p.Light(i) {
			lightLayers = append(lightLayers, i)
			continue
		}
		c := p.Cinematic(i)
		id := effectMaterial(c, p.Additive(i), p.Distortion(i), budget.Overdraw)
		if ordered != nil {
			id = assets.MaterialDefinitionVFXOrdered
		} else if !p.Additive(i) && !p.Distortion(i) && !budget.Overdraw {
			id = weightedVFXMaterial(base, p, i, budget, id)
		}
		mat, err := host.MaterialCache().Material(id)
		if err != nil {
			return nil, err
		}
		var mesh *rendering.Mesh
		if p.MeshParticle(i) {
			mesh, err = particleMesh(host, p.Mesh(i))
			if err != nil {
				return nil, fmt.Errorf("layer %q: %w", p.LayerName(i), err)
			}
		} else if p.Shard(i) {
			mesh = shardMesh(host.MeshCache())
		} else if p.FullQuad(i) {
			mesh = rendering.NewMeshQuad(host.MeshCache())
		} else {
			mesh = roundMesh(host.MeshCache())
		}
		var tex *rendering.Texture
		if ordered != nil && ordered.texture != nil && p.RGBATexture(i) {
			tex, mesh = ordered.texture, ordered.mesh
		} else {
			tex, err = effectTexture(host.TextureCache(), p.Texture(i), p.RGBATexture(i))
		}
		if err != nil {
			return nil, fmt.Errorf("layer %q: %w", p.LayerName(i), err)
		}
		maps := []*rendering.Texture{tex}
		if c != (vfx.Cinematic{}) || budget.Overdraw || id == assets.MaterialDefinitionVFXReduced {
			if surfaces == nil {
				surfaces = make([]*rendering.VFXSurface, p.Layers())
			}
			if n := c.Voxels; n > 0 {
				cols, rows := p.AtlasGrid(i)
				if tex.Width%(cols*n) != 0 || tex.Height%(rows*n) != 0 {
					return nil, fmt.Errorf("layer %q: density atlas dimensions must be divisible by %d x %d", p.LayerName(i), cols*n, rows*n)
				}
			}
			if motion == nil && budget.MotionVectors && !budget.Overdraw && !c.Volume && !p.Distortion(i) && id != assets.MaterialDefinitionVFXReduced {
				motion, err = host.MaterialCache().Material(assets.MaterialDefinitionVFXMotion)
				if err != nil {
					return nil, err
				}
			}
			surfaces[i] = effectSurface(c, budget.Overdraw)
			// Always populate every descriptor. Unused auxiliary bindings
			// alias the base texture and require no additional uploads.
			maps = []*rendering.Texture{tex, tex, tex, tex}
			for j, key := range [...]string{c.Normal, c.Positive, c.Negative} {
				if key != "" {
					maps[j+1], err = host.TextureCache().Texture(key, textures.TextureFilterLinear)
					if err != nil {
						return nil, fmt.Errorf("layer %q texture %q: %w", p.LayerName(i), key, err)
					}
				}
			}
		}
		draws[i] = rendering.Drawing{Mesh: mesh, Material: mat.CreateInstance(maps), Layer: budget.RenderLayer, SkipShadows: true}
		if ordered != nil {
			order := ordered.order
			order.Part = i
			draws[i].Order = &order
		}
	}
	supported := false
	if gpuMinCapacity > 0 && p.HasGPULayers(count, gpuMinCapacity) {
		host.RunOnRenderThread(func(g *rendering.GPUDevice) {
			supported = g.SupportsGPUVFXPlan(p, count, gpuMinCapacity, budget.MaxDrawPerLayer)
		})
	}
	if !supported {
		gpuMinCapacity = 0
	}
	pool := reserveBindings(p, count, gpuMinCapacity)
	if p.UsesSceneCollision() {
		pool.query = PhysicsQuery(host.Physics(), box3d.DefaultQueryFilter())
	}
	pool.players.SetThreads(host.Threads())
	if len(lightLayers) > 0 {
		pool.reserveLights(&host.Lighting().Lights, host.Window.GpuInstance.PrimaryDevice(), lightLayers)
	}
	for j := range pool.slots {
		for i := range p.Layers() {
			k := j*p.Layers() + i
			if k != i {
				draws[k] = draws[i]
			}
			batch := &pool.slots[j].batches[i]
			if surfaces != nil {
				batch.Surface = surfaces[i]
			}
			if draws[k].Material != nil && draws[k].Material.Id == assets.MaterialDefinitionVFXReduced {
				batch.Resolution = budget.Resolution
			} else if motion != nil && batch.Surface != nil && !p.Distortion(i) && !p.Cinematic(i).Volume {
				batch.Motion = motion
			}
			draws[k].ShaderData = batch
		}
	}
	// Cinematic lighting also applies to CPU-simulated particles. Select
	// its budget after binding the surfaces and before grouping the draws.
	pool.configureBudget(host.Window.GpuInstance.PrimaryDevice(), p, budget)
	draws = pool.combineDrawings(draws, p.Layers())
	host.Drawings.RequireWorldPassForLayer(base, budget.RenderLayer)
	if len(draws) != 0 {
		host.Drawings.AddDrawings(draws)
	}
	pool.cancel = host.AddPoseFollower(pool.update)
	return pool, nil
}

// A pool owns all its leases for the same lifetime. One registration per
// batchable layer is enough, even if the first lease isn't currently playing.
func (p *Pool) combineDrawings(draws []rendering.Drawing, layers int) []rendering.Drawing {
	for i := range layers {
		first := &p.slots[0].batches[i]
		if first.GPU == nil || !first.GPU.Plan.Batched {
			continue
		}
		first.Pooled = make([]*rendering.SpriteBatch, len(p.slots))
		for j := range p.slots {
			first.Pooled[j] = &p.slots[j].batches[i]
			if j != 0 {
				draws[j*layers+i] = rendering.Drawing{}
			}
		}
	}
	// Light layers have no geometry either.
	return slices.DeleteFunc(draws, func(d rendering.Drawing) bool { return d.Mesh == nil })
}

func effectTexture(cache *rendering.TextureCache, id string, rgba bool) (*rendering.Texture, error) {
	const linear = textures.TextureFilterLinear
	if id == "" {
		return cache.Texture(assets.TextureSquare, linear)
	}
	if _, builtin := vfx.BuiltinTexture(id); !builtin {
		return cache.Texture(id, linear)
	}
	// A single mask can serve both straight-alpha sprites and shapes
	// that sample the red channel. Upload each encoding only on demand.
	key := id
	if !rgba {
		key += ":mask"
	}
	if tex, ok := cache.Find(key, linear); ok {
		return tex, nil
	}
	mask, err := vfx.DecodeTextureMask(id)
	if err != nil {
		return nil, err
	}
	data := make([]byte, len(mask.Pix)*4)
	for i, a := range mask.Pix {
		r := byte(255)
		if !rgba {
			r = a
		}
		data[4*i], data[4*i+1], data[4*i+2], data[4*i+3] = r, r, r, a
	}
	return cache.InsertRawLinearTextureWithPriority(key, data, mask.Rect.Dx(), mask.Rect.Dy(), linear, rendering.TextureUploadPriorityNormal)
}

// Associate each render stream with its fixed backing array before the
// first capture so per-view buffers can reserve the complete budget.
func reserveBindings(p *vfx.Plan, count, gpuMinCapacity int) *Pool {
	pool := &Pool{slots: make([]binding, count), spatial: p.UsesSpatialInputs()}
	if gpuMinCapacity > 0 {
		pool.players = p.NewResidentGPUPool(count, gpuMinCapacity)
	} else {
		pool.players = p.NewPool(count)
	}
	batches := make([]rendering.SpriteBatch, p.Layers()*count)
	for range count {
		player, _ := pool.players.Acquire()
		slot := &pool.slots[player.Index()]
		slot.player = player
		slot.batches, batches = batches[:p.Layers():p.Layers()], batches[p.Layers():]
		for i := range slot.batches {
			batch := &slot.batches[i]
			batch.Setup()
			batch.Sprites = player.RenderSprites(i)
			batch.GPU = player.GPUStream(i)
		}
	}
	for i := range pool.slots {
		pool.slots[i].player.Release()
	}
	return pool
}

// Acquire uses the fixed seed in the effect asset.
func (p *Pool) Acquire() (Playback, bool) {
	if p.players == nil {
		return Playback{}, false
	}
	return p.bind(p.players.Acquire())
}

// AcquireInstance chooses a fresh random seed for the new playback.
func (p *Pool) AcquireInstance() (Playback, bool) {
	if p.players == nil {
		return Playback{}, false
	}
	return p.bind(p.players.AcquireInstance())
}

// AcquireSeeded overrides the effect seed for this playback, including restarts.
func (p *Pool) AcquireSeeded(seed uint64) (Playback, bool) {
	if p.players == nil {
		return Playback{}, false
	}
	return p.bind(p.players.AcquireSeeded(seed))
}

// Seed returns the effective effect seed, or zero for an expired lease.
func (b *Playback) Seed() uint64 { return b.player.Seed() }

func (p *Pool) bind(player vfx.Player, ok bool) (Playback, bool) {
	if !ok {
		return Playback{}, false
	}
	p.slots[player.Index()].player = player
	if p.query != nil {
		player.SetCollisionQuery(p.query)
	}
	b := Playback{player: player, pool: p}
	b.SetVisible(true)
	return b, true
}

func (p *Pool) update(dt float64) {
	if q := &p.quality; q.device != nil {
		if q.observe(q.device.GPUTiming()) {
			p.applyQuality()
		}
	}
	for i := range p.slots {
		slot := &p.slots[i]
		if e := slot.entity; e != nil {
			b := Playback{player: slot.player, pool: p}
			active := e.IsActive() && !e.IsDestroyed()
			b.SetVisible(active)
			if active {
				source := slot.socket
				if source == nil {
					source = &e.Transform
				}
				if p.spatial {
					b.StepTransform(dt, source.WorldMatrix())
				} else {
					b.Step(dt, source.WorldPosition())
				}
			}
		}
	}
}

func (p *Pool) Close() {
	if q := &p.quality; q.stop != nil {
		q.stop()
	}
	p.quality = qualityController{}
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	for i := range p.slots {
		slot := &p.slots[i]
		slot.removeLights()
		slot.player.Release()
		for j := range slot.batches {
			slot.batches[j].Destroy()
		}
	}
	p.players = nil
	p.query = nil
	p.slots = nil
}

func (b *Playback) SetWind(w matrix.Vec3) bool { return b.player.SetWind(w) }

// Exposed inputs take effect together on the next simulation tick.
// Invalid values and expired leases leave the current settings unchanged.
func (b *Playback) SetFloat(name string, value matrix.Float) bool {
	return b.player.SetFloat(name, value)
}
func (b *Playback) SetColor(name string, value matrix.Color) bool {
	return b.player.SetColor(name, value)
}
func (b *Playback) SetVector(name string, value matrix.Vec3) bool {
	return b.player.SetVector(name, value)
}
func (b *Playback) ResetParameters() { b.player.ResetParameters() }

// Trigger queues named secondary births for the next simulation tick.
func (b *Playback) Trigger(name string) bool { return b.player.Trigger(name) }

// SetCollisionQuery installs a world-space sweep for scene colliders on this lease.
func (b *Playback) SetCollisionQuery(query vfx.CollisionQuery) bool {
	return b.player.SetCollisionQuery(query)
}

// SetTarget aims all beams at a world point, including while paused.
func (b *Playback) SetTarget(world matrix.Vec3) bool {
	if !b.player.SetTarget(world) {
		return false
	}
	b.sync()
	return true
}

// ClearTarget restores the authored endpoints relative to the source.
func (b *Playback) ClearTarget() {
	b.player.ClearTarget()
	b.sync()
}

// Stop leaves the existing sprites to fade out. Close releases the lease.
func (b *Playback) Stop() { b.player.Stop() }

func (b *Playback) Finished() bool { return b.player.Finished() }

func (b *Playback) Restart() {
	b.player.Restart()
	b.sync()
}

func (b *Playback) Step(dt float64, origin matrix.Vec3) {
	b.player.Step(dt, origin)
	b.sync()
}

// StepTransform manually drives an effect from a source pose, including
// rotation and scale on local and transform-inheriting layers.
func (b *Playback) StepTransform(dt float64, source matrix.Mat4) {
	b.player.StepTransform(dt, source)
	b.sync()
}

func (b *Playback) EmitterFrame(i int, origin matrix.Vec3) (matrix.Mat4, bool) {
	return b.player.EmitterFrame(i, origin)
}

func (b *Playback) SetAnchor(name string, pose matrix.Mat4) bool {
	if !b.player.SetAnchor(name, pose) {
		return false
	}
	b.sync()
	return true
}

// BindAnchor follows an entity, bone or other transform on each Step.
func (b *Playback) BindAnchor(name string, transform *matrix.Transform) bool {
	if !b.player.BindAnchor(name, transform) {
		return false
	}
	b.sync()
	return true
}

func (b *Playback) ClearAnchor(name string) bool {
	if !b.player.ClearAnchor(name) {
		return false
	}
	b.sync()
	return true
}

func (b *Playback) sync() {
	if !b.player.Valid() {
		return
	}
	slot := &b.pool.slots[b.player.Index()]
	for i := range slot.batches {
		slot.batches[i].Sprites = b.player.RenderSprites(i)
	}
	slot.syncLights()
}

func (b *Playback) SetVisible(visible bool) {
	if !b.player.Valid() {
		return
	}
	slot := &b.pool.slots[b.player.Index()]
	for i := range slot.batches {
		setVisible(&slot.batches[i], visible)
	}
	slot.syncLights()
}

// SetLayerVisible changes rendering without interrupting the layer's simulation.
// SetVisible and entity attachment updates override individual layer settings.
func (b *Playback) SetLayerVisible(layer int, visible bool) {
	if !b.player.Valid() {
		return
	}
	batches := b.pool.slots[b.player.Index()].batches
	if layer >= 0 && layer < len(batches) {
		setVisible(&batches[layer], visible)
		b.pool.slots[b.player.Index()].syncLights()
	}
}

func setVisible(batch *rendering.SpriteBatch, visible bool) {
	if visible {
		batch.Activate()
	} else {
		batch.Deactivate()
	}
}

// GPULayer reports whether this lease uses GPU execution for a given layer.
func (b *Playback) GPULayer(layer int) bool {
	return b.player.GPUStream(layer) != nil
}

// GPUEventSchedule reports whether this layer's event admission and indirect
// dispatch are produced on the device. False also covers non-event layers.
func (b *Playback) GPUEventSchedule(layer int) bool {
	g := b.player.GPUStream(layer)
	return g != nil && len(g.Plan.Schedule) != 0
}

// LayerExecution reports the active simulation backend. Invalid layers and
// expired leases have no execution mode.
func (b *Playback) LayerExecution(layer int) string {
	if !b.player.Valid() || layer < 0 || layer >= len(b.pool.slots[b.player.Index()].batches) {
		return ""
	}
	g := b.player.GPUStream(layer)
	if g == nil {
		return "cpu"
	}
	if g.Plan.Analytical {
		return "analytical"
	}
	return "compute"
}

// LayerStats reports the simulated population and births dropped since restart,
// including hidden sprites. Stale leases and unknown layers return zero.
func (b *Playback) LayerStats(layer int) (live int, dropped uint64) {
	if !b.player.Valid() || layer < 0 || layer >= len(b.pool.slots[b.player.Index()].batches) {
		return 0, 0
	}
	return b.player.Live(layer), b.player.Dropped(layer)
}

// Attach follows the entity on the simulation clock. Pass nil for manual stepping.
func (b *Playback) Attach(e *engine.Entity) {
	if !b.player.Valid() {
		return
	}
	slot := &b.pool.slots[b.player.Index()]
	slot.entity, slot.socket = e, nil
	b.SetVisible(e == nil || e.IsActive())
}

// AttachSocket uses the owner's activation state and the socket's world pose.
// Attach(nil) returns to manual stepping and drops the borrowed socket.
func (b *Playback) AttachSocket(owner *engine.Entity, socket *matrix.Transform) bool {
	if !b.player.Valid() || owner == nil || socket == nil {
		return false
	}
	b.Attach(owner)
	b.pool.slots[b.player.Index()].socket = socket
	return true
}

// AttachBone resolves a joint once after the skin has been initialized.
// Bone transforms already include the entity and parent joint chain.
func (b *Playback) AttachBone(owner *engine.Entity, jointID int32) bool {
	if !b.player.Valid() || owner == nil {
		return false
	}
	data := owner.ShaderData()
	if data == nil || data.SkinningHeader() == nil {
		return false
	}
	bone := data.SkinningHeader().FindBone(jointID)
	return bone != nil && b.AttachSocket(owner, &bone.Transform)
}

// Close also releases the registrations for a standalone playback.
func (b *Playback) Close() {
	if !b.player.Valid() {
		return
	}
	if b.pool.standalone {
		b.pool.Close()
		return
	}
	slot := &b.pool.slots[b.player.Index()]
	slot.entity, slot.socket = nil, nil
	slot.removeLights()
	for i := range slot.batches {
		batch := &slot.batches[i]
		batch.Sprites = batch.Sprites[:0]
	}
	b.player.Release()
}
