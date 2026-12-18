package editor

import (
	"testing"

	"kaijuengine.com/editor/editor_action"
)

func TestStageTexturePreviewActionsAvailableToLiveAutomation(t *testing.T) {
	ed := &Editor{}
	ed.initializeActions()
	live := &liveAdapter{ed: ed}
	defs := map[editor_action.ActionID]editor_action.Definition{}
	for _, def := range ed.actions.Definitions() {
		defs[def.ID] = def
	}
	for _, id := range []editor_action.ActionID{
		ActionStagePreviewTexture,
		ActionStageCloseTexturePreview,
	} {
		if _, ok := ed.actions.Registry().Registered(id); !ok {
			t.Fatalf("unregistered action %s", id)
		}
		def, ok := defs[id]
		if !ok {
			t.Fatalf("missing definition for %s", id)
		}
		if def.UndoPolicy != editor_action.UndoPolicyNone {
			t.Fatalf("expected UndoPolicyNone for %s, got %v", id, def.UndoPolicy)
		}
		if err := live.authorize(id); err != nil {
			t.Fatalf("authorize(%s): %v", id, err)
		}
		if topics := live.ActionHelp(string(id)); len(topics) != 1 || topics[0]["name"] != string(id) {
			t.Fatalf("missing action help for %s: %+v", id, topics)
		}
	}

	res := ed.actionPreviewTexture(editor_action.Context{}, editor_action.Request{
		ID:     ActionStagePreviewTexture,
		Params: &previewTextureActionArgs{ID: "   "},
	})
	if res.OK {
		t.Fatalf("expected failure for empty texture id, got %+v", res)
	}
	res = ed.actionPreviewTexture(editor_action.Context{}, editor_action.Request{
		ID: ActionStagePreviewTexture,
	})
	if res.OK {
		t.Fatalf("expected failure for missing texture id params, got %+v", res)
	}
}
