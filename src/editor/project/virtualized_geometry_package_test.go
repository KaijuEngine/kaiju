package project

import (
	"encoding/json"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	vg "kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/rendering/virtual_geometry/fixture"
)

func TestVirtualizedGeometryGamePackaging(t *testing.T) {
	p := guidProject(t)
	root := p.FileSystem()
	t.Chdir(root.Name())
	for _, dir := range []string{"build", "database/stock", "src", "Content"} {
		if err := root.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	lights := lighting.Default()
	mobile, _ := lighting.Preset("performance")
	mobile.Skylight.Mode = "baked"
	bake := lighting.BakeVisibility(mobile.Skylight, matrix.Vec3{1, 2, 3}, func(*lighting.Volume) {})
	lights = lights.With("test", "android", mobile, false).WithBake("test", "android", bake)
	rawLights, err := json.Marshal(lights)
	if err != nil {
		t.Fatal(err)
	}
	if err = root.WriteFile(lighting.ProjectPath, rawLights, 0644); err != nil {
		t.Fatal(err)
	}
	settings := vg.DefaultSettings()
	settings.MinimumTriangles, settings.PixelError = 128, 1.75
	p.Settings.VirtualizedGeometry = settings
	p.Settings.ArchiveEncryptionKey = "archive test"
	p.Settings.EntryPointStage = "test"
	if err := p.Settings.Save(root); err != nil {
		t.Fatal(err)
	}
	verts, indices := fixture.Arch(64, 0)
	asset, err := (kaiju_mesh.KaijuMesh{Name: "Arch", Verts: verts, Indexes: indices}).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile("Content/arch.glb", asset, 0644); err != nil {
		t.Fatal(err)
	}
	if err := p.cacheDatabase.Build(root); err != nil {
		t.Fatal(err)
	}
	mesh, err := p.cacheDatabase.Resolve("arch.glb")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.cacheDatabase.Expose(root, mesh.Id(), "Arch"); err != nil {
		t.Fatal(err)
	}
	guidAsset(t, p, "Stage", "test", `{"Id":"test"}`, "")
	if err := p.PackageDebug(); err != nil {
		t.Fatal(err)
	}
	debug, err := assets.NewDebugContentDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer debug.Close()
	if err := p.Package(debug); err != nil {
		t.Fatal(err)
	}
	packed, err := assets.NewArchiveDatabase(p.packagePath(), []byte(p.Settings.ArchiveEncryptionKey))
	if err != nil {
		t.Fatal(err)
	}
	defer packed.Close()
	const webPath = "build/web.dat"
	if err := p.packageTarget(debug, p.EntityData(), webPath, archiveTarget{web: true}); err != nil {
		t.Fatal(err)
	}
	web, err := assets.NewArchiveDatabase(webPath, []byte(p.Settings.ArchiveEncryptionKey))
	if err != nil {
		t.Fatal(err)
	}
	defer web.Close()
	for _, db := range []assets.Database{debug, packed, web} {
		rawLights, err := db.Read(lighting.AssetKey)
		if err != nil {
			t.Fatal(err)
		}
		gotLights, err := lighting.Decode(rawLights)
		if err != nil || gotLights.Default != lights.Default || gotLights.Resolve("test", "android") != mobile || !gotLights.BakeFor("test", "android").Matches(mobile.Skylight) {
			t.Fatalf("%T: lighting %#v, %v", db, gotLights, err)
		}
		data, err := db.Read(mesh.Id())
		if err != nil {
			t.Fatal(err)
		}
		m, err := kaiju_mesh.Deserialize(data)
		if err != nil || m.VirtualizedGeometry == nil || len(m.Indexes) != len(indices) {
			t.Fatalf("%T: cooked=%t, %d source indices, %v", db, m.VirtualizedGeometry != nil, len(m.Indexes), err)
		}
		if len(m.VirtualizedGeometry.Groups) < 2 {
			t.Fatalf("%T: expected multiple groups", db)
		}
		for _, ref := range []string{mesh.Id(), kaiju_mesh.MeshRefString(mesh.Id(), m.Key)} {
			archive, err := vg.OpenArchiveMesh(db, ref)
			if err != nil {
				t.Fatal(err)
			}
			if _, debugBuild := db.(assets.DebugContentDatabase); debugBuild {
				if archive != nil {
					t.Fatal("expected the editable GLB path in debug builds")
				}
				continue
			}
			if archive == nil || archive.SourceTriangles != len(indices)/3 || archive.Hierarchy.Indices != nil {
				t.Fatalf("invalid archive mesh %q", ref)
			}
			for i := range archive.Hierarchy.Groups {
				if _, _, err := archive.ReadPage(i); err != nil {
					t.Fatalf("%s page %d: %v", ref, i, err)
				}
			}
		}
		raw, err := db.Read(vg.SettingsKey)
		if err != nil {
			t.Fatal(err)
		}
		var got vg.Settings
		if err := json.Unmarshal(raw, &got); err != nil || got != settings {
			t.Fatalf("%T: geometry settings %#v, %v", db, got, err)
		}
	}
}
