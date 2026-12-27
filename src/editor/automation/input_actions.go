package automation

import (
	"context"
	"encoding/json"
	"errors"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/platform/hid"
)

func inputActions(b *batch, name string, args Args) (any, error) {
	switch name {
	case "input.controls":
		return Args{"gestures": hid.GestureControls(), "keys": hid.KeyboardNames(), "buttons": hid.ButtonNames(), "axes": hid.AxisNames(), "devices": hid.GamepadMaxDevices}, nil
	case "input.current":
		if b.doc.Files == nil {
			return nil, errors.New("input actions require an open project")
		}
		config, revision, err := pfs.ReadInputActions(b.doc.Files)
		if err != nil {
			return nil, err
		}
		return Args{"actions": config, "revision": revision, "path": pfs.InputActionsPath}, nil
	}

	// Lua represents an empty table as an object. An explicit {} clears
	// the list, whereas omitting actions must never clear the file.
	raw := args["actions"]
	if obj, ok := raw.(map[string]any); ok && len(obj) == 0 {
		raw = []any{}
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	config, err := hid.ParseActionConfig(data)
	if name == "input.validate" {
		if err != nil {
			return Args{"valid": false, "error": err.Error()}, nil
		}
		return Args{"valid": true}, nil
	}
	if err != nil {
		return nil, err
	}
	if err := b.independent(); err != nil {
		return nil, err
	}
	revision, _ := args["revision"].(string)
	if revision == "" {
		return nil, errors.New("provide the revision from input.current")
	}
	b.write = func(ctx context.Context, d *Document) (Args, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if d.Files == nil {
			return nil, errors.New("input actions require an open project")
		}
		next, err := pfs.SaveInputActions(d.Files, config, revision)
		if err != nil {
			return nil, err
		}
		return Args{"path": pfs.InputActionsPath, "revision": next, "count": len(config)}, nil
	}
	return true, nil
}
