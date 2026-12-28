package content_database

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	terrain "kaijuengine.com/editor/mesh_terrain"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

// Commit keeps converters which expect absolute OS filenames away from the
// live project until dependencies, products and generated materials succeed.
// The caller owns the project lock throughout the write.
func (p *ProjectImport) Commit(ctx context.Context, cache *Cache) ([]CachedContent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, ok := p.inputs[p.Path]; !ok {
		return nil, errors.New("invalid import plan")
	}
	dir, err := os.MkdirTemp("", "kaiju-import-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	r, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	tmp := &pfs.FileSystem{Root: r}
	for _, files := range []map[string][]byte{p.inputs, p.manifests} {
		for key, data := range files {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if data == nil {
				continue
			}
			if err := writeNew(tmp, key, data); err != nil {
				return nil, err
			}
		}
	}
	if p.Kind == "Mesh" {
		if err := regularProjectFile(p.root, pfs.ProjectConfigFile); err != nil {
			return nil, err
		}
		settings, err := p.root.ReadFile(pfs.ProjectConfigFile)
		if err != nil {
			return nil, err
		}
		if err = writeNew(tmp, pfs.ProjectConfigFile, settings); err != nil {
			return nil, err
		}
	}
	if p.replacement != nil {
		if err := WriteConfig(p.Path, p.replacement.seed, tmp); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := convertSources(tmp, p.Path)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.replacement != nil {
		if err := p.replacement.verify(tmp, entries[0]); err != nil {
			return nil, err
		}
	}
	if err = p.publish(ctx, cache, tmp, entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func convertSources(tmp *pfs.FileSystem, name string) (entries []CachedContent, err error) {
	// Match Geometry's handling of malformed input in older mesh readers.
	defer func() {
		if v := recover(); v != nil {
			entries = nil
			err = fmt.Errorf("converting %s: %v", name, v)
		}
	}()
	staged := New()
	result, err := Import(tmp.FullPath(name), tmp, &staged, "")
	if err != nil {
		return nil, err
	}
	if len(result) == 0 {
		return nil, errors.New("converter produced no assets")
	}
	entries = staged.List()
	i := slices.IndexFunc(entries, func(e CachedContent) bool { return e.Id() == result[0].Id })
	if i < 0 {
		return nil, errors.New("imported source missing from index")
	}
	entries[0], entries[i] = entries[i], entries[0]
	return entries, nil
}

func optionalBytes(root *pfs.FileSystem, name string) ([]byte, error) {
	if err := regularProjectFile(root, name); err != nil {
		return nil, err
	}
	data, err := root.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

func (p *ProjectImport) publish(ctx context.Context, cache *Cache, tmp *pfs.FileSystem, entries []CachedContent) (err error) {
	root := p.root
	if !cache.isBuilding.CompareAndSwap(false, true) {
		return ReadDuringBuildError{}
	}
	defer cache.isBuilding.Store(false)
	for _, name := range slices.Sorted(maps.Keys(p.manifests)) {
		if err := ctx.Err(); err != nil {
			return err
		}
		root.Lock(name)
		defer root.Unlock(name)
		current, err := optionalBytes(root, name)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, p.manifests[name]) {
			return fmt.Errorf("manifest changed: %s", name)
		}
	}
	files := maps.Clone(p.inputs)
	// Assign a fresh publishing identity only when committing a new copy.
	// Planning stays deterministic and importing in place preserves links.
	if p.Kind == (Terrain{}).TypeName() && !p.existing[p.Path] {
		files[p.Path], err = terrain.CopySource(files[p.Path], fileNameNoExt(p.Path))
		if err != nil {
			return err
		}
	}
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if old, err := cache.Read(e.Id()); err == nil && old.Path != e.Path {
			return fmt.Errorf("asset ID already used by %s", old.Path)
		}
		if e.Virtual {
			if err := ValidateTextureProduct(tmp, e); err != nil {
				return err
			}
		} else {
			if old, err := cache.Resolve(e.Path); err == nil && old.Id() != e.Id() {
				return fmt.Errorf("asset identity changed at %s", e.Path)
			}
		}
		for _, name := range []string{e.Path, e.Product, ManifestPath(path.Dir(e.Path))} {
			if name == "" || files[name] != nil {
				continue
			}
			if !inContent(name) && !strings.HasPrefix(name, pfs.EditorCache+"/") {
				return fmt.Errorf("invalid import output %s", name)
			}
			files[name], err = tmp.ReadFile(name)
			if err != nil {
				return err
			}
		}
	}
	// Only a reviewed model replacement can overwrite its source.
	// Publish metadata last. If publication
	// fails, revert only files this operation actually modified.
	type change struct {
		name   string
		before []byte
	}
	var changes []change
	defer func() {
		if err == nil {
			return
		}
		for _, c := range slices.Backward(changes) {
			now, readErr := root.ReadFile(c.name)
			if readErr != nil || !bytes.Equal(now, files[c.name]) {
				err = errors.Join(err, fmt.Errorf("cannot revert changed file %s", c.name))
				continue
			}
			if c.before == nil {
				err = errors.Join(err, root.Remove(c.name))
			} else {
				err = errors.Join(err, atomicWrite(root, c.name, c.before))
			}
		}
	}()
	names := slices.Sorted(maps.Keys(files))
	for _, manifest := range []bool{false, true} {
		for _, name := range names {
			if (path.Base(name) == ManifestName) != manifest {
				continue
			}
			if err = ctx.Err(); err != nil {
				return err
			}
			before, err := optionalBytes(root, name)
			if err != nil {
				return err
			}
			if manifest && !bytes.Equal(before, p.manifests[name]) {
				return fmt.Errorf("manifest changed: %s", name)
			}
			data := files[name]
			replace := p.replacement != nil && name == p.Path
			if replace && (before == nil || sha256.Sum256(before) != p.replacement.previous) {
				return fmt.Errorf("reimport destination changed: %s", name)
			}
			if bytes.Equal(before, data) {
				continue
			}
			if !replace && (p.existing[name] || before != nil && inContent(name) && !manifest) {
				return fmt.Errorf("destination conflict: %s", name)
			}
			if before == nil {
				err = writeNew(root, name, data)
			} else {
				err = atomicWrite(root, name, data)
			}
			if err != nil {
				return err
			}
			changes = append(changes, change{name, before})
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := recordImportedProducts(root, entries); err != nil {
		return err
	}
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	// A changed in-place model can drop images or change their variants.
	// Replace the entire virtual family with this conversion's children.
	if p.Kind == "Mesh" {
		for _, old := range slices.Backward(cache.cache) {
			if old.Virtual && old.Config.LinkedId == entries[0].Id() {
				cache.removeLocked(old.Id())
			}
		}
	}
	for _, e := range entries {
		cache.indexLocked(e)
	}
	return nil
}

// Retain completed conversions so a later headless save can refresh the
// runtime index without reimporting content or rewriting manifests.
func recordImportedProducts(root *pfs.FileSystem, entries []CachedContent) error {
	if !slices.ContainsFunc(entries, func(e CachedContent) bool { return !e.Virtual && e.Product != "" }) {
		return nil
	}
	data, err := optionalBytes(root, historyPath)
	if err != nil {
		return err
	}
	history := map[string]fingerprint{}
	if data != nil && (json.Unmarshal(data, &history) != nil || history == nil) {
		return errors.New("invalid content index, rebuild it in the editor")
	}
	byPath := map[string]string{}
	for _, e := range entries {
		if !e.Virtual {
			byPath[e.Path] = e.Id()
		}
	}
	for _, model := range entries {
		if model.Virtual || model.Product == "" {
			continue
		}
		m, err := ReadManifest(root, path.Dir(model.Path))
		if err != nil {
			return err
		}
		fp, err := fingerprintFile(root, model.Path, fingerprint{})
		if err != nil {
			return err
		}
		fp.Folder = m.ID
		fp.Conversion = conversionRecord(root, model, fp.Hash, byPath, entries)
		history[model.Id()] = fp
	}
	return writeJSON(root, historyPath, history)
}
