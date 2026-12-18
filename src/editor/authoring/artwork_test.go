package authoring

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

func artPreview(t *testing.T, d *Document, req ArtworkRequest) *ArtworkPreview {
	t.Helper()
	p, err := PreviewArtwork(d.Files, d.Cache, req)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func artApply(t *testing.T, d *Document, p *ArtworkPreview) *SpriteEditor {
	t.Helper()
	e, err := p.ApplyTo(d.Files, d.Cache)
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenSprite(d.Files, d.Cache, e.Path())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reopened.Document(), p.Document) {
		t.Fatalf("preview differs from reopened sprite: %+v vs %+v", reopened.Document(), p.Document)
	}
	return reopened
}

func TestArtworkImagesPreviewReimport(t *testing.T) {
	d, e := spriteFixture(t)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 4, 2))); err != nil {
		t.Fatal(err)
	}
	write(t, d.Files.Name(), "Content/Eyes.png", buf.String())
	if err := d.Cache.Build(d.Files); err != nil {
		t.Fatal(err)
	}
	req := ArtworkRequest{Path: e.Path(), Images: []string{"Content/Test.png", "Eyes.png"}}
	initial := artPreview(t, d, req)
	if d.Files.FileExists(req.Path) || len(initial.Document.Layers) != 2 || len(initial.Changes) != 3 {
		t.Fatalf("preview unexpectedly wrote a file or omitted changes: %+v", initial)
	}
	eye := initial.Document.Layers[1]
	if eye.Name != "Eyes" || eye.Pivot != (matrix.Vec2{2, 1}) || eye.Offset != eye.Pivot {
		t.Fatal(eye)
	}
	editor := artApply(t, d, initial)
	doc := editor.Document()
	doc.Layers[1].Offset = matrix.Vec2{5, 5}
	doc.Layers[1].Order = 8
	doc.Layers[1].Name = "My eyes"
	doc.Layers[1].Visible = false
	doc.Layers[1].Tint = matrix.ColorRed()
	doc.Layers[1].Opacity = .3
	doc.Variations = []v.Variation{{ID: "wink", Name: "Wink", Layers: []string{eye.ID}}}
	mesh, err := v.NewRigGrid("face", eye.ID, "", matrix.Vec2{4, 2}, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	doc.Rig = &v.Rig{Meshes: []v.RigMesh{mesh}}
	if err := editor.Edit(doc); err != nil {
		t.Fatal(err)
	}
	if err := editor.Save(); err != nil {
		t.Fatal(err)
	}
	req.Images = nil
	stale := artPreview(t, d, req)
	buf.Reset()
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 6, 4))); err != nil {
		t.Fatal(err)
	}
	write(t, d.Files.Name(), "Content/Eyes.png", buf.String())
	if _, err := stale.ApplyTo(d.Files, d.Cache); err == nil {
		t.Fatal("applied stale preview")
	}
	changed := artPreview(t, d, req)
	if len(changed.Changes) != 1 || changed.Changes[0].Action != "Update" || !slices.Contains(changed.Changes[0].Overrides, "offset") {
		t.Fatal(changed.Changes)
	}
	restored := artApply(t, d, changed).Document()
	doc.Layers[1].Pivot = matrix.Vec2{3, 2}
	if restored.Rig == nil || restored.Rig.Meshes[0].Layer != eye.ID || restored.Rig.Meshes[0].Origin != (matrix.Vec2{2, 3}) {
		t.Fatalf("lost layer binding or failed to update canvas origin: %+v", restored.Rig)
	}
	if !reflect.DeepEqual(restored.Variations, doc.Variations) || !reflect.DeepEqual(restored.Layers, doc.Layers) {
		t.Fatalf("lost override or failed to adopt new pivot: %+v", restored)
	}
	req.Images = []string{"Content/Test.png"}
	removed := artPreview(t, d, req)
	if len(removed.Warnings) != 1 || len(removed.Document.Layers) != 2 || removed.Document.Layers[1].ID != eye.ID {
		t.Fatal(removed)
	}
	if _, err := PreviewArtwork(d.Files, d.Cache, ArtworkRequest{Path: e.Path(), Images: []string{"Test.png", "Test.png"}}); err == nil {
		t.Fatal("accepted duplicate texture")
	}
	buf.Reset()
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	write(t, d.Files.Name(), "Content/Eyes.png", buf.String())
	req.Images = nil
	if _, err := PreviewArtwork(d.Files, d.Cache, req); err == nil || !strings.Contains(err.Error(), "outside visible image") {
		t.Fatal("accepted a hidden rig mesh extending beyond a smaller replacement", err)
	}
}

