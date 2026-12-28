package authoring

import (
	"encoding/json"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/matrix"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestRVTSourceAndStage(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	d.Name = "RVT"
	src := RVTSource{Path: "Content/Grass.rvt", Settings: vt.DefaultAsset()}
	save := func(a RVTSource) string {
		t.Helper()
		out, err := d.SaveRVT(t.Context(), a)
		if err != nil {
			t.Fatal(err)
		}
		return out["id"].(string)
	}
	id := save(src)
	if _, err := d.SaveRVT(t.Context(), src); err == nil {
		t.Fatal("overwrote existing RVT without revision")
	}
	initial, err := d.OpenRVT(src.Path, "")
	if err != nil || initial.ID != id {
		t.Fatal(initial, err)
	}
	for _, budget := range []int{33, 8} {
		current, err := d.OpenRVT("", id)
		if err != nil {
			t.Fatal(err)
		}
		current.Settings.UploadsPerFrame = budget
		save(current)
		if _, err := d.SaveRVT(t.Context(), current); err == nil {
			t.Fatal("accepted stale RVT edit")
		}
		d = open(t, root, "")
		read, err := d.OpenRVT("", id)
		if err != nil || read.Settings != current.Settings {
			t.Fatal(read, err)
		}
	}
	d.Name = "RVT"
	call(t, d, "stage.create", args{"kind": "cube", "name": "Ground", "position": matrix.Vec3{8, 0, 0}, "components": args{"terrainVT": args{"Asset": id, "Writer": true, "Receiver": false, "GeneratedSource": "Grass"}}})
	call(t, d, "stage.create", args{"kind": "entity", "name": "Bounds", "components": args{"rvtVolume": args{"Asset": id}}})
	call(t, d, "stage.create", args{"kind": "cube", "name": "Hill", "position": matrix.Vec3{-8, 2, 0}})
	fit, err := d.FitRVT("Bounds", []string{"Ground", "Hill"}, "", 1)
	if err != nil || fit["min"].(matrix.Vec3)[0] > -9 || fit["max"].(matrix.Vec3)[0] < 9 {
		t.Fatal(fit, err)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	d = open(t, root, "RVT")
	if d.Stage.Entities[0].DataBinding[0].Fields["GeneratedSource"] != "Grass" {
		t.Fatal("lost generated writer")
	}
	check := func(want string) {
		t.Helper()
		report, err := d.ValidateProject(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if want == "" && report.Valid {
			return
		}
		for _, issue := range report.Issues {
			if issue.Code == want {
				return
			}
		}
		t.Fatalf("wanted %q, got %+v", want, report.Issues)
	}
	check("")
	// A legacy receiver reserves the same samplers but does not decode
	// the asset-managed projection. Validate the compiled graph too.
	for _, preset := range []string{"terrain-vt-receiver", "rvt-receiver"} {
		state, err := ms.FromPreset(preset)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(struct{ Studio ms.State }{state})
		if err != nil {
			t.Fatal(err)
		}
		if err := d.WriteStudio(t.Context(), "Content/"+preset+".material", preset, "", raw); err != nil {
			t.Fatal(err)
		}
		call(t, d, "stage.set", args{"id": "Hill", "material": preset, "components": args{"terrainVT": args{"Asset": id}}})
		if preset == "rvt-receiver" {
			check("")
		} else {
			check("terrainVT.binding")
		}
	}
	call(t, d, "stage.set", args{"id": "Bounds", "components": args{"rvtVolume": args{"Enabled": false}}})
	check("rvtVolume.missing")
	call(t, d, "stage.set", args{"id": "Bounds", "components": args{"rvtVolume": args{"Enabled": true}}})
	call(t, d, "stage.create", args{"kind": "entity", "name": "Other", "components": args{"rvtVolume": args{"Asset": id}}})
	check("rvtVolume.duplicate")
}

func TestRVTLowMipRecovery(t *testing.T) {
	d := open(t, fixture(t), "")
	out, err := d.SaveRVT(t.Context(), RVTSource{Path: "Content/Hills.rvt", Settings: vt.DefaultAsset()})
	if err != nil {
		t.Fatal(err)
	}
	id := out["id"].(string)
	read := func() RVTSource {
		t.Helper()
		src, err := d.OpenRVT("", id)
		if err != nil {
			t.Fatal(err)
		}
		return src
	}
	src := read()
	if err := db.WriteRVTBake(d.Files, id, []byte("bad")); err == nil {
		t.Fatal("published corrupt bake")
	}
	if err := d.Files.MkdirAll("database/rvt", 0755); err != nil {
		t.Fatal(err)
	}
	if err := d.Files.WriteFile(db.RVTBakePath(id), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	changed := read()
	if changed.BakeIssue == "" || changed.BakedBytes != 3 || changed.Revision == src.Revision {
		t.Fatal(changed)
	}
	if _, err := db.PackageRVTBake(d.Files, id); err == nil {
		t.Fatal("invalid cache packaged")
	}
	if _, err := d.BakeRVT(t.Context(), nil, id, src.Revision, 0); err == nil {
		t.Fatal("stale clear accepted")
	}
	if _, err := d.BakeRVT(t.Context(), nil, id, changed.Revision, 0); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != src {
		t.Fatal("clear changed asset", got)
	}
}
