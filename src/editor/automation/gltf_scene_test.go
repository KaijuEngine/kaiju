// Copyright (c) 2015-present Brent Farris. MIT License.
package automation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/authoring"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/matrix"
)

func TestGLTFPlaceSceneComponents(t *testing.T) {
	root := t.TempDir()
	for _, folder := range []string{"database", "Content", "Imports"} {
		if err := os.Mkdir(filepath.Join(root, folder), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "database/project.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	src := `{"asset":{"version":"2.0"},"scene":1,
 "scenes":[{"nodes":[0]},{"nodes":[1]}],
 "nodes":[{"name":"Plan","camera":0},{"name":"Rig","children":[2],"matrix":[0,2,0,0,-3,0,0,0,0,0,4,0,7,8,9,1]},
 {"name":"Lens","translation":[1,0,0],"camera":1,"extensions":{"KHR_lights_punctual":{"light":0}}}],
 "extensionsUsed":["KHR_lights_punctual"],
 "extensions":{"KHR_lights_punctual":{"lights":[{"type":"spot","color":[1,0.5,0.25],"intensity":3,"range":17,"spot":{"innerConeAngle":0.2,"outerConeAngle":0.5}}]}},
 "cameras":[{"type":"orthographic","orthographic":{"xmag":4,"ymag":2,"znear":0,"zfar":50}},
 {"type":"perspective","perspective":{"yfov":1,"aspectRatio":1.5,"znear":0.1,"zfar":88}}]}`
	if err := os.WriteFile(filepath.Join(root, "Imports/Views.gltf"), []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	h := Session("headless", &Offline{Current: d}, Permissions{Save: true}).Handler()
	run(t, h, `kaiju.assets.import{source="Imports/Views.gltf"}`)
	run(t, h, `kaiju.assets.place_model{id="Content/Views.gltf",name="Default"}
 kaiju.assets.place_model{id="Content/Views.gltf",name="Other",scene=0}
 kaiju.stage.current():save("Views")`)
	reopened, err := authoring.Open(root, "Views")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	roots := reopened.Stage.Entities
	if len(roots) != 2 || len(roots[0].Children) != 1 || len(roots[1].Children) != 1 {
		t.Fatalf("unexpected roots %+v", roots)
	}
	rig := roots[0].Children[0]
	if rig.Name != "Rig" || rig.Position != (matrix.Vec3{7, 8, 9}) || rig.Scale != (matrix.Vec3{2, 3, 4}) || !matrix.Vec3Approx(rig.Rotation, matrix.Vec3{0, 0, 90}) || len(rig.Children) != 1 {
		t.Fatalf("rig %+v", rig)
	}
	decode := func(fields any, v any) {
		b, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(b, v); err != nil {
			t.Fatal(err)
		}
	}
	lens := rig.Children[0]
	if !matrix.Vec3Approx(lens.Position, matrix.Vec3{0, 2, 0}) || len(lens.DataBinding) != 2 {
		t.Fatal(lens)
	}
	preview := previewScene{}
	if err := preview.collect(t.Context(), reopened, roots, matrix.Mat4Identity(), "Lens"); err != nil || !matrix.Vec3Approx(preview.eye, matrix.Vec3{7, 10, 9}) {
		t.Fatalf("nested preview camera: %v, %v", preview.eye, err)
	}
	var c camera.CameraEntityData
	var l light.LightEntityData
	decode(lens.DataBinding[0].Fields, &c)
	decode(lens.DataBinding[1].Fields, &l)
	if c.IsMainCamera || c.Type != camera.CameraTypePerspective || c.Width != 1.5 || c.FarPlane != 88 || c.FOV < 57 || c.FOV > 58 {
		t.Fatal(c)
	}
	if l.Type != light.LightTypeSpot || l.Intensity != 3 || l.Range != 17 || l.Diffuse != (matrix.Vec3{1, .5, .25}) || l.OuterCutoff < .87 || l.OuterCutoff > .88 {
		t.Fatal(l)
	}
	decode(roots[1].Children[0].DataBinding[0].Fields, &c)
	if c.Type != camera.CameraTypeOrthographic || c.Width != 8 || c.Height != 4 {
		t.Fatal(c)
	}
}

func TestGLTFPreviewStroke(t *testing.T) {
	p, q := matrix.Vec3{1, 2, 3}, matrix.Vec3{5, 2, 1}
	a, b, c, ids := previewStroke(p, q, 2, 4, false)
	d, e, f, other := previewStroke(p, q, 2, 4, true)
	if a != d || c != e || a[1]-b[1] != 1 || f[1]-c[1] != 1 || a[2] != 3 || f[2] != 1 || ids != ([3]uint32{2, 2, 4}) || other != ([3]uint32{2, 4, 4}) {
		t.Fatal(a, b, c, d, e, f, ids, other)
	}
	a, b, c, _ = previewStroke(p, p, 0, 0, false)
	if a[1]-b[1] != 1 || c[0]-b[0] != 1 {
		t.Fatal(a, b, c)
	}
}
