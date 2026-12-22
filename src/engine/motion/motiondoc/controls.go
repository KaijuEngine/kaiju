package motiondoc

import (
	"maps"
	"slices"
)

// Control describes one public parameter before per-instance overrides.
type Control struct {
	Name, Type string
	Default    any
}

// Controls returns the declared inputs in stable order without loading
// textures or linked compositions. It accepts numeric shorthand too.
func (d Document) Controls() ([]Control, error) {
	o := read(map[string]any(d))
	p := o.bindings(nil)
	if o.err != nil {
		return nil, o.err
	}
	controls := make([]Control, 0, len(p.kinds))
	for _, name := range slices.Sorted(maps.Keys(p.kinds)) {
		controls = append(controls, Control{name, p.kinds[name], p.values[name]})
	}
	return controls, nil
}
