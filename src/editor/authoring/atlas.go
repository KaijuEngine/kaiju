package authoring

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"path"
	"reflect"
	"slices"
	"strings"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

type AtlasRequest struct {
	Path           string   `json:"path"`
	Inputs         []string `json:"inputs,omitempty"`
	PageSize       *int     `json:"pageSize,omitempty"`
	Padding        *int     `json:"padding,omitempty"`
	Extrusion      *int     `json:"extrusion,omitempty"`
	Revision       string   `json:"revision,omitempty"`
	ConfirmRemoved bool     `json:"confirmRemoved,omitempty"`
}

type AtlasPreview struct {
	Definition       db.AtlasDocument `json:"definition"`
	SpritePath       string           `json:"spritePath"`
	TexturePath      string           `json:"texturePath"`
	Filter           string           `json:"filter"`
	Revision         string           `json:"revision"`
	Added            []string         `json:"added,omitempty"`
	Removed          []string         `json:"removed,omitempty"`
	Moved            int              `json:"moved"`
	Reused           int              `json:"reused"`
	Changed          bool             `json:"changed"`
	project          string
	request          AtlasRequest
	previous         db.AtlasDocument
	sprite           v.SpriteDocument
	original, output [3][]byte // PNG, sprite and definition, in publication order
}

type atlasSource struct {
	doc     v.SpriteDocument
	digest  string
	regions map[string]v.Region
}

func (p *AtlasPreview) read(files *pfs.FileSystem, cache *db.Cache) error {
	name := p.request.Path
	if !strings.HasPrefix(name, pfs.ContentFolder+"/") || !strings.EqualFold(path.Ext(name), ".atlas") {
		return errors.New("expected a .atlas file under Content/")
	}
	if err := db.ValidateSourcePath(files, name); err != nil {
		return err
	}
	_, err := files.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		stem := strings.TrimSuffix(name, path.Ext(name))
		p.SpritePath, p.TexturePath = stem+".sprite", stem+".png"
		id := artID(p.project, "atlas:"+name)
		p.Definition = db.AtlasDocument{Header: v.Header{ContentID: id, Kind: "atlas", Version: 1}, Sprite: artID(id, "sprite"), Texture: artID(id, "texture"), PageSize: 1024, Padding: 1, Extrusion: 1}
		for _, asset := range p.assets() {
			if err := db.ValidateSourcePath(files, asset.name); err != nil {
				return err
			}
			if _, err := files.Lstat(asset.name); !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("atlas destination in use: %s", asset.name)
			}
			if _, err := cache.Read(asset.id); err == nil {
				return fmt.Errorf("atlas asset already exists at another path: %s", asset.id)
			}
			p.Added = append(p.Added, asset.id)
		}
		p.sprite = v.SpriteDocument{Header: v.Header{ContentID: p.Definition.Sprite, Kind: "sprite", Version: 1}, Texture: p.Definition.Texture}
		return nil
	}
	if err != nil {
		return err
	}
	cc, err := cache.Resolve(name)
	if err != nil || cc.Path != name || cc.Config.Type != "Atlas" || cc.Virtual || cc.Missing {
		return fmt.Errorf("expected a registered atlas at %s", name)
	}
	p.original[2], err = files.ReadFile(name)
	if err != nil {
		return err
	}
	d, err := db.DecodeAtlas(p.original[2], cc.Id())
	if err != nil {
		return err
	}
	p.previous = d
	p.Definition = d
	p.Definition.Inputs = nil
	p.SpritePath = cache.SourcePath(d.Sprite)
	p.TexturePath = cache.SourcePath(d.Texture)
	tex, err := cache.Read(d.Texture)
	if err != nil || !strings.EqualFold(path.Ext(p.TexturePath), ".png") {
		return errors.New("missing atlas PNG")
	}
	p.Filter = tex.Filter()
	raw, size, err := cache.SpriteTexture(files, d.Texture)
	if err != nil {
		return err
	}
	if artDigest(raw) != d.Digest || size != (matrix.Vec2i{int32(d.PageSize), int32(d.PageSize)}) {
		return errors.New("generated atlas PNG was modified, restore it or create a new atlas")
	}
	p.original[0] = raw
	p.original[1], err = readSprite(files, p.SpritePath, d.Sprite)
	if err != nil {
		return err
	}
	p.sprite, err = v.DecodeSprite(p.original[1], d.Sprite)
	if err != nil {
		return err
	}
	if p.sprite.Texture != d.Texture || len(p.sprite.Regions) != len(d.Inputs) {
		return errors.New("output sprite texture or region set changed, restore before repacking")
	}
	byID := make(map[string]db.AtlasInput, len(d.Inputs))
	for _, input := range d.Inputs {
		byID[input.Baseline.ID] = input
	}
	for i, r := range p.sprite.Regions {
		input, ok := byID[r.ID]
		if !ok || r.Source != input.Baseline.Source || !r.Packed {
			return fmt.Errorf("output region %s was moved or replaced, restore its layout before repacking", r.ID)
		}
		p.previous.Inputs[i] = input
	}
	return p.sprite.Validate(size)
}

