package mesh_terrain

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"sync"
	"uuid"
)

const (
	sourceDir = "database/terrain"
	suffix    = ".terrain.json"
	// MaxSourceBytes bounds terrain documents and exported JSON snapshots.
	MaxSourceBytes = 512 << 20
)

func DefaultPath(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune("\\/:*\"<>|?", r) {
			return '_'
		}
		return r
	}, strings.Trim(name, " ."))
	if name == "" {
		name = "Terrain"
	}
	return sourceDir + "/" + name + suffix
}

func checkPath(root *os.Root, p string) error {
	if root == nil || !fs.ValidPath(p) || path.Dir(p) != sourceDir || !strings.HasSuffix(p, suffix) || p != DefaultPath(strings.TrimSuffix(path.Base(p), suffix)) {
		return fmt.Errorf("expected a terrain source under %s with extension %s", sourceDir, suffix)
	}
	return nil
}

// SourcePaths lists candidate terrain sources in filename order for both
// the workspace and scripts. Validate contents when the artist opens one.
func SourcePaths(root *os.Root) ([]string, error) {
	if root == nil {
		return nil, errors.New("terrain sources require an open project")
	}
	files, err := fs.ReadDir(root.FS(), sourceDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	paths := make([]string, 0, len(files))
	for _, file := range files {
		p := path.Join(sourceDir, file.Name())
		if file.Type().IsRegular() && checkPath(root, p) == nil {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

// Hash the same stream that was decoded. A stale-write check needs only
// the digest, not a second full-size JSON buffer or another mesh replay.
func readSource(root *os.Root, p string, file *sourceFile) ([32]byte, error) {
	var digest [32]byte
	f, err := root.Open(p)
	if err != nil {
		return digest, err
	}
	defer f.Close()
	input := &io.LimitedReader{R: f, N: MaxSourceBytes + 1}
	h := sha256.New()
	if file == nil {
		_, err = io.Copy(h, input)
	} else {
		decoder := json.NewDecoder(io.TeeReader(input, h))
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(file); err == nil {
			if decoder.Decode(new(any)) != io.EOF {
				return digest, errors.New("unexpected trailing terrain data")
			}
			err = file.resolve()
		}
	}
	if input.N == 0 {
		return digest, errors.New("terrain source exceeds 512 MiB")
	}
	h.Sum(digest[:0])
	return digest, err
}

func Open(root *os.Root, p string) (*Session, error) {
	if err := checkPath(root, p); err != nil {
		return nil, err
	}
	var file sourceFile
	digest, err := readSource(root, p, &file)
	if err != nil {
		return nil, err
	}
	s := &Session{Path: p, Revision: 1, saved: digest}
	if err = s.install(file.Document); err != nil {
		return nil, err
	}
	count := len(layerRefs(&s.Doc))
	if file.ActiveLayer < 0 || file.ActiveLayer > count {
		return nil, errors.New("invalid active terrain layer")
	}
	s.Active = file.ActiveLayer - 1
	if file.ActiveLayer == 0 {
		s.Active = count - 1
	}
	s.MarkClean()
	return s, nil
}

func (s *Session) MarkClean() {
	s.history.serial = s.Revision
	s.history.saved = s.Revision
	s.Dirty = false
}

// Serialize writers within the editor. External changes are detected from
// the original bytes before atomically replacing an existing document.
var saveMu sync.Mutex

// SavedSource lets a deferred Stage edit verify its source at commit without
// retaining the entire terrain, undo history or a mutable draft.
type SavedSource struct {
	path   string
	digest [32]byte
}

func (s *Session) SavedSource() (SavedSource, error) {
	if s.Dirty || s.Path == "" || s.Stroking() {
		return SavedSource{}, errors.New("save the current Mesh Terrain edits before publishing")
	}
	return SavedSource{s.Path, s.saved}, nil
}

// CheckSaved verifies that the live source still matches the last successful
// save or open. Publishing must not quietly replace a newer artist edit.
func (s *Session) CheckSaved(root *os.Root) error {
	source, err := s.SavedSource()
	if err != nil {
		return err
	}
	return source.Check(root)
}

func (s SavedSource) Check(root *os.Root) error {
	if err := checkPath(root, s.path); err != nil {
		return err
	}
	old, err := readSource(root, s.path, nil)
	if err != nil {
		return err
	}
	if old != s.digest {
		return fmt.Errorf("%s changed on disk, reopen before saving or publishing", s.path)
	}
	return nil
}

func (s *Session) Save(root *os.Root, p string) error {
	if s.Stroking() {
		return errors.New("finish the active stroke before saving")
	}
	if p == "" {
		p = s.Path
		if p == "" {
			p = DefaultPath(s.Doc.Name)
		}
	}
	if err := checkPath(root, p); err != nil {
		return err
	}
	file := sourceFile{Document: s.Doc}
	count := len(layerRefs(&s.Doc))
	if s.Active < 0 || s.Active >= count {
		return errors.New("select a terrain layer before saving")
	}
	if s.Active != count-1 {
		file.ActiveLayer = s.Active + 1
	}
	if s.Path != "" && s.Path != p {
		file.ID = uuid.NewV4().String()
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	if err := root.MkdirAll(sourceDir, 0755); err != nil {
		return err
	}
	tmp := sourceDir + "/." + uuid.NewV4().String() + ".tmp"
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	h := sha256.New()
	err = file.encode(io.MultiWriter(f, h))
	if err == nil {
		if stat, e := f.Stat(); e != nil {
			err = e
		} else if stat.Size() > MaxSourceBytes {
			err = errors.New("terrain source exceeds 512 MiB")
		}
	}
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if s.Path == p {
		source := SavedSource{s.Path, s.saved}
		if err = source.Check(root); err != nil {
			return err
		}
		if err = root.Rename(tmp, p); err != nil {
			return err
		}
	} else {
		// Link fails if a concurrent author already created this name.
		if err = root.Link(tmp, p); err != nil {
			// FAT, some network volumes and sandboxed roots lack hard links.
			// Reserve the name exclusively before installing the synced file.
			reserved, createErr := root.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
			if createErr != nil {
				return fmt.Errorf("create terrain %s: %w", p, createErr)
			}
			err = reserved.Close()
			if err == nil {
				err = root.Rename(tmp, p)
			}
			if err != nil {
				root.Remove(p)
				return err
			}
		}
	}
	if file.ID != s.Doc.ID {
		s.Doc.ID = file.ID
		for i := range s.history.undo {
			s.history.undo[i].doc.ID = file.ID
		}
		for i := range s.history.redo {
			s.history.redo[i].doc.ID = file.ID
		}
	}
	s.Path = p
	h.Sum(s.saved[:0])
	s.history.saved = s.history.serial
	s.Dirty = false
	return nil
}
