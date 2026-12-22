package project

import (
	"crypto/sha256"
	"fmt"
	"io"
	"strings"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/motion/motiondoc"
)

// MotionSources validates a composition against the same project snapshot
// used by the editor and collects the transitive IDs the game must package.
// It never executes a frame script or loads texture pixels.
type MotionSources struct {
	Files  *pfs.FileSystem
	Index  *db.Cache
	Inputs []string
	// Linked pins the exact transitive Motion sources used by Compile. Texture
	// bytes remain the responsibility of the texture cache.
	Linked MotionRevisions
}

type MotionRevisions map[string]string

// Check compares a reviewed snapshot to the current Content graph by ID.
func (r MotionRevisions) Check(files *pfs.FileSystem, index *db.Cache) error {
	m := motionLinks{sources: &MotionSources{Files: files, Index: index}, seen: map[string]bool{}}
	for id, rev := range r {
		data, err := m.Read(id)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != rev {
			return fmt.Errorf("linked Motion %q changed, reopen and review before applying", id)
		}
	}
	return nil
}

// Validate checks an indexed source and its links using the same restricted
// resolver as the packager, without opening a draft or evaluating any scripts.
func (s *MotionSources) Validate(id string) error {
	return s.ValidateOverrides(id, nil)
}

// ValidateOverrides checks an instance against its indexed source and links.
func (s *MotionSources) ValidateOverrides(id string, overrides map[string]any) error {
	s.Inputs = nil
	s.Linked = nil
	c, err := motiondoc.Load(&motionLinks{sources: s, seen: map[string]bool{}}, id, overrides)
	if err != nil {
		return err
	}
	c.Canvas.Close()
	return nil
}

func (s *MotionSources) Compile(data []byte, overrides map[string]any) (*motiondoc.Composition, error) {
	s.Inputs = nil
	s.Linked = nil
	links := &motionLinks{sources: s, seen: map[string]bool{}, archive: map[string][]byte{}, record: true}
	c, err := motiondoc.CompileAsset(data, links, overrides)
	if err != nil {
		return nil, err
	}
	// A CPU renderer must supply its own bounded texture and font database.
	c.Canvas.SetAssets(nil)
	return c, nil
}

// CompileAsset only reads child documents and queries image availability.
// Keep this resolver private so no arbitrary file lookup can escape the index.
type motionLinks struct {
	sources *MotionSources
	seen    map[string]bool
	archive map[string][]byte
	record  bool
}

func (m *motionLinks) resolve(id, kind string) (string, error) {
	s := m.sources
	if s.Index == nil || s.Files == nil {
		return "", fmt.Errorf("missing project for %s %q", kind, id)
	}
	cc, err := s.Index.Read(id)
	if err != nil || cc.Missing || !cc.MatchesType(kind) || !strings.HasPrefix(cc.Path, pfs.ContentFolder+"/") {
		return "", fmt.Errorf("unknown %s %q", kind, id)
	}
	if !m.seen[id] {
		if err := db.ValidateSourcePath(s.Files, cc.Path); err != nil {
			return "", err
		}
		if !s.Files.FileExists(cc.Path) {
			return "", fmt.Errorf("missing %s %q", kind, cc.Path)
		}
		s.Inputs = append(s.Inputs, id)
		m.seen[id] = true
	}
	return cc.Path, nil
}

func (m *motionLinks) Exists(id string) bool {
	if motiondoc.StockImage(id) {
		return true
	}
	_, err := m.resolve(id, "Texture")
	return err == nil
}

func (m *motionLinks) Read(id string) ([]byte, error) {
	path, err := m.resolve(id, "Motion")
	if err != nil {
		return nil, err
	}
	if data, ok := m.archive[id]; ok {
		return data, nil
	}
	f, err := m.sources.Files.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (8<<20)+1))
	if err == nil && m.record {
		if m.sources.Linked == nil {
			m.sources.Linked = MotionRevisions{}
		}
		m.sources.Linked[id] = fmt.Sprintf("%x", sha256.Sum256(data))
	}
	if err == nil && m.archive != nil {
		m.archive[id] = data
	}
	return data, err
}

func (m *motionLinks) ReadText(id string) (string, error) {
	data, err := m.Read(id)
	return string(data), err
}

func (*motionLinks) PostWindowCreate(assets.PostWindowCreateHandle) error { return nil }
func (*motionLinks) Cache(string, []byte)                                 {}
func (*motionLinks) CacheRemove(string)                                   {}
func (*motionLinks) CacheClear()                                          {}
func (*motionLinks) Close()                                               {}
