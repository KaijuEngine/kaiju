package publish

import (
	"bytes"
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
	"kaijuengine.com/rendering/textures"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestTerrainHLODHierarchyPublish(t *testing.T) {
	root := newProject(t)
	d := openProject(t, root)
	addWeightMaterial(t, d)
	m, err := mt.Grid(16, 16, 64, 64)
	if err != nil {
		t.Fatal(err)
	}
	m.Weights = map[string][]matrix.Float{"Soil": make([]matrix.Float, len(m.Positions)), "Snow": make([]matrix.Float, len(m.Positions))}
	for i, v := range m.Positions {
		m.Weights["Soil"][i] = .5 + v.X()/16
		m.Weights["Snow"][i] = matrix.Float(205) / 255
	}
	s, err := mt.New("Foothills", m)
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.GridSize = 4
	s.Doc.Material = "strata"
	s.Doc.TextureChannels = "Soil,Gravel,Grass,Moss,Snow,Wetness"
	s.Doc.ChannelTexelWidth = .5
	s.Doc.Collision = true
	s.Doc.CollisionSurfaces = "Soil:43:0.7:0.2"
	s.Doc.HLODCellSize, s.Doc.HLODDistance, s.Doc.HLODEdgeLength = 4, 20, .45
	s.Doc.HLODLevels = []mt.HLODLevel{{CellSize: 8, Distance: 40, EdgeLength: .7}, {CellSize: 12, Distance: 60, EdgeLength: 1.1}, {CellSize: 24, Distance: 80, EdgeLength: 2}}
	r, err := Compile(d, &s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Assets) != 16 || len(r.CollisionAssets) != 16 || len(r.HLODAssets) != 30 || len(r.HLODAssetLevels) != 30 || len(r.HLODWeightMaps) != 30 {
		t.Fatal("incorrect product counts", len(r.Assets), len(r.HLODAssets), r.HLODAssetLevels)
	}
	placed, err := Place(d, &s.Doc)
	if err != nil || !reflect.DeepEqual(placed, r) {
		t.Fatal("compile and placement diverged", err)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	fresh := openProject(t, root)
	t.Chdir(root)
	db, err := assets.NewDebugContentDatabase()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	host := engine.NewHost("Terrain hierarchy", nil, db)
	members := map[string]int{}
	byID := map[string]int{}
	var counts, triangles [4]int
	for index, id := range r.HLODAssets {
		level := r.HLODAssetLevels[index] - 1
		byID[id] = index
		counts[level]++
		proxy, err := km.ReadMesh(id, host)
		if err != nil || proxy.VirtualizedGeometry == nil || len(proxy.Indexes) == 0 {
			t.Fatalf("level %d mesh missing VG: %v", level+1, err)
		}
		triangles[level] += len(proxy.Indexes) / 3
		if len(r.HLODWeightMaps[index]) != 2 {
			t.Fatal("wrong weight page count", level)
		}
		cc, err := fresh.Cache.Read(r.HLODWeightMaps[index][1])
		if err != nil {
			t.Fatal(err)
		}
		raw, err := fresh.Files.ReadFile(cc.Path)
		if err != nil {
			t.Fatal(err)
		}
		page, err := textures.ReadBaked(raw)
		if err != nil || !bytes.Contains(page.Mem, []byte{205, 0, 0, 0}) {
			t.Fatal("snow channel missing", level, err)
		}
	}
	if counts != [4]int{16, 9, 4, 1} || triangles[0] >= len(m.Indices)/3 || triangles[1] >= triangles[0] || triangles[2] >= triangles[1] || triangles[3] >= triangles[2] {
		t.Fatal("unreduced hierarchy", counts, triangles)
	}
	childIDs := []string{}
	expected := map[string]string{}
	prefixes := []string{"HLOD", "HLOD2", "HLOD3", "HLOD4"}
	for i, e := range fresh.Stage.Entities[0].Children {
		childIDs = append(childIDs, e.Id)
		if !generatedSpatial(e) || !generatedCollider(e) || e.Mesh != r.Assets[i] || !reflect.DeepEqual(e.Textures, r.WeightMaps[i]) {
			t.Fatal("missing original section", i)
		}
		for _, b := range e.DataBinding {
			if b.RegistraionKey == physics.BindingKey() && fmt.Sprint(b.Fields["AssetKey"]) != r.CollisionAssets[i] {
				t.Fatal("collision changed", i)
			}
			if b.RegistraionKey != response.SpatialMeshKey() {
				continue
			}
			if fmt.Sprint(b.Fields["HLODSource"]) != response.HLODSourceKey(e.Mesh, e.Textures) {
				t.Fatal("source signature mismatch", i)
			}
			for level, prefix := range prefixes {
				id := fmt.Sprint(b.Fields[prefix+"Mesh"])
				index, ok := byID[id]
				if !ok || r.HLODAssetLevels[index] != level+1 || fmt.Sprint(b.Fields[prefix+"Weight2"]) != r.HLODWeightMaps[index][1] || fmt.Sprint(b.Fields[prefix+"Distance"]) != fmt.Sprint((level+1)*20) {
					t.Fatal("lost level or weight map", level+1, i)
				}
				members[id]++
				expected[id] = fmt.Sprint(b.Fields[prefix+"Members"])
			}
		}
	}
	for _, id := range r.HLODAssets {
		if fmt.Sprint(members[id]) != expected[id] {
			t.Fatal("region must count original sections", id, members[id], expected[id])
		}
	}
	s.Doc.HLODLevels = nil
	next, err := Publish(fresh, &s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(next.HLODAssets, r.HLODAssets[:16]) || !reflect.DeepEqual(next.CollisionAssets, r.CollisionAssets) || !reflect.DeepEqual(next.Assets, r.Assets) {
		t.Fatal("reducing levels changed retained cuts or collision")
	}
	if err := fresh.Save(); err != nil {
		t.Fatal(err)
	}
	reopened := openProject(t, root)
	for i, e := range reopened.Stage.Entities[0].Children {
		if e.Id != childIDs[i] {
			t.Fatal("republish moved section identities")
		}
		for _, b := range e.DataBinding {
			if b.RegistraionKey != response.SpatialMeshKey() {
				continue
			}
			for _, prefix := range prefixes[1:] {
				if fmt.Sprint(b.Fields[prefix+"Mesh"]) != "" || fmt.Sprint(b.Fields[prefix+"Weight2"]) != "" || fmt.Sprint(b.Fields[prefix+"Distance"]) != "0" || fmt.Sprint(b.Fields[prefix+"Members"]) != "0" {
					t.Fatal("stale fields after republish", prefix)
				}
			}
		}
	}
}

func TestTerrainHLODSparseRepublish(t *testing.T) {
	root := newProject(t)
	d := openProject(t, root)
	m, err := mt.Grid(16, 16, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	s, err := mt.New("Plateau", m)
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.Collision = true
	s.Doc.GridSize = 8
	s.Doc.HLODCellSize, s.Doc.HLODDistance, s.Doc.HLODEdgeLength = 8, 20, .01
	s.Doc.HLODLevels = []mt.HLODLevel{{CellSize: 20, Distance: 40, EdgeLength: 1}}
	r, err := Publish(d, &s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.HLODAssetLevels, []int{2}) || len(r.HLODAssets) != 1 {
		t.Fatal("irreducible children should join level 2", r)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	fresh := openProject(t, root)
	for i, e := range fresh.Stage.Entities[0].Children {
		if !generatedSpatial(e) {
			t.Fatal("missing level 2 spatial component")
		}
		for _, b := range e.DataBinding {
			if b.RegistraionKey != response.SpatialMeshKey() {
				continue
			}
			if fmt.Sprint(b.Fields["HLODMesh"]) != "" || fmt.Sprint(b.Fields["HLOD2Mesh"]) != r.HLODAssets[0] || fmt.Sprint(b.Fields["HLODSource"]) != response.HLODSourceKey(r.Assets[i], nil) {
				t.Fatal("incorrect sparse hierarchy", b)
			}
		}
	}
	s.Doc.HLODLevels = nil
	cleared, err := Publish(fresh, &s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(cleared.HLODAssets) > 0 || !reflect.DeepEqual(cleared.Assets, r.Assets) {
		t.Fatal("redundant proxy survived", cleared)
	}
	for _, e := range fresh.Stage.Entities[0].Children {
		if generatedSpatial(e) || !generatedCollider(e) {
			t.Fatal("expected original collision and no stale proxy", e)
		}
	}
}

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
