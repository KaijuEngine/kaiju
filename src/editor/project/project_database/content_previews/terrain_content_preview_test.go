package content_previews

import (
	"bytes"
	"image/png"
	"slices"
	"testing"

	terrain "kaijuengine.com/editor/mesh_terrain"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/matrix"
)

func TestTerrainThumbnailCache(t *testing.T) {
	fs, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	cache := db.New()
	cc := db.CachedContent{Path: "Content/World/Terraces.terrain", Config: db.ContentConfig{ID: "plateau", Type: db.Terrain{}.TypeName()}}
	cache.IndexCachedContent(cc)
	p := ContentPreviewer{ed: stagePreviewEditor{previewTestEditor{&cache}, &fs}, inProc: true}
	if !HasSourcePreview(cc) {
		t.Fatal("missing terrain preview provider")
	}
	mesh, err := terrain.Grid(4, 4, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	for range mesh.Positions {
		mesh.Colors = append(mesh.Colors, matrix.ColorGreen())
	}
	session, err := terrain.New("Terraces", mesh)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Save(fs.Root, cc.Path); err != nil {
		t.Fatal(err)
	}
	first, err := p.cacheSourcePreview(cc)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(first))
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	r, g, blue, _ := img.At(b.Dx()/2, b.Dy()/2).RGBA()
	if b.Dx() != 192 || b.Dy() != 192 || g <= max(r, blue) || img.At(0, 0) == img.At(b.Dx()/2, b.Dy()/2) {
		t.Fatal("thumbnail lost framing or painted vertex color")
	}
	if hit, err := p.cacheSourcePreview(cc); err != nil || hit != nil {
		t.Fatalf("unchanged terrain replayed, error %v", err)
	}
	// The base mesh stays the same. The saved layer must alter the preview.
	if err := session.Apply(terrain.Operation{Tool: "heightSculpt", Radius: 2, Strength: 4}); err != nil {
		t.Fatal(err)
	}
	if err := session.Save(fs.Root, ""); err != nil {
		t.Fatal(err)
	}
	p.contentSaved(cc.Id())
	if !slices.Equal(p.pending, []string{cc.Id()}) || p.previewExists(cc.Id()) {
		t.Fatal("save did not invalidate and schedule the terrain")
	}
	second, err := p.cacheSourcePreview(cc)
	if err != nil || len(second) == 0 || bytes.Equal(first, second) {
		t.Fatalf("changed layers did not produce a new thumbnail: %v", err)
	}
	cc.Missing = true
	if HasSourcePreview(cc) {
		t.Fatal("missing terrain requested a thumbnail")
	}
}

func TestTerrainThumbnailEmpty(t *testing.T) {
	fs, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	s, err := terrain.New("Blank", terrain.Mesh{})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Save(fs.Root, "Content/Blank.terrain"); err != nil {
		t.Fatal(err)
	}
	if data, err := renderTerrainThumbnail(fs.Root, s.Path); err == nil || data != nil {
		t.Fatal("empty terrain should fall back to its type icon")
	}
}

func TestTerrainThumbnailFraming(t *testing.T) {
	grid, err := terrain.Grid(12, 10, 20, 20)
	if err != nil {
		t.Fatal(err)
	}
	// A large, sparsely tessellated backdrop should not shrink the detailed
	// terrain in the foreground. Its full depth still needs to be rasterized.
	points := append(grid.Positions, matrix.Vec3{-460, -100, 300}, matrix.Vec3{460, -100, -300})
	lo, hi := terrainFrame(points)
	if lo.Y() > -100 || hi.Y() < 0 || lo.X() >= -6 || hi.X() <= 6 || hi.X()-lo.X() > 24 {
		t.Fatalf("foreground terrain not framed: %v to %v", lo, hi)
	}
}
