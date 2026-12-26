/******************************************************************************/
/* archive_database.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package assets

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"kaijuengine.com/engine/assets/content_archive"
	"kaijuengine.com/platform/profiler/tracing"
)

type ArchiveDatabase struct {
	archive     *content_archive.Archive
	archivePath string
	paths       map[string]string
	key         []byte
}

func NewArchiveDatabase(archive string, key []byte) (Database, error) {
	defer tracing.NewRegion("ArchiveDatabase.NewArchiveDatabase").End()
	switch runtime.GOOS {
	case "android":
		return &ArchiveDatabase{archivePath: archive, key: key}, nil
	default:
		ar, err := content_archive.OpenArchiveFile(archive, key)
		if err != nil {
			return nil, err
		}
		a := &ArchiveDatabase{archive: ar}
		if err := a.loadPaths(); err != nil {
			ar.Close()
			return nil, err
		}
		return a, nil
	}
}

func (a *ArchiveDatabase) PostWindowCreate(windowHandle PostWindowCreateHandle) error {
	defer tracing.NewRegion("ArchiveDatabase.PostWindowCreate").End()
	switch runtime.GOOS {
	case "android":
		var err error
		a.archive, err = openApplicationArchive(windowHandle, a.archivePath, a.key)
		a.archivePath = ""
		a.key = nil
		if err != nil {
			return err
		}
		if err = a.loadPaths(); err != nil {
			a.Close()
			return err
		}
		return nil
	}
	return nil
}

type applicationAssetFile interface {
	OpenApplicationAssetFile(path string) (*os.File, int64, int64, error)
}

func openApplicationArchive(handle PostWindowCreateHandle, path string, key []byte) (*content_archive.Archive, error) {
	if opener, ok := handle.(applicationAssetFile); ok {
		file, start, size, err := opener.OpenApplicationAssetFile(path)
		if err == nil {
			return content_archive.OpenArchiveSection(file, start, size, key)
		}
		if !errors.Is(err, errors.ErrUnsupported) {
			return nil, err
		}
	}
	// Compressed application assets cannot supply a seekable file.
	data, err := handle.ReadApplicationAsset(path)
	if err != nil {
		return nil, err
	}
	return content_archive.OpenArchiveFromBytes(data, key)
}

func (a *ArchiveDatabase) Cache(key string, data []byte) {}
func (a *ArchiveDatabase) CacheRemove(key string)        {}
func (a *ArchiveDatabase) CacheClear()                   {}

func (a *ArchiveDatabase) ReadText(key string) (string, error) {
	defer tracing.NewRegion("ArchiveDatabase.ReadText: " + key).End()
	data, err := a.Read(key)
	return string(data), err
}

func (a *ArchiveDatabase) Read(key string) ([]byte, error) {
	defer tracing.NewRegion("ArchiveDatabase.Read: " + key).End()
	if filepath.IsAbs(key) {
		return os.ReadFile(key[1:])
	}
	if id := a.paths[filepath.ToSlash(key)]; id != "" {
		key = id
	}
	return a.archive.Read(key)
}

func (a *ArchiveDatabase) Exists(key string) bool {
	defer tracing.NewRegion("ArchiveDatabase.Exists: " + key).End()
	if filepath.IsAbs(key) {
		return assetFileExists(key[1:])
	}
	if id := a.paths[filepath.ToSlash(key)]; id != "" {
		key = id
	}
	return a.archive.Exists(key)
}

func (a *ArchiveDatabase) Close() {
	if a.archive != nil {
		a.archive.Close()
	}
}

func assetFileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func (a *ArchiveDatabase) loadPaths() error {
	if !a.archive.Exists(".content-paths") {
		return nil
	}
	raw, err := a.archive.Read(".content-paths")
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, &a.paths)
}

func (a *ArchiveDatabase) ContentFilter(key string) string {
	if id := a.paths[filepath.ToSlash(key)]; id != "" {
		key = id
	}
	return a.paths["#filter/"+key]
}

func (a *ArchiveDatabase) TextureMeta(key string) string {
	if id := a.paths[filepath.ToSlash(key)]; id != "" {
		key = id
	}
	return a.paths["#texturemeta/"+key]
}
