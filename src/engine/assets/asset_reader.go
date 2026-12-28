package assets

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
)

// Opening each range avoids pinning a descriptor for every texture in a
// scene. The ReaderAt owns no resource beyond the lifetime of the database.
type fileReader struct {
	root *os.Root
	path string
}

func (r fileReader) ReadAt(dst []byte, offset int64) (int, error) {
	var file *os.File
	var err error
	if r.root != nil {
		file, err = r.root.Open(r.path)
	} else {
		file, err = os.Open(r.path)
	}
	if err != nil {
		return 0, err
	}
	defer file.Close()
	return file.ReadAt(dst, offset)
}

// OpenFileReader exposes a loose asset as a non-owning range reader.
func OpenFileReader(path string) (io.ReaderAt, int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, 0, err
	}
	return fileReader{path: path}, info.Size(), nil
}

func (d *FileDatabase) OpenAssetReader(key string) (io.ReaderAt, int64, error) {
	if data, ok := d.cache[key]; ok {
		return bytes.NewReader(data), int64(len(data)), nil
	}
	if d.root == nil {
		return nil, 0, os.ErrClosed
	}
	info, err := d.root.Stat(key)
	if err != nil {
		return nil, 0, err
	}
	return fileReader{root: d.root, path: key}, info.Size(), nil
}

func (d DebugContentDatabase) OpenAssetReader(key string) (io.ReaderAt, int64, error) {
	if filepath.IsAbs(key) {
		return OpenFileReader(key[1:])
	}
	return OpenFileReader(d.findDebugDatabaseFile(key))
}

func (d *ArchiveDatabase) OpenAssetReader(key string) (io.ReaderAt, int64, error) {
	if filepath.IsAbs(key) {
		return OpenFileReader(key[1:])
	}
	if d.archive == nil {
		return nil, 0, os.ErrClosed
	}
	if id := d.paths[filepath.ToSlash(key)]; id != "" {
		key = id
	}
	return d.archive.OpenAssetReader(key)
}
