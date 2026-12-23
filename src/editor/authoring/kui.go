package authoring

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/ui/kui"
)

// StudioDocument is a private working copy shared by the visual editor and
// automation. The project and its last on-disk digest stay outside history.
// Callers serialize access as for Document and clone before a speculative edit.
type StudioDocument struct {
	files      *pfs.FileSystem
	cache      *db.Cache
	path, id   string
	disk       [sha256.Size]byte
	current    studioSnapshot
	undo, redo []studioSnapshot
	textures   map[string]studioTexture
}

// A snapshot is immutable once published. The resolver reads the exact source
// that contributed to the revision, even if a file changes mid-render.
type studioSnapshot struct {
	source, revision string
	deps             map[string]studioSource
	selection        []string
}

type studioSource struct {
	path, source string
}

type studioTexture struct {
	path   string
	digest [sha256.Size]byte
}

func (s *StudioDocument) Source() string   { return s.current.source }
func (s *StudioDocument) Revision() string { return s.current.revision }
func (s *StudioDocument) Path() string     { return s.path }
func (s *StudioDocument) ID() string       { return s.id }
func (s *StudioDocument) CanUndo() bool    { return len(s.undo) > 0 }
func (s *StudioDocument) CanRedo() bool    { return len(s.redo) > 0 }

// Selection travels with the source without changing its revision or dirty
// state. Replace the slice so speculative clones can share the previous keys.
func (s *StudioDocument) Selection() []string { return slices.Clone(s.current.selection) }
func (s *StudioDocument) SetSelection(keys []string) {
	s.current.selection = slices.Clone(keys)
}

func (s *StudioDocument) Dirty() bool {
	return s.id == "" || sha256.Sum256([]byte(s.Source())) != s.disk
}
func (s *StudioDocument) Dependencies() []string { return slices.Sorted(maps.Keys(s.current.deps)) }
func (s *StudioDocument) Clone() *StudioDocument {
	c := *s
	c.undo, c.redo = slices.Clone(s.undo), slices.Clone(s.redo)
	c.textures = maps.Clone(s.textures)
	return &c
}

func (s *StudioDocument) Resolve(id string) (string, error) {
	file, ok := s.current.deps[id]
	if !ok {
		return "", fmt.Errorf("UI dependency %q is not in this revision", id)
	}
	return file.source, nil
}

func studioPath(files *pfs.FileSystem, name, ext string) error {
	if !strings.HasPrefix(name, pfs.ContentFolder+"/") || path.Ext(name) != ext {
		return fmt.Errorf("expected a %s source under Content/", ext)
	}
	return db.ValidateSourcePath(files, name)
}

func NewStudio(d *Document, name, source string) (*StudioDocument, error) {
	if d == nil || d.Files == nil || d.Cache == nil {
		return nil, errors.New("UI Studio requires a project")
	}
	s := &StudioDocument{files: d.Files, cache: d.Cache, path: name}
	if err := s.Check(d); err != nil {
		return nil, err
	}
	snapshot, err := s.snapshot(source)
	if err != nil {
		return nil, err
	}
	s.current = snapshot
	return s, nil
}

func OpenStudio(d *Document, key string) (*StudioDocument, error) {
	if d == nil || d.Files == nil || d.Cache == nil {
		return nil, errors.New("UI Studio requires a project")
	}
	cc, err := d.asset(key, "Kui")
	if err != nil {
		return nil, err
	}
	s := &StudioDocument{files: d.Files, cache: d.Cache, id: cc.Id(), path: cc.Path}
	file, err := s.readSource(s.id, ".kui")
	if err != nil {
		return nil, err
	}
	s.disk = sha256.Sum256([]byte(file.source))
	s.current, err = s.snapshot(file.source)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (s *StudioDocument) readSource(id, ext string) (studioSource, error) {
	var file studioSource
	cc, err := s.cache.Read(id)
	if err != nil || cc.Id() != id || cc.Missing || cc.Virtual || cc.Product != "" ||
		(ext == ".kui" && cc.Config.Type != "Kui") || (ext == ".css" && cc.Config.Type != "Css") {
		return file, fmt.Errorf("missing UI source %q (%s)", id, ext)
	}
	if err := studioPath(s.files, cc.Path, ext); err != nil {
		return file, err
	}
	if err := s.checkManifest(cc.Path, id); err != nil {
		return file, err
	}
	f, err := s.files.Open(cc.Path)
	if err != nil {
		return file, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxUISource+1))
	if err != nil {
		return file, err
	}
	file = studioSource{path: cc.Path, source: string(raw)}
	return file, checkUISize(file.source)
}

func (s *StudioDocument) checkManifest(file, id string) error {
	m, err := db.ReadManifest(s.files, path.Dir(file))
	if err != nil {
		return err
	}
	if m.Files[path.Base(file)].ID != id {
		return fmt.Errorf("UI asset %s was moved or reindexed, reopen it", file)
	}
	return nil
}

