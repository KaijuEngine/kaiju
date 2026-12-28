package engine_entity_data_material

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/terrainvt"
	"kaijuengine.com/rendering/textures"
	vt "kaijuengine.com/rendering/virtual_texture"
)

// The volume is shared by its Stage participants on one host. All cache
// changes run before drawing, on that host's main thread.
type volumeKey struct {
	host  *engine.Host
	name  string
	asset bool
}

var terrainVolumes sync.Map
var pairID atomic.Uint64

// RVTAllStats and RVTStats are queried on the owning host's main thread.
func RVTAllStats(host *engine.Host) map[string]terrainvt.Stats {
	out := make(map[string]terrainvt.Stats)
	terrainVolumes.Range(func(k, value any) bool {
		key := k.(volumeKey)
		if key.host == host {
			if v := value.(*terrainVolume); v.cache != nil {
				out[key.name] = v.stats()
			}
		}
		return true
	})
	return out
}

func RVTStats(host *engine.Host, assetOrVolume string) (terrainvt.Stats, bool) {
	for _, asset := range []bool{true, false} {
		if entry, ok := terrainVolumes.Load(volumeKey{host, assetOrVolume, asset}); ok {
			if v := entry.(*terrainVolume); v.cache != nil {
				return v.stats(), true
			}
		}
	}
	return terrainvt.Stats{}, false
}

func (v *terrainVolume) stats() terrainvt.Stats {
	stats := v.cache.Stats()
	stats.Format = v.current.atlas.PhysicalFormat()
	stats.AtlasBytes = v.current.atlas.TextureGPUBytes()
	if v.current.atlas != nil {
		stats.Bytes = v.current.table.TextureGPUBytes() + stats.AtlasBytes
	}
	return stats
}

type volumeParticipant struct {
	settings  terrainvt.WriterSettings
	mainPass  string
	surface   rendering.DrawInstance
	show      func()
	id        uint64
	mat       *rendering.Material
	draw      *rendering.PropertyDrawInstance
	version   uint64
	textures  []*rendering.Texture
	writer    terrainvt.Writer
	gpuWriter *terrainvt.GPUWriter
	cpuOnly   bool
	owner     *engine.Entity
	bind      func(*rendering.Texture, *rendering.Texture)
	source    []terrainvt.Triangle
	world     matrix.Mat4
	active    bool
}
type terrainVolume struct {
	preview        []RVTPreviewInstances
	hidePrimitives bool
	key            volumeKey
	volume         *engine.Entity
	config         vt.Asset
	feedback       uint16
	device         *rendering.GPUDevice
	lo, hi         matrix.Vec3
	members        []*volumeParticipant
	cache          *terrainvt.Cache
	dirty          bool
	current        volumePair
	renderTarget   *rendering.Texture // valid only during cache.Update
	stop           func()
}

func (v *terrainVolume) start() {
	key, host := v.key, v.key.host
	terrainVolumes.Store(key, v)
	tick := host.OnFrameEnd.Add(v.update)
	closeID := host.OnClose.Add(func() { v.stopFeedback(); terrainVolumes.Delete(key) })
	v.stop = func() { host.OnFrameEnd.Remove(tick); host.OnClose.Remove(closeID) }
}

func (v *terrainVolume) stopFeedback() {
	if v.feedback != 0 {
		v.device.UnregisterVirtualTexture(v.feedback)
		v.feedback, v.device = 0, nil
	}
}

func (v *terrainVolume) closeIfEmpty() {
	if len(v.members) > 0 {
		return
	}
	v.stopFeedback()
	v.cache = nil
	v.current.release(v.key.host)
	v.current = volumePair{}
	if v.volume == nil {
		v.stop()
		terrainVolumes.Delete(v.key)
	}
}

// AttachRVTVolume allows receiver and writer components to be loaded before
// the projection entity. An asset key is distinct from legacy named volumes.
func AttachRVTVolume(host *engine.Host, e *engine.Entity, c RVTVolume) (func(), error) {
	return AttachRVTPreviewVolume(host, e, c, string(c.Asset))
}

