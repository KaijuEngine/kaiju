/******************************************************************************/
/* content_selector_overlay.go                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_selector

import (
	"log/slog"
	"path"
	"strings"

	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_database/content_previews"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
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
	Texture string
	Icon    string
	Preview bool
}

func selectorOptions(ed editor_workspace.WorkspaceEditorInterface, typeName string) (contentSelectorData, []string, error) {
	icon := common_workspace.TypeIcon(typeName)
	if typeName == "Terrain" {
		// Terrain documents live outside the content cache. Read the directory
		// each time so another author's saves appear without a project reload.
		files, err := terrain.SourcePaths(ed.ProjectFileSystem().Root)
		if err != nil {
			return contentSelectorData{}, nil, err
		}
		data := contentSelectorData{
			Title: "Open Terrain", Placeholder: "Search terrains...", Empty: "No matching terrains",
			WideTiles: true,
			Options:   make([]contentSelectorEntry, 0, len(files)),
		}
		if len(files) == 0 {
			data.Empty = "No saved terrains in this project"
		}
		for _, file := range files {
			data.Options = append(data.Options, contentSelectorEntry{
				Id: file, Name: strings.TrimSuffix(path.Base(file), ".terrain.json"), Icon: icon,
			})
		}
		return data, nil, nil
	}
	all := ed.Cache().ListByType(typeName)
	var previews []string
	data := contentSelectorData{
		Title: "Select content", Placeholder: "Search assets...", Empty: "No matching assets",
		Options: make([]contentSelectorEntry, 0, len(all)+2),
	}
	for i := range all {
		if all[i].ImportError() != nil {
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
			{rendering.PrimitiveMeshTexturableCube, "Cube"},
			{rendering.PrimitiveMeshSphere, "Sphere"},
			{rendering.PrimitiveMeshPlane, "Plane"},
			{rendering.PrimitiveMeshCapsule, "Capsule"},
			{rendering.PrimitiveMeshCylinder, "Cylinder"},
			{rendering.PrimitiveMeshCone, "Cone"},
			{rendering.PrimitiveMeshArrow, "Arrow"},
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
		Name: "None",
		Icon: "\ue14c",
	})
	return data, previews, nil
}

// Show returns a content ID on selection, or a project-relative source path
// for Terrain documents.
func Show(ed editor_workspace.WorkspaceEditorInterface, typeName string, onSelect func(id string), onClose func()) (*ContentSelector, error) {
	defer tracing.NewRegion("content_selector.Show").End()
	data, previews, err := selectorOptions(ed, typeName)
	if err != nil {
		return nil, err
	}
	o := &ContentSelector{onSelect: onSelect, onClose: onClose}
	host := ed.Host()
	o.uiMan.Init(host)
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
		o.watchPreviews(ed, previews, typeName == (content_database.Stage{}).TypeName())
	}
	return o, err
}

func (o *ContentSelector) watchPreviews(ed editor_workspace.WorkspaceEditorInterface, ids []string, stages bool) {
	previews := ed.ContentPreviewer()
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
		if !show(id) || stages {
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
		match := strings.Contains(strings.ToLower(c.Attribute("title")), q)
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
