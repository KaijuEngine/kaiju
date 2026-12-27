package content_database

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets/svg"
)

const historyPath = pfs.EditorCache + "/index.json"

type fingerprint struct {
	Conversion     *productRecord `json:",omitempty"`
	Image          *uint64        `json:",omitempty"`
	Hash           string
	Size, Modified int64
	Path           string
	Folder         string
	info           os.FileInfo
	// Never trust a serialized index for source validation. Only reuse
	// metadata from an identical document parsed in this process.
	svgMetadata *svg.Metadata
	svgErr      error
}

func fingerprintFile(root *pfs.FileSystem, path string, old fingerprint) (fingerprint, error) {
	fi, err := root.Stat(path)
	if err != nil {
		return fingerprint{}, err
	}
	fp := fingerprint{Path: path, Size: fi.Size(), Modified: fi.ModTime().UnixNano(), info: fi}
	isSVG := strings.EqualFold(filepath.Ext(path), ".svg")
	if !isSVG && old.Hash != "" && old.Path == path && old.Size == fp.Size && old.Modified == fp.Modified {
		fp.Hash = old.Hash
		fp.Image = old.Image
		return fp, nil
	}
	f, err := root.Open(path)
	if err != nil {
		return fp, err
	}
	defer f.Close()
	h := sha256.New()
	if isSVG {
		// Parse the same snapshot we hash. Keep the error on the entry so
		// a broken external edit cannot prevent discovery or change its ID.
		data, err := io.ReadAll(io.LimitReader(io.TeeReader(f, h), svg.MaxSourceBytes+1))
		if err != nil {
			return fp, err
		}
		if len(data) > svg.MaxSourceBytes {
			if _, err := io.Copy(h, f); err != nil {
				return fp, err
			}
		}
		fp.Hash = fmt.Sprintf("%x", h.Sum(nil))
		if old.Hash == fp.Hash && (old.svgMetadata != nil || old.svgErr != nil) {
			fp.svgMetadata, fp.svgErr = old.svgMetadata, old.svgErr
		} else {
			fp.svgMetadata, fp.svgErr = inspectSVG(data, nil)
		}
		return fp, nil
	}
	if _, err = io.Copy(h, f); err != nil {
		return fp, err
	}
	fp.Hash = fmt.Sprintf("%x", h.Sum(nil))
	return fp, nil
}

func walkContent(root *pfs.FileSystem, visit func(string, fs.DirEntry) error) error {
	return fs.WalkDir(root.FS(), pfs.ContentFolder, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") && d.Name() != ManifestName {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		return visit(path, d)
	})
}

// Stamp includes companion buffers and manifests. Watchers are only hints;
// rescanning also works after an atomic save, checkout or directory move.
func Stamp(root *pfs.FileSystem) (string, error) {
	h := sha256.New()
	err := walkContent(root, func(path string, d fs.DirEntry) error {
		fi, err := d.Info()
		if err != nil {
			return err
		}
		fmt.Fprintln(h, path, fi.Size(), fi.ModTime().UnixNano())
		return nil
	})
	return fmt.Sprintf("%x", h.Sum(nil)), err
}

type directory struct {
	Manifest
	inherited FolderDefaults
	dirty     bool
}
type discovered struct {
	path string
	cat  ContentCategory
	fp   fingerprint
}

