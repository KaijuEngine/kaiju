/******************************************************************************/
/* material_window.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package shader_designer

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"weak"

	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/rendering"
)

func collectSpecificFileOptions(pfs *project_file_system.FileSystem, cache *content_database.Cache, cat content_database.ContentCategory) []ui.SelectOption {
	found := cache.ListByType(cat.TypeName())
	options := make([]ui.SelectOption, 0, len(found))
	for i := range found {
		options = append(options, ui.SelectOption{
			Name:  found[i].Config.Name,
			Value: found[i].Id(),
		})
	}
	stock := project_file_system.StockFolder
	dir, err := pfs.ReadDir(stock)
	if err != nil {
		return options
	}
	for i := range dir {
		if dir[i].IsDir() {
			continue
		}
		if slices.Contains(cat.ExtNames(), filepath.Ext(dir[i].Name())) {
			options = append(options, ui.SelectOption{
				Name:  dir[i].Name(),
				Value: dir[i].Name(),
			})
		}
	}
	return options
}

func collectShaderOptions(pfs *project_file_system.FileSystem, cache *content_database.Cache) []ui.SelectOption {
	return collectSpecificFileOptions(pfs, cache, content_database.Shader{})
}

func collectRenderPassOptions(pfs *project_file_system.FileSystem, cache *content_database.Cache) []ui.SelectOption {
	return collectSpecificFileOptions(pfs, cache, content_database.RenderPass{})
}

func collectShaderPipelinesOptions(pfs *project_file_system.FileSystem, cache *content_database.Cache) []ui.SelectOption {
	return collectSpecificFileOptions(pfs, cache, content_database.ShaderPipeline{})
}

func (win *ShaderDesigner) materialPullTextureLabels() {
	if win.material.Shader == "" {
		return
	}
	s, err := win.host.AssetDatabase().Read(win.material.Shader)
	if err != nil {
		return
	}
	var sh rendering.ShaderData
	err = json.Unmarshal(s, &sh)
	if err != nil {
		return
	}
	for i := range min(len(win.material.Textures), len(sh.SamplerLabels)) {
		win.material.Textures[i].Label = sh.SamplerLabels[i]
	}
}

func (win *ShaderDesigner) reloadMaterialDoc() {
	sy := float32(0)
	if win.materialDoc != nil {
		content := win.materialDoc.GetElementsByClass("topFields")[0]
		sy = content.UIPanel.ScrollY()
		win.materialDoc.Destroy()
	}
	pfs := win.ed.ProjectFileSystem()
	cache := win.ed.Cache()
	listings := map[string][]ui.SelectOption{}
	listings["Shader"] = collectShaderOptions(pfs, cache)
	listings["RenderPass"] = collectRenderPassOptions(pfs, cache)
	listings["ShaderPipeline"] = collectShaderPipelinesOptions(pfs, cache)
	win.materialPullTextureLabels()
	data := common_workspace.ReflectUIStructure(win.ed.Cache(),
		&win.material.MaterialData, "", listings)
	data.Name = "Material Editor"
	data.GroupName = win.material.name
	win.materialDoc, _ = markup.DocumentFromHTMLAsset(win.uiMan, dataInputHTML,
		data, map[string]func(*document.Element){
			"showTooltip":          showMaterialTooltip,
			"nameChanged":          win.materialNameChanged,
			"valueChanged":         win.materialValueChanged,
			"addToSlice":           win.materialAddToSlice,
			"removeFromSlice":      win.materialRemoveFromSlice,
			"clickSelectContentId": win.clickSelectContentId,
			"saveData":             win.materialSave,
		})
	input, _ := win.materialDoc.GetElementById("nameInput")
	win.nameInputField = weak.Make(input)
	if sy != 0 {
		content := win.materialDoc.GetElementsByClass("topFields")[0]
		win.uiMan.Host.RunAfterFrames(2, func() {
			content.UIPanel.SetScrollY(sy)
		})
	}
}

func showMaterialTooltip(e *document.Element) { showTooltip(materialTooltips, e) }

func (win *ShaderDesigner) syncMaterialNameFromInput() {
	input := win.nameInputField.Value()
	if input != nil && input.UI != nil {
		win.material.name = input.UI.ToInput().Text()
	}
}

func (win *ShaderDesigner) materialNameChanged(e *document.Element) {
	win.material.name = e.UI.ToInput().Text()
}

func (win *ShaderDesigner) materialAddToSlice(e *document.Element) {
	// Adding a row rebuilds the material document. Capture the name first so
	// the new document is populated with the text the user has entered.
	win.syncMaterialNameFromInput()
	common_workspace.ReflectAddToSlice(&win.material, e)
	win.reloadMaterialDoc()
}

func (win *ShaderDesigner) clickSelectContentId(e *document.Element) {
	cache := win.ed.Cache()
	win.ed.BlurInterface()
	content_selector.Show(win.host, e.Attribute("data-type"), cache,
		func(id string) {
			e.SetAttribute("value", id)
			cc, err := cache.Read(id)
			if err != nil || cc.Config.Name == "" {
				e.InnerLabel().SetText(id)
			} else {
				e.InnerLabel().SetText(cc.Config.Name)
			}
			win.materialValueChanged(e)
			win.ed.FocusInterface()
		}, win.ed.FocusInterface)

}

func (win *ShaderDesigner) materialRemoveFromSlice(e *document.Element) {
	// Removing a row rebuilds the material document just like adding one does.
	win.syncMaterialNameFromInput()
	common_workspace.ReflectRemoveFromSlice(&win.material, e)
	win.reloadMaterialDoc()
}

func (win *ShaderDesigner) materialValueChanged(e *document.Element) {
	common_workspace.SetObjectValueFromUI(&win.material, e)
}

func loadMaterialData(path string) (rendering.MaterialData, bool) {
	m := rendering.MaterialData{}
	data, err := os.ReadFile(path)
	if err != nil {
		slog.Error("failed to load the material file", "file", path, "error", err)
		return m, false
	}
	if err := json.Unmarshal(data, &m); err != nil {
		slog.Error("failed to unmarshal the material data", "error", err)
		return m, false
	}
	return m, true
}

func (win *ShaderDesigner) materialSave(e *document.Element) {
	if win.material.Program != nil {
		slog.Warn("Compiled materials must be edited from their source in Material Studio or materialc")
		return
	}
	win.syncMaterialNameFromInput()
	win.material.RenderPass = filepath.ToSlash(win.material.RenderPass)
	win.material.Shader = filepath.ToSlash(win.material.Shader)
	win.material.ShaderPipeline = filepath.ToSlash(win.material.ShaderPipeline)
	for i := range win.material.Textures {
		win.material.Textures[i].Texture = filepath.ToSlash(win.material.Textures[i].Texture)
	}
	res, err := json.Marshal(win.material)
	if err != nil {
		slog.Error("failed to marshal the material data", "error", err)
		return
	}
	if win.material.id != "" {
		err = win.ed.Cache().WriteDocument(win.ed.ProjectFileSystem(), win.material.id, res)
		if _, err := win.ed.Cache().Rename(win.material.id, win.material.name, win.ed.ProjectFileSystem()); err == nil {
			win.ed.Events().OnContentRenamed.Execute(win.material.id)
		}
	} else {
		ids := content_database.ImportRaw(win.material.name, res, content_database.Material{}, win.ed.ProjectFileSystem(), win.ed.Cache())
		if len(ids) > 0 {
			win.material.id = ids[0]
			win.ed.Events().OnContentAdded.Execute(ids)
		} else {
			err = errors.New("failed to import the raw material file data to the database")
		}
	}
	if err != nil {
		slog.Error("failed to write the material data to file", "error", err)
		return
	}
	// Replace the cached material so it updates instances in the viewport
	cache := win.host.MaterialCache()
	if _, loaded := cache.FindMaterial(win.material.id); loaded {
		if err := cache.ReplaceMaterial(win.material.id); err != nil {
			slog.Warn("material saved, keeping the previous viewport material", "error", err)
		}
	}
	slog.Info("material successfully saved")
	// TODO:  Show an in-window popup for prompting that things saved
	if len(e.Children) > 0 {
		u := e.Children[0].UI
		if u.IsType(ui.ElementTypeLabel) {
			u.ToLabel().SetText("File saved!")
		}
	}
}
