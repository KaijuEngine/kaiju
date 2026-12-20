package authoring

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestStagePrimitiveMaterial(t *testing.T) {
	d := open(t, fixture(t), "")
	for kind := range primitives {
		obj := call(t, d, "stage.create", args{"kind": kind, "name": kind}).(args)
		if obj["material"] != "pbr_opaque.material" {
			t.Fatalf("%s material = %v", kind, obj["material"])
		}
	}
	call(t, d, "stage.set", args{"id": "cube", "shader": args{"Color": []any{1, .5, 0, 1}}})
	call(t, d, "stage.set", args{"id": "cube", "shader": args{"MeRoEmAo": []any{0, .4, 0, 1}}})
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	r := open(t, d.Files.Name(), d.Name)
	cube := call(t, r, "stage.get", args{"id": "cube"}).(args)
	shader := cube["shader"].(args)
	// Shader property values round-trip through 32-bit GPU words.
	wantSurface := matrix.NewVec4(0, float32(.4), 0, 1)
	if cube["material"] != "pbr_opaque.material" || shader["VertColors"] != (matrix.Color{1, .5, 0, 1}) ||
		shader["MeRoEmAo"] != wantSurface {
		t.Fatal(cube)
	}
}

func TestStockMaterialStageFields(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/Paint.material", `{"ContentID":"paint","Shader":"pbr_opaque.shader"}`)
	write(t, root, "Content/Sky.material", `{"ContentID":"sky","Shader":"unlit.shader"}`)
	d := open(t, root, "")
	call(t, d, "stage.create", args{"kind": "cube", "name": "Roof", "material": "paint"})
	call(t, d, "stage.create", args{"kind": "plane", "name": "Bay", "material": "sky", "shader": args{"UVs": []any{0, 0, 1, 1}}})
	call(t, d, "stage.set", args{"id": "Roof", "shader": args{"VertColors": []any{.25, .5, 1, 1}}})
	call(t, d, "stage.set", args{"id": "Roof", "shader": args{"MeRoEmAo": []any{.75, .5, 0, 1}}})
	for _, bad := range []args{{"Flags": 1}, {"LightIds": []any{1, 2, 3, 4}}, {"VertColors": []any{1, 2}}, {"MeRoEmAo": []any{1, 1, "x", 1}}} {
		if _, err := d.Call("stage.set", args{"id": "Roof", "shader": bad}); err == nil {
			t.Fatal(bad)
		}
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	r := open(t, root, "")
	roof := call(t, r, "stage.get", args{"id": "Roof"}).(args)
	fields := roof["shader"].(args)
	if len(roof["shaderProperties"].([]rendering.ShaderProperty)) != 2 || fields["VertColors"] != (matrix.Color{.25, .5, 1, 1}) || fields["MeRoEmAo"] != (matrix.Vec4{.75, .5, 0, 1}) {
		t.Fatal(roof)
	}
	bay := call(t, r, "stage.get", args{"id": "Bay"}).(args)
	if bay["shader"].(args)["UVs"] != (matrix.Vec4{0, 0, 1, 1}) {
		t.Fatal(bay)
	}
}
