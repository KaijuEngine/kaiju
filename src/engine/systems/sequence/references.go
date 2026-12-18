package sequence

import "encoding/json"

// VisitReferences rewrites only typed references. A cue, expression or
// display name may have exactly the same spelling as a Stage or asset ID.
func VisitReferences(raw string, entity, material func(string) string) string {
	d, err := Decode(raw)
	if err != nil {
		return raw
	}
	changed := false
	visit := func(id string, f func(string) string) string {
		if id == "" || f == nil {
			return id
		}
		next := f(id)
		if next != id {
			changed = true
		}
		return next
	}
	for _, c := range d.Clips {
		for i, ch := range c.Children {
			c.Children[i].Target = visit(ch.Target, entity)
		}
		for i, t := range c.Tracks {
			c.Tracks[i].Target = visit(t.Target, entity)
			if t.Property == "sprite.material" {
				for j, k := range t.Keys {
					id, _ := k.Value.(string)
					t.Keys[j].Value = visit(id, material)
				}
			}
		}
	}
	if !changed {
		return raw
	}
	result, err := json.Marshal(d)
	if err != nil {
		return raw
	}
	return string(result)
}
