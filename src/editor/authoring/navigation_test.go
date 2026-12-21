package authoring

import (
	"fmt"
	"testing"

	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/navasset"
)

// Use real imported products. A source-only headless document must agree
// with the editor cache after the model is reimported under its stable ID.
func TestNavigationMeshReimport(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	const obj = "o Ramp\nusemtl Mat\nv 0 0 0\nv 0 0 10\nv %d 0 0\nvt 0 0\nvt 1 0\nvt 0 1\nvn 0 1 0\nvn 0 1 0\nvn 0 1 0\nf 1/1/1 2/2/2 3/3/3\n"
	write(t, root, "ramp.obj", fmt.Sprintf(obj, 10))
	a := args{"source": "ramp.obj", "path": "Content/ramp.obj"}
	plan, err := d.PlanImport(a)
	if err != nil {
		t.Fatal(err)
	}
	a["revision"] = plan["revision"]
	result, err := d.ImportAsset(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	call(t, d, "stage.create", args{"kind": "NavigationSettings"})
	call(t, d, "stage.create", args{"kind": "mesh", "mesh": result["id"], "components": args{"NavigationSurface": args{}}})
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	read := func() *nav.Mesh {
		t.Helper()
		a, err := navasset.Load(func(key string) ([]byte, error) { return d.Files.ReadFile(".kaiju/" + key) }, d.Stage.Id)
		if err != nil {
			t.Fatal(err)
		}
		m, err := a.Detail(nil)
		if err != nil || len(m.Groups[0].Tiles) == 0 {
			t.Fatalf("missing baked surface: %v", err)
		}
		return m
	}
	first := read()
	write(t, root, "Content/ramp.obj", fmt.Sprintf(obj, 30))
	if err := d.Cache.Build(d.Files); err != nil {
		t.Fatal(err)
	}
	if err := d.RefreshDebug(); err != nil {
		t.Fatal(err)
	}
	second := read()
	if second.SourceDigest == first.SourceDigest || len(second.Groups[0].Tiles) <= len(first.Groups[0].Tiles) {
		t.Fatal("reimport retained stale navigation")
	}
	reopened := open(t, root, "Main")
	if err := reopened.Save(); err != nil {
		t.Fatal(err)
	}
	if read().SourceDigest != second.SourceDigest {
		t.Fatal("headless save disagrees with reimport")
	}
}
