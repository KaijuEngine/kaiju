// Copyright (c) 2015-present Brent Farris. MIT License.
package project

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
	"kaijuengine.com/rendering/textures"
)

// Build real archives through both the graph collector and stage serializer.
// The alternative is a source-only asset, not itself an export root.
func TestMaterialQualityArchive(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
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
			if mat.Program.Picking != nil {
				t.Fatal("picking shader shipped")
			}
			if !strings.HasPrefix(mat.Program.Surface.Shader.Name, "material/primary/") {
				t.Fatal("wrong program identity")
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
			if values["tint"] != matrix.ColorBlue() || values["layer.rim.power"] != matrix.Float(5) {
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
