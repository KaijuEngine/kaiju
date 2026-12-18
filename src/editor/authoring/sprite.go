package authoring

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"path"
	"reflect"
	"strings"
	"uuid"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

// SpriteEditor edits an isolated document. Immutable history entries never
// rewind the file or image digest used for conflict checks.
type SpriteEditor struct {
	files             *pfs.FileSystem
	cache             *db.Cache
	path              string
	img               image.Image
	size              matrix.Vec2i
	imageDigest, disk [sha256.Size]byte
	doc, saved        visual2d.SpriteDocument
	undo, redo        []visual2d.SpriteDocument
}

func OpenSprite(files *pfs.FileSystem, cache *db.Cache, asset string) (*SpriteEditor, error) {
	if files == nil || cache == nil {
		return nil, errors.New("sprite authoring requires an open project")
	}
	cc, err := cache.Resolve(asset)
	if err != nil || cc.Missing || cc.Virtual || cc.Config.Type != "Sprite" {
		return nil, fmt.Errorf("expected a sprite asset, got %q", asset)
	}
	raw, err := readSprite(files, cc.Path, cc.Id())
	if err != nil {
		return nil, err
	}
	doc, err := visual2d.DecodeSprite(raw, cc.Id())
	if err != nil {
		return nil, err
	}
	e := &SpriteEditor{files: files, cache: cache, path: cc.Path, doc: doc, saved: doc, disk: sha256.Sum256(raw)}
	if err := e.loadImage(); err != nil {
		return nil, err
	}
	if err := e.doc.Validate(e.size); err != nil {
		return nil, err
	}
	return e, nil
}

func readSprite(files *pfs.FileSystem, name, id string) ([]byte, error) {
	if err := spritePath(files, name); err != nil {
		return nil, err
	}
	m, err := db.ReadManifest(files, path.Dir(name))
	if err != nil {
		return nil, err
	}
	if m.Files[path.Base(name)].ID != id {
		return nil, fmt.Errorf("sprite %s was moved or replaced, reopen it", name)
	}
	return files.ReadFile(name)
}

func spritePath(files *pfs.FileSystem, name string) error {
	if !strings.HasPrefix(name, pfs.ContentFolder+"/") || !strings.EqualFold(path.Ext(name), ".sprite") {
		return errors.New("expected a .sprite file under Content/")
	}
	return db.ValidateSourcePath(files, name)
}

