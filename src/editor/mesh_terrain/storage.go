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
	sourceDir      = "database/terrain"
	suffix         = ".terrain.json"
	maxSourceBytes = 512 << 20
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

// Hash the same stream that was decoded. A stale-write check needs only
// the digest, not a second full-size JSON buffer or another mesh replay.
func readSource(root *os.Root, p string, doc *Document) ([32]byte, error) {
	var digest [32]byte
	f, err := root.Open(p)
	if err != nil {
		return digest, err
	}
	defer f.Close()
	input := &io.LimitedReader{R: f, N: maxSourceBytes + 1}
	h := sha256.New()
	if doc == nil {
		_, err = io.Copy(h, input)
	} else {
		decoder := json.NewDecoder(io.TeeReader(input, h))
		decoder.DisallowUnknownFields()
		var file sourceFile
		if err = decoder.Decode(&file); err == nil {
			if decoder.Decode(new(any)) != io.EOF {
				return digest, errors.New("unexpected trailing terrain data")
			}
			err = file.resolve()
			*doc = file.Document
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
	var doc Document
	digest, err := readSource(root, p, &doc)
	if err != nil {
		return nil, err
	}
	s := &Session{Path: p, Revision: 1, saved: digest}
	if err = s.install(doc); err != nil {
		return nil, err
	}
	s.Active = len(s.Layers()) - 1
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
	doc := s.Doc
	if s.Path != "" && s.Path != p {
		doc.ID = uuid.NewV4().String()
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
	err = EncodeSource(io.MultiWriter(f, h), &doc)
	if err == nil {
		if stat, e := f.Stat(); e != nil {
			err = e
		} else if stat.Size() > maxSourceBytes {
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
		old, err := readSource(root, p, nil)
		if err != nil {
			return err
		}
		if old != s.saved {
			return fmt.Errorf("%s changed on disk, reopen before saving", p)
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
	if doc.ID != s.Doc.ID {
		s.Doc.ID = doc.ID
		for i := range s.history.undo {
			s.history.undo[i].doc.ID = doc.ID
		}
		for i := range s.history.redo {
			s.history.redo[i].doc.ID = doc.ID
		}
	}
	s.Path = p
	h.Sum(s.saved[:0])
	s.history.saved = s.history.serial
	s.Dirty = false
	return nil
}
