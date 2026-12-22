package project

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/motion/motiondoc"
)

func TestMotionContentDependencies(t *testing.T) {
	p := guidProject(t)
	guidAsset(t, p, "Texture", "badge.png", "tex", "")
	guidAsset(t, p, "Texture", "unrelated.png", "tex", "")
	child := guidAsset(t, p, "Motion", "child", `{"version":1,"width":16,"height":16,"shapes":[
		{"id":"g","type":"group","children":[{"id":"c","type":"image","key":"badge.png","width":10,"height":10}]},
		{"id":"label","type":"text","text":"badge.png","size":8},
		{"id":"unrelated.png","type":"text","text":"unrelated.png","size":8}]}`, "")
	parent := guidAsset(t, p, "Motion", "parent", `{"version":1,"width":32,"height":32,"shapes":[{"id":"child","type":"instance","asset":"child"}]}`, "")
	guidAsset(t, p, "Motion", "unused", `{"version":2}`, "")
	if err := p.ChangeContentGuid("badge.png", "kaiju-icon"); err == nil {
		t.Fatal("renaming to a stock image key would silently redirect the composition")
	}
	for _, tc := range []struct{ id, owner string }{{"child", "parent"}, {"badge.png", "child"}, {"unrelated.png", ""}} {
		refs, err := p.FindReferences(tc.id)
		if err != nil || tc.owner == "" && len(refs) != 0 || tc.owner != "" && (len(refs) != 1 || refs[0].Id != tc.owner) {
			t.Fatal(tc.id, refs, err)
		}
	}
	for _, change := range [][2]string{{"badge.png", "logo"}, {"child", "nested"}} {
		if err := p.ChangeContentGuid(change[0], change[1]); err != nil {
			t.Fatal(err)
		}
	}
	if raw := guidRead(t, p, child); !strings.Contains(raw, `"key":"logo.png"`) || !strings.Contains(raw, `"text":"badge.png"`) {
		t.Fatal(raw)
	}
	if raw := guidRead(t, p, parent); !strings.Contains(raw, `"asset":"nested"`) || !strings.Contains(raw, `"id":"child"`) {
		t.Fatal(raw)
	}
	guidWrite(t, p, "src/game.go", `const fx = "parent"`)
	items, err := p.packageContent()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, item := range items {
		ids = append(ids, item.Id())
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []string{"logo.png", "nested", "parent"}) {
		t.Fatal(ids)
	}
}

func TestMotionPackageRejectsBadLinks(t *testing.T) {
	for _, item := range []string{
		`{"id":"a","type":"instance","asset":"missing"}`,
		`{"id":"a","type":"instance","asset":"self"}`,
		`{"id":"a","type":"instance","asset":"tex"}`,
		`{"id":"a","type":"image","key":"self","width":1,"height":1}`,
	} {
		p := guidProject(t)
		guidWrite(t, p, "src/game.go", `const fx = "self"`)
		guidAsset(t, p, "Texture", "tex", `{"version":1,"width":10,"height":10,"shapes":[]}`, "")
		guidAsset(t, p, "Motion", "self", `{"version":1,"width":16,"height":16,"shapes":[`+item+`]}`, "")
		if _, err := p.packageContent(); err == nil || !strings.Contains(err.Error(), "self.kmotion") {
			t.Fatal(item, err)
		}
	}
}

func TestMotionDebugAndReleasePlayback(t *testing.T) {
	p := guidProject(t)
	t.Chdir(p.FileSystem().Name())
	for _, dir := range []string{"build", "database/stock"} {
		if err := p.FileSystem().MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	guidWrite(t, p, "src/game.go", `const fx = "intro"`)
	p.Settings.EntryPointStage = "main"
	guidAsset(t, p, "Stage", "main", `{"Id":"main"}`, "")
	pixel := image.NewRGBA(image.Rect(0, 0, 1, 1))
	pixel.SetRGBA(0, 0, color.RGBA{B: 255, A: 255})
	var texture bytes.Buffer
	if err := png.Encode(&texture, pixel); err != nil {
		t.Fatal(err)
	}
	guidAsset(t, p, "Texture", "icon.png", texture.String(), "")
	guidAsset(t, p, "Motion", "intro", `{"version":1,"width":32,"height":32,"shapes":[
		{"type":"instance","asset":"card","id":"part"}]}`, "")
	guidAsset(t, p, "Motion", "card", `{"version":1,"width":32,"height":32,"shapes":[
		{"type":"image","id":"icon","key":"icon.png","width":8,"height":8},
		{"type":"circle","id":"dot","y":16,"radius":4,"fill":"#f00"}],
		"tracks":[{"id":"slide","target":"dot","property":"x","duration":1,"from":4,"to":28}]}`, "")
	if err := p.PackageDebug(); err != nil {
		t.Fatal(err)
	}
	debug, err := assets.NewDebugContentDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer debug.Close()
	if err := p.packageTo(debug, nil, p.packagePath(), false); err != nil {
		t.Fatal(err)
	}
	release, err := assets.NewArchiveDatabase(p.packagePath(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer release.Close()
	for _, db := range []assets.Database{debug, release} {
		c, err := motiondoc.Load(db, "intro", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Canvas.Close()
		player := c.Canvas.Player()
		player.Play()
		player.Advance(.5)
		frame, err := c.Canvas.PreviewAt(t.Context(), 32, 32, player.Time())
		if err != nil {
			t.Fatal(err)
		}
		r, g, b, a := frame.At(16, 16).RGBA()
		if r != 65535 || g != 0 || b != 0 || a != 65535 {
			t.Errorf("%T: expected a red dot in the middle, got %d %d %d %d", db, r, g, b, a)
		}
		if got := frame.RGBAAt(4, 4); got != pixel.RGBAAt(0, 0) {
			t.Errorf("%T: incorrect nested texture %v", db, got)
		}
	}
}
