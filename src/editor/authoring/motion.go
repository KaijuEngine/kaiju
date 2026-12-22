package authoring

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"kaijuengine.com/engine/motion/motiondoc"
)

// Motion files live outside Content. A render must never trigger asset imports
// or a debug package refresh for a directory of numbered frames.
const MotionDir = "Motion"

var motionName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

func MotionFile(name string) (string, error) {
	if !motionName.MatchString(name) || !filepath.IsLocal(name) {
		return "", errors.New("motion: use a name of 1..128 letters, digits, underscores or hyphens")
	}
	return name + ".motion.json", nil
}

func (d *Document) motionRoot() (*os.Root, error) {
	info, err := d.Files.Lstat(MotionDir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("motion: expected a project Motion directory, not a symlink or file")
	}
	return d.Files.OpenRoot(MotionDir)
}

// WriteMotion runs under the live editor's writer lock or takes one offline.
func (d *Document) WriteMotion(write func(*os.Root) (args, error)) (args, error) {
	if d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	if err := d.Files.Mkdir(MotionDir, 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	root, err := d.motionRoot()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return write(root)
}

func (d *Document) OpenMotion(name string) (motiondoc.Document, string, error) {
	file, err := MotionFile(name)
	if err != nil {
		return nil, "", err
	}
	root, err := d.motionRoot()
	if err != nil {
		return nil, "", err
	}
	defer root.Close()
	return readMotion(root, file)
}

func readMotion(root *os.Root, file string) (motiondoc.Document, string, error) {
	info, err := root.Lstat(file)
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() {
		return nil, "", errors.New("motion: expected a regular composition file")
	}
	f, err := root.Open(file)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, (8<<20)+1))
	if err != nil {
		return nil, "", err
	}
	drawing, err := motiondoc.Decode(raw)
	return drawing, fmt.Sprintf("%x", sha256.Sum256(raw)), err
}

// SaveMotion replaces only the reviewed revision. Recheck the live write grant
// after writing the temporary file and immediately before publishing the bytes.
func (d *Document) SaveMotion(root *os.Root, name, revision string, data []byte, commit func() error) (args, error) {
	file, err := MotionFile(name)
	if err != nil {
		return nil, err
	}
	d.Files.Lock(MotionDir)
	defer d.Files.Unlock(MotionDir)
	tmp := "." + rand.Text()
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return nil, err
	}
	defer root.Remove(tmp)
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	_, current, err := readMotion(root, file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if current != revision {
		return nil, errors.New("motion: composition changed or already exists, reopen and review before saving")
	}
	if err := commit(); err != nil {
		return nil, err
	}
	if err := root.Rename(tmp, file); err != nil {
		return nil, err
	}
	return args{"path": MotionDir + "/" + file, "revision": fmt.Sprintf("%x", sha256.Sum256(data))}, nil
}
