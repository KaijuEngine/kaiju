package authoring

import (
	"fmt"
	"slices"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
)

// BindResponse changes a stage component through the same lock, schema and
// transactional stage edit as an ordinary property change.
func (d *Document) BindResponse(entity, revision string, b response.Binding, remove bool) (any, error) {
	l, err := d.find(entity)
	if err != nil {
		return nil, err
	}
	e := l.get()
	if e.Locked {
		return nil, fmt.Errorf("entity %q is locked", entity)
	}
	var raw string
	sources, drivers := 0, 0
	for _, x := range e.DataBinding {
		if x.RegistraionKey == response.BindingKey() {
			drivers++
			raw, _ = x.Fields["Bindings"].(string)
		}
		if x.RegistraionKey == b.Component {
			sources++
		}
	}
	if drivers > 1 {
		return nil, fmt.Errorf("ambiguous response bindings")
	}
	if !remove || revision != "" {
		if e.Mesh == "" || e.Material == "" {
			return nil, fmt.Errorf("choose a mesh with a saved Studio material")
		}
		s, _, _, err := d.OpenStudio(e.Material)
		if err != nil {
			return nil, err
		}
		if revision != "" && revision != ms.Revision(s) {
			return nil, fmt.Errorf("saved material revision changed")
		}
		if !remove {
			i := slices.IndexFunc(s.Responses, func(r ms.Response) bool { return r.ID == b.Response })
			if i < 0 {
				return nil, fmt.Errorf("unknown response %q", b.Response)
			}
			if sources != 1 {
				return nil, fmt.Errorf("expected a single %s component on %s", b.Component, e.Name)
			}
			schema, _, err := d.componentLayout(b.Component)
			if err != nil {
				return nil, err
			}
			if err := b.Validate(s.Responses[i], schema); err != nil {
				return nil, err
			}
		}
	}
	raw, err = response.Update(raw, b, remove)
	if err != nil {
		return nil, err
	}
	var fields any = false
	if raw != "" {
		fields = args{"Bindings": raw}
	}
	return d.Call("stage.set", args{"id": e.Id, "components": args{"materialResponse": fields}})
}
