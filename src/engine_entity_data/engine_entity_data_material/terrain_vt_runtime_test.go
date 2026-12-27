package engine_entity_data_material

import (
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/terrainvt"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestRVTVolumeOrderMotionAndTeardown(t *testing.T) {
	cfg := vt.DefaultAsset()
	cfg.TileSize, cfg.VirtualSide, cfg.Layout, cfg.UploadsPerFrame = 8, 8, vt.LayoutSurface, 64
	data, err := vt.EncodeAsset(cfg)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "volume"), data, 0600); err != nil {
		t.Fatal(err)
	}
	db, err := assets.NewFileDatabase(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	host := engine.NewHost("RVT", nil, db)
	*host.TextureCache() = rendering.NewTextureCache(nil, db)
	e := engine.NewEntity(host.WorkGroup())
	owner := engine.NewEntity(host.WorkGroup())
	verts := []rendering.Vertex{
		{Position: matrix.Vec3{.2, 1, .2}}, {Position: matrix.Vec3{.2, 1, .8}}, {Position: matrix.Vec3{.8, 1, .2}},
	}
	writer := TerrainVT{Asset: "volume", Enabled: true, Writer: true}
	remove, err := AttachTerrainVTMesh(host, e, writer, verts, []uint32{0, 1, 2}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	key := volumeKey{host, "volume", true}
	value, ok := terrainVolumes.Load(key)
	if !ok {
		t.Fatal("writer must be able to arrive first")
	}
	v := value.(*terrainVolume)
	v.update()
	if v.cache != nil {
		t.Fatal("participant bounds used before volume arrived")
	}
	volume := RVTVolume{Asset: "volume", Enabled: true, Maximum: matrix.Vec3{8, 2, 8}}
	closeVolume, err := AttachRVTVolume(host, owner, volume)
	if err != nil {
		t.Fatal(err)
	}
	defer closeVolume()
	if _, err := AttachRVTVolume(host, e, volume); err == nil {
		t.Fatal("duplicate volume accepted")
	}
	// The CPU fixture intercepts the receiver callback before GPU creation.
	receiver := &volumeParticipant{owner: owner, bind: func(*rendering.Texture, *rendering.Texture) {}}
	v.members = append(v.members, receiver)
	v.update()
	stats, ok := RVTStats(host, "volume")
	if !ok || stats.Resident == 0 || stats.VirtualSide != 8 || stats.TileSize != 8 || RVTAllStats(host)["volume"] != stats {
		t.Fatal("asset settings or statistics lost", stats)
	}
	if v.cache.Table.NRGBAAt(0, 0).A != 255 || v.cache.Table.NRGBAAt(0, 0).B != 255 {
		t.Fatal("missing initial leaf")
	}
	before := v.current
	e.Transform.SetPosition(matrix.Vec3{6, 0, 6})
	v.update()
	if before != v.current || v.cache.Stats().Dirty == 0 || v.cache.Table.NRGBAAt(6, 6).A != 255 || v.cache.Table.NRGBAAt(6, 6).B != 255 {
		t.Fatal("writer move did not refresh cache in place", v.cache.Stats())
	}
	e.Deactivate()
	v.update()
	if v.cache.Stats().Resident != 0 {
		t.Fatal("inactive writer remained resident")
	}
	e.Activate()
	v.update()
	if v.cache.Stats().Resident == 0 {
		t.Fatal("reactivation lost writer")
	}
	remove()
	v.update()
	if v.cache.Stats().Resident != 0 {
		t.Fatal("detached writer still visible")
	}
	v.members = nil
	closeVolume()
	if _, ok := terrainVolumes.Load(key); ok {
		t.Fatal("leaked empty volume")
	}
	end, err := AttachRVTPreviewVolume(host, owner, volume, "preview")
	if err != nil {
		t.Fatal(err)
	}
	defer end()
	if _, ok := terrainVolumes.Load(key); ok {
		t.Fatal("preview shared runtime volume key")
	}
	if _, ok := terrainVolumes.Load(volumeKey{host, "preview", true}); !ok {
		t.Fatal("preview alias missing")
	}
}

func TestRVTWriterNormalMatrix(t *testing.T) {
	cfg := vt.DefaultAsset()
	cfg.Layout, cfg.VirtualSide, cfg.TileSize = vt.LayoutSurface, 8, 8
	cache, err := terrainvt.NewRVT(matrix.Vec3{}, matrix.Vec3{8, 2, 8}, nil, cfg)
	if err != nil {
		t.Fatal(err)
	}
	world := matrix.Mat4Identity()
	world.Scale(matrix.Vec3{2, 1, 1})
	n := matrix.Vec3{1, 1, 0}.Normal()
	m := volumeParticipant{active: true, id: 10, world: world, source: []terrainvt.Triangle{{
		P:      [3]matrix.Vec3{{0, 1, 0}, {0, 1, 8}, {4, 1, 0}},
		Normal: [3]matrix.Vec3{n, n, n},
	}}}
	if err := m.project(cache); err != nil {
		t.Fatal(err)
	}
	if !cache.Update(matrix.Vec3{}, 1) {
		t.Fatal("missing projected surface")
	}
	p := cache.Atlas.NRGBAAt(2, cache.Atlas.Rect.Dx()+2)
	if p.R != 170 || p.G != 128 {
		t.Fatalf("expected inverse-transpose normal, got %v", p)
	}
}

func TestRVTMainPassVisibility(t *testing.T) {
	h := engine.NewHost("RVT", nil, nil)
	e := engine.NewEntity(h.WorkGroup())
	surface := new(rendering.ShaderDataCombine)
	e.StoreShaderData(surface)
	vertices := []rendering.Vertex{{}, {Position: matrix.Vec3{0, 0, 1}}, {Position: matrix.Vec3{1, 0, 0}}}
	attach := func(mode string) func() {
		t.Helper()
		c := TerrainVT{Asset: "projection", Enabled: true, Writer: true, MainPass: mode}
		end, err := AttachTerrainVTMesh(h, e, c, vertices, []uint32{0, 1, 2}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return end
	}
	release := attach("from-volume")
	defer release()
	if !surface.IsInView() {
		t.Fatal("absent volume hid writer")
	}
	vv, _ := terrainVolumes.Load(volumeKey{h, "projection", true})
	v := vv.(*terrainVolume)
	v.volume = engine.NewEntity(h.WorkGroup())
	v.hidePrimitives = true
	v.update()
	if surface.IsInView() || !e.IsActive() {
		t.Fatal("volume suppression changed entity activity")
	}
	end := attach("never")
	v.volume.Deactivate()
	v.update()
	if surface.IsInView() {
		t.Fatal("one volume restored an independently suppressed drawing")
	}
	end()
	if !surface.IsInView() {
		t.Fatal("inactive volume retained suppression")
	}
	v.volume.Activate()
	v.update()
	surface.Deactivate()
	v.volume = nil
	release()
	if surface.IsInView() {
		t.Fatal("detaching writer restored an intentionally inactive drawing")
	}
	surface.Activate()
	if !surface.IsInView() {
		t.Fatal("suppression leaked")
	}
	for _, c := range []TerrainVT{{MainPass: "sometimes"}, {SortPriority: 32768}, {SkipMips: 8}, {MinCoverage: -1}} {
		c.Asset, c.Enabled, c.Writer = "projection", true, true
		if err := c.Validate(); err == nil {
			t.Fatalf("invalid writer accepted: %+v", c)
		}
	}
}

func TestRVTMultipleWritersShareSource(t *testing.T) {
	h := engine.NewHost("RVT outputs", nil, nil)
	e := engine.NewEntity(h.WorkGroup())
	verts := []rendering.Vertex{{}, {Position: matrix.Vec3{0, 0, 1}}, {Position: matrix.Vec3{1, 0, 0}}}
	cfg := TerrainVT{Asset: "one", WriterAsset2: "two", WriterAsset4: "four", Enabled: true, Writer: true}
	stop, err := AttachTerrainVTMesh(h, e, cfg, verts, []uint32{0, 1, 2}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	verts[0].Position[0] = 100
	var first *terrainvt.Triangle
	for _, name := range []string{"one", "two", "four"} {
		key := volumeKey{h, name, true}
		v, ok := terrainVolumes.Load(key)
		if !ok {
			t.Fatal("missing target", name)
		}
		tri := &v.(*terrainVolume).members[0].source[0]
		if tri.P[0].X() != 0 || first != nil && first != tri {
			t.Fatal("source mesh duplicated or mutable")
		}
		first = tri
	}
	stop()
	for _, name := range []string{"one", "two", "four"} {
		if _, ok := terrainVolumes.Load(volumeKey{h, name, true}); ok {
			t.Fatal("stale participant", name)
		}
	}
}
