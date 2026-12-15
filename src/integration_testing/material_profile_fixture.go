//go:build editor

package integration_testing

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/project"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/rendering"
)

// Round-trip the cooked programs through game.dat, including the generated
// lookup texture. The test host has a fixed editor asset database, so return
// that texture inline after checking the game's archive reader.
func packagedStudy(master, low ms.State, masterData, lowData rendering.MaterialData) rendering.MaterialData {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	root, err := os.MkdirTemp("", "kaiju-quality-")
	must(err)
	defer os.RemoveAll(root)
	for _, dir := range []string{"Content", "database/stock", "build", "src", "debug"} {
		must(os.MkdirAll(filepath.Join(root, dir), 0755))
	}
	must(os.WriteFile(filepath.Join(root, "database", "project.json"), []byte("{}"), 0600))
	var p project.Project
	must(p.Open(root))
	defer p.FileSystem().Close()
	asset := func(kind, id string, value any) []byte {
		raw, err := json.Marshal(value)
		must(err)
		cat, ok := db.CategoryFromTypeName(kind)
		if !ok {
			panic(kind)
		}
		path := "Content/" + id + cat.ExtNames()[0]
		must(p.FileSystem().WriteFile(path, raw, 0644))
		cfg := db.ContentConfig{ID: id, Name: id, Type: kind}
		must(db.WriteConfig(path, cfg, p.FileSystem()))
		p.CacheDatabase().IndexCachedContent(db.CachedContent{Path: path, Config: cfg})
		return raw
	}
	type editable struct {
		rendering.MaterialData
		Studio ms.State
	}
	candidate := asset("Material", "candidate", editable{lowData, low})
	must(master.Approve("Mobile", "candidate", candidate, low, nil))
	asset("Material", "master", editable{masterData, master})
	scene := stages.Stage{Id: "scene", Entities: []stages.EntityDescription{{Id: "object", Material: "master"}}}
	asset("Stage", "scene", scene.ToMinimized())
	p.Settings.EntryPointStage = "scene"
	var result rendering.MaterialData
	for _, profile := range []string{"", "Desktop", "Handheld", "Mobile"} {
		p.Settings.MaterialQuality = profile
		must(p.Package(nil))
		func() {
			game, err := assets.NewArchiveDatabase(filepath.Join(root, "build", "game.dat"), nil)
			must(err)
			defer game.Close()
			raw, err := game.Read("master")
			must(err)
			if game.Exists("candidate") || bytes.Contains(raw, []byte("Studio")) {
				panic("leaked editor data")
			}
			var data rendering.MaterialData
			must(json.Unmarshal(raw, &data))
			must(data.ValidateProgram())
			expected := masterData
			if profile == "Mobile" {
				expected = lowData
			}
			if data.Program.Surface.Shader.Name != masterData.Program.Surface.Shader.Name || !bytes.Equal(data.Program.Surface.Fragment, expected.Program.Surface.Fragment) || data.Program.Picking != nil {
				panic("wrong shader for " + profile)
			}
			if profile == "Mobile" {
				if len(data.Textures) != 1 {
					panic("missing packaged LUT")
				}
				key := data.Textures[0].Texture
				_, err := rendering.TexturePixelsFromAsset(game, key)
				must(err)
				raw, err := game.Read(ms.TextureID(key))
				must(err)
				data.Textures[0].Texture = ms.EmbeddedTexture(raw)
				result = data
			}
			fmt.Printf("verified game.dat material profile %q\n", profile)
		}()
	}
	return result
}