func TestArtworkAsepriteMetadataAndOverrides(t *testing.T) {
	d, e := spriteFixture(t)
	req := ArtworkRequest{Path: e.Path(), Source: "face.json"}
	const a = `{"frame":{"x":0,"y":0,"w":2,"h":2},"trimmed":true,"spriteSourceSize":{"x":4,"y":3,"w":2,"h":2},"sourceSize":{"w":8,"h":8},"duration":80}`
	const b = `{"frame":{"x":2,"y":0,"w":2,"h":2},"duration":120}`
	const format = `{"frames":%s,"meta":{"image":"Test.png","size":{"w":12,"h":6},"frameTags":[{"name":"blink","from":0,"to":1,"direction":"pingpong","repeat":"3"}]}}`
	write(t, d.Files.Name(), req.Source, fmt.Sprintf(format, `{"Z":`+a+`,"A":`+b+`}`))
	initial := artPreview(t, d, req)
	editor := artApply(t, d, initial)
	doc := editor.Document()
	frames := doc.Artwork.Frames
	if frames[0].Key != "Z" || frames[1].Key != "A" || frames[0].Duration != 80 || frames[1].Duration != 120 || doc.Artwork.Tags[0].Repeat != "3" || doc.Artwork.Tags[0].Direction != "pingpong" || doc.Regions[0].Trim != (matrix.Vec2i{4, 3}) || !doc.Regions[0].Packed {
		t.Fatal(doc.Artwork)
	}
	if len(doc.Clips) != 1 || doc.Clips[0].Name != "blink" || !doc.Clips[0].PingPong || doc.Clips[0].Repeat != 3 {
		t.Fatal(doc.Clips)
	}
	// Upgrade an existing pre-animation export once, while preserving a
	// subsequent manual deletion if that same tag is reimported again.
	legacy := doc.Clone()
	legacy.Clips = nil
	legacy.Artwork.ClipsImported = false
	if err := editor.Edit(legacy); err != nil {
		t.Fatal(err)
	}
	if err := editor.Save(); err != nil {
		t.Fatal(err)
	}
	editor = artApply(t, d, artPreview(t, d, req))
	if !reflect.DeepEqual(editor.Document().Clips, doc.Clips) {
		t.Fatal("old export did not acquire clips")
	}
	removed := editor.Document()
	removed.Clips = nil
	if err := editor.Edit(removed); err != nil {
		t.Fatal(err)
	}
	if err := editor.Save(); err != nil {
		t.Fatal(err)
	}
	if len(artPreview(t, d, req).Document.Clips) != 0 {
		t.Fatal("reimport restored a manually deleted clip")
	}
	seq, err := doc.Sequence(doc.Clips[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		time     float64
		index    int
		finished bool
	}{{.079, 0, false}, {.08, 1, false}, {.2, 0, false}, {.6, 0, true}} {
		if idx, done := seq.Sample(sample.time); idx != sample.index || done != sample.finished {
			t.Fatal(sample, idx, done)
		}
	}
	doc.Clips[0].Frames[0].Event = "close"
	doc.Clips[0].Frames[1].Duration = 70
	doc.Regions[0].Name = "Closed"
	doc.Regions[0].Pivot = matrix.Vec2{3, 6}
	mesh, err := v.NewRigGrid("face", "", doc.Regions[0].ID, matrix.Vec2{2, 2}, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	doc.Rig = &v.Rig{Meshes: []v.RigMesh{mesh}}
	if err := editor.Edit(doc); err != nil {
		t.Fatal(err)
	}
	if err := editor.Save(); err != nil {
		t.Fatal(err)
	}
	array := `[{"filename":"A",` + b[1:] + `,{"filename":"Z",` + strings.Replace(a[1:], "80", "90", 1) + `]`
	write(t, d.Files.Name(), req.Source, fmt.Sprintf(format, array))
	req.Source = ""
	p := artPreview(t, d, req)
	after := artApply(t, d, p).Document()
	if after.Rig == nil || after.Rig.Meshes[0].Region != after.Regions[1].ID || !reflect.DeepEqual(after.Rig.Meshes[0].Vertices, mesh.Vertices) {
		t.Fatal("changed rig mesh after Aseprite reordering")
	}
	if clip, ok := after.Clip(doc.Clips[0].ID); !ok || clip.Frames[0].Duration != 90 || clip.Frames[1].Duration != 70 || clip.Frames[0].Event != "close" || clip.Frames[0].Region != after.Regions[1].ID {
		t.Fatal(clip)
	}
	if after.Regions[1].ID != doc.Regions[0].ID || after.Regions[1].Name != "Closed" || after.Regions[1].Pivot != doc.Regions[0].Pivot || after.Artwork.Frames[1].Duration != 90 {
		t.Fatal(after)
	}
	for _, bad := range []string{strings.Replace(array, `"Z"`, `"A"`, 1), strings.Replace(array, `"A",`, `"A","rotated":true,`, 1), "[]"} {
		write(t, d.Files.Name(), "face.json", fmt.Sprintf(format, bad))
		if _, err := PreviewArtwork(d.Files, d.Cache, req); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}

type psdBytes struct{ bytes.Buffer }

func (b *psdBytes) u16(n int)                    { binary.Write(&b.Buffer, binary.BigEndian, uint16(n)) }
func (b *psdBytes) u32(n int)                    { binary.Write(&b.Buffer, binary.BigEndian, uint32(n)) }
func (b *psdBytes) block(x psdBytes)             { b.u32(x.Len()); b.Write(x.Bytes()) }
func (b *psdBytes) extra(key string, x psdBytes) { b.WriteString("8BIM" + key); b.block(x) }

func testPSD(name string, x int, red byte) []byte {
	var doc, section, info, pixels psdBytes
	doc.WriteString("8BPS")
	doc.u16(1)
	doc.Write(make([]byte, 6))
	doc.u16(4)
	doc.u32(8)
	doc.u32(12)
	doc.u16(8)
	doc.u16(3)
	doc.u32(0)
	doc.u32(0)
	info.u16(2)
	for i := range 2 {
		var extra, id, title psdBytes
		left := 2
		if i == 1 {
			left = x
		}
		info.u32(3)
		info.u32(left)
		info.u32(4)
		info.u32(left + 2)
		info.u16(4)
		for c, v := range []byte{red, 20, 30, 127} {
			if c == 3 {
				c = -1
			}
			info.u16(c)
			if i == 0 {
				info.u32(4)
				pixels.u16(0)
				pixels.Write([]byte{v, v})
			} else {
				info.u32(6)
				pixels.u16(1)
				pixels.u16(2)
				pixels.Write([]byte{255, v})
			}
		}
		if i == 0 {
			info.WriteString("8BIMnorm")
		} else {
			info.WriteString("8BIMmul ")
		}
		info.Write([]byte{128, 0, byte(i * 2), 0})
		extra.u32(0)
		extra.u32(0)
		extra.Write([]byte{3, 'A', 'r', 't'})
		id.u32(i + 1)
		extra.extra("lyid", id)
		if i == 1 {
			chars := utf16.Encode([]rune(name))
			title.u32(len(chars))
			for _, unit := range chars {
				title.u16(int(unit))
			}
			extra.extra("luni", title)
			extra.extra("lfx2", psdBytes{})
		}
		info.block(extra)
	}
	info.Write(pixels.Bytes())
	section.block(info)
	section.u32(0)
	doc.block(section)
	doc.u16(0)
	doc.Write(make([]byte, 4*12*8))
	return doc.Bytes()
}

func TestArtworkPSDLayerReimport(t *testing.T) {
	d, e := spriteFixture(t)
	req := ArtworkRequest{Path: e.Path(), Source: "face.psd"}
	write(t, d.Files.Name(), req.Source, string(testPSD("光", -1, 10)))
	p := artPreview(t, d, req)
	if d.Files.FileExists("Content/Sprites/Face.layers") || len(p.Warnings) != 2 {
		t.Fatal(p.Warnings)
	}
	editor := artApply(t, d, p)
	doc := editor.Document()
	layer := doc.Layers[1]
	if doc.Artwork.Canvas != (matrix.Vec2i{12, 8}) || layer.Name != "光" || layer.Visible || layer.Offset != (matrix.Vec2{0, 3.5}) || layer.Pivot != (matrix.Vec2{1, .5}) || layer.Opacity != float32(128)/255 {
		t.Fatal(doc)
	}
	img, err := editor.LayerImage(layer.Texture)
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{10, 20, 30, 127}) {
		t.Fatal(got)
	}
	doc.Layers[1].Visible = true
	doc.Layers[1].Tint = matrix.ColorRed()
	if err = editor.Edit(doc); err != nil {
		t.Fatal(err)
	}
	if err = editor.Save(); err != nil {
		t.Fatal(err)
	}
	req.Source = ""
	write(t, d.Files.Name(), "face.psd", string(testPSD("Spark", 4, 140)))
	changed := artPreview(t, d, req)
	updated := artApply(t, d, changed).Document()
	next := updated.Layers[1]
	if next.ID != layer.ID || next.Texture == layer.Texture || next.Name != "Spark" || next.Offset != (matrix.Vec2{5, 3.5}) || next.Tint != matrix.ColorRed() || !next.Visible {
		t.Fatal(next)
	}
	if _, err := d.Cache.Read(layer.Texture); err != nil {
		t.Fatal("deleted prior image", err)
	}
	for _, bad := range [][]byte{nil, []byte("8BPS"), testPSD("X", 0, 10)[:60]} {
		write(t, d.Files.Name(), "face.psd", string(bad))
		if _, err = PreviewArtwork(d.Files, d.Cache, req); err == nil {
			t.Fatal("accepted malformed PSD")
		}
	}
}

func TestPSDZIPAndBadRow(t *testing.T) {
	for _, mode := range []byte{2, 3} {
		var encoded bytes.Buffer
		encoded.Write([]byte{0, mode})
		z := zlib.NewWriter(&encoded)
		raw := []byte{23, 55, 89, 100}
		if mode == 3 {
			raw = []byte{23, 32, 89, 11}
		}
		z.Write(raw)
		z.Close()
		got, err := decodePSDChannel(encoded.Bytes(), 2, 2)
		if err != nil || !bytes.Equal(got, []byte{23, 55, 89, 100}) {
			t.Fatal(got, err)
		}
	}
	if unpackPSDRow(make([]byte, 1), []byte{255, 1}) == nil {
		t.Fatal("accepted expanding PackBits run")
	}
}
