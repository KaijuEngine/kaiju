package authoring

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"slices"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

func (p *AtlasPreview) assets() [3]artworkTexture {
	d := p.Definition
	return [3]artworkTexture{{p.TexturePath, d.Texture, p.output[0]}, {p.SpritePath, d.Sprite, p.output[1]}, {p.request.Path, d.ContentID, p.output[2]}}
}

// ApplyTo rechecks the inputs and the current Sprite Studio overrides. Writes
// publish the definition last. Roll back companion assets if a write fails.
func (p *AtlasPreview) ApplyTo(files *pfs.FileSystem, cache *db.Cache) error {
	if p == nil || files == nil || p.project != files.Name() || p.Revision == "" {
		return errors.New("expected an atlas preview for this project")
	}
	req := p.request
	req.Revision = p.Revision
	next, err := PreviewAtlas(files, cache, req)
	if err != nil {
		return err
	}
	if len(next.Removed) > 0 && !req.ConfirmRemoved {
		return fmt.Errorf("repacking removes %d output regions, review references before supplying confirmRemoved", len(next.Removed))
	}
	if !next.Changed {
		return nil
	}
	assets := next.assets()
	if next.original[2] == nil {
		var created []artworkTexture
		rollback := func(cause error) error {
			for _, asset := range created {
				cause = errors.Join(cause, undoArtworkTexture(files, cache, asset))
			}
			return cause
		}
		for i, asset := range assets {
			if _, err := db.CreateDocumentAtWithID(files, cache, asset.name, asset.id, asset.data); err != nil {
				return rollback(err)
			}
			created = append(created, asset)
			if i == 0 && next.Filter != "" {
				if err := cache.SetTextureFilter(files, asset.id, next.Filter); err != nil {
					return rollback(err)
				}
			}
			if i > 0 {
				// The Content writer normalizes JSON formatting and the embedded ID.
				data, err := files.ReadFile(asset.name)
				if err != nil {
					return rollback(err)
				}
				if !equalAtlasJSON(data, asset.data) {
					return rollback(errors.New("atlas output changed during creation"))
				}
				created[i].data = data
			}
		}
		return nil
	}
	var keys []string
	for _, asset := range assets {
		keys = append(keys, db.ManifestPath(path.Dir(asset.name)))
	}
	slices.Sort(keys)
	for _, key := range slices.Compact(keys) {
		files.Lock(key)
		defer files.Unlock(key)
	}
	for i, asset := range assets {
		manifest, err := db.ReadManifest(files, path.Dir(asset.name))
		if err != nil {
			return err
		}
		raw, err := files.ReadFile(asset.name)
		if err != nil {
			return err
		}
		if cache.SourcePath(asset.id) != asset.name || manifest.Files[path.Base(asset.name)].ID != asset.id || !bytes.Equal(raw, next.original[i]) {
			return fmt.Errorf("%s changed, preview the atlas again", asset.name)
		}
	}
	for i, asset := range assets {
		if bytes.Equal(asset.data, next.original[i]) {
			continue
		}
		if err := cache.WriteDocument(files, asset.id, asset.data); err != nil {
			for j := i - 1; j >= 0; j-- {
				if !bytes.Equal(assets[j].data, next.original[j]) {
					err = errors.Join(err, cache.WriteDocument(files, assets[j].id, next.original[j]))
				}
			}
			return err
		}
	}
	return nil
}
