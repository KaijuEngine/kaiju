package publish

import (
	"fmt"
	"reflect"
	"testing"

	"kaijuengine.com/editor/authoring"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestTerrainHLODPublish(t *testing.T) {
	root := newProject(t)
	d := openProject(t, root)
	addWeightMaterial(t, d)
	asset, err := d.SaveRVT(t.Context(), authoring.RVTSource{Path: "Content/Ridge.rvt", Settings: vt.DefaultAsset()})
	if err != nil {
		t.Fatal(err)
	}
	m, err := mt.Grid(16, 16, 32, 32)
	if err != nil {
		t.Fatal(err)
	}
	m.Weights = map[string][]matrix.Float{"Soil": make([]matrix.Float, len(m.Positions))}
	for i, p := range m.Positions {
		m.Weights["Soil"][i] = .5 + p.X()/16
	}
	s, err := mt.New("Ridge", m)
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.GridSize = 8
	s.Doc.Collision = true
	s.Doc.CollisionSurfaces = "Soil:43:0.7:0.2"
	s.Doc.Material = "strata"
	s.Doc.TextureChannels = "Soil,Gravel,Grass,Moss,Snow,Wetness"
	s.Doc.ChannelTexelWidth = .5
	s.Doc.RuntimeVirtualTexture = asset["id"].(string)
	s.Doc.HLODDistance = 100
	s.Doc.HLODCellSize = 20
	s.Doc.HLODEdgeLength = 2
	r, err := Compile(d, &s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Assets) != 4 || len(r.CollisionAssets) != 4 || len(r.HLODAssets) != 1 || len(r.HLODWeightMaps) != 1 || len(r.HLODWeightMaps[0]) != 2 || len(r.WeightMaps) != 4 {
		t.Fatal("expected four detailed sections and one aggregate with two weight pages", r)
	}
	p, err := Place(d, &s.Doc)
	if err != nil || !reflect.DeepEqual(r, p) {
		t.Fatal("compile and placement diverged", err, r, p)
	}
	if err = d.Save(); err != nil {
		t.Fatal(err)
	}
	fresh := openProject(t, root)
	children := fresh.Stage.Entities[0].Children
	if len(children) != 4 {
		t.Fatal("proxy must not add a duplicated Stage entity")
	}
	for i, e := range children {
		if !generatedSpatial(e) || !generatedCollider(e) || e.Mesh != r.Assets[i] || e.Material != "strata" || !reflect.DeepEqual(e.Textures, r.WeightMaps[i]) {
			t.Fatal("lost detail", e)
		}
		writer := false
		for _, b := range e.DataBinding {
			switch b.RegistraionKey {
			case physics.BindingKey():
				if fmt.Sprint(b.Fields["AssetKey"]) != r.CollisionAssets[i] {
					t.Fatal("collision replaced", b)
				}
			case response.TerrainVTKey():
				writer = b.Fields["Writer"] == true && fmt.Sprint(b.Fields["Asset"]) == s.Doc.RuntimeVirtualTexture
			case response.SpatialMeshKey():
				if fmt.Sprint(b.Fields["HLODMesh"]) != r.HLODAssets[0] || fmt.Sprint(b.Fields["HLODMembers"]) != "4" || fmt.Sprint(b.Fields["HLODWeight2"]) != r.HLODWeightMaps[0][1] {
					t.Fatal("lost proxy", b)
				}
			}
		}
		if !writer {
			t.Fatal("source RVT writer removed")
		}
	}
	t.Chdir(root)
	db, err := assets.NewDebugContentDatabase()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	host := engine.NewHost("HLOD", nil, db)
	proxy, err := km.ReadMesh(r.HLODAssets[0], host)
	if err != nil {
		t.Fatal(err)
	}
	if proxy.VirtualizedGeometry == nil || len(proxy.Indexes) >= len(m.Indices) || len(proxy.Indexes) == 0 {
		t.Fatal("missing VG or reduction", len(proxy.Indexes))
	}
	s.Doc.HLODDistance = 0
	s.Doc.StreamDistance = 200
	next, err := Publish(fresh, &s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.HLODAssets) > 0 || !reflect.DeepEqual(next.Assets, r.Assets) || !reflect.DeepEqual(next.CollisionAssets, r.CollisionAssets) {
		t.Fatal("turning off HLOD changed the source", next)
	}
	for _, e := range fresh.Stage.Entities[0].Children {
		for _, b := range e.DataBinding {
			if b.RegistraionKey == response.SpatialMeshKey() && (fmt.Sprint(b.Fields["HLODMesh"]) != "" || fmt.Sprint(b.Fields["HLODWeight1"]) != "") {
				t.Fatal("stale proxy and sampler", b)
			}
		}
	}
}
