package content_database

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

func TestRigExternalLayerReimport(t *testing.T) {
	root, dir := newConfigFS(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	put := func(name string, w, h int) {
		t.Helper()
		var b bytes.Buffer
		must(png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h))))
		writeFile(t, dir, "Content/"+name+".png", b.Bytes())
	}
	put("Canvas", 32, 32)
	put("Eyes", 12, 6)
	c := New()
	must(c.Build(root))
	canvas, err := c.Resolve("Canvas.png")
	must(err)
	eyes, err := c.Resolve("Eyes.png")
	must(err)
	m, err := v.NewRigGrid("lid", "blink", "", matrix.Vec2{12, 6}, 2, 2)
	must(err)
	d := v.SpriteDocument{
		Header:  v.Header{Kind: "sprite", ContentID: "actor", Version: v.DocumentVersion},
		Texture: canvas.Id(), PixelsPerUnit: 16,
		Regions:    []v.Region{{ID: "canvas", Name: "Canvas", Frame: v.Frame{Source: matrix.Vec4i{0, 0, 32, 32}, Size: matrix.Vec2i{32, 32}}}},
		Layers:     []v.SpriteLayer{{ID: "blink", Name: "Blink", Texture: eyes.Id(), Visible: false, Opacity: 1, Tint: matrix.ColorWhite()}},
		Variations: []v.Variation{{ID: "wink", Name: "Wink", Layers: []string{"blink"}}},
		Rig:        &v.Rig{Meshes: []v.RigMesh{m}},
	}
	original, err := d.RuntimeBytes(matrix.Vec2i{32, 32})
	must(err)
	cc, err := CreateDocumentAtWithID(root, &c, "Content/Actor.sprite", d.ContentID, original)
	must(err)
	check := func() {
		t.Helper()
		got, err := c.SpriteRuntimeBytes(root, cc)
		must(err)
		if !bytes.Equal(original, got) {
			t.Fatal("reimport modified the rig or a stable binding")
		}
	}
	check()
	put("Eyes", 12, 5)
	must(c.Build(root))
	if _, err = c.SpriteRuntimeBytes(root, cc); err == nil || !strings.Contains(err.Error(), `layer "blink"`) || !strings.Contains(err.Error(), `mesh "lid"`) {
		t.Fatalf("expected hidden layer mesh dimension error, got %v", err)
	}
	// A compatible replacement under the existing ID recovers immediately.
	put("Eyes", 14, 8)
	must(c.Build(root))
	check()
}
