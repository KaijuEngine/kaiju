package authoring

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

type ArtworkRequest struct {
	Path     string   `json:"path"`
	Source   string   `json:"source,omitempty"`
	Images   []string `json:"images,omitempty"`
	Texture  string   `json:"texture,omitempty"`
	Revision string   `json:"revision,omitempty"`
}

type ArtworkChange struct {
	Action    string   `json:"action"`
	Name      string   `json:"name"`
	ID        string   `json:"id,omitempty"`
	Fields    []string `json:"fields,omitempty"`
	Overrides []string `json:"overrides,omitempty"`
}

type ArtworkPreview struct {
	Document v.SpriteDocument `json:"document"`
	Changes  []ArtworkChange  `json:"changes"`
	Warnings []string         `json:"warnings"`
	Revision string           `json:"revision"`
	Added    []string         `json:"added,omitempty"`
	request  ArtworkRequest
	project  string
	textures []artworkTexture
	original []byte
	size     matrix.Vec2i
}

type artworkTexture struct {
	name, id string
	data     []byte
}

type artworkImport struct {
	*ArtworkPreview
	files    *pfs.FileSystem
	cache    *db.Cache
	baseline *v.Artwork
	next     *v.Artwork
}

func artDigest(raw []byte) string { return fmt.Sprintf("%x", sha256.Sum256(raw)) }

