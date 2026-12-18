package authoring

import (
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

func TestCompositionCameraAndLayers(t *testing.T) {
	d, editor := spriteFixture(t)
	doc := editor.Document()
	doc.PixelsPerUnit = 10
	if err := editor.Edit(doc); err != nil {
		t.Fatal(err)
	}
	if err := editor.Save(); err != nil {
		t.Fatal(err)
	}
	d.Name = "Framed"
	call(t, d, "stage.create", args{"kind": "camera", "name": "Frame", "position": []any{1.023, 0, 10}, "fields": args{
		"Type": 1, "ReferenceWidth": 320, "ReferenceHeight": 180, "FitMode": 5, "IntegerScale": true, "PixelPerfect": true, "SnapCamera": true, "PixelsPerUnit": 20, "SafeArea": .1}})
	for _, tc := range []struct {
		name   string
		x, y   float64
		fields args
	}{
		{"Low", 0, -1, args{"LayerName": "Actors", "SortY": true}},
		{"High", 0, 1, args{"LayerName": "Actors", "SortY": true}},
		{"Overlay", .236, 0, args{"SortingLayer": 1, "CameraRelative": true, "PixelSnap": true}},
		{"Far", 0, 0, args{"SortingLayer": -2, "Parallax": []any{.5, 1}}},
	} {
		tc.fields["Sprite"] = doc.ContentID
		call(t, d, "stage.create", args{"kind": "sprite", "name": tc.name, "position": []any{tc.x, tc.y, 0}, "fields": tc.fields})
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	d = open(t, d.Files.Root.Name(), d.Name)
	f, err := d.Framing("Frame", 800, 480)
	if err != nil || f["viewport"] != (matrix.Vec4{80, 60, 640, 360}) || f["safeArea"] != (matrix.Vec4{144, 96, 512, 288}) || f["position"] != (matrix.Vec3{1, 0, 10}) || f["min"] != (matrix.Vec2{-7, -4.5}) {
		t.Fatalf("bad framing %+v, %v", f, err)
	}
	rows, err := d.DrawOrder("Frame", 800, 480)
	if err != nil || len(rows) != 4 {
		t.Fatal(rows, err)
	}
	for i, name := range []string{"Far", "High", "Low", "Overlay"} {
		if rows[i]["name"] != name {
			t.Fatal(rows)
		}
	}
	if rows[0]["displayPosition"] != (matrix.Vec3{.5, 0, 0}) || rows[3]["displayPosition"] != (matrix.Vec3{1.2, 0, 0}) || rows[3]["worldPosition"] != (matrix.Vec3{.236, 0, 0}) {
		t.Fatal(rows)
	}
	for _, fields := range []args{{"FitMode": -1}, {"ReferenceHeight": 0}, {"SafeArea": .5}} {
		if _, err := d.Call("stage.set", args{"id": "Frame", "fields": fields}); err == nil || !strings.Contains(err.Error(), "camera") {
			t.Fatalf("accepted invalid camera %v: %v", fields, err)
		}
	}
}
