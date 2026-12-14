package materials

import (
	"slices"
)

// Link snapshots referenced shared functions into an independently editable
// document. Local definitions take precedence. A project can resolve IDs from
// its asset database before calling Link, keeping the compiler free of I/O.
// Unused library entries are never included. Compile checks signatures and
// cycles after all forward references have been resolved.
func Link(d Document, library map[string]Function) (Document, error) {
	present := make(map[string]bool, len(d.Functions))
	for _, f := range d.Functions {
		present[f.ID] = true
	}
	d.Functions = slices.Clone(d.Functions)
	resolve := func(path string, nodes []Node) error {
		for _, n := range nodes {
			if n.Op != "call" || present[n.Ref] {
				continue
			}
			fn, ok := library[n.Ref]
			if !ok || fn.ID != n.Ref {
				return problem(path+"/"+n.ID, "missing or mismatched library function %q", n.Ref)
			}
			present[n.Ref] = true
			d.Functions = append(d.Functions, fn)
		}
		return nil
	}
	if err := resolve("nodes", d.Nodes); err != nil {
		return Document{}, err
	}
	// Grow the worklist as new transitive dependencies are discovered.
	for i := 0; i < len(d.Functions); i++ {
		f := d.Functions[i]
		if err := resolve("functions/"+f.ID, f.Nodes); err != nil {
			return Document{}, err
		}
	}
	data, err := Encode(d)
	if err != nil {
		return Document{}, err
	}
	return Decode(data)
}
