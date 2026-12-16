package project

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/materialbuild"
)

func TestCameraEffectOnlyReferencedByLighting(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires Vulkan SDK")
	}
	p := guidProject(t)
	root := p.FileSystem()
	t.Chdir(root.Name())
	for _, dir := range []string{"build", "database/stock", "src", "Content"} {
		if err := root.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	s, err := ms.FromPreset("camera-echo")
	if err != nil {
		t.Fatal(err)
	}
	program, err := materialbuild.BuildCameraEffect(t.Context(), s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"Camera": program, "Studio": s})
	if err != nil {
		t.Fatal(err)
	}
	const path = "Content/Echo.material"
	guidWrite(t, p, path, string(data))
	if err := p.cacheDatabase.Build(root); err != nil {
		t.Fatal(err)
	}
	cc, err := p.cacheDatabase.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg := lighting.Default()
	profile := cfg.Default
	pass, _ := lighting.NewCameraPass("ghost", lighting.CameraGraph)
	pass.Asset, pass.Disabled = cc.Id(), true
	profile.Post.Passes[0] = pass
	cfg = cfg.With("", "windows", profile, false)
	data, err = json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	guidWrite(t, p, lighting.ProjectPath, string(data))
	p.Settings.EntryPointStage = "test"
	guidAsset(t, p, "Stage", "test", `{"Id":"test"}`, "")
	if err := p.PackageDebug(); err != nil {
		t.Fatal(err)
	}
	debug, err := assets.NewDebugContentDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer debug.Close()
	if err = p.Package(debug); err != nil {
		t.Fatal(err)
	}
	archive, err := assets.NewArchiveDatabase(filepath.Join(root.Name(), "build", "game.dat"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	for _, db := range []assets.Database{debug, archive} {
		raw, err := db.Read(pass.Asset)
		if err != nil {
			t.Fatal(err)
		}
		got, err := rendering.ReadCameraProgram(raw)
		if err != nil || got.SHA256 != program.SHA256 || !got.History {
			t.Fatal("lost camera program", err)
		}
		if db == archive && bytes.Contains(raw, []byte(`"Studio"`)) {
			t.Error("editor graph in game archive")
		}
	}
	guidWrite(t, p, path, "{}")
	if _, err := p.packageContent(); err == nil {
		t.Fatal("shipped a missing camera effect")
	}
}