// Build reconciles the entire tree before publishing a new snapshot. The
// tracked manifests own identity. Local history can be discarded at any time.
func (c *Cache) Build(root *pfs.FileSystem) error {
	if !c.isBuilding.CompareAndSwap(false, true) {
		return ReadDuringBuildError{}
	}
	defer func() { c.isBuilding.Store(false); c.OnBuildFinished.Execute() }()
	next := New()
	next.folder = c.folder
	history := c.history
	if history == nil {
		history = map[string]fingerprint{}
		if raw, err := root.ReadFile(historyPath); err == nil {
			_ = json.Unmarshal(raw, &history)
		}
	}
	next.history = map[string]fingerprint{}
	oldFolders := map[string]string{}
	for _, fp := range history {
		if fp.Folder != "" {
			oldFolders[fp.Folder] = filepath.ToSlash(filepath.Dir(fp.Path))
		}
	}
	dirs := map[string]*directory{}
	owners := map[string]string{}
	present := map[string]bool{}
	var found []discovered
	counts := map[string]int{}
	err := walkContent(root, func(path string, d fs.DirEntry) error {
		if d.IsDir() {
			m, err := ReadManifest(root, path)
			if err != nil {
				return err
			}
			// A copied directory contains the original manifest. Only fork
			// identities when the original is still present at its known location.
			forked := false
			if old := oldFolders[m.ID]; old != "" && old != path && root.FileExists(ManifestPath(old)) {
				original, err := ReadManifest(root, old)
				if err == nil && original.ID == m.ID && !strings.EqualFold(old, path) {
					forked = true
					m.ID = newID()
					for name, cfg := range m.Files {
						if !root.FileExists(path + "/" + name) {
							delete(m.Files, name)
							continue
						}
						cfg.ID = newID()
						cfg.Export = ""
						cfg.LinkedId = ""
						cfg.Mesh = nil
						m.Files[name] = cfg
					}
				}
			}
			if other, ok := owners[m.ID]; ok {
				return fmt.Errorf("duplicate folder identity: %s and %s", other, path)
			}
			owners[m.ID] = path
			dir := &directory{Manifest: m, dirty: forked || !root.Exists(ManifestPath(path))}
			if parent := dirs[filepath.ToSlash(filepath.Dir(path))]; parent != nil {
				dir.inherited = parent.inherited
			}
			dir.inherited = dir.inherited.inherit(m.Defaults)
			dirs[path] = dir
			for name, cfg := range m.Files {
				if other, ok := owners[cfg.ID]; ok {
					return fmt.Errorf("duplicate content ID %s in %s and %s", cfg.ID, other, path)
				}
				owners[cfg.ID] = path + "/" + name
			}
			return nil
		}
		cat, ok := selectCategoryForFile(path)
		if !ok || !d.Type().IsRegular() {
			return nil
		}
		dir := dirs[filepath.ToSlash(filepath.Dir(path))]
		id := dir.Files[d.Name()].ID
		fp, err := fingerprintFile(root, path, history[id])
		if err != nil {
			return err
		}
		if cat.TypeName() == "Texture" && fp.Image == nil && fp.Size < 16<<20 {
			if history[id].Hash != fp.Hash {
				fp.Image = differenceHash(root, path)
			}
		}
		counts[fp.Hash]++
		found = append(found, discovered{path, cat, fp})
		present[path] = true
		return nil
	})
	if err != nil {
		return err
	}
	missing := map[string][]string{}
	for id, path := range owners {
		if present[path] || dirs[path] != nil {
			continue
		}
		if old := history[id]; old.Hash != "" {
			missing[old.Hash] = append(missing[old.Hash], id)
		}
	}
	byPath := map[string]string{}
	var pending []CachedContent
	for _, f := range found {
		dir := dirs[filepath.ToSlash(filepath.Dir(f.path))]
		base := filepath.Base(f.path)
		cfg := dir.Files[base]
		if cfg.ID == "" {
			var match string
			if embedded := embeddedID(root, f.path, f.cat.TypeName()); embedded != "" {
				if oldPath := owners[embedded]; oldPath != "" && !present[oldPath] && dirs[oldPath] == nil {
					match = embedded
				} else if oldPath == "" {
					cfg.ID = embedded
					owners[embedded] = f.path
				}
			}
			if ids := missing[f.fp.Hash]; match == "" && cfg.ID == "" && len(ids) == 1 && counts[f.fp.Hash] == 1 {
				match = ids[0]
			}
			if match == "" && cfg.ID == "" {
				for id, old := range history {
					if counts[f.fp.Hash] == 1 && old.info != nil && owners[id] != "" && !present[owners[id]] && os.SameFile(old.info, f.fp.info) {
						match = id
						break
					}
				}
			}
			if match != "" {
				before := owners[match]
				prev := dirs[filepath.ToSlash(filepath.Dir(before))]
				oldCat, ok := selectCategoryForFile(before)
				if ok && oldCat.TypeName() == f.cat.TypeName() && prev.Files[filepath.Base(before)].ID == match {
					cfg = prev.Files[filepath.Base(before)]
					delete(prev.Files, filepath.Base(before))
					prev.dirty = true
					owners[match] = f.path
				}
			}
			if cfg.ID == "" {
				cfg.ID = newID()
			}
			dir.Files[base] = cfg
			dir.dirty = true
		}
		cc := sourceEntry(f.path, cfg, dir.inherited, f.cat)
		cc.svgMetadata, cc.conversionErr = f.fp.svgMetadata, f.fp.svgErr
		f.fp.Folder = dir.ID
		next.history[cc.Id()] = f.fp
		byPath[cc.Path] = cc.Id()
		if needsProduct(f.cat, f.path) {
			pending = append(pending, cc)
		} else {
			next.IndexCachedContent(cc)
		}
	}
	for path, dir := range dirs {
		if dir.dirty {
			if err := WriteManifest(root, path, dir.Manifest); err != nil {
				return err
			}
		}
		for name, cfg := range dir.Files {
			src := path + "/" + name
			if present[src] {
				continue
			}
			cat, ok := selectCategoryForFile(src)
			if !ok {
				continue
			}
			cc := sourceEntry(src, cfg, dir.inherited, cat)
			cc.Missing = true
			next.IndexCachedContent(cc)
			next.history[cc.Id()] = history[cc.Id()]
		}
	}
	// Index textures before the models which refer to them.
	slices.SortStableFunc(pending, func(a, b CachedContent) int {
		if a.Config.Type == b.Config.Type {
			return 0
		}
		if a.Config.Type == "Mesh" {
			return 1
		}
		if b.Config.Type == "Mesh" {
			return -1
		}
		return 0
	})
	for _, cc := range pending {
		fp := next.history[cc.Id()]
		if prior := history[cc.Id()].Conversion; prior.restore(root, &next, cc, fp.Hash, byPath) {
			fp.Conversion = prior
			next.history[cc.Id()] = fp
			continue
		}
		start := len(next.cache)
		cat, _ := CategoryFromTypeName(cc.Config.Type)
		if _, err := process(cc, cat, root, &next); err != nil {
			slog.Warn("failed to process content", "path", cc.Path, "error", err)
			cc.Missing = true
			cc.conversionErr = err
			next.IndexCachedContent(cc)
			continue
		}
		processed, err := next.Read(cc.Id())
		if err != nil {
			return err
		}
		fp.Conversion = conversionRecord(root, processed, fp.Hash, byPath, next.cache[start:])
		next.history[cc.Id()] = fp
	}
	for i := range next.cache {
		cc := &next.cache[i]
		if cc.Config.VirtualTexture != "" && !cc.Missing && cc.conversionErr == nil {
			cc.VirtualTextureProduct, cc.conversionErr = virtualTextureProduct(root, cc, next.history[cc.Id()].Hash)
		}
	}
	if err := next.generateGo(root); err != nil {
		return err
	}
	if err := writeJSON(root, historyPath, next.history); err != nil {
		return err
	}
	c.mutex.Lock()
	c.cache, c.lookup, c.history = next.cache, next.lookup, next.history
	c.mutex.Unlock()
	return nil
}