// PreviewAtlas binds names once, then retains only Content IDs and local
// region IDs. Reordering or renaming a source cannot change the mapping.
func PreviewAtlas(files *pfs.FileSystem, cache *db.Cache, req AtlasRequest) (*AtlasPreview, error) {
	if files == nil || cache == nil {
		return nil, errors.New("atlas packing needs a project")
	}
	req.Inputs = slices.Clone(req.Inputs)
	p := &AtlasPreview{request: req, project: files.Name()}
	if err := p.read(files, cache); err != nil {
		return nil, err
	}
	d := &p.Definition
	if req.PageSize != nil {
		d.PageSize = *req.PageSize
	}
	if req.Padding != nil {
		d.Padding = *req.Padding
	}
	if req.Extrusion != nil {
		d.Extrusion = *req.Extrusion
	}
	if err := d.ValidateSettings(); err != nil {
		return nil, err
	}
	sources := map[string]*atlasSource{}
	type sheet struct {
		digest string
		size   matrix.Vec2i
	}
	textures := map[string]sheet{}
	incoming := map[v.Ref]v.Region{}
	var ordered []v.Ref
	add := func(id, key string) error {
		source := sources[id]
		if source == nil {
			cc, err := cache.Read(id)
			if err != nil || cc.Config.Type != "Sprite" || cc.Virtual || cc.Missing || id == d.Sprite {
				return fmt.Errorf("expected source sprite %q distinct from atlas output", id)
			}
			raw, err := readSprite(files, cc.Path, id)
			if err != nil {
				return err
			}
			doc, err := v.DecodeSprite(raw, id)
			if err != nil {
				return err
			}
			if doc.Texture == d.Texture {
				return errors.New("cannot pack the output PNG into itself")
			}
			tex, ok := textures[doc.Texture]
			if !ok {
				pixels, size, err := cache.SpriteTexture(files, doc.Texture)
				if err != nil {
					return err
				}
				tex = sheet{artDigest(pixels), size}
				textures[doc.Texture] = tex
			}
			if err := doc.Validate(tex.size); err != nil {
				return err
			}
			if p.sprite.PixelsPerUnit == 0 {
				p.sprite.PixelsPerUnit = doc.PixelsPerUnit
				cc, _ := cache.Read(doc.Texture)
				p.Filter = cc.Filter()
			}
			source = &atlasSource{doc: doc, digest: tex.digest, regions: map[string]v.Region{}}
			for _, r := range doc.Regions {
				source.regions[r.ID] = r
			}
			sources[id] = source
		}
		appendOne := func(r v.Region) {
			ref := v.Ref{ContentID: id, ID: r.ID}
			if _, exists := incoming[ref]; !exists {
				ordered = append(ordered, ref)
				incoming[ref] = r
			}
		}
		if key == "" {
			for _, r := range source.doc.Regions {
				appendOne(r)
			}
		} else if r, ok := source.regions[key]; ok {
			appendOne(r)
		} else {
			return fmt.Errorf("missing atlas source region %s#%s", id, key)
		}
		return nil
	}
	if req.Inputs == nil {
		for _, input := range p.previous.Inputs {
			if err := add(input.ContentID, input.ID); err != nil {
				return nil, err
			}
		}
	} else {
		for _, spec := range req.Inputs {
			asset, key, part := strings.Cut(spec, "#")
			key = strings.TrimPrefix(key, "region=")
			cc, err := cache.Resolve(asset)
			if err != nil || part && key == "" {
				return nil, fmt.Errorf("invalid atlas source %q", spec)
			}
			if err := add(cc.Id(), key); err != nil {
				return nil, err
			}
		}
	}
	if len(ordered) == 0 || len(ordered) > v.MaxSpriteRegions {
		return nil, fmt.Errorf("choose 1 to %d sprite regions", v.MaxSpriteRegions)
	}
	if err := p.layout(incoming, ordered, sources); err != nil {
		return nil, err
	}
	if err := p.render(files, cache, sources); err != nil {
		return nil, err
	}
	size := matrix.Vec2i{int32(d.PageSize), int32(d.PageSize)}
	p.sprite.Rig.SyncOrigins(p.sprite)
	if err := p.sprite.Rig.ValidateLayerSizes(p.sprite, func(id string) (matrix.Vec2i, error) {
		if id == d.Texture {
			return size, nil
		}
		_, dims, err := cache.SpriteTexture(files, id)
		return dims, err
	}); err != nil {
		return nil, err
	}
	var err error
	p.output[1], err = p.sprite.RuntimeBytes(size)
	if err != nil {
		return nil, err
	}
	p.output[2], err = json.Marshal(d)
	if err != nil {
		return nil, err
	}
	if _, err = db.DecodeAtlas(p.output[2], d.ContentID); err != nil {
		return nil, err
	}
	// Preserve source formatting and modification times for unchanged files.
	for i := range p.output {
		if i > 0 && p.original[i] != nil && equalAtlasJSON(p.original[i], p.output[i]) {
			p.output[i] = p.original[i]
		}
		if !bytes.Equal(p.original[i], p.output[i]) {
			p.Changed = true
		}
	}
	revision, _ := json.Marshal([]any{req.Path, p.SpritePath, p.TexturePath, p.Filter, artDigest(p.original[2]), artDigest(p.original[1]), artDigest(p.output[2]), artDigest(p.output[1])})
	p.Revision = artDigest(revision)
	if req.Revision != "" && req.Revision != p.Revision {
		return nil, errors.New("atlas inputs changed, preview again")
	}
	return p, nil
}

