// Copyright (c) 2026 Brent Farris. MIT License.
package automation

import (
	"context"
	"errors"
	"fmt"

	"kaijuengine.com/automation/mcp"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/matrix"
)

// Decode numeric inputs explicitly. JSON null otherwise silently becomes 0
// when decoded into a float, which could hide a missing gameplay value.
func responseStates(d materialDraft, a Args) ([]ms.ResponseSample, error) {
	if err := materialRevision(a, d); err != nil {
		return nil, err
	}
	items, ok := a["states"].([]any)
	if !ok || len(items) < 1 || len(items) > 8 {
		return nil, errors.New("provide 1..8 named gameplay states")
	}
	states := make([]ms.ResponseState, len(items))
	for i, item := range items {
		var state struct {
			Name   string
			Inputs Args
		}
		if err := materialDecode(item, &state); err != nil {
			return nil, fmt.Errorf("state %d: %w", i+1, err)
		}
		inputs := make(map[string]matrix.Float, len(state.Inputs))
		for id, value := range state.Inputs {
			var v matrix.Float
			if err := readNumber(value, &v); err != nil {
				return nil, fmt.Errorf("state %d: expected numeric input for %q", i+1, id)
			}
			inputs[id] = v
		}
		states[i] = ms.ResponseState{Name: state.Name, Inputs: inputs}
	}
	return ms.SampleResponseStates(d.State, states)
}

func materialResponseStates(b *batch, name string, a Args) (any, error) {
	if err := materialOptions(name, a, "states", "id", "path", "variation"); err != nil {
		return nil, err
	}
	d, err := b.resolveMaterial(a)
	if err != nil {
		return nil, err
	}
	samples, err := responseStates(d, a)
	if err != nil {
		return nil, err
	}
	return Args{"revision": ms.Revision(d.State), "states": samples}, nil
}

// A sheet freezes the material source once and renders isolated Vulkan
// frames. Never scrub the live playhead or replace the session's preview.
func (w *workspace) captureResponseStates(ctx context.Context, a Args) (mcp.Result, error) {
	var empty mcp.Result
	if err := materialOptions("studio response", a, "target", "states", "id", "path", "variation", "mesh", "columns", "width", "height", "eye", "lookAt", "rig", "exposure", "time", "pose", "shadows", "ground", "settle"); err != nil {
		return empty, err
	}
	doc, err := w.a.Snapshot(ctx)
	if err != nil {
		return empty, err
	}
	b := batch{workspace: w, doc: doc, ctx: ctx}
	var d materialDraft
	var studio materialSession
	if a["path"] != nil || a["id"] != nil || a["variation"] != nil {
		d, err = b.resolveMaterial(a)
	} else {
		var meta Args
		d, meta, err = b.currentMaterial()
		if err == nil {
			studio.mesh, _ = meta["mesh"].(string)
			studio.study, err = studioSettingsFor(meta, studioSettings{})
		}
	}
	if err != nil {
		return empty, err
	}
	samples, err := responseStates(d, a)
	if err != nil {
		return empty, err
	}
	source := studioFrameSource{doc: doc, studio: studio, state: d.State, revision: ms.Revision(d.State)}
	return renderStudioSheet(ctx, a, len(samples), func(i int, opts Args) (mcp.Result, error) {
		r, err := source.render(ctx, opts, samples[i].Inputs)
		if err != nil {
			return empty, fmt.Errorf("state %q: %w", samples[i].Name, err)
		}
		r.Data.(Args)["state"] = samples[i]
		return r, nil
	})
}
