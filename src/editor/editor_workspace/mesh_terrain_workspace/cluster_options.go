package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"strconv"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

type clusterOptions struct {
	enabled bool
	edge    matrix.Float
	minimum int
}

func (o *clusterOptions) set(key string, raw any) error {
	switch key {
	case "previewSimplify":
		enabled, ok := raw.(bool)
		if !ok {
			return errors.New("previewSimplify must be a boolean")
		}
		o.enabled = enabled
	case "previewEdgeLength":
		var edge matrix.Float
		if err := viewNumbers(key, raw, &edge); err != nil || edge <= 0 {
			return errors.New("preview edge length must be a positive number")
		}
		o.edge = edge
	case "previewMinVertices":
		var minimum matrix.Float
		if err := viewNumbers(key, raw, &minimum); err != nil || minimum < 0 || minimum > mt.MaxVertices || matrix.Float(int(minimum)) != minimum {
			return fmt.Errorf("preview minimum must be an integer in 0..%d", mt.MaxVertices)
		}
		o.minimum = int(minimum)
	}
	return nil
}

func (w *Workspace) showClusterOptions() {
	o := w.view.cook.options
	w.highlight("previewSimplify", o.enabled)
	w.show("clusterSettings", o.enabled, "group")
	w.el("previewEdgeLength").UI.ToInput().SetTextWithoutEvent(fmt.Sprint(o.edge))
	w.el("previewMinVertices").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(o.minimum))
}

func (w *Workspace) setClusterOptions(options clusterOptions) {
	if options == w.view.cook.options {
		return
	}
	if w.view.view != nil && w.view.mode == clusters {
		w.view.retireClusters()
	}
	w.view.cook.options = options
	w.showClusterOptions()
}

func (w *Workspace) clusterOption(key string) {
	options := w.view.cook.options
	var raw any = !options.enabled
	if key != "previewSimplify" {
		n, err := strconv.ParseFloat(w.el(key).UI.ToInput().Text(), 64)
		if err != nil {
			w.showClusterOptions()
			w.status(w.messages().Label("editor.terrain.enterANumberForThePreviewSetting", "Enter a number for the preview setting."))
			return
		}
		raw = n
	}
	if err := options.set(key, raw); err != nil {
		w.showClusterOptions()
		w.status(w.terrainDiagnostic(err))
		return
	}
	w.setClusterOptions(options)
	if w.view.mode == clusters {
		w.view.refresh()
	} else {
		w.status(w.messages().Label("editor.terrain.switchToClustersToViewThesePreview", "Switch to Clusters to view these preview settings."))
	}
}
