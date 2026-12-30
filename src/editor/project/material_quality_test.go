// Copyright (c) 2015-present Brent Farris. MIT License.
package project

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring/materialcook"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_embedded_content"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
	"kaijuengine.com/rendering/textures"
)

func lightingMaterialSDK(t *testing.T) {
	t.Helper()
	original := pfs.EngineFS
	t.Cleanup(func() { pfs.EngineFS = original })
	pfs.EngineFS.EngineFileSystemInterface = os.DirFS("../..").(pfs.EngineFileSystemInterface)
}

func TestMaterialLightingUpgrade(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	lightingMaterialSDK(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p := guidProject(t)
	s, err := ms.FromPreset("metal")
	must(err)
	s.Shadows = true
	data, err := materialcook.Build(t.Context(), s.Doc, materialcook.Options(s, "lens"))
	must(err)
	data.Program.LightingVersion = 0
	data.Program.Surface.Fragment = []byte("obsolete")
	// A pre-probe program has the same authored slots without the private
	// receiver word. Keep the fixture representative of projects on disk.
	data.Program.Surface.Shader.InstanceLayout, err = rendering.MaterialRecord(data.Program.Surface.Shader.Properties)
	must(err)
	raw, err := json.Marshal(struct {
		rendering.MaterialData
		Studio ms.State
	}{data, s})
	must(err)
	path := guidAsset(t, p, "Material", "lens", string(raw), "")
	check := func(raw []byte, archive bool) {
		t.Helper()
		var out rendering.MaterialData
		must(json.Unmarshal(raw, &out))
		must(out.ValidateProgram())
		if out.Program.LightingVersion != rendering.MaterialLightingVersion || out.Program.Shadow == nil ||
			archive != (out.Program.Picking == nil) || out.Program.Surface.Shader.Name != data.Program.Surface.Shader.Name {
			t.Fatal("lost lighting, identity, picking or shadow program")
		}
		found := false
		for _, group := range out.Program.Surface.Shader.LayoutGroups {
			for _, layout := range group.Layouts {
				found = found || layout.Set == 0 && layout.Binding == 14 && layout.NonWritable
			}
		}
		if !found || !out.Program.Surface.Shader.InstanceLayout.ReceiverFlags {
			t.Fatal("upgraded PBR shader lacks a read-only baked irradiance field")
		}
		if !archive {
			got, err := ms.ReadSource(raw)
			must(err)
			if ms.Revision(got) != ms.Revision(s) {
				t.Fatal("source changed")
			}
		}
		same, changed, err := materialcook.Upgrade(t.Context(), raw)
		must(err)
		if changed || !bytes.Equal(same, raw) {
			t.Fatal("unnecessary rebuild")
		}
	}
	// Version 3 existed both with and without the private probe receiver
	// word. Both layouts must upgrade once without changing public slots.
	legacy := data.Program.Surface.Shader.InstanceLayout
	for _, prior := range []struct {
		version int
		probes  bool
	}{{1, false}, {2, false}, {3, false}, {3, true}, {4, true}} {
		data.Program.LightingVersion = prior.version
		layout := *legacy
		if prior.probes {
			layout.AppendReceiverFlags()
		}
		data.Program.Surface.Shader.InstanceLayout = &layout
		old, err := json.Marshal(struct {
			rendering.MaterialData
			Studio ms.State
		}{data, s})
		must(err)
		product, changed, err := materialcook.Upgrade(t.Context(), old)
		must(err)
		if !changed {
			t.Fatalf("lighting v%d (probes=%v) was not refreshed", prior.version, prior.probes)
		}
		check(product, false)
	}
	data.Program.Surface.Shader.InstanceLayout = legacy
	data.Program.LightingVersion = 0

	editor := editor_embedded_content.EditorContent{Pfs: p.FileSystem()}
	editor.SetProjectContentIndex(p.CacheDatabase().List())
	preview, err := editor.Read("lens")
	must(err)
	check(preview, false)
	must(p.CacheDatabase().WriteDebugIndex(p.FileSystem(), "entry", "main"))
	var paths map[string]string
	must(json.Unmarshal([]byte(guidRead(t, p, pfs.DebugFolder+"/paths.json")), &paths))
	if paths[path] != paths["lens"] || paths[strings.TrimPrefix(path, "Content/")] != paths["lens"] || paths["lens"] == path {
		t.Fatal("debug aliases bypassed the upgraded material")
	}
	check([]byte(guidRead(t, p, paths["lens"])), false)
	cc, err := p.CacheDatabase().Read("lens")
	must(err)
	a := archiveMaterials{programs: map[string][]byte{}}
	product, err := p.materialForArchive(&a, cc, raw)
	must(err)
	check(product, true)
	if guidRead(t, p, path) != string(raw) {
		t.Fatal("overwrote material source")
	}
	data.Program.Surface.Shader.Properties[0].ID = "different"
	if err := materialcook.Refresh(t.Context(), &data, s); err == nil {
		t.Fatal("accepted incompatible saved controls")
	}
}

// Build real archives through both the graph collector and stage serializer.
// The alternative is a source-only asset, not itself an export root.
func TestMaterialQualityArchive(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	lightingMaterialSDK(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p := guidProject(t)
	for _, dir := range []string{"build", "database/stock", "src"} {
		must(p.FileSystem().MkdirAll(dir, 0755))
	}
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.Pix[0], img.Pix[1] = 211, 135
	var buf bytes.Buffer
	must(png.Encode(&buf, img))
	guidAsset(t, p, "Texture", "fulltex", buf.String(), "")
	bakedPath := guidAsset(t, p, "Texture", "lowtex", buf.String(), "")
	state, err := ms.FromPreset("unlit")
	must(err)
	state.Doc.Nodes = append(state.Doc.Nodes, materials.Apply("rest", "position"),
		materials.Apply("clock", "time"), materials.Apply("pulse", "sin", "clock"),
		materials.Constant("direction", materials.Vec3, 0, 1, 0),
		materials.Apply("offset", "mul", "direction", "pulse"),
		materials.Apply("animated", "add", "rest", "offset"))
	state.Doc.Outputs["position"] = "animated"
	ms.Parameter(&state.Doc, "baseMap").Asset = "fulltex"
	must(ms.AddLayer(&state.Doc, "rim"))
	optional := ms.BakeRecipe{Kind: "optional", Layers: []string{"layer.rim"}}
	alt, err := state.Candidate(optional, map[string]string{"lowtex": ms.Digest(buf.Bytes())}, func(s *ms.State) error {
		layer := ms.Layers(s.Doc)[0]
		layer.Enabled = false
		return ms.SetLayer(&s.Doc, layer)
	}, nil)
	must(err)
	ms.Parameter(&alt.Doc, "baseMap").Asset = textures.BakedData + "lowtex"
	cook := func(id string, s ms.State) []byte {
		mat, err := materialbuild.Build(t.Context(), s.Doc, materialbuild.Options{ID: id, Picking: true, IncludeDir: "../editor_embedded_content/editor_content/renderer/src"})
		must(err)
		if id == "candidate" {
			// Approval digests refer to the original, pre-upgrade candidate.
			mat.Program.LightingVersion = 0
		}
		raw, err := json.Marshal(struct {
			rendering.MaterialData
			Studio ms.State
		}{mat, s})
		must(err)
		return raw
	}
	low := cook("candidate", alt)
	guidAsset(t, p, "Material", "candidate", string(low), "")
	must(state.Approve("Mobile", "candidate", low, alt, nil))
	mainPath := guidAsset(t, p, "Material", "primary", string(cook("primary", state)), "")
	stage := stages.Stage{Id: "scene", Entities: []stages.EntityDescription{{Id: "object", Material: "primary", ShaderData: []stages.EntityDescriptionShaderDataField{
		{Name: "tint", Index: -1, Value: matrix.ColorBlue()},
		{Name: "layer.rim.power", Index: -1, Value: matrix.Float(5)},
	}}}}
	stageData, err := json.Marshal(stage.ToMinimized())
	must(err)
	p.Settings.EntryPointStage = "scene"
	guidWrite(t, p, "database/stock/rigid_motion.renderpass", "{}")
	guidWrite(t, p, "database/stock/rigid_motion.shaderpipeline", "{}")
	guidAsset(t, p, "Stage", "scene", string(stageData), "")
	for _, profile := range []string{"", "Handheld", "Desktop", "Mobile"} {
		func() {
			p.Settings.MaterialQuality = profile
			must(p.Package(nil))
			archive, err := assets.NewArchiveDatabase(filepath.Join(p.FileSystem().Name(), "build", "game.dat"), nil)
			must(err)
			raw, err := archive.Read("primary")
			defer archive.Close()
			must(err)
			if bytes.Contains(raw, []byte("Studio")) || archive.Exists("candidate") {
				t.Fatal("editor history or candidate leaked into archive")
			}
			var mat rendering.MaterialData
			must(json.Unmarshal(raw, &mat))
			must(mat.ValidateProgram())
			if mat.Program.LightingVersion != rendering.MaterialLightingVersion {
				t.Fatal("old lighting program shipped")
			}
			if mat.Program.Picking != nil {
				t.Fatal("picking shader shipped")
			}
			if !strings.HasPrefix(mat.Program.Surface.Shader.Name, "material/primary/") {
				t.Fatal("wrong program identity")
			}
			if mat.Program.Motion == nil || !mat.Program.MotionTime || mat.Program.Motion.Shader.Name != mat.Program.Surface.Shader.Name+"/motion" {
				t.Fatal("lost the motion companion or shipped it under the candidate's name")
			}
			if !archive.Exists("rigid_motion.renderpass") || !archive.Exists("rigid_motion.shaderpipeline") {
				t.Fatal("missing implicit motion companion dependencies")
			}
			expected, excluded := "fulltex", "lowtex"
			if profile == "Mobile" {
				expected, excluded = excluded, expected
				data, err := rendering.TexturePixelsFromAsset(archive, mat.Textures[0].Texture)
				must(err)
				if !bytes.Equal(img.Pix, data.Mem) {
					t.Fatal("RGBA data lost at zero alpha")
				}
			}
			if !archive.Exists(expected) || archive.Exists(excluded) || ms.TextureID(mat.Textures[0].Texture) != expected {
				t.Fatalf("%q wrong dependency set, got %v", profile, mat.Textures)
			}
			stageRaw, err := archive.Read("scene")
			must(err)
			decoded, err := stages.ArchiveDeserializer(stageRaw)
			must(err)
			values := map[string]any{}
			for _, field := range decoded.Entities[0].ShaderData {
				values[field.Name] = field.Value
			}
			// Scalar shader properties are stored as float32 in the runtime archive.
			if values["tint"] != matrix.ColorBlue() || values["layer.rim.power"] != float32(5) {
				t.Fatalf("stage override dropped: %#v", values)
			}
		}()
	}
	guidWrite(t, p, bakedPath, "changed")
	if err := p.Package(nil); err == nil || !strings.Contains(err.Error(), "rebake") {
		t.Fatalf("stale bake accepted: %v", err)
	}
	p.Settings.MaterialQuality = ""
	must(p.Package(nil))
	p.Settings.MaterialQuality = "Mobile"
	state.Doc.Name = "changed"
	guidWrite(t, p, mainPath, string(cook("primary", state)))
	if err := p.Package(nil); err == nil || !strings.Contains(err.Error(), "source changed") {
		t.Fatalf("stale source accepted: %v", err)
	}
}

func TestMaterialBundleRollback(t *testing.T) {
	p := guidProject(t)
	guidWrite(t, p, "Content/Low.material", "preserve")
	files := []db.MaterialFile{{Path: "Content/Low.png", ID: "lowtex", Data: []byte("data")}, {Path: "Content/Low.material", ID: "candidate", Data: []byte("{}")}}
	if err := db.CommitMaterialBundle(t.Context(), p.FileSystem(), p.CacheDatabase(), files); err == nil {
		t.Fatal("expected file conflict")
	}
	if p.FileSystem().FileExists("Content/Low.png") || len(p.CacheDatabase().List()) != 0 || guidRead(t, p, "Content/Low.material") != "preserve" {
		t.Fatal("partial publication")
	}
}

func TestMaterialKTXArchive(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	p := guidProject(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"build", "database/stock", "src"} {
		must(p.FileSystem().MkdirAll(dir, 0755))
	}
	// Exercise both archive identities. Inline assets are deduplicated, while
	// published files keep the texture ID assigned by the content database.
	raw, err := textures.EncodeBaked("rgba16f", 2, 1, []float32{2, -0.5, 1, 0, 4, 0, 0, 1})
	must(err)
	must(db.CommitMaterialBundle(t.Context(), p.FileSystem(), p.CacheDatabase(), []db.MaterialFile{{Path: "Content/Emission.ktx", ID: "emission", Data: raw}}))
	var entities []stages.EntityDescription
	for _, id := range []string{"inline", "published"} {
		s, err := ms.FromPreset("unlit")
		must(err)
		key := textures.EmbedBaked(raw)
		if id == "published" {
			key = textures.BakedData + "emission"
			s.Quality = &ms.QualitySettings{Dependencies: map[string]string{"emission": ms.Digest(raw)}}
		}
		ms.Parameter(&s.Doc, "baseMap").Asset = key
		mat, err := materialbuild.Build(t.Context(), s.Doc, materialbuild.Options{ID: id, Picking: true, IncludeDir: "../editor_embedded_content/editor_content/renderer/src"})
		must(err)
		b, err := json.Marshal(struct {
			rendering.MaterialData
			Studio ms.State
		}{mat, s})
		must(err)
		guidAsset(t, p, "Material", id, string(b), "")
		entities = append(entities, stages.EntityDescription{Id: id + "-mesh", Material: id})
	}
	stage := stages.Stage{Id: "scene", Entities: entities}
	b, err := json.Marshal(stage.ToMinimized())
	must(err)
	guidAsset(t, p, "Stage", "scene", string(b), "")
	p.Settings.EntryPointStage = "scene"
	must(p.Package(nil))
	archive, err := assets.NewArchiveDatabase(filepath.Join(p.FileSystem().Name(), "build", "game.dat"), nil)
	must(err)
	defer archive.Close()
	for _, id := range []string{"inline", "published"} {
		b, err := archive.Read(id)
		must(err)
		var mat rendering.MaterialData
		must(json.Unmarshal(b, &mat))
		if len(mat.Textures) != 1 || bytes.Contains(b, []byte(textures.BakedKTX)) {
			t.Fatalf("%s leaked inline texture data", id)
		}
		key := mat.Textures[0].Texture
		data, err := archive.Read(ms.TextureID(key))
		must(err)
		if !bytes.Equal(data, raw) {
			t.Fatal("KTX payload changed in archive")
		}
		loaded, err := rendering.TexturePixelsFromAsset(archive, key)
		must(err)
		if loaded.InternalFormat != textures.TextureInputTypeRgba16F || len(loaded.Mem) != 16 {
			t.Fatal("wrong archived texture layout")
		}
	}
}

func TestMaterialBakeDependencies(t *testing.T) {
	p := guidProject(t)
	fs, cache := p.FileSystem(), p.CacheDatabase()
	const model = `{"asset":{"version":"2.0"},"buffers":[{"uri":"mesh.bin","byteLength":4}]}`
	guidAsset(t, p, "Mesh", "model.gltf", model, "")
	guidWrite(t, p, "Content/Fixtures/mesh.bin", "abcd")
	digest, err := db.BakeDependencyDigest(fs, cache, "model.gltf")
	if err != nil {
		t.Fatal(err)
	}
	portable := fmt.Sprintln("Content/Fixtures/mesh.bin", sha256.Sum256([]byte("abcd")))
	if digest != ms.Digest([]byte(model+portable)) {
		t.Fatal("mesh hash did not use portable project paths")
	}
	guidWrite(t, p, "Content/Fixtures/mesh.bin", "efgh")
	if db.MatchesBakeDependency(fs, cache, "model.gltf", digest) {
		t.Fatal("accepted changed external geometry")
	}
	guidAsset(t, p, "Texture", "source", "pixels", "")
	cc, err := cache.Read("source")
	if err != nil {
		t.Fatal(err)
	}
	sampled := "sampled:" + db.BakeTextureDigest([]byte("pixels"), cc.Filter())
	if !db.MatchesBakeDependency(fs, cache, "source", sampled) {
		t.Fatal("sampled texture digest changed")
	}
	cc.Config.Filter = "nearest"
	cache.IndexCachedContent(cc)
	if db.MatchesBakeDependency(fs, cache, "source", sampled) {
		t.Fatal("accepted changed filter")
	}
	if !db.MatchesBakeDependency(fs, cache, "source", ms.Digest([]byte("pixels"))) {
		t.Fatal("data texture depends on filter override")
	}
}
