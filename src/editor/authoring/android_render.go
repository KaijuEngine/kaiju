package authoring

import (
	"encoding/json"
	"errors"
	"strings"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/display"
)

// SetAndroidRender updates the single render scale while preserving unknown
// settings, including newer keys inside the nested Display object.
func (d *Document) SetAndroidRender(a args) (args, error) {
	v, ok := argFloat(a, "percent")
	if !ok || v != float64(int(v)) {
		return nil, errors.New("percent must be an integer")
	}
	next := d.ProjectDisplay
	next.AndroidRenderPercent = int(v)
	if _, err := next.Parse(); err != nil {
		return nil, err
	}
	if d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	raw, err := d.Files.ReadFile(pfs.ProjectConfigFile)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, errors.New("expected project settings object")
	}
	key := func(fields map[string]json.RawMessage, name string) string {
		for k := range fields {
			if strings.EqualFold(k, name) {
				return k
			}
		}
		return name
	}
	group := key(fields, "Display")
	displayFields := make(map[string]json.RawMessage)
	var saved display.Settings
	if raw, exists := fields[group]; exists {
		if err = json.Unmarshal(raw, &saved); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &displayFields); err != nil || displayFields == nil {
			return nil, errors.New("expected Display settings object")
		}
	}
	if saved != d.ProjectDisplay {
		return nil, errors.New("display settings changed or have unsaved edits, reload and retry")
	}
	displayFields[key(displayFields, "AndroidRenderPercent")], err = json.Marshal(next.AndroidRenderPercent)
	if err != nil {
		return nil, err
	}
	fields[group], err = json.Marshal(displayFields)
	if err != nil {
		return nil, err
	}
	if err = d.writeProjectSettings(fields); err != nil {
		return nil, err
	}
	d.ProjectDisplay = next
	return args{"percent": next.AndroidRenderPercent}, nil
}