func equalAtlasJSON(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

func (p *AtlasPreview) layout(incoming map[v.Ref]v.Region, ordered []v.Ref, sources map[string]*atlasSource) error {
	d := &p.Definition
	prior := map[string]matrix.Vec4i{}
	oldInputs := map[v.Ref]db.AtlasInput{}
	oldRegions := map[string]v.Region{}
	var refs []v.Ref
	for i, input := range p.previous.Inputs {
		oldInputs[input.Ref] = input
		r := p.sprite.Regions[i]
		if _, ok := incoming[input.Ref]; !ok {
			p.Removed = append(p.Removed, r.ID)
			continue
		}
		refs = append(refs, input.Ref)
		prior[r.ID] = r.Source
		oldRegions[r.ID] = r
	}
	for _, ref := range ordered {
		if _, ok := oldInputs[ref]; !ok {
			refs = append(refs, ref)
		}
	}
	repack := p.previous.PageSize != d.PageSize || p.previous.Padding+p.previous.Extrusion != d.Padding+d.Extrusion
	for _, ref := range refs {
		r := incoming[ref]
		old, exists := oldInputs[ref]
		if exists {
			r.ID = old.Baseline.ID
		} else {
			r.ID = artID(d.ContentID, ref.ContentID+"#"+ref.ID)
		}
		r.Packed = true
		digest := artDigest([]byte(fmt.Sprint(sources[ref.ContentID].digest, r.Source)))
		if exists && old.Baseline.Source[2] == r.Source[2] && old.Baseline.Source[3] == r.Source[3] {
			r.Source = old.Baseline.Source
		} else {
			repack = true
		}
		d.Inputs = append(d.Inputs, db.AtlasInput{Ref: ref, Baseline: r, Digest: digest})
	}
	if repack {
		if err := placeAtlas(d, prior); err != nil {
			return err
		}
	}
	p.sprite.Regions = nil
	for _, input := range d.Inputs {
		r := input.Baseline
		if old, ok := oldRegions[r.ID]; ok {
			base := oldInputs[input.Ref].Baseline
			if old.Source != r.Source {
				p.Moved++
			}
			if old.Name != base.Name {
				r.Name = old.Name
			}
			if old.Pivot != base.Pivot {
				r.Pivot = old.Pivot
			}
			if !reflect.DeepEqual(old.Borders, base.Borders) {
				r.Borders = old.Borders
			}
			if old.Size != base.Size {
				r.Size = old.Size
			}
			if old.Trim != base.Trim {
				r.Trim = old.Trim
			}
		}
		p.sprite.Regions = append(p.sprite.Regions, r)
	}
	return nil
}

func (p *AtlasPreview) render(files *pfs.FileSystem, cache *db.Cache, sources map[string]*atlasSource) error {
	d := &p.Definition
	old := map[v.Ref]db.AtlasInput{}
	for _, input := range p.previous.Inputs {
		old[input.Ref] = input
	}
	same := func(in db.AtlasInput) bool {
		prev, ok := old[in.Ref]
		return ok && prev.Digest == in.Digest && prev.Baseline.Source == in.Baseline.Source && p.previous.Extrusion == d.Extrusion
	}
	for _, input := range d.Inputs {
		if same(input) {
			p.Reused++
		}
	}
	if p.Reused == len(d.Inputs) && len(d.Inputs) == len(old) && p.previous.PageSize == d.PageSize {
		p.output[0] = p.original[0]
		return nil
	}
	dst := image.NewNRGBA(image.Rect(0, 0, d.PageSize, d.PageSize))
	if p.Reused > 0 {
		src, err := png.Decode(bytes.NewReader(p.original[0]))
		if err != nil {
			return err
		}
		for _, input := range d.Inputs {
			if same(input) {
				to := atlasRect(input.Baseline.Source)
				blitAtlas(dst, to, src, to.Min, d.Extrusion)
			}
		}
	}
	changed := map[string][]db.AtlasInput{}
	for _, input := range d.Inputs {
		if !same(input) {
			tex := sources[input.ContentID].doc.Texture
			changed[tex] = append(changed[tex], input)
		}
	}
	for id, inputs := range changed {
		raw, size, err := cache.SpriteTexture(files, id)
		if err != nil {
			return err
		}
		if artDigest(raw) != sources[inputs[0].ContentID].digest {
			return errors.New("atlas source changed while packing")
		}
		img, err := decodeSpriteImage(raw)
		if err != nil {
			return err
		}
		if img.Bounds().Size() != image.Pt(int(size[0]), int(size[1])) {
			return fmt.Errorf("expected full-resolution source image %q", id)
		}
		for _, input := range inputs {
			from := atlasRect(sources[input.ContentID].regions[input.ID].Source)
			blitAtlas(dst, atlasRect(input.Baseline.Source), img, from.Min, d.Extrusion)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, dst); err != nil {
		return err
	}
	p.output[0] = b.Bytes()
	d.Digest = artDigest(p.output[0])
	return nil
}
