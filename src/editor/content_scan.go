package editor

import (
	"log/slog"
	"reflect"

	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/rendering/textures"
)

type contentScan struct {
	ready          bool
	stamp, pending string
	interval       float64
	result         chan string
}

// Poll metadata off the main thread. Require two equal observations so an
// exporter replacing a file or a checkout does not publish intermediate data.
func (ed *Editor) pollContent(dt float64) {
	scan := &ed.contentScan
	if !scan.ready {
		return
	}
	root := ed.project.FileSystem()
	if scan.result == nil {
		scan.interval -= dt
		if scan.interval > 0 {
			return
		}
		scan.interval = 0.8
		scan.result = make(chan string, 1)
		go func(out chan string) {
			stamp, err := db.Stamp(root)
			if err != nil {
				stamp = ""
			}
			out <- stamp
		}(scan.result)
		return
	}
	select {
	case stamp := <-scan.result:
		scan.result = nil
		if stamp == "" || stamp == scan.stamp {
			scan.pending = ""
			return
		}
		if stamp != scan.pending {
			scan.pending = stamp
			return
		}
		scan.pending = ""
		cache := ed.project.CacheDatabase()
		before := map[string]db.CachedContent{}
		hashes := cache.Hashes()
		for _, cc := range cache.List() {
			before[cc.Id()] = cc
		}
		if err := cache.Build(root); err != nil {
			slog.Error("refreshing Content", "error", err)
			scan.stamp = stamp
			return
		}
		scan.stamp = stamp
		if err := ed.project.PackageDebug(); err != nil {
			slog.Warn("refreshing debug index", "error", err)
		}
		after := cache.List()
		ed.host.AssetDatabase().(*editor_embedded_content.EditorContent).SetProjectContentIndex(after)
		hashesNow := cache.Hashes()
		var added, removed, changed []string
		for _, cc := range after {
			id := cc.Id()
			old, ok := before[id]
			delete(before, id)
			if !ok {
				added = append(added, id)
				continue
			}
			if reflect.DeepEqual(old, cc) && hashes[id] == hashesNow[id] {
				continue
			}
			changed = append(changed, id)
			if old.Path != cc.Path {
				ed.events.OnContentRenamed.Execute(id)
			}
			if cc.Missing {
				continue
			}
			if cc.Config.Type == (db.Mesh{}).TypeName() {
				editor_workspace.RefreshParticleMeshes(ed.host, cc)
			} else if cc.Config.Type == "Texture" {
				for _, filter := range []textures.Filter{textures.TextureFilterLinear, textures.TextureFilterNearest} {
					if err := ed.host.TextureCache().ReloadTexture(id, filter); err != nil {
						slog.Warn("reloading texture", "path", cc.Path, "error", err)
					}
					if cc.Filter() != "" {
						break
					}
				}
			}
			ed.events.OnContentChangesSaved.Execute(id)
		}
		for id := range before {
			removed = append(removed, id)
		}
		if len(removed) > 0 {
			ed.events.OnContentRemoved.Execute(removed)
		}
		if len(added) > 0 {
			ed.events.OnContentAdded.Execute(added)
		}
		ed.events.OnContentRefreshed.Execute(changed)
	default:
	}
}
