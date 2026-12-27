/******************************************************************************/
/* archive_database.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package assets

import (
	"encoding/json"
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
		data, err := windowHandle.ReadApplicationAsset(a.archivePath)
		if err != nil {
			return err
		}
		a.archive, err = content_archive.OpenArchiveFromBytes(data, a.key)
		a.archivePath = ""
		a.key = nil
		if err != nil {
			return err
		}
		return a.loadPaths()
	}
	return nil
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

// AssetSize is available for indexed assets without opening their data.
func (a *ArchiveDatabase) AssetSize(key string) (int, bool) {
	if a.archive == nil || filepath.IsAbs(key) {
		return 0, false
	}
	if id := a.paths[filepath.ToSlash(key)]; id != "" {
		key = id
	}
	return a.archive.AssetSize(key)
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