// AttachRVTPreviewVolume reads the actual asset but binds it to a
// viewport-local name. Use that name as TerrainVT.Asset on preview meshes.
func AttachRVTPreviewVolume(host *engine.Host, e *engine.Entity, c RVTVolume, previewName string, instances ...RVTPreviewInstances) (func(), error) {
	if !c.Enabled {
		return func() {}, nil
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if previewName == "" {
		return nil, errors.New("missing RVT preview name")
	}
	if len(instances) != 0 && previewName == string(c.Asset) {
		return nil, errors.New("preview instances need a private RVT volume")
	}
	key := volumeKey{host, previewName, true}
	config, err := vt.ReadRVT(string(c.Asset), host.AssetDatabase())
	if err != nil {
		return nil, err
	}
	v := &terrainVolume{key: key}
	if existing, ok := terrainVolumes.Load(key); ok {
		v = existing.(*terrainVolume)
		if v.volume != nil {
			return nil, errors.New("RVT asset already has a Stage volume")
		}
	} else {
		v.start()
	}
	v.volume, v.config, v.lo, v.hi, v.dirty = e, config, c.Minimum, c.Maximum, true
	v.preview = instances
	v.hidePrimitives = c.HidePrimitives
	v.syncVisibility()
	detach := sync.OnceFunc(func() {
		v.stopFeedback()
		v.volume, v.cache, v.preview = nil, nil, nil
		v.syncVisibility()
		v.swap(volumePair{})
		v.closeIfEmpty()
	})
	handle := e.OnDestroy.Add(detach)
	return func() { e.OnDestroy.Remove(handle); detach() }, nil
}

type volumePair struct {
	table, atlas *rendering.Texture
	source       *terrainvt.Cache
}

func (p volumePair) release(h *engine.Host) {
	if p.table == nil {
		return
	}
	table, atlas := p.table, p.atlas
	release := func(device *rendering.GPUDevice, _ engine.RenderFrame) {
		if device != nil {
			device.DiscardRVTPages(atlas)
			device.DiscardRVTPages(table)
		}
		h.TextureCache().ForceRemoveTexture(table.Key, textures.TextureFilterNearest)
		h.TextureCache().ForceRemoveTexture(atlas.Key, textures.TextureFilterLinear)
	}
	if h.HasRenderer() {
		h.RunAfterRender(release)
	} else {
		release(nil, engine.RenderFrame{})
	}
}

func readWriter(h *engine.Host, e *engine.Entity) ([]terrainvt.Triangle, error) {
	keys := e.NamedData(engine.TextureWriterMeshKey)
	if len(keys) != 1 {
		return nil, errors.New("terrain VT writer needs a Stage mesh")
	}
	key, ok := keys[0].(string)
	if !ok || key == "" {
		return nil, errors.New("invalid terrain VT writer mesh")
	}
	verts, idx, builtin := rendering.BuiltInMeshData(key)
	if !builtin {
		m, err := kaiju_mesh.ReadMesh(key, h)
		if err != nil {
			return nil, err
		}
		verts, idx = m.Verts, m.Indexes
	}
	return writerTriangles(verts, idx)
}

func writerTriangles(verts []rendering.Vertex, idx []uint32) ([]terrainvt.Triangle, error) {
	if len(idx) == 0 || len(idx)%3 != 0 {
		return nil, errors.New("expected triangles on terrain VT writer")
	}
	out := make([]terrainvt.Triangle, len(idx)/3)
	for i, id := range idx {
		if uint64(id) >= uint64(len(verts)) {
			return nil, errors.New("invalid terrain VT writer vertex")
		}
		out[i/3].P[i%3] = verts[id].Position
		out[i/3].Color[i%3] = verts[id].Color
		out[i/3].UV[i%3] = verts[id].UV0
		out[i/3].Normal[i%3] = verts[id].Normal
	}
	return out, nil
}

func BindTerrainVT(host *engine.Host, e *engine.Entity, c TerrainVT) error {
	_, err := AttachTerrainVT(host, e, c)
	return err
}

// AttachTerrainVT returns a main-thread detach function for editor changes.
// Destroying the entity also releases the binding.
func AttachTerrainVT(host *engine.Host, e *engine.Entity, c TerrainVT) (func(), error) {
	return AttachTerrainVTMesh(host, e, c, nil, nil, nil)
}

// AttachTerrainVTMesh accepts transient editor geometry before upload.
// Passing nil slices reads the writer mesh from the Stage asset instead.
func AttachTerrainVTMesh(host *engine.Host, e *engine.Entity, c TerrainVT, verts []rendering.Vertex, indices []uint32, mat *rendering.Material) (func(), error) {
	draw := e.ShaderData()
	// Transient terrain sections display the diagnostic receiver shader.
	// Resolve their separate writer graph against its Studio defaults.
	if c.Writer && draw == nil && len(verts) != 0 && mat != nil && mat.Shader != nil && mat.Shader.UsesProperties() {
		draw = mat.Shader.NewPropertyDrawInstance()
	}
	return attachTerrainVT(host, e, c, verts, indices, mat, draw)
}

// AttachTerrainVTDraw uses the editor's live property instance and mesh asset.
func AttachTerrainVTDraw(host *engine.Host, e *engine.Entity, c TerrainVT, mat *rendering.Material, draw rendering.DrawInstance) (func(), error) {
	return attachTerrainVT(host, e, c, nil, nil, mat, draw)
}

func attachTerrainVT(host *engine.Host, e *engine.Entity, c TerrainVT, verts []rendering.Vertex, indices []uint32, mat *rendering.Material, draw rendering.DrawInstance) (func(), error) {
	if !c.Enabled {
		return func() {}, nil
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	// All outputs project the same immutable input mesh. Do not read the
	// source asset or retain another copy of it for each additional target.
	var source []terrainvt.Triangle
	if c.Writer {
		var err error
		if verts != nil || indices != nil {
			source, err = writerTriangles(verts, indices)
		} else {
			source, err = readWriter(host, e)
		}
		if err != nil {
			return nil, err
		}
	}
	assets := c.WriterAssets()
	c.WriterAsset2, c.WriterAsset3, c.WriterAsset4 = "", "", ""
	var releases []func()
	closeAll := sync.OnceFunc(func() {
		for i := len(releases) - 1; i >= 0; i-- {
			releases[i]()
		}
	})
	for i, id := range assets {
		if i > 0 && id == "" {
			continue
		}
		c.Asset = id
		if i > 0 {
			c.Receiver = false
		}
		release, err := attachOneTerrainVT(host, e, c, source, mat, draw)
		if err != nil {
			closeAll()
			return nil, err
		}
		releases = append(releases, release)
	}
	return closeAll, nil
}

func attachOneTerrainVT(host *engine.Host, e *engine.Entity, c TerrainVT, source []terrainvt.Triangle, mat *rendering.Material, draw rendering.DrawInstance) (func(), error) {
	key := volumeKey{host, c.Volume, false}
	if c.Asset != "" {
		key = volumeKey{host, string(c.Asset), true}
	}
	member := &volumeParticipant{owner: e, source: source}
	existing, found := terrainVolumes.Load(key)
	v := &terrainVolume{key: key, config: vt.DefaultAsset(), lo: c.Minimum, hi: c.Maximum, dirty: true}
	if found {
		v = existing.(*terrainVolume)
		if !key.asset && (v.lo != c.Minimum || v.hi != c.Maximum) {
			return nil, errors.New("terrain VT bounds differ within the named volume")
		}
	}
	var err error
	var release func()
	if mat == nil {
		for _, record := range e.NamedData(engine.DynamicMaterialKey) {
			if m, ok := record.(*rendering.Material); ok {
				mat = m
				break
			}
		}
	}
	if c.Writer {
		member.settings, member.mainPass, member.surface = c.WriterSettings(), c.MainPass, draw
		member.id = pairID.Add(1)
		member.mat = mat
		member.draw, _ = draw.(*rendering.PropertyDrawInstance)
		member.cpuOnly = !v.key.asset || v.config.EffectiveWriterMode() == vt.WriterCPU
		if err := member.compile(host); err != nil {
			return nil, err
		}
	}
	if c.Receiver {
		member.bind, release, err = host.Drawings.BindTexturePair(mat, "vt0Table", "vt1Atlas")
		if err != nil {
			return nil, err
		}
		if v.current.table != nil {
			member.bind(v.current.table, v.current.atlas)
		}
	}
	if !found {
		v.start()
	}
	v.members = append(v.members, member)
	member.visibility(v.hidePrimitives && v.volume != nil && v.volume.IsActive())
	detach := sync.OnceFunc(func() {
		if member.show != nil {
			member.show()
			member.show = nil
		}
		if release != nil {
			release()
		}
		v.members = slices.DeleteFunc(v.members, func(m *volumeParticipant) bool { return m == member })
		if len(member.source) > 0 && v.cache != nil {
			_ = v.cache.SetWriter(member.id, nil)
		}
		v.closeIfEmpty()
	})
	handle := e.OnDestroy.Add(detach)
	return func() { e.OnDestroy.Remove(handle); detach() }, nil
}

func (m *volumeParticipant) propertyVersion() uint64 {
	if m.draw != nil {
		return m.draw.PropertyValueVersion()
	}
	return 0
}

func (m *volumeParticipant) compile(host *engine.Host) error {
	if m.mat == nil {
		return nil
	}
	var writer terrainvt.Writer
	var gpuWriter *terrainvt.GPUWriter
	var err error
	if m.cpuOnly {
		writer, err = m.mat.RVTWriter(host.AssetDatabase(), m.draw)
	} else {
		writer, gpuWriter, err = m.mat.RVTWriters(host.AssetDatabase(), m.draw)
	}
	if err != nil {
		return err
	}
	m.writer, m.gpuWriter = writer, gpuWriter
	m.version = m.propertyVersion()
	m.textures = slices.Clone(m.mat.Textures)
	return nil
}

// Writer-only meshes can be admitted by Stage spatial loading after Init.
// Recompile when the live draw arrives, or when its inputs change.
func (m *volumeParticipant) refreshMaterial(host *engine.Host, cpuOnly bool) (bool, error) {
	attached := m.cpuOnly != cpuOnly
	m.cpuOnly = cpuOnly
	if m.mat == nil {
		for _, record := range m.owner.NamedData(engine.DynamicMaterialKey) {
			if mat, ok := record.(*rendering.Material); ok && mat != nil {
				m.mat = mat
				m.draw, _ = m.owner.ShaderData().(*rendering.PropertyDrawInstance)
				attached = true
				break
			}
		}
	}
	if m.mat == nil || !attached && m.propertyVersion() == m.version && slices.Equal(m.mat.Textures, m.textures) {
		return false, nil
	}
	return true, m.compile(host)
}

func (m *volumeParticipant) project(c *terrainvt.Cache) error {
	if !m.active {
		return c.SetWriter(m.id, nil)
	}
	out := slices.Clone(m.source)
	normal := m.world.Inverted().Transpose()
	for i := range out {
		t := &out[i]
		t.Writer = m.writer
		t.GPUWriter = m.gpuWriter
		for j, p := range t.P {
			t.P[j] = m.world.TransformPoint(p)
			n := t.Normal[j]
			n = matrix.Mat4MultiplyVec4(normal, matrix.Vec4{n[0], n[1], n[2], 0}).AsVec3()
			if n.LengthSquared() > 0 && !n.IsInf(0) {
				t.Normal[j] = n.Normal()
			} else {
				t.Normal[j] = matrix.Vec3{}
			}
		}
	}
	return c.TakeWriterWithSettings(m.id, out, m.settings)
}

func (m *volumeParticipant) visibility(hide bool) {
	if m.mainPass != "never" && m.mainPass != "from-volume" {
		return
	}
	if m.surface == nil {
		m.surface = m.owner.ShaderData()
	}
	if m.surface == nil {
		return
	}
	if m.mainPass == "never" || hide {
		if m.show == nil {
			m.show = m.surface.Base().HideForVirtualTexture()
		}
	} else if m.show != nil {
		m.show()
		m.show = nil
	}
}

func (v *terrainVolume) syncVisibility() {
	hide := v.hidePrimitives && v.volume != nil && v.volume.IsActive()
	for _, member := range v.members {
		member.visibility(hide)
	}
}

func (v *terrainVolume) update() {
	v.prepare(false)
}

// A manual bake needs the current projection even without a receiver.
func (v *terrainVolume) prepare(baking bool) {
	v.syncVisibility()
	if v.key.asset && (v.volume == nil || !v.volume.IsActive()) {
		v.stopFeedback()
		v.cache = nil
		if v.current.table != nil {
			v.swap(volumePair{})
		}
		return
	}
	h := v.key.host
	if !baking && !slices.ContainsFunc(v.members, func(m *volumeParticipant) bool { return m.bind != nil && m.owner.IsActive() }) {
		return
	}
	rebuilt := v.dirty || v.cache == nil
	if rebuilt {
		var err error
		if v.key.asset {
			v.cache, err = terrainvt.NewRVT(v.lo, v.hi, nil, v.config)
		} else {
			v.cache, err = terrainvt.New(v.lo, v.hi, nil)
		}
		if err != nil {
			slog.Error("building terrain VT", "error", err)
			v.swap(volumePair{})
			return
		}
		if v.key.asset {
			if v.feedback == 0 {
				h.RunOnRenderThread(func(device *rendering.GPUDevice) {
					v.device, v.feedback = device, device.RegisterVirtualTexture()
				})
			}
			v.cache.SetFeedbackID(v.feedback)
			if v.config.EffectiveWriterMode() == vt.WriterGPU || v.device.SupportsRVTWriter() {
				v.cache.SetBatchRenderer(v)
			}
		}
		v.dirty = false
	}
	if v.feedback != 0 {
		for _, p := range v.device.VirtualTextureRequests(v.feedback) {
			v.cache.RequestPage(p.Mip, p.X, p.Y)
		}
	}
	for _, m := range v.members {
		active := m.owner.IsActive()
		if m.bind != nil && active {
			v.cache.Request(m.owner.Transform.WorldPosition())
		}
		if len(m.source) == 0 {
			continue
		}
		model := m.owner.Transform.WorldMatrix()
		changed, err := m.refreshMaterial(h, !v.cache.UsesGPUWriter())
		if err != nil {
			slog.Error("updating RVT writer", "error", err)
			continue
		}
		if rebuilt || changed || active != m.active || model != m.world {
			m.active, m.world = active, model
			if err := m.project(v.cache); err != nil {
				_ = v.cache.SetWriter(m.id, nil)
				slog.Error("projecting RVT writer", "error", err)
			}
		}
	}
	if baking {
		return
	}
	if rebuilt && v.key.asset {
		if len(v.preview) == 0 {
			v.loadBake()
		} else if err := v.projectPreview(); err != nil {
			slog.Error("projecting RVT preview instances", "error", err)
		}
	}
	if err := v.publish(); err != nil {
		// GPU tiles have no CPU mirror. A partial transfer invalidates the
		// entire generation. Reproject from the writers on the next update.
		slog.Error("publishing terrain VT", "error", err)
		v.swap(volumePair{})
		v.cache = nil
	}
}

func (v *terrainVolume) swap(p volumePair) {
	for _, m := range v.members {
		if m.bind != nil {
			m.bind(p.table, p.atlas)
			// Receiver slots are runtime outputs. Rebinding the table must
			// not invalidate the same mesh's writer at every atlas refresh.
			if m.writer != nil && len(m.textures) >= 2 {
				copy(m.textures[:2], m.mat.Textures[:2])
			}
		}
	}
	v.current.release(v.key.host)
	v.current = p
}

// A cache generation owns a single persistent atlas. A manual bake may
// create a new cache before the first receiver requests it, so identity,
// not a per-frame rebuild flag, determines when to allocate the images.
func (v *terrainVolume) publish() error {
	h, c := v.key.host, v.cache
	p := v.current
	fresh := p.source != c
	if fresh {
		key := fmt.Sprintf("terrain-vt-%d", pairID.Add(1))
		p = volumePair{source: c}
		if err := volumeTransfer(h, func(device *rendering.GPUDevice) error {
			var err error
			p.table, p.atlas, err = h.TextureCache().CreateVirtualPair(device, key, c.Table, c.Atlas, v.config.Compression)
			return err
		}); err != nil {
			return err
		}
	}
	v.renderTarget = p.atlas
	changed := c.Update(h.PrimaryCamera().Position(), v.config.UploadsPerFrame)
	v.renderTarget = nil
	if changed {
		if err := volumeTransfer(h, p.patch); err != nil {
			if fresh {
				p.release(h)
			}
			return err
		}
	}
	if fresh {
		v.swap(p)
	}
	return nil
}

func volumeTransfer(h *engine.Host, transfer func(*rendering.GPUDevice) error) error {
	if !h.HasRenderer() {
		return transfer(nil)
	}
	err := errors.New("RVT render thread unavailable")
	h.RunOnRenderThread(func(device *rendering.GPUDevice) { err = transfer(device) })
	return err
}

// Only CPU-rendered and baked tiles have valid bytes in c.Atlas. Submit
// their individual rectangles before exposing any new table mappings.
func (p volumePair) patch(device *rendering.GPUDevice) error {
	c := p.source
	if err := p.atlas.WriteRegions(device, c.Atlas, c.AtlasChanges); err != nil {
		return err
	}
	return p.table.WriteRegions(device, c.Table, c.TableChanges)
}