// Resolve accepts a persistent identity or an exact path relative to Content.
func (c *Cache) Resolve(key string) (CachedContent, error) {
	if cc, err := c.Read(key); err == nil {
		return cc, nil
	}
	path := filepath.ToSlash(key)
	if !inContent(path) {
		path = pfs.ContentFolder + "/" + path
	}
	for _, cc := range c.List() {
		if !cc.Virtual && cc.Path == path {
			return cc, nil
		}
	}
	return CachedContent{}, NotInCacheError{Id: key}
}

func (c *Cache) SourcePath(id string) string {
	cc, err := c.Read(id)
	if err != nil || cc.Virtual || cc.Missing {
		return ""
	}
	return cc.Path
}

func (c *Cache) Hashes() map[string]string {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	out := make(map[string]string, len(c.history))
	for id, fp := range c.history {
		out[id] = fp.Hash
	}
	return out
}

// SourceHashes returns the same hashes the importers used, indexed by path.
// Refuse a stale snapshot instead of labelling old products with a new revision.
// Reuse the scan's fingerprints so Play need not reread every GLB and texture.
func (c *Cache) SourceHashes(root *pfs.FileSystem) (map[string]string, error) {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	out := make(map[string]string, len(c.history))
	for _, cc := range c.cache {
		if cc.Virtual || cc.Missing {
			continue
		}
		fp := c.history[cc.Id()]
		if fp.Hash == "" {
			continue
		}
		info, err := root.Stat(cc.Path)
		if err != nil {
			return nil, err
		}
		if fp.Path != cc.Path || info.Size() != fp.Size || info.ModTime().UnixNano() != fp.Modified {
			return nil, fmt.Errorf("%s changed after import, refresh and retry", cc.Path)
		}
		out[cc.Path] = fp.Hash
	}
	return out, nil
}
