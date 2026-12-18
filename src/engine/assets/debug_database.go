/******************************************************************************/
/* debug_database.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package assets

import (
	"encoding/json"
	"os"
	"path/filepath"

	"kaijuengine.com/platform/profiler/tracing"
)

type DebugContentDatabase struct{ paths map[string]string }

func (DebugContentDatabase) Cache(key string, data []byte) { /* No caching planned*/ }
func (DebugContentDatabase) CacheRemove(key string)        { /* No caching planned*/ }
func (DebugContentDatabase) CacheClear()                   { /* No caching planned*/ }
func (DebugContentDatabase) Close()                        {}

func NewDebugContentDatabase() (Database, error) {
	raw, err := os.ReadFile(".kaiju/debug/paths.json")
	if err != nil {
		return nil, err
	}
	d := DebugContentDatabase{}
	err = json.Unmarshal(raw, &d.paths)
	return d, err
}

func (e DebugContentDatabase) findDebugDatabaseFile(key string) string {
	if path := e.paths[filepath.ToSlash(key)]; filepath.IsLocal(path) {
		return path
	}
	if filepath.IsLocal(key) && key == filepath.Base(key) {
		return filepath.Join("database/stock", key)
	}
	return ""
}

func (e DebugContentDatabase) Read(key string) ([]byte, error) {
	defer tracing.NewRegion("DebugContentDatabase.Read: " + key).End()
	if filepath.IsAbs(key) {
		return os.ReadFile(key[1:])
	}
	return os.ReadFile(e.findDebugDatabaseFile(key))
}

func (e DebugContentDatabase) ReadText(key string) (string, error) {
	defer tracing.NewRegion("DebugContentDatabase.ReadText: " + key).End()
	b, err := e.Read(key)
	return string(b), err
}

func (e DebugContentDatabase) Exists(key string) bool {
	defer tracing.NewRegion("DebugContentDatabase.Exists: " + key).End()
	if filepath.IsAbs(key) {
		return assetFileExists(key)
	}
	_, err := os.Stat(e.findDebugDatabaseFile(key))
	return err == nil
}

func (DebugContentDatabase) PostWindowCreate(PostWindowCreateHandle) error { return nil }

func (d DebugContentDatabase) ContentFilter(key string) string {
	return d.paths["#filter/"+filepath.ToSlash(key)]
}

func (d DebugContentDatabase) TextureMeta(key string) string {
	return d.paths["#texturemeta/"+filepath.ToSlash(key)]
}
