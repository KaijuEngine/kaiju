package content_previews

import (
	"bytes"
	"fmt"
	"image/png"
	"slices"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

type motionPreviewEditor struct {
	previewTestEditor
	files *pfs.FileSystem
}

func (e motionPreviewEditor) ProjectFileSystem() *pfs.FileSystem { return e.files }

func TestMotionSourceThumbnail(t *testing.T) {
	files, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	cache := db.New()
	child, err := db.CreateDocumentAt(&files, &cache, "Content/Child.kmotion", []byte(`{"version":1,"width":320,"height":180,"shapes":[{"type":"circle","id":"dot","radius":16,"fill":"#f00","x":160,"y":90}]}`))
	if err != nil {
		t.Fatal(err)
	}
	parent, err := db.CreateDocumentAt(&files, &cache, "Content/Parent.kmotion", fmt.Appendf(nil, `{"version":1,"width":320,"height":180,"duration":2,
		"shapes":[{"type":"instance","asset":"%s","id":"part"}],
		"tracks":[{"id":"slide","target":"part","property":"x","from":-80,"to":80,"duration":2}]}`, child.Id()))
	if err != nil {
		t.Fatal(err)
	}
	if !HasSourcePreview(parent) {
		t.Fatal("no Motion thumbnail registered")
	}
	p := ContentPreviewer{ed: motionPreviewEditor{previewTestEditor{&cache}, &files}, inProc: true}
	raw, err := p.cacheSourcePreview(parent)
	if err != nil {
		t.Fatal(err)
	}
	image, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, a := image.At(160, 90).RGBA()
	if r != 65535 || g != 0 || b != 0 || a != 65535 {
		t.Fatal("expected midpoint red dot", r, g, b, a)
	}
	if raw, err := p.cacheSourcePreview(parent); err != nil || raw != nil {
		t.Fatal("unexpected cache miss", err)
	}
	p.contentSaved(child.Id())
	if !slices.Contains(p.pending, parent.Id()) {
		t.Fatal("parent not refreshed after child saved")
	}
}
