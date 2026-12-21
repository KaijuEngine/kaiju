/******************************************************************************/
/* history_stage_workspace_details_change.go                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"reflect"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/platform/profiler/tracing"
)

type detailsDataChangeHistory struct {
	ValueChangeProcedure func(newVal reflect.Value)
	From                 any
	To                   any
}

func (h *detailsDataChangeHistory) Redo() {
	defer tracing.NewRegion("DetailsChangeHistory.Redo").End()
	h.ValueChangeProcedure(reflect.ValueOf(h.To))
}

func (h *detailsDataChangeHistory) Undo() {
	defer tracing.NewRegion("DetailsChangeHistory.Undo").End()
	h.ValueChangeProcedure(reflect.ValueOf(h.From))
}

func (h *detailsDataChangeHistory) Delete() {}
func (h *detailsDataChangeHistory) Exit()   {}

// An undo record can outlive the reflected struct that was edited. Resolve
// the saved field key against today's layout, including any declared rename.
func restoreComponentValue(entry *entity_data_binding.EntityDataEntry, version int, key string, value any) (reflect.Value, error) {
	schema, err := entry.Gen.ComponentSchema()
	if err != nil {
		return reflect.Value{}, err
	}
	field, ok := schema.SavedField(version, key)
	if !ok {
		if _, retained := entry.UnresolvedFields[key]; retained {
			entry.UnresolvedFields[key] = value
			return reflect.Value{}, nil
		}
		return reflect.Value{}, entity_data_binding.ErrUnknownField
	}
	fields, err := schema.Migrate(version, map[string]any{key: value})
	if err != nil {
		return reflect.Value{}, err
	}
	if err := entry.TrySetFieldByName(field.Name, fields[field.Name]); err != nil {
		return reflect.Value{}, err
	}
	return go_binding.FieldValue(reflect.ValueOf(entry.BoundData).Elem(), field.Name), nil
}
