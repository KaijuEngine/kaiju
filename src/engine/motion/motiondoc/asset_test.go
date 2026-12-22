package motiondoc

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
)

func TestMotionContentInstances(t *testing.T) {
	// The bar extends past its own canvas. The second instance also has
	// an explicit clip. Neither may paint into the surrounding composition.
	db := assets.NewMockDB(map[string][]byte{
		"bar": []byte(`{
			"version":1,"width":16,"height":16,"background":"#00f",
			"parameters":{"ink":{"type":"color","default":"#fff"},"extent":24},
			"shapes":[{"id":"rect","type":"rect","width":24,"height":8,"fill":{"param":"ink"}}],
			"moments":[{"id":"land","time":1}],
			"tracks":[{"id":"expand","target":"rect","property":"width","from":0,"to":"$extent","endAt":"land","duration":1}]
		}`),
		"badge": []byte(`{
			"version":1,"width":32,"height":16,
			"parameters":{"accent":{"type":"color","default":"#f00"}},
			"shapes":[{"type":"group","id":"content","children":[
			    {"type":"instance","id":"bar","asset":"bar","overrides":{"ink":{"param":"accent"}}}
			]}]
		}`),
		"screen": []byte(`{
			"version":1,"width":64,"height":32,
			"parameters":{"color":{"type":"color","default":"#fff"}},
			"events":[{"id":"shown","time":1}],
			"shapes":[
				{"type":"instance","id":"a","asset":"badge","x":4,"overrides":{"accent":{"param":"color"}}},
				{"type":"instance","id":"b","asset":"badge","x":36,"clip":[2,0,12,16]}
			]
		}`),
	})
	c, err := Load(db, "screen", args{"color": "#0f0"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Canvas.Close()
	if c.Canvas.Duration() != 1 || len(c.Events) != 1 || c.Events[0].ID != "shown" {
		t.Fatalf("incorrect expanded duration/events: %+v", c)
	}
	pose, err := c.Canvas.AtTime(.5)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a/bar/rect", "b/bar/rect"} {
		if value, ok := pose.Snapshot()[id].(args); !ok || value["width"] != matrix.Float(12) {
			t.Fatalf("missing or misbound track on %q: %v", id, pose.Snapshot())
		}
	}
	final, err := c.Canvas.PreviewAt(t.Context(), 64, 32, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, pt := range []struct {
		x, y int
		want color.RGBA
	}{
		{6, 4, color.RGBA{G: 255, A: 255}},
		{6, 12, color.RGBA{B: 255, A: 255}},
		{22, 4, color.RGBA{}},
		{36, 4, color.RGBA{}},
		{42, 4, color.RGBA{R: 255, A: 255}},
		{51, 4, color.RGBA{}},
	} {
		if got := final.RGBAAt(pt.x, pt.y); got != pt.want {
			t.Errorf("(%d,%d) got %v want %v", pt.x, pt.y, got, pt.want)
		}
	}
}

func TestMotionContentReferences(t *testing.T) {
	source := []byte(`{
		"version":1,"width":32,"height":16,
		"shapes":[
			{"type":"image","id":"one","key":"b","width":8,"height":8},
			{"type":"group","id":"layer","children":[
				{"type":"image","id":"two","key":"a","x":8,"width":8,"height":8},
				{"type":"image","id":"stock","key":"kaiju-icon.png","width":8,"height":8,"opacity":0},
				{"type":"instance","id":"tag","asset":"badge"}
			]},
			{"type":"image","id":"three","key":"b","x":16,"width":8,"height":8},
			{"type":"instance","id":"another","asset":"badge"}
		]
	}`)
	textures, motions, err := References(source)
	if err != nil || !slices.Equal(textures, []string{"b", "a"}) || !slices.Equal(motions, []string{"badge"}) {
		t.Fatalf("texture IDs %v, motion IDs %v, err %v", textures, motions, err)
	}
	db := assets.NewMockDB(map[string][]byte{"badge": []byte(`{"version":1,"width":1,"height":1,"shapes":[]}`)})
	if _, err := CompileAsset(source, db, nil); err == nil {
		t.Fatal("accepted missing texture")
	}
	pixel := image.NewRGBA(image.Rect(0, 0, 1, 1))
	pixel.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	var data bytes.Buffer
	if err := png.Encode(&data, pixel); err != nil {
		t.Fatal(err)
	}
	db.AddFile("a", data.Bytes())
	db.AddFile("b", data.Bytes())
	c, err := CompileAsset(source, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Canvas.Close()
	frame, err := c.Canvas.PreviewAt(t.Context(), 32, 16, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := frame.RGBAAt(3, 3); got.R != 255 {
		t.Errorf("project texture not loaded: %v", got)
	}
}

func TestMotionContentRejectsBadLinks(t *testing.T) {
	if _, _, err := References([]byte(`{"version":1,"width":10,"height":10,"duration":1,
		"events":[{"id":"late","time":2}],"shapes":[{"type":"instance","id":"ref","asset":"child"}]}`)); err == nil {
		t.Fatal("linked source allowed event past explicit duration")
	}
	link := func(asset string) []byte {
		return []byte(`{"version":1,"width":10,"height":10,"shapes":[{"type":"instance","id":"ref","asset":"` + asset + `"}]}`)
	}
	db := assets.NewMockDB(map[string][]byte{
		"a": link("b"), "b": link("a"), "self": link("self"),
		"child":  []byte(`{"version":1,"width":10,"height":10,"shapes":[{"type":"circle","id":"inner","radius":2}]}`),
		"script": []byte(`{"version":1,"width":10,"height":10,"duration":1,"script":"return {}"}`),
	})
	for _, id := range []string{"a", "self"} {
		if c, err := Load(db, id, nil); err == nil || c != nil || !strings.Contains(err.Error(), "cyclic") {
			t.Errorf("cycle %q: %v", id, err)
		}
	}
	for _, source := range [][]byte{
		link("../child"), link("missing"), link("script"),
		[]byte(`{"version":1,"width":10,"height":10,"shapes":[{"type":"instance","id":"ref","asset":"child","overrides":{"bogus":1}}]}`),
		[]byte(`{"version":1,"width":10,"height":10,"shapes":[{"type":"instance","id":"ref","asset":"child","children":[]}]}`),
		[]byte(`{"version":1,"width":10,"height":10,"shapes":[{"type":"instance","id":"ref","asset":"child"}],
		"tracks":[{"id":"move","target":"ref/inner","property":"x","from":0,"to":10,"duration":1}]}`),
	} {
		if c, err := CompileAsset(source, db, nil); err == nil || c != nil {
			t.Errorf("accepted invalid reference %s", source)
		}
	}
}

func TestMotionContentUpgrade(t *testing.T) {
	legacy := []byte(`{
		"width":32,"height":16,"parameters":{"goal":22},"duration":2,
		"shapes":[{"type":"group","children":[{"type":"rect","width":8,"height":6},{"type":"circle","id":"shape1","radius":2}]}],
		"tracks":[{"target":"shape1","property":"x","from":1,"to":"$goal","duration":2}]
	}`)
	upgraded, err := Upgrade(legacy)
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range [][]byte{legacy, upgraded} {
		again, err := Upgrade(source)
		if err != nil || !bytes.Equal(upgraded, again) {
			t.Fatalf("unstable upgrade: %s, %v", again, err)
		}
	}
	if _, err := CompileAsset(legacy, nil, nil); err == nil {
		t.Fatal("unversioned asset skipped explicit migration")
	}
	d, err := Decode(legacy)
	if err != nil {
		t.Fatal(err)
	}
	original, err := d.Compile(args{"goal": 30}, nil)
	if err != nil {
		t.Fatal(err)
	}
	migrated, err := CompileAsset(upgraded, nil, args{"goal": 30})
	if err != nil {
		t.Fatal(err)
	}
	if len(migrated.Canvas.Snapshot()) != 3 || migrated.Canvas.Find("shape1") == nil {
		t.Fatalf("identity loss: %s", upgraded)
	}
	for _, time := range []float64{0, 1, 2, .5} {
		a, err := original.Canvas.PreviewAt(t.Context(), 32, 16, time)
		if err != nil {
			t.Fatal(err)
		}
		b, err := migrated.Canvas.PreviewAt(t.Context(), 32, 16, time)
		if err != nil || !bytes.Equal(a.Pix, b.Pix) {
			t.Fatalf("migration changed frame %g: %v", time, err)
		}
	}
}
