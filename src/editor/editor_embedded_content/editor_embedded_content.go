/******************************************************************************/
/* editor_embedded_content.go                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_embedded_content

import (
	"context"
	"path/filepath"
	"strings"
	"sync"

	"kaijuengine.com/editor/authoring/materialcook"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/platform/profiler/tracing"
)

type EditorContent struct {
	Pfs          *project_file_system.FileSystem
	contentIndex map[string]string
	indexMutex   sync.RWMutex
}

func (*EditorContent) Cache(key string, data []byte) { /* No caching planned*/ }
func (*EditorContent) CacheRemove(key string)        { /* No caching planned*/ }
func (*EditorContent) CacheClear()                   { /* No caching planned*/ }
func (*EditorContent) Close()                        {}

func (e *EditorContent) SetProjectContentIndex(contents []content_database.CachedContent) {
	defer tracing.NewRegion("EditorContent.SetProjectContentIndex").End()
	index := make(map[string]string, len(contents))
	for i := range contents {
		if !contents[i].Missing {
			index[contents[i].Id()] = contents[i].ContentPath()
			if filter := contents[i].Filter(); filter != "" {
				for _, key := range []string{contents[i].Id(), contents[i].Path, strings.TrimPrefix(contents[i].Path, "Content/")} {
					index["#filter/"+key] = filter
				}
			}
			if meta := contents[i].TextureMetaJSON(); meta != "" {
				for _, key := range []string{contents[i].Id(), contents[i].Path, strings.TrimPrefix(contents[i].Path, "Content/")} {
					index["#texturemeta/"+key] = meta
				}
			}
			if !contents[i].Virtual {
				index[contents[i].Path] = contents[i].ContentPath()
				index[strings.TrimPrefix(contents[i].Path, "Content/")] = contents[i].ContentPath()
			}
		}
	}
	e.indexMutex.Lock()
	e.contentIndex = index
	e.indexMutex.Unlock()
}

func (e *EditorContent) ContentFilter(key string) string {
	filter, _ := e.indexedProjectContentPath("#filter/" + filepath.ToSlash(key))
	return filter
}

func (e *EditorContent) TextureMeta(key string) string {
	meta, _ := e.indexedProjectContentPath("#texturemeta/" + filepath.ToSlash(key))
	return meta
}

func toEmbedPath(key string) string {
	const prefix = "editor/editor_embedded_content/editor_content"
	key = filepath.ToSlash(key)
	// The engine requests the same key in the editor and in a running game.
	// Keep Workbench styles out of the stock console copied to game projects.
	if key == "console.html" {
		key = "editor/ui/global/console.go.html"
	}
	if strings.HasPrefix(key, "editor/") {
		return filepath.ToSlash(filepath.Join(prefix, key))
	}
	if strings.HasSuffix(key, ".strikes.zip") {
		return filepath.ToSlash(filepath.Join(prefix, "fonts", key))
	}
	switch filepath.Ext(key) {
	case ".bin":
		return filepath.ToSlash(filepath.Join(prefix, "fonts", key))
	case ".fbx":
		fallthrough
	case ".gltf":
		return filepath.ToSlash(filepath.Join(prefix, "meshes", key))
	case ".png":
		for _, folder := range []string{"textures", "fonts", "meshes"} {
			target := filepath.ToSlash(filepath.Join(prefix, folder, key))
			if f, err := project_file_system.EngineFS.Open(target); err == nil {
				f.Close()
				return target
			}
		}
		return filepath.ToSlash(filepath.Join(prefix, "textures", key))
	case ".css":
		fallthrough
	case ".html":
		return filepath.ToSlash(filepath.Join(prefix, "ui", key))
	case ".material":
		return filepath.ToSlash(filepath.Join(prefix, "renderer/materials", key))
	case ".renderpass":
		return filepath.ToSlash(filepath.Join(prefix, "renderer/passes", key))
	case ".shaderpipeline":
		return filepath.ToSlash(filepath.Join(prefix, "renderer/pipelines", key))
	case ".shader":
		return filepath.ToSlash(filepath.Join(prefix, "renderer/shaders", key))
	case ".spv":
		return filepath.ToSlash(filepath.Join(prefix, "renderer/spv", key))
	default:
		return key
	}
}

func (e *EditorContent) indexedProjectContentPath(key string) (string, bool) {
	e.indexMutex.RLock()
	defer e.indexMutex.RUnlock()
	path, ok := e.contentIndex[key]
	return path, ok
}

func (e *EditorContent) Read(key string) ([]byte, error) {
	defer tracing.NewRegion("EditorContent.Read: " + key).End()
	if filepath.IsAbs(key) {
		return filesystem.ReadFile(key)
	}
	if e.Pfs != nil {
		if path, ok := e.indexedProjectContentPath(filepath.ToSlash(key)); ok && !strings.HasPrefix(key, "#filter/") && !strings.HasPrefix(key, "#texturemeta/") {
			raw, err := e.Pfs.ReadFile(path)
			if err == nil && strings.EqualFold(filepath.Ext(path), ".material") {
				raw, _, err = materialcook.Upgrade(context.Background(), raw)
			}
			return raw, err
		}
	}
	return project_file_system.EngineFS.ReadFile(toEmbedPath(key))
}

func (e *EditorContent) ReadText(key string) (string, error) {
	defer tracing.NewRegion("EditorContent.ReadText: " + key).End()
	b, err := e.Read(key)
	return string(b), err
}

func (e *EditorContent) Exists(key string) bool {
	defer tracing.NewRegion("EditorContent.Exists: " + key).End()
	if strings.TrimSpace(key) == "" {
		return false
	}
	if filepath.IsAbs(key) {
		return filesystem.FileExists(key)
	}
	if e.Pfs != nil {
		if path, ok := e.indexedProjectContentPath(filepath.ToSlash(key)); ok && !strings.HasPrefix(key, "#filter/") && !strings.HasPrefix(key, "#texturemeta/") {
			return e.Pfs.FileExists(path)
		}
	}
	f, err := project_file_system.EngineFS.Open(toEmbedPath(key))
	if err != nil {

		return false
	}
	f.Close()
	return true
}

func (a *EditorContent) PostWindowCreate(assets.PostWindowCreateHandle) error { return nil }
