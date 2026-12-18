package editor

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_action"
)

func TestLiveHelpUsesActionRegistry(t *testing.T) {
	ed := &Editor{}
	ed.initializeActions()
	s := ed.automationSession()
	for _, def := range ed.Actions().Definitions() {
		p, ok := actionAccess(def.ID)
		var found bool
		for _, op := range s.Help("actions.run." + string(def.ID)) {
			if op.Name != "actions.run" {
				continue
			}
			for _, topic := range op.Topics {
				if topic["name"] != string(def.ID) {
					continue
				}
				found = true
				if topic["requiredWorkspace"] != def.RequiredWorkspace || !reflect.DeepEqual(topic["parameters"], def.Parameters) {
					t.Errorf("%s metadata differs from editor registry", def.ID)
				}
				if topic["async"] != p.Build || topic["undoable"] != (def.UndoPolicy != editor_action.UndoPolicyNone) {
					t.Errorf("%s incorrect execution policy", def.ID)
				}
				grants := topic["requires"].([]string)
				if slices.Contains(grants, "launch") != p.Launch || slices.Contains(grants, "build") != p.Build || slices.Contains(grants, "save") != p.Save {
					t.Errorf("%s grants %v", def.ID, grants)
				}
			}
		}
		if found != ok {
			t.Errorf("%s differs from action allowlist", def.ID)
		}
	}
	if _, ok := actionAccess("lua.runScript"); ok {
		t.Fatal("unexpected script permission")
	}
	live := &liveAdapter{ed: ed, permissions: automation.Permissions{Save: true, Build: true, Launch: true}}
	for _, q := range []string{"stage.spawnSound", "stage.spawnMusic", "stage.previewAudio", "editor.runPlaytest"} {
		if topics := live.ActionHelp(strings.ToLower(q)); len(topics) != 1 || topics[0]["name"] != q {
			t.Errorf("missing %s", q)
		}
	}
	cfg := &ed.settings.MCP
	for _, id := range []editor_action.ActionID{ActionEditorOpenRelatedAsset, ActionEditorReturnFromAsset} {
		if topics := live.ActionHelp(string(id)); len(topics) != 1 || !slices.Contains(topics[0]["requires"].([]string), "save") {
			t.Errorf("missing workspace navigation grant in help for %s", id)
		}
		if err := live.authorize(id); err == nil || !strings.Contains(err.Error(), "save") {
			t.Errorf("navigation without save permission for %s: %v", id, err)
		}
		cfg.AllowSave = true
		if err := live.authorize(id); err != nil {
			t.Error(err)
		}
		cfg.AllowSave = false
	}
	for _, grant := range []string{"launch", "build", "save"} {
		if err := live.authorize(ActionEditorRunPlaytest); err == nil || !strings.Contains(err.Error(), grant) {
			t.Fatalf("expected %s permission, got %v", grant, err)
		}
		switch grant {
		case "launch":
			cfg.AllowLaunch = true
		case "build":
			cfg.AllowBuild = true
		case "save":
			cfg.AllowSave = true
		}
	}
	if err := live.authorize(ActionEditorRunPlaytest); err != nil {
		t.Fatal(err)
	}
	cfg.AllowLaunch = false
	if p := live.effectivePermissions(); p.Launch || !p.Build || !p.Save {
		t.Fatalf("stale permissions after revocation: %+v", p)
	}
}
