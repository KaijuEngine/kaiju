// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"fmt"
)

// preparePropertyMigration stages a new GPU record without touching the old
// draw or its ancestors. Commit at a frame boundary while the simulation is
// paused, after detaching the old draw and before registering the new stride.
// The same instance retains its model, lifecycle, pose and parameter handles.
func preparePropertyMigration(draw *PropertyDrawInstance, target *Material) (commit func(), dropped []string, err error) {
	if draw == nil || draw.schema == nil || draw.source == nil || draw.IsDestroyed() {
		return nil, nil, errors.New("cannot migrate an invalid material instance")
	}
	if target == nil || target.Shader == nil || target.Shader.properties == nil {
		return nil, nil, errors.New("replacement material has no instance schema")
	}
	source := target.Shader.properties
	schema := source.current.Load()
	if schema == nil {
		return nil, nil, errors.New("replacement shader has no published instance schema")
	}
	if schema.skinned != (draw.skin != nil) {
		return nil, nil, fmt.Errorf("material %q: changing skinning requires rebinding the mesh skeleton", target.Id)
	}
	record, overrides := draw.remap(schema)
	for i, field := range draw.schema.fields {
		if draw.overridden(i) {
			if _, ok := schema.match(field); !ok {
				dropped = append(dropped, field.ID)
			}
		}
	}
	return func() {
		// Each shader starts its revisions at 1. Ensure gameplay components
		// rebind even if the old and new shaders have identical revisions.
		draw.revisionBase = draw.PropertyRevision()
		draw.source, draw.schema = source, schema
		draw.record, draw.overrides = record, overrides
		draw.version++
		if draw.parent != nil {
			draw.inherit(true)
		}
		draw.MarkDataChanged()
	}, dropped, nil
}
