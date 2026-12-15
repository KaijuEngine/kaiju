package authoring

import (
	"errors"

	ms "kaijuengine.com/editor/authoring/materialstudio"
)

// OpenStudio resolves identifiers through the project index, never as arbitrary
// filesystem paths. Only editable source crosses the automation boundary.
func (d *Document) OpenStudio(key string) (ms.State, string, string, error) {
	data, id, file, err := d.StudioSource(key)
	if err != nil {
		return ms.State{}, "", "", err
	}
	state, err := ms.ReadSource(data)
	return state, id, file, err
}

// StudioSource lets apply validate both source and runtime against one read.
func (d *Document) StudioSource(key string) ([]byte, string, string, error) {
	cc, err := d.asset(key, "Material")
	if err != nil {
		return nil, "", "", err
	}
	if cc.Virtual || cc.Product != "" {
		return nil, "", "", errors.New("Studio requires a project material")
	}
	if err := d.CheckStudioPath(cc.Path); err != nil {
		return nil, "", "", err
	}
	data, err := d.Files.ReadFile(cc.Path)
	return data, cc.Id(), cc.Path, err
}