// NewSprite starts with one full-image region. It does not write a source or
// allocate a manifest entry until Save succeeds.
func NewSprite(files *pfs.FileSystem, cache *db.Cache, texture, name string) (*SpriteEditor, error) {
	if files == nil || cache == nil {
		return nil, errors.New("sprite authoring requires an open project")
	}
	if err := spritePath(files, name); err != nil {
		return nil, err
	}
	if _, err := files.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
		if err == nil {
			err = fs.ErrExist
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	cc, err := cache.Resolve(texture)
	if err != nil {
		return nil, err
	}
	d := visual2d.SpriteDocument{
		Header:  visual2d.Header{ContentID: uuid.NewV7().String(), Version: visual2d.DocumentVersion, Kind: "sprite"},
		Texture: cc.Id(), PixelsPerUnit: 100,
	}
	e := &SpriteEditor{files: files, cache: cache, path: name, doc: d}
	if err := e.loadImage(); err != nil {
		return nil, err
	}
	e.doc.Regions = []visual2d.Region{{
		ID: uuid.NewV7().String(), Name: strings.TrimSuffix(path.Base(name), path.Ext(name)),
		Frame: visual2d.Frame{
			Source: matrix.Vec4i{0, 0, e.size[0], e.size[1]}, Size: e.size, Pivot: matrix.Vec2FromArray(e.size).Scale(.5),
		},
	}}
	if err := e.doc.Validate(e.size); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *SpriteEditor) loadImage() error {
	raw, size, err := e.cache.SpriteTexture(e.files, e.doc.Texture)
	if err != nil {
		return err
	}
	e.imageDigest = sha256.Sum256(raw)
	e.size = size
	e.img, err = decodeSpriteImage(raw)
	return err
}

func (e *SpriteEditor) LayerImage(id string) (image.Image, error) {
	if id == "" || id == e.doc.Texture {
		return e.img, nil
	}
	raw, _, err := e.cache.SpriteTexture(e.files, id)
	if err != nil {
		return nil, err
	}
	return decodeSpriteImage(raw)
}

func decodeSpriteImage(raw []byte) (image.Image, error) {
	if textures.IsKTX(raw) {
		return textures.BakedThumbnail(raw)
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	return img, err
}

func (e *SpriteEditor) Path() string       { return e.path }
func (e *SpriteEditor) Size() matrix.Vec2i { return e.size }

// Image is shared read-only with the preview canvas.
func (e *SpriteEditor) Image() image.Image { return e.img }

func (e *SpriteEditor) Document() visual2d.SpriteDocument {
	return e.doc.Clone()
}

func (e *SpriteEditor) Revision() string {
	raw, _ := e.doc.RuntimeBytes(e.size)
	h := sha256.New()
	h.Write(e.imageDigest[:])
	h.Write(raw)
	return fmt.Sprintf("%x", h.Sum(nil))
}

func equalSprite(a, b visual2d.SpriteDocument) bool {
	return reflect.DeepEqual(a, b)
}

func (e *SpriteEditor) Dirty() bool { return !equalSprite(e.doc, e.saved) }

// Edit is one undo step, regardless of how many regions changed.
func (e *SpriteEditor) Edit(d visual2d.SpriteDocument) error {
	if d.Header != e.doc.Header || d.Texture != e.doc.Texture {
		return errors.New("cannot change a sprite's identity or source through a region edit")
	}
	d = d.Clone()
	d.Rig.SyncOrigins(d)
	if err := d.Validate(e.size); err != nil {
		return err
	}
	if equalSprite(e.doc, d) {
		return nil
	}
	e.undo = append(e.undo, e.doc)
	e.doc = d
	e.redo = nil
	return nil
}

func (e *SpriteEditor) Undo() bool {
	if len(e.undo) == 0 {
		return false
	}
	e.redo = append(e.redo, e.doc)
	i := len(e.undo) - 1
	e.doc = e.undo[i]
	e.undo = e.undo[:i]
	return true
}

func (e *SpriteEditor) Redo() bool {
	if len(e.redo) == 0 {
		return false
	}
	e.undo = append(e.undo, e.doc)
	i := len(e.redo) - 1
	e.doc = e.redo[i]
	e.redo = e.redo[:i]
	return true
}

func (e *SpriteEditor) Duplicate(id string) (string, error) {
	d := e.Document()
	r, ok := d.Region(id)
	if !ok {
		return "", fmt.Errorf("unknown region %q", id)
	}
	r.ID = uuid.NewV7().String()
	r.Name += " Copy"
	d.Regions = append(d.Regions, r)
	if err := e.Edit(d); err != nil {
		return "", err
	}
	return r.ID, nil
}

func (e *SpriteEditor) Rename(prefix string, start int) error {
	d := e.Document()
	if start < 0 || start > int(^uint(0)>>1)-len(d.Regions)+1 {
		return errors.New("invalid numbering start")
	}
	for i := range d.Regions {
		d.Regions[i].Name = fmt.Sprintf("%s%d", prefix, start+i)
	}
	return e.Edit(d)
}

func (e *SpriteEditor) Save() error { return e.SaveTo(e.files, e.cache) }

// SaveTo permits a deferred authoring operation to use a freshly opened
// handle to the same project. The caller owns project-level authorization.
func (e *SpriteEditor) SaveTo(files *pfs.FileSystem, cache *db.Cache) error {
	if files == nil || cache == nil || files.Name() != e.files.Name() {
		return errors.New("sprite belongs to another project")
	}
	if err := spritePath(files, e.path); err != nil {
		return err
	}
	raw, size, err := cache.SpriteTexture(files, e.doc.Texture)
	if err != nil {
		return err
	}
	if sha256.Sum256(raw) != e.imageDigest {
		return errors.New("sprite texture changed on disk, reopen the document")
	}
	sizes := map[string]matrix.Vec2i{e.doc.Texture: size}
	for _, id := range e.doc.TextureIDs()[1:] {
		_, dims, err := cache.SpriteTexture(files, id)
		if err != nil {
			return err
		}
		sizes[id] = dims
	}
	if err := e.doc.Rig.ValidateLayerSizes(e.doc, func(id string) (matrix.Vec2i, error) {
		return sizes[id], nil
	}); err != nil {
		return err
	}
	data, err := e.doc.RuntimeBytes(e.size)
	if err != nil {
		return err
	}
	id := e.doc.ContentID
	if e.saved.ContentID == "" {
		if _, err = db.CreateDocumentAtWithID(files, cache, e.path, id, data); err != nil {
			return err
		}
	} else {
		key := db.ManifestPath(path.Dir(e.path))
		files.Lock(key)
		defer files.Unlock(key)
		old, err := readSprite(files, e.path, id)
		if err != nil {
			return err
		}
		if cache.SourcePath(id) != e.path || sha256.Sum256(old) != e.disk {
			return errors.New("sprite changed on disk, reopen the document")
		}
		if err = cache.WriteDocument(files, id, data); err != nil {
			return err
		}
	}
	written, err := files.ReadFile(e.path)
	if err != nil {
		return err
	}
	e.files, e.cache = files, cache
	e.disk = sha256.Sum256(written)
	e.saved = e.doc
	return nil
}