// Use name-based UUIDs so planning twice without writing yields the same IDs.
func artID(scope, key string) string {
	sum := sha256.Sum256([]byte(scope + "\x00" + key))
	sum[6] = sum[6]&15 | 128
	sum[8] = sum[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

func (p *artworkImport) source(name string) ([]byte, error) {
	if err := db.ValidateSourcePath(p.files, name); err != nil {
		return nil, err
	}
	f, err := p.files.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	limit := 128 << 20
	if strings.EqualFold(path.Ext(name), ".json") {
		limit = 16 << 20
	}
	raw, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, fmt.Errorf("artwork source exceeds %d MiB", limit>>20)
	}
	return raw, nil
}

// PreviewArtwork reads the current .sprite directly. Its previous rectangles
// might no longer fit an updated sheet, which is precisely what reimport fixes.
func PreviewArtwork(files *pfs.FileSystem, cache *db.Cache, req ArtworkRequest) (*ArtworkPreview, error) {
	if files == nil || cache == nil {
		return nil, errors.New("artwork import needs an open project")
	}
	if err := spritePath(files, req.Path); err != nil {
		return nil, err
	}
	req.Images = slices.Clone(req.Images)
	out := &ArtworkPreview{project: files.Name(), request: req, Changes: []ArtworkChange{}, Warnings: []string{}}
	p := artworkImport{ArtworkPreview: out, files: files, cache: cache, next: &v.Artwork{}}
	if _, err := files.Lstat(req.Path); err == nil {
		cc, err := cache.Resolve(req.Path)
		if err != nil {
			return nil, err
		}
		if cc.Config.Type != "Sprite" || cc.Path != req.Path {
			return nil, errors.New("expected a sprite at the exact destination path")
		}
		p.original, err = readSprite(files, req.Path, cc.Id())
		if err != nil {
			return nil, err
		}
		p.Document, err = v.DecodeSprite(p.original, cc.Id())
		if err != nil {
			return nil, err
		}
		p.baseline = p.Document.Artwork
		if p.baseline == nil {
			return nil, errors.New("destination already contains a hand-authored sprite, choose a new path")
		}
		if req.Source == "" && len(req.Images) == 0 {
			req.Source = p.baseline.Source
			if p.baseline.Kind == "images" {
				for _, item := range p.baseline.Layers {
					req.Images = append(req.Images, item.Layer.Texture)
				}
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	} else {
		id := artID(files.Name(), req.Path)
		if _, err := cache.Read(id); err == nil {
			return nil, errors.New("sprite identity already exists under another name, choose another destination")
		}
		p.Document = v.SpriteDocument{Header: v.Header{ContentID: id, Kind: "sprite", Version: v.DocumentVersion}, PixelsPerUnit: 100}
		p.Added = append(p.Added, id)
	}
	p.next.Source = req.Source
	switch {
	case len(req.Images) > 0:
		if req.Source != "" || req.Texture != "" {
			return nil, errors.New("provide either images or one artwork source")
		}
		p.next.Kind = "images"
	case strings.EqualFold(path.Ext(req.Source), ".psd"):
		if req.Texture != "" {
			return nil, errors.New("texture is only used for Aseprite exports")
		}
		p.next.Kind = "psd"
	case strings.EqualFold(path.Ext(req.Source), ".json"):
		p.next.Kind = "aseprite"
	default:
		return nil, errors.New("provide Content images, a layered .psd or exported Aseprite .json and sheet")
	}
	if p.baseline != nil && p.baseline.Kind != p.next.Kind {
		return nil, errors.New("changing the import format needs a new destination")
	}
	if p.baseline == nil {
		p.baseline = &v.Artwork{}
	}
	var err error
	if p.next.Kind == "images" {
		err = p.images(req.Images)
	} else {
		var raw []byte
		raw, err = p.source(req.Source)
		if err == nil {
			p.next.Digest = artDigest(raw)
			if p.next.Kind == "psd" {
				err = p.psd(raw)
			} else {
				err = p.aseprite(raw, req.Texture)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	if err = p.merge(); err != nil {
		return nil, err
	}
	p.Document.Artwork = p.next
	p.Document.Rig.SyncOrigins(p.Document)
	// PSD layers may still be in the preview and have no disk file yet.
	if err := p.Document.Rig.ValidateLayerSizes(p.Document, func(id string) (matrix.Vec2i, error) {
		for _, tex := range p.textures {
			if tex.id == id {
				cfg, err := png.DecodeConfig(bytes.NewReader(tex.data))
				return matrix.Vec2i{int32(cfg.Width), int32(cfg.Height)}, err
			}
		}
		_, size, err := cache.SpriteTexture(files, id)
		return size, err
	}); err != nil {
		return nil, err
	}
	data, err := p.Document.RuntimeBytes(p.size)
	if err != nil {
		return nil, err
	}
	revision, _ := json.Marshal([]any{req.Path, artDigest(p.original), artDigest(data), p.Added})
	p.Revision = artDigest(revision)
	if req.Revision != "" && req.Revision != p.Revision {
		return nil, errors.New("artwork inputs changed, preview again")
	}
	return out, nil
}

// ApplyTo repeats the read-only plan with fresh inputs. Never trust exported
// preview fields as source bytes or as authorization to overwrite a file.
func (p *ArtworkPreview) ApplyTo(files *pfs.FileSystem, cache *db.Cache) (*SpriteEditor, error) {
	if files == nil || p == nil || p.project != files.Name() || p.Revision == "" {
		return nil, errors.New("expected an artwork preview for this project")
	}
	req := p.request
	req.Revision = p.Revision
	next, err := PreviewArtwork(files, cache, req)
	if err != nil {
		return nil, err
	}
	data, err := next.Document.RuntimeBytes(next.size)
	if err != nil {
		return nil, err
	}
	created := []artworkTexture{}
	rollback := func(cause error) error {
		for _, tex := range created {
			cause = errors.Join(cause, undoArtworkTexture(files, cache, tex))
		}
		return cause
	}
	for _, tex := range next.textures {
		if _, err = db.CreateDocumentAtWithID(files, cache, tex.name, tex.id, tex.data); err != nil {
			return nil, rollback(err)
		}
		created = append(created, tex)
	}
	id := next.Document.ContentID
	if next.original == nil {
		_, err = db.CreateDocumentAtWithID(files, cache, req.Path, id, data)
	} else {
		key := db.ManifestPath(path.Dir(req.Path))
		files.Lock(key)
		var prior []byte
		prior, err = readSprite(files, req.Path, id)
		if err == nil && (!bytes.Equal(prior, next.original) || cache.SourcePath(id) != req.Path) {
			err = errors.New("sprite changed, preview again")
		}
		if err == nil {
			err = cache.WriteDocument(files, id, data)
		}
		files.Unlock(key)
	}
	if err != nil {
		return nil, rollback(err)
	}
	return OpenSprite(files, cache, id)
}

func undoArtworkTexture(files *pfs.FileSystem, cache *db.Cache, tex artworkTexture) error {
	dir := path.Dir(tex.name)
	key := db.ManifestPath(dir)
	files.Lock(key)
	defer files.Unlock(key)
	m, err := db.ReadManifest(files, dir)
	if err != nil {
		return err
	}
	data, err := files.ReadFile(tex.name)
	if err != nil {
		return err
	}
	if m.Files[path.Base(tex.name)].ID != tex.id || !bytes.Equal(data, tex.data) {
		return fmt.Errorf("cannot roll back changed image %s", tex.name)
	}
	delete(m.Files, path.Base(tex.name))
	if err := db.WriteManifest(files, dir, m); err != nil {
		return err
	}
	cache.Remove(tex.id)
	return files.Remove(tex.name)
}

// PSD images are immutable. Reimport reuses identical pixels and keeps old
// files available to hand-authored layers or other consumers.
func (p *artworkImport) generated(img image.Image) (string, string, error) {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return "", "", err
	}
	digest := artDigest(b.Bytes())
	for _, tex := range p.textures {
		if bytes.Equal(tex.data, b.Bytes()) {
			return tex.id, digest, nil
		}
	}
	// A Content move may have separated a PSD sprite from its generated
	// directory. Resolve previously emitted images by identity before path.
	id := artID(p.Document.ContentID, "png:"+digest)
	if cc, err := p.cache.Read(id); err == nil && !cc.Missing {
		data, _, err := p.cache.SpriteTexture(p.files, id)
		if err != nil {
			return "", "", err
		}
		if !bytes.Equal(b.Bytes(), data) {
			return "", "", fmt.Errorf("generated texture %s was edited, choose a new destination", cc.Path)
		}
		return id, digest, nil
	}
	name := strings.TrimSuffix(p.request.Path, path.Ext(p.request.Path)) + ".layers/" + digest[:24] + ".png"
	if err := db.ValidateSourcePath(p.files, name); err != nil {
		return "", "", err
	}
	if p.files.FileExists(name) {
		cc, err := p.cache.Resolve(name)
		if err != nil {
			return "", "", err
		}
		data, _, err := p.cache.SpriteTexture(p.files, cc.Id())
		if err != nil {
			return "", "", err
		}
		if !bytes.Equal(b.Bytes(), data) {
			return "", "", fmt.Errorf("generated texture %s was edited, choose a new destination", name)
		}
		return cc.Id(), digest, nil
	}
	p.textures = append(p.textures, artworkTexture{name, id, b.Bytes()})
	p.Added = append(p.Added, id)
	return id, digest, nil
}
