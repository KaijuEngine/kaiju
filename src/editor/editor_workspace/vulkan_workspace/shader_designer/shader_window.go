/******************************************************************************/
/* shader_window.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package shader_designer

import (
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"time"

	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace/shader_output"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/shaderbuild"
)

func collectFileOptions(pfs *project_file_system.FileSystem) map[string][]ui.SelectOption {
	vert := []ui.SelectOption{}
	frag := []ui.SelectOption{}
	geom := []ui.SelectOption{}
	tesc := []ui.SelectOption{}
	tese := []ui.SelectOption{}
	comp := []ui.SelectOption{}
	if dir, err := pfs.ReadDir(project_file_system.SrcShaderFolder); err == nil {
		for i := range dir {
			f := dir[i]
			if f.IsDir() {
				continue
			}
			op := ui.SelectOption{
				Name:  f.Name(),
				Value: filepath.ToSlash(filepath.Join(project_file_system.SrcShaderFolder, f.Name())),
			}
			switch filepath.Ext(f.Name()) {
			case ".vert":
				vert = append(vert, op)
			case ".frag":
				frag = append(frag, op)
			case ".geom":
				geom = append(geom, op)
			case ".tesc":
				tesc = append(tesc, op)
			case ".tese":
				tese = append(tese, op)
			case ".comp":
				comp = append(comp, op)
			}
		}
	}
	sort.Slice(vert, func(i, j int) bool { return vert[i].Name < vert[j].Name })
	sort.Slice(frag, func(i, j int) bool { return frag[i].Name < frag[j].Name })
	sort.Slice(geom, func(i, j int) bool { return geom[i].Name < geom[j].Name })
	sort.Slice(tesc, func(i, j int) bool { return tesc[i].Name < tesc[j].Name })
	sort.Slice(tese, func(i, j int) bool { return tese[i].Name < tese[j].Name })
	sort.Slice(comp, func(i, j int) bool { return comp[i].Name < comp[j].Name })
	return map[string][]ui.SelectOption{
		"Vertex":                 vert,
		"Fragment":               frag,
		"Geometry":               geom,
		"TessellationControl":    tesc,
		"TessellationEvaluation": tese,
		"Compute":                comp,
	}
}

func (win *ShaderDesigner) reloadShaderDoc() {
	win.liveShader = nil
	win.refreshShaderDoc()
}

// Refreshing the compiled interface must not cancel a live editing session.
func (win *ShaderDesigner) refreshShaderDoc() {
	defer tracing.NewRegion("ShaderDesigner.refreshShaderDoc").End()
	sy := float32(0)
	if win.shaderDoc != nil {
		content := win.shaderDoc.GetElementsByClass("topFields")[0]
		sy = content.UIPanel.ScrollY()
		win.shaderDoc.Destroy()
	}
	// Input events can still be queued when a save rebuilds or closes the
	// document. Never apply those edits to the next shader.
	var doc *document.Document
	current := func(handle func(*document.Element)) func(*document.Element) {
		return func(e *document.Element) {
			if doc != nil && win.shaderDoc == doc && win.state == StateShader {
				handle(e)
			}
		}
	}
	doc, _ = markup.DocumentFromHTMLAsset(win.uiMan, dataInputHTML,
		win.shaderForm(), map[string]func(*document.Element){
			"showTooltip":     current(showShaderTooltip),
			"valueChanged":    current(win.shaderValueChanged),
			"propertyChanged": current(win.propertyChanged),
			"saveData":        current(win.shaderSave),
			"clickLiveShader": current(win.clickLiveShader),
		})
	win.shaderDoc = doc
	if sy != 0 {
		win.uiMan.Host.RunAfterFrames(2, func() {
			if win.shaderDoc == doc {
				doc.GetElementsByClass("topFields")[0].UIPanel.SetScrollY(sy)
			}
		})
	}
}

func showShaderTooltip(e *document.Element) {
	defer tracing.NewRegion("shader_designer.showShaderTooltip").End()
	id := e.Attribute("data-tooltip")
	tip, ok := shaderTooltips[id]
	if !ok {
		return
	}
	tipElm := e.Root().FindElementById("toolTip")
	if tipElm == nil || len(tipElm.Children) == 0 {
		return
	}
	lbl := tipElm.Children[0].UI
	if !lbl.IsType(ui.ElementTypeLabel) {
		return
	}
	lbl.ToLabel().SetText(tip)
}

func (win *ShaderDesigner) shaderValueChanged(e *document.Element) {
	defer tracing.NewRegion("ShaderDesigner.shaderValueChanged").End()
	common_workspace.SetObjectValueFromUI(&win.shader, e)
	win.markShaderDirty()
}

func (win *ShaderDesigner) propertyChanged(_ *document.Element) {
	// Changes can arrive after Save has already read these exact controls.
	draft := win.shader.ShaderData
	if err := win.readShaderProperties(&draft); err == nil &&
		reflect.DeepEqual(draft.Properties, win.shader.Properties) &&
		slices.Equal(draft.SamplerLabels, textureLabels(&win.shader.ShaderData)) {
		return
	}
	win.markShaderDirty()
}

func (win *ShaderDesigner) markShaderDirty() {
	win.shaderStatus("Unsaved changes")
	if win.liveShader != nil {
		win.liveShader.dirty = true
	}
}

func (win *ShaderDesigner) shaderStatus(message string) {
	if status, ok := win.shaderDoc.GetElementById("shaderStatus"); ok {
		status.InnerLabel().SetText(message)
	}
}

func (win *ShaderDesigner) shaderSave(_ *document.Element) {
	defer tracing.NewRegion("ShaderDesigner.shaderSave").End()
	before := win.shader.LayoutGroups
	propertyCount := len(win.shader.Properties)
	if err := win.buildShader(); err != nil {
		slog.Error("failed to save shader", "error", err)
		win.shaderStatus("Save failed. " + err.Error())
		return
	}
	slog.Info("shader successfully saved")
	// Keep focus and the cursor while live-saving property edits.
	if propertyCount != len(win.shader.Properties) || !reflect.DeepEqual(before, win.shader.LayoutGroups) {
		win.refreshShaderDoc()
	}
	win.shaderStatus("Shader saved")
}

func (win *ShaderDesigner) buildShader() error {
	next := win.shader
	if win.shaderDoc != nil {
		if err := win.readShaderProperties(&next.ShaderData); err != nil {
			return err
		}
	}
	next.Vertex = filepath.ToSlash(next.Vertex)
	next.Fragment = filepath.ToSlash(next.Fragment)
	next.Geometry = filepath.ToSlash(next.Geometry)
	next.TessellationControl = filepath.ToSlash(next.TessellationControl)
	next.TessellationEvaluation = filepath.ToSlash(next.TessellationEvaluation)
	next.Compute = filepath.ToSlash(next.Compute)
	data, binaries, err := shaderbuild.Build(next.ShaderData, win.ed.ProjectFileSystem().FullPath)
	if err != nil {
		return err
	}
	next.ShaderData = data
	next.SamplerLabels = textureLabels(&next.ShaderData)
	if err = shader_output.ValidateReload(win.host.ShaderCache(), data); err != nil {
		return err
	}
	err = shader_output.Publish(win.ed, func(b *shader_output.Bundle) error {
		var err error
		next.id, err = b.Shader(next.id, "", &next.ShaderData, binaries)
		return err
	})
	if err != nil {
		return err
	}
	win.shader = next
	win.host.ShaderCache().ReloadShader(next.Compile())
	return nil
}

type shaderWatch struct {
	files map[string]time.Time
	dirty bool
}

func (win *ShaderDesigner) clickLiveShader(elm *document.Element) {
	defer tracing.NewRegion("ShaderDesigner.clickLiveShader").End()
	if win.liveShader != nil {
		elm.InnerLabel().SetText("Start live")
		win.liveShader = nil
		return
	}
	elm.InnerLabel().SetText("Stop live")
	watch := &shaderWatch{}
	win.liveShader = watch
	watch.refresh(win.shader.ShaderData, win.ed.ProjectFileSystem().FullPath)
	// Poll and publish on the host thread. A pending callback cannot revive
	// an earlier session after a stop, restart or change of document.
	var poll func()
	poll = func() {
		if win.liveShader != watch {
			return
		}
		if watch.changed() {
			win.shaderSave(nil)
			watch.refresh(win.shader.ShaderData, win.ed.ProjectFileSystem().FullPath)
		}
		win.host.RunAfterTime(time.Second, poll)
	}
	win.host.RunAfterTime(time.Second, poll)
}

func shaderFileTime(path string) time.Time {
	if info, err := os.Stat(path); err == nil {
		return info.ModTime()
	}
	return time.Time{}
}

func (watch *shaderWatch) changed() bool {
	if watch.dirty {
		return true
	}
	for path, mod := range watch.files {
		if !shaderFileTime(path).Equal(mod) {
			return true
		}
	}
	return false
}

func (watch *shaderWatch) refresh(data rendering.ShaderData, resolve func(string) string) {
	files := make(map[string]time.Time)
	for _, stage := range shaderbuild.Stages(&data) {
		if stage.Path == "" {
			continue
		}
		path := resolve(stage.Path)
		files[path] = shaderFileTime(path)
		deps, err := shaderbuild.Dependencies(path, stage.Flags, data.EnableDebug)
		if err != nil {
			// A broken include can prevent dependency discovery. Keep
			// watching the old files and notice newly created includes.
			dir := filepath.Dir(path)
			files[dir] = shaderFileTime(dir)
			for old := range watch.files {
				files[old] = shaderFileTime(old)
			}
		}
		for _, dep := range deps {
			files[dep] = shaderFileTime(dep)
		}
	}
	watch.files = files
	watch.dirty = false
}
