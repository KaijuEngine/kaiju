//go:build debug

package stage_workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/ui/markup"
	spatial "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	skin "kaijuengine.com/engine_entity_data/engine_entity_data_skin_animation"
	"kaijuengine.com/framework"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func TestMorphInspectorRoundTripAndPlay(t *testing.T) {
	w, base := newHierarchyWorkspace(t)
	ed := &motionDropEditor{propertyEditor: base}
	ed.project.LoadBuiltInBindings()
	w.ed = ed
	w.UiMan.Init(w.Host)
	dui := &w.detailsUI
	funcs := dui.setupFuncs()
	var err error
	w.detailsDoc, err = markup.DocumentFromHTMLAssetWithCSS(&w.UiMan, "editor/ui/workspace/stage_workspace_details.go.html", ":root { --ed-menu-bar-height: 0px; --ed-status-bar-height: 0px; }", nil, funcs, nil)
	if err != nil {
		t.Fatal(err)
	}
	dui.setup(w)
	dui.open()
	verts, indices := rendering.MeshQuadData()
	model := km.KaijuMesh{Verts: verts, Indexes: indices, MorphTargets: []km.MorphTarget{
		{Name: "Width", DefaultWeight: .25, Positions: []matrix.Vec3{{2, 0, 0}, {}, {}, {}}},
		{Name: "Height", DefaultWeight: .5, Positions: []matrix.Vec3{{0, 2, 0}, {}, {}, {}}},
	}}
	raw, err := model.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	const ref = "test-morph.glb"
	host := w.Host
	host.AssetDatabase().Cache(ref, raw)
	cache := host.MeshCache()
	*cache = rendering.NewMeshCache(nil, host.AssetDatabase())
	m := w.stageView.Manager()
	entity := m.AddEntity("Morph", matrix.Vec3{})
	entity.StageData.Description.Mesh = ref
	entity.StageData.Mesh = cache.Instantiate(model.CachedMesh(cache, ref), nil, nil, nil)
	key := skin.BindingKey()
	g := codegen.GeneratedTypeFromValue(key, skin.SkinAnimationEntityData{})
	entry := w.attachEntityData(entity, g)
	m.SelectEntity(entity)
	read := func() []framework.MorphWeight { return entry.BoundData.(*skin.SkinAnimationEntityData).MorphWeights }
	if values := read(); len(values) != 2 || values[0].Name != "Width" || values[1].Name != "Height" {
		t.Fatalf("missing automatic target labels: %v", values)
	}
	change := func(value string) {
		t.Helper()
		for el, row := range dui.nestedRows {
			if row.path == "MorphWeights[1].Weight" && !row.header {
				input := el.Children[1].Children[0]
				input.UI.ToInput().SetTextWithoutEvent(value)
				funcs["changeData"](input)
				return
			}
		}
		t.Fatal("no weight control in Stage Details")
	}
	file := filepath.Join(t.TempDir(), "shape.stage")
	for _, tc := range []struct {
		text string
		want matrix.Float
	}{{"0.75", .75}, {"0.25", .25}} {
		change(tc.text)
		if got := cache.MorphWeights(entity.StageData.Mesh); len(got) != 2 || got[0] != tc.want || got[1] != .5 {
			t.Fatalf("inspector preview %v", got)
		}
		desc := stages.EntityDescription{Id: "shape", Mesh: ref, Material: "surface", Scale: matrix.Vec3One(), DataBinding: []stages.EntityDataBinding{{RegistraionKey: key, Fields: entry.SavedFields()}}}
		desc.DataBinding = append(desc.DataBinding, stages.EntityDataBinding{RegistraionKey: spatial.SpatialMeshKey(), Fields: map[string]any{"Distance": 20}})
		stage := stages.Stage{Entities: []stages.EntityDescription{desc}}
		data, err := json.Marshal(stage.ToMinimized())
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		data, err = os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := stages.Deserialize(data)
		if err != nil {
			t.Fatal(err)
		}
		if err = entry.LoadSaved(g, 0, saved.Entities[0].DataBinding[0].Fields, false); err != nil {
			t.Fatal(err)
		}
		dui.reload()
		if read()[0].Weight != tc.want {
			t.Fatal("reopen", read())
		}
		db := assets.NewMockDB(map[string][]byte{ref: raw})
		play := engine.NewHost("morph play", nil, db)
		*play.MeshCache() = rendering.NewMeshCache(&rendering.GPUDevice{}, db)
		*play.MaterialCache() = rendering.NewMaterialCache(nil, db)
		play.MaterialCache().AddMaterial(&rendering.Material{Id: "surface", Shader: rendering.NewShader(rendering.ShaderDataCompiled{Name: "basic"}), Textures: []*rendering.Texture{{Key: "solid"}}})
		e := saved.Load(play).Roots[0]
		live := e.NamedData(km.MorphMeshKey)[0].(*rendering.Mesh)
		weights := play.MeshCache().MorphWeights(live)
		if weights[0] != tc.want || weights[1] != .5 {
			t.Fatalf("Play weights %v", weights)
		}
		// Production captures use the same component without a live player.
		if err := play.MeshCache().SetMorphWeights(live, []matrix.Float{0, 0}); err != nil {
			t.Fatal(err)
		}
		if err := entry.BoundData.(*skin.SkinAnimationEntityData).ApplyInitialPose(e, play); err != nil {
			t.Fatal(err)
		}
		if got := play.MeshCache().MorphWeights(live); got[0] != tc.want || got[1] != .5 {
			t.Fatalf("capture weights %v", got)
		}
		v, err := model.MorphedVertices(weights)
		if err != nil || v[0].Position != verts[0].Position.Add(matrix.Vec3{2 * tc.want, 1, 0}) {
			t.Fatalf("Play vertex %v %v", v, err)
		}
	}
}