func (s *StudioDocument) snapshot(source string) (studioSnapshot, error) {
	next := studioSnapshot{source: source, deps: make(map[string]studioSource), selection: s.current.selection}
	if err := checkUISize(source); err != nil {
		return next, err
	}
	err := kui.Validate(source, func(id, ext string) (string, error) {
		if id == s.id {
			return "", fmt.Errorf("component cycle at %q", id)
		}
		file, err := s.readSource(id, ext)
		if err != nil {
			return "", err
		}
		if prev, ok := s.current.deps[id]; ok {
			if prev != file {
				return "", fmt.Errorf("UI dependency %s changed, reopen the document", file.path)
			}
			file = prev // share immutable source strings across history entries
		}
		next.deps[id] = file
		return file.source, nil
	})
	if err != nil {
		return next, err
	}
	h := sha256.New()
	fmt.Fprintf(h, "%q %x\n", s.path, sha256.Sum256([]byte(source)))
	for _, id := range slices.Sorted(maps.Keys(next.deps)) {
		f := next.deps[id]
		fmt.Fprintf(h, "%q %q %x\n", id, f.path, sha256.Sum256([]byte(f.source)))
	}
	next.revision = fmt.Sprintf("%x", h.Sum(nil))
	return next, nil
}

func (s *StudioDocument) project(d *Document) error {
	if d == nil || d.Files != s.files || d.Cache != s.cache {
		return errors.New("UI draft belongs to another project session")
	}
	return nil
}

// CheckAssets pins the set of textures selected by compilation for this data
// sample. A different sample may reference different IDs at the same revision.
func (s *StudioDocument) CheckAssets(d *Document, ids []string) error {
	if err := s.project(d); err != nil {
		return err
	}
	next := make(map[string]studioTexture)
	var total int64
	for _, id := range ids {
		if _, ok := next[id]; ok {
			continue
		}
		cc, err := s.cache.Read(id)
		if err != nil || cc.Missing || !cc.IsTexture() || cc.Virtual || cc.Id() != id {
			return fmt.Errorf("expected a project texture ID, got %q", id)
		}
		if err := db.ValidateSourcePath(s.files, cc.Path); err != nil {
			return err
		}
		if err := s.checkManifest(cc.Path, id); err != nil {
			return err
		}
		f, err := s.files.Open(cc.ContentPath())
		if err != nil {
			return err
		}
		h := sha256.New()
		fmt.Fprintf(h, "%q %q\n", cc.ContentPath(), cc.Filter())
		n, err := io.Copy(h, io.LimitReader(f, (256<<20)-total+1))
		f.Close()
		if err != nil {
			return err
		}
		total += n
		if total > 256<<20 {
			return errors.New("UI texture inputs exceed 256 MiB")
		}
		file := studioTexture{path: cc.Path, digest: [sha256.Size]byte(h.Sum(nil))}
		if prev, ok := s.textures[id]; ok && prev != file {
			return fmt.Errorf("UI texture %s changed, reopen the document", cc.Path)
		}
		next[id] = file
	}
	s.textures = next
	return nil
}

// Check revalidates all inputs immediately before rendering or committing.
// Locking for publication is centralized in Save.
func (s *StudioDocument) Check(d *Document) error {
	if err := s.project(d); err != nil {
		return err
	}
	if err := studioPath(s.files, s.path, ".kui"); err != nil {
		return err
	}
	if s.id == "" {
		if _, err := s.files.Lstat(s.path); !errors.Is(err, fs.ErrNotExist) {
			if err == nil {
				return errors.New("UI source exists, open it instead")
			}
			return err
		}
	} else {
		before, err := s.readSource(s.id, ".kui")
		if err != nil {
			return err
		}
		if before.path != s.path || sha256.Sum256([]byte(before.source)) != s.disk {
			return errors.New("UI source changed on disk, reopen it")
		}
	}
	for _, id := range s.Dependencies() {
		file := s.current.deps[id]
		if before, err := s.readSource(id, path.Ext(file.path)); err != nil {
			return err
		} else if before != file {
			return fmt.Errorf("UI dependency %s changed, reopen the document", file.path)
		}
	}
	return s.CheckAssets(d, slices.Sorted(maps.Keys(s.textures)))
}

// Save publishes a previously compiled draft. The caller owns permission and
// sample-specific validation. History remains available across saves.
func (s *StudioDocument) Save(d *Document, revision string) (string, error) {
	if err := s.project(d); err != nil {
		return "", err
	}
	if err := s.expect(revision); err != nil {
		return "", err
	}
	if d.source != nil {
		release, err := acquireLock(s.files.Root)
		if err != nil {
			return "", err
		}
		defer release()
	}
	if s.id != "" {
		key := db.ManifestPath(path.Dir(s.path))
		s.files.Lock(key)
		defer s.files.Unlock(key)
	}
	if err := s.Check(d); err != nil {
		return "", err
	}
	data := []byte(s.Source())
	if s.id == "" {
		cc, err := db.CreateDocumentAt(s.files, s.cache, s.path, data)
		if err != nil {
			return "", err
		}
		s.id = cc.Id()
	} else if err := s.cache.WriteDocument(s.files, s.id, data); err != nil {
		return "", err
	}
	s.disk = sha256.Sum256(data)
	return s.id, nil
}
