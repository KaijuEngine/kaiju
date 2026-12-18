package content_previews

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"slices"
	"testing"

	"kaijuengine.com/editor/authoring"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/matrix"
)

func TestSpriteRegionPreviews(t *testing.T) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	files, err := pfs.New(t.TempDir())
	must(err)
	defer files.Close()
	cache := db.New()
	const texture = "Content/Sheet.png"
	red := color.RGBA{R: 255, A: 255}
	blue := color.RGBA{B: 255, A: 255}
	green := color.RGBA{G: 255, A: 255}
	write := func(left color.RGBA) {
		img := image.NewRGBA(image.Rect(0, 0, 4, 2))
		for y := range 2 {
			for x := range 2 {
				img.SetRGBA(x, y, left)
				img.SetRGBA(x+2, y, blue)
			}
		}
		var b bytes.Buffer
		must(png.Encode(&b, img))
		must(files.WriteFile(texture, b.Bytes(), 0644))
	}
	must(files.MkdirAll("Content", 0755))
	write(red)
	must(cache.Build(&files))
	sprite, err := authoring.NewSprite(&files, &cache, texture, "Content/Sheet.sprite")
	must(err)
	grid, err := sprite.Preview(authoring.SliceOptions{Mode: "grid", Cell: matrix.Vec2i{2, 2}})
	must(err)
	must(sprite.Apply(grid))
	must(sprite.Save())
	d := sprite.Document()
	cc, err := cache.Read(d.ContentID)
	must(err)
	if !HasSourcePreview(cc) {
		t.Fatal("sprite has no thumbnail")
	}
	p := ContentPreviewer{ed: stagePreviewEditor{previewTestEditor{&cache}, &files}, inProc: true}
	group := cc.Id() + "#region="
	left, right := group+d.Regions[0].ID, group+d.Regions[1].ID
	var published []string
	notify := func(key string, data []byte) {
		published = append(published, key)
		if data != nil {
			raw, err := files.ReadFile(p.previewPath(key))
			must(err)
			if !bytes.Equal(raw, data) {
				t.Fatal("notification preceded cache write")
			}
		}
	}
	read := func(key string, x, y int) color.Color {
		raw, err := files.ReadFile(p.previewPath(key))
		must(err)
		img, err := png.Decode(bytes.NewReader(raw))
		must(err)
		if img.Bounds() != image.Rect(0, 0, 96, 96) {
			t.Fatal(img.Bounds())
		}
		return img.At(x, y)
	}
	must(p.cacheSpritePreviews(cc, false, notify))
	if !slices.Equal(published, []string{cc.Id()}) || p.previewExists(left) || p.previewExists(right) {
		t.Fatal("eager expansion", published)
	}
	if read(cc.Id(), 24, 48) != red || read(cc.Id(), 72, 48) != blue || read(cc.Id(), 0, 0) != (color.RGBA{52, 52, 52, 255}) {
		t.Fatal("incorrect sheet or aspect fit")
	}
	must(p.cacheSpritePreviews(cc, true, notify))
	if !slices.Equal(published, []string{cc.Id(), left, right}) || read(left, 95, 95) != red || read(right, 0, 0) != blue {
		t.Fatal("incorrect child crop or ID", published)
	}
	p.contentSaved("unrelated")
	if len(p.pending) != 0 {
		t.Fatal("irrelevant edit triggered a redraw")
	}
	write(green)
	p.contentSaved(d.Texture)
	p.contentSaved(d.Texture)
	slices.Sort(p.pending)
	if !slices.Equal(p.pending, []string{cc.Id(), group}) {
		t.Fatal("expected one job per sheet and group", p.pending)
	}
	p.pending, p.queued = nil, nil
	must(p.cacheSpritePreviews(cc, true, notify))
	if read(left, 24, 24) != green || read(right, 24, 24) != blue {
		t.Fatal("stale pixels after source edit")
	}
	p.contentSaved(cc.Id())
	if !slices.Equal(p.pending, []string{cc.Id(), group}) {
		t.Fatal("definition save missed region thumbnails", p.pending)
	}
	must(files.Remove(texture))
	for _, children := range []bool{false, true} {
		if p.cacheSpritePreviews(cc, children, notify) == nil {
			t.Fatal("accepted deleted texture")
		}
	}
	if p.previewExists(cc.Id()) || p.previewExists(left) || p.previewExists(right) {
		t.Fatal("stale preview files after missing image")
	}
	p.pending, p.queued = nil, nil
	write(red)
	p.contentSaved(d.Texture)
	if len(p.pending) != 2 {
		t.Fatal("missing recovery subscriptions", p.pending)
	}
}

func TestSpriteThumbnailTransparentBounds(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for _, rect := range []image.Rectangle{{}, image.Rect(-1, 0, 1, 3), image.Rect(0, 0, 4, 5)} {
		if _, err := spriteThumbnail(img, rect); err == nil {
			t.Fatal("accepted invalid crop", rect)
		}
	}
	raw, err := spriteThumbnail(img, img.Bounds())
	if err != nil {
		t.Fatal(err)
	}
	thumb, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if thumb.At(0, 0) != (color.RGBA{52, 52, 52, 255}) || thumb.At(8, 0) != (color.RGBA{66, 66, 66, 255}) {
		t.Fatal("transparent pixels hid checkerboard")
	}
}
