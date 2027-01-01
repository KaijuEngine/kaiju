/******************************************************************************/
/* content_selector_overlay.go                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_selector

import (
	"log/slog"
	"path"
	"slices"
	"strings"

	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_database/content_previews"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type ContentSelector struct {
	doc          *document.Document
	uiMan        ui.Manager
	keyKb        hid.KeyCallbackId
	onSelect     func(id string)
	onClose      func()
	list         *document.Element
	stopPreviews func()
}

type contentSelectorData struct {
	Title       string
	Placeholder string
	Empty       string
	WideTiles   bool
	Options     []contentSelectorEntry
}

func (data contentSelectorData) ShortList() bool {
	columns := 8
	if data.WideTiles {
		columns = 5
	}
	return len(data.Options) > 0 && len(data.Options) <= columns
}

type contentSelectorEntry struct {
	Id      string
	Name    string
	Folder  string
	Texture string
	Icon    string
	Preview bool
}

func selectorOptions(ed editor_workspace.WorkspaceEditorInterface, typeName string) (contentSelectorData, []string) {
	var m *localization.Messages
	if host := ed.Host(); host != nil {
		m = host.Messages
	}
	icon := common_workspace.TypeIcon(typeName)
	all := ed.Cache().ListByType(typeName)
	var previews []string
	data := contentSelectorData{
		Title: m.Label("editor.dialog.selectContent", "Select content"), Placeholder: m.Label("editor.dialog.searchAssets", "Search assets..."), Empty: m.Label("editor.noMatch", "No matching assets"),
		Options: make([]contentSelectorEntry, 0, len(all)+2),
	}
	terrain := typeName == (content_database.Terrain{}).TypeName()
	for i := range all {
		if all[i].ImportError() != nil || terrain && all[i].Missing {
			continue
		}
		if typeName == (content_database.Mesh{}).TypeName() && len(contentSelectorMeshSubmeshes(all[i].Config.Mesh)) > 1 {
			for _, submesh := range contentSelectorMeshSubmeshes(all[i].Config.Mesh) {
				data.Options = append(data.Options, contentSelectorEntry{
					Id:   kaiju_mesh.MeshRefString(all[i].Id(), submesh.Key),
					Name: all[i].Config.Name + " / " + contentSelectorMeshName(submesh.Name, submesh.Key),
					Icon: icon,
				})
			}
		} else {
			entry := contentSelectorEntry{
				Id:   all[i].Id(),
				Name: all[i].Config.Name,
			}
			if terrain {
				entry.Folder = path.Dir(all[i].Path)
			}
			if all[i].IsTexture() {
				entry.Texture = entry.Id
			} else {
				entry.Icon = icon
				if content_previews.HasSourcePreview(all[i]) {
					entry.Preview = true
					previews = append(previews, entry.Id)
				}
			}
			data.Options = append(data.Options, entry)
		}
	}
	if terrain {
		data.Title, data.Placeholder, data.Empty = m.Label("editor.dialog.openTerrain", "Open Terrain"), m.Label("editor.dialog.searchTerrains", "Search terrains..."), m.Label("editor.dialog.noTerrains", "No matching terrains")
		data.WideTiles = true
		if len(data.Options) == 0 {
			data.Empty = m.Label("editor.dialog.unsavedTerrains", "No saved terrains in this project")
		}
		slices.SortFunc(data.Options, func(a, b contentSelectorEntry) int {
			if a.Name == b.Name {
				return strings.Compare(a.Folder, b.Folder)
			}
			return strings.Compare(a.Name, b.Name)
		})
		return data, previews
	}
	if typeName == (content_database.Texture{}).TypeName() {
		data.Options = append(data.Options, contentSelectorEntry{
			Id:      assets.TextureSquare,
			Name:    assets.TextureSquare,
			Texture: assets.TextureSquare,
		})
	}
	if typeName == (content_database.Mesh{}).TypeName() {
		primitives := []struct {
			mesh rendering.PrimitiveMesh
			name string
		}{
			{rendering.PrimitiveMeshTexturableCube, m.Label("editor.dialog.cube", "Cube")},
			{rendering.PrimitiveMeshSphere, m.Label("editor.sphere", "Sphere")},
			{rendering.PrimitiveMeshPlane, m.Label("editor.plane", "Plane")},
			{rendering.PrimitiveMeshCapsule, m.Label("editor.capsule", "Capsule")},
			{rendering.PrimitiveMeshCylinder, m.Label("editor.cylinder", "Cylinder")},
			{rendering.PrimitiveMeshCone, m.Label("editor.cone", "Cone")},
			{rendering.PrimitiveMeshArrow, m.Label("editor.arrow", "Arrow")},
		}
		for _, p := range primitives {
			data.Options = append(data.Options, contentSelectorEntry{
				Id:   string(p.mesh),
				Name: p.name,
				Icon: icon,
			})
		}
	}
	data.Options = append(data.Options, contentSelectorEntry{
		Name: m.Label("editor.none", "None"),
		Icon: "\ue14c",
	})
	return data, previews
}

// Show passes the selected content ID to onSelect.
func Show(ed editor_workspace.WorkspaceEditorInterface, typeName string, onSelect func(id string), onClose func()) (*ContentSelector, error) {
	defer tracing.NewRegion("content_selector.Show").End()
	data, previews := selectorOptions(ed, typeName)
	o := &ContentSelector{onSelect: onSelect, onClose: onClose}
	host := ed.Host()
	o.uiMan.Init(host)
	var err error
	o.doc, err = markup.DocumentFromHTMLAsset(&o.uiMan, "editor/ui/overlay/content_selector_overlay.go.html",
		data, map[string]func(*document.Element){
			"search":        o.search,
			"close":         func(*document.Element) { o.Close() },
			"selectContent": o.selectContent,
		})
	if err != nil {
		o.uiMan.Shutdown()
		return o, err
	}
	o.keyKb = host.Window.Keyboard.AddKeyCallback(func(keyId int, keyState hid.KeyState) {
		if keyId == hid.KeyboardKeyEscape {
			o.Close()
		}
	})
	o.list, _ = o.doc.GetElementById("list")
	if len(previews) > 0 {
		o.watchPreviews(ed, previews, typeName == (content_database.Stage{}).TypeName() || typeName == (content_database.Terrain{}).TypeName())
	}
	return o, err
}

func (o *ContentSelector) watchPreviews(ed editor_workspace.WorkspaceEditorInterface, ids []string, refresh bool) {
	previews := ed.ContentPreviewer()
	if previews == nil {
		return
	}
	show := func(id string) bool {
		art, ok := o.doc.GetElementById("preview-" + id)
		if !ok {
			return false
		}
		tex, err := previews.LoadPreviewImage(id)
		if err != nil {
			if art.HasClass("ready") {
				o.doc.SetElementClasses(art, "art")
			}
			return false
		}
		art.Children[0].UIPanel.SetBackground(tex)
		o.doc.SetElementClasses(art, "art", "ready")
		return true
	}
	generated := &ed.Events().OnContentPreviewGenerated
	token := generated.Add(func(id string) { show(id) })
	o.stopPreviews = func() { generated.Remove(token) }
	var pending []string
	for _, id := range ids {
		if !show(id) || refresh {
			pending = append(pending, id)
		}
	}
	if len(pending) > 0 {
		previews.GeneratePreviews(pending)
	}
}

func contentSelectorMeshSubmeshes(cfg *content_database.MeshConfig) []content_database.MeshSubmeshConfig {
	if cfg == nil || len(cfg.Submeshes) <= 1 {
		return nil
	}
	out := make([]content_database.MeshSubmeshConfig, 0, len(cfg.Submeshes))
	for i := range cfg.Submeshes {
		if !cfg.Submeshes[i].Missing {
			out = append(out, cfg.Submeshes[i])
		}
	}
	if len(out) <= 1 {
		return nil
	}
	return out
}

func contentSelectorMeshName(name, key string) string {
	if strings.TrimSpace(name) != "" {
		parts := strings.Split(name, "/")
		return parts[len(parts)-1]
	}
	if strings.TrimSpace(key) != "" {
		return key
	}
	return "Mesh"
}

func (o *ContentSelector) Close() {
	defer tracing.NewRegion("ContentSelector.Close").End()
	if o.doc == nil {
		return
	}
	o.closeInternal()
	if o.onClose == nil {
		slog.Warn("onClose was not set on the ContentSelector")
		return
	}
	o.onClose()
}

func (o *ContentSelector) closeInternal() {
	if o.stopPreviews != nil {
		o.stopPreviews()
		o.stopPreviews = nil
	}
	o.uiMan.Host.Window.CursorStandard()
	o.doc.Destroy()
	o.doc = nil
	o.uiMan.Host.Window.Keyboard.RemoveKeyCallback(o.keyKb)
	o.uiMan.Host.RunNextFrame(o.uiMan.Shutdown)
}

func (o *ContentSelector) search(e *document.Element) {
	defer tracing.NewRegion("ContentSelector.search").End()
	q := strings.ToLower(strings.TrimSpace(e.UI.ToInput().Text()))
	found := false
	for _, c := range o.list.Children {
		match := strings.Contains(strings.ToLower(c.Attribute("title")), q) || strings.Contains(strings.ToLower(c.Attribute("data-folder")), q)
		c.UI.SetVisibility(match)
		found = found || match
	}
	empty, _ := o.doc.GetElementById("empty")
	if empty.HasClass("hidden") != found {
		if found {
			o.doc.SetElementClasses(empty, "pickerMessage", "hidden")
		} else {
			o.doc.SetElementClasses(empty, "pickerMessage")
		}
	}
	o.list.UI.ToPanel().SetScrollY(0)
}

func (o *ContentSelector) selectContent(e *document.Element) {
	defer tracing.NewRegion("ContentSelector.selectContent").End()
	if o.doc == nil {
		return
	}
	id := e.Attribute("data-id")
	o.closeInternal()
	o.onSelect(id)
}
