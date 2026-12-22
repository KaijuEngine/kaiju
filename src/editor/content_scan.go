package editor

import (
	"fmt"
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
	if !scan.ready || ed.buildJobs.active() {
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
		if err := ed.refreshContentIndex(); err != nil {
			slog.Error("refreshing Content", "error", err)
			return
		}
		if err := ed.project.PackageDebug(); err != nil {
			slog.Error("updating debug content", "error", err)
			// A failed import is already visible in the new index. Wait for
			// a source edit before reporting it again. Retry transient I/O.
			if ed.Cache().CheckConversions() == nil {
				return
			}
		}
		scan.stamp = stamp
	default:
	}
}

// Builds cannot wait for the poller's two stable observations.
func (ed *Editor) refreshBuildContent() error {
	if err := ed.refreshContentIndex(); err != nil {
		return err
	}
	return ed.project.PackageDebug()
}

func (ed *Editor) refreshContentIndex() error {
	root := ed.project.FileSystem()
	cache := ed.project.CacheDatabase()
	before := map[string]db.CachedContent{}
	hashes := cache.Hashes()
	for _, cc := range cache.List() {
		before[cc.Id()] = cc
	}
	if err := cache.Build(root); err != nil {
		return fmt.Errorf("refresh Content: %w", err)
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
	return nil
}
