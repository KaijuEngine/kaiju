package vfx_workspace

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/vfx"
)

type productionState struct {
	filter  string
	folders []string
	copied  []byte
	layer   string
}

func inFolder(path, parent string) bool {
	return parent == "" || path == parent || strings.HasPrefix(path, parent+"/")
}

func (w *Workspace) productionFuncs() map[string]func(*document.Element) {
	return map[string]func(*document.Element){
		"assignFolder": func(*document.Element) {
			name := strings.TrimSpace(w.element("trackGroup").UI.ToInput().Text())
			if w.edit(func(e *vfx.Effect) { e.Layers[w.selected].Group = name }) {
				w.production.filter = name
			}
		},
		"filterFolder": func(e *document.Element) {
			w.production.filter = e.UI.ToSelect().Value()
			for i, l := range w.model.Effect().Layers {
				if inFolder(l.Group, w.production.filter) {
					w.selected = i
					break
				}
			}
			w.element("trackList").UIPanel.ResetScroll()
			w.refreshPending = true
		},
		"muteFolder": func(*document.Element) { w.toggleFolder(false) },
		"soloFolder": func(*document.Element) { w.toggleFolder(true) },
		"layerLock": func(*document.Element) {
			w.edit(func(e *vfx.Effect) { l := &e.Layers[w.selected]; l.Locked = !l.Locked })
		},
		"makeRecipe": func(*document.Element) {
			name := strings.TrimSpace(w.element("localRecipe").UI.ToInput().Text())
			w.finish(w.model.ShareRecipe(w.selected, name, false), w.selected)
		},
		"publishRecipe": func(*document.Element) { w.finish(w.model.ShareRecipe(w.selected, "", true), w.selected) },
		"detachRecipe":  func(*document.Element) { w.finish(w.model.DetachRecipe(w.selected), w.selected) },
		"copyTrack": func(*document.Element) {
			w.production.copied = slices.Clone(w.model.Data())
			w.production.layer = w.inspectedLayer().Name
			w.element("pasteTrack").UI.SetDisabled(false)
			w.message(w.Host.Messages.FormatLabel("editor.vfx.status.copied", "Copied {layer} with dependencies", localization.Args{"layer": w.production.layer}))
		},
		"pasteTrack": func(*document.Element) { w.compose(w.production.copied, w.production.layer) },
		"nestEffect": func(*document.Element) {
			w.ed.BlurInterface()
			_, err := content_selector.Show(w.ed, "Effect", func(id string) {
				w.ed.FocusInterface()
				if id == "" {
					return
				}
				data, err := w.Host.AssetDatabase().Read(id)
				if err != nil {
					w.fail(err)
					return
				}
				w.compose(data, "")
			}, w.ed.FocusInterface)
			if err != nil {
				w.ed.FocusInterface()
				w.fail(err)
			}
		},
	}
}
func (w *Workspace) compose(data []byte, selected string) {
	child, err := vfx.Decode(data)
	if err != nil {
		w.fail(err)
		return
	}
	group := strings.TrimSpace(w.element("importFolder").UI.ToInput().Text())
	if group == "" {
		base := strings.ReplaceAll(child.Name, "/", "-")
		if selected != "" {
			base = "Copy"
		}
		group = base
		for i := 2; slices.Contains(w.production.folders, group); i++ {
			group = fmt.Sprintf("%s %d", base, i)
		}
	}
	i := w.model.Plan().Layers()
	if w.finish(w.model.Compose(&child, selected, group), i) {
		w.production.filter = group
		w.element("importFolder").UI.ToInput().SetTextWithoutEvent("")
		w.revealSelection = true
	}
}
func (w *Workspace) toggleFolder(solo bool) {
	w.endComparison()
	all := true
	for i, l := range w.model.Effect().Layers {
		if inFolder(l.Group, w.production.filter) {
			all = all && ((solo && w.player.soloed(i)) || (!solo && w.player.muted(i)))
		}
	}
	for i, l := range w.model.Effect().Layers {
		if !inFolder(l.Group, w.production.filter) {
			continue
		}
		if solo {
			w.player.filters[i].solo = !all
		} else {
			w.player.filters[i].mute = !all
		}
	}
	w.player.applyVisibility()
	w.refreshPending = true
}
func (w *Workspace) refreshProduction() {
	l := w.inspectedLayer()
	if l == nil {
		return
	}
	p := &w.production
	groups := map[string]bool{"": true}
	for _, track := range w.model.Effect().Layers {
		for path := track.Group; path != "" && !groups[path]; {
			groups[path] = true
			j := strings.LastIndexByte(path, '/')
			if j < 0 {
				break
			}
			path = path[:j]
		}
	}
	if !groups[p.filter] || !inFolder(l.Group, p.filter) {
		p.filter = ""
	}
	sel := w.element("folderFilter").UI.ToSelect()
	if names := slices.Sorted(maps.Keys(groups)); !slices.Equal(names, p.folders) {
		p.folders = names
		sel.ClearOptions()
		for _, name := range names {
			label := name
			if name == "" {
				label = w.Host.Messages.Label("editor.vfx.allTracks", "All tracks")
			}
			sel.AddOption(label, name)
		}
	}
	sel.PickOptionWithoutEvent(slices.Index(p.folders, p.filter))
	w.element("trackGroup").UI.ToInput().SetTextWithoutEvent(l.Group)
	recipe := w.model.Recipe(w.selected)
	if strings.HasPrefix(recipe, "builtin/") {
		recipe = ""
	}
	w.element("localRecipe").UI.ToInput().SetTextWithoutEvent(recipe)
	w.element("pasteTrack").UI.SetDisabled(p.copied == nil)
	label := w.Host.Messages.Label("editor.vfx.lock", "Lock")
	if l.Locked {
		label = w.Host.Messages.Label("editor.vfx.unlock", "Unlock")
	}
	w.element("layerLock").InnerLabel().SetText(label)
}
