package mesh_terrain

import "errors"

// MeshAt returns a read-only surface at a terrain stack checkpoint. Source
// indices are one-based. Layer zero selects the completed surface. Operation
// zero includes the whole layer. A subpriority instead samples immediately
// before all writers at that priority to avoid feeding a write into itself.
func (s *Session) MeshAt(layer, operation int, subpriority *int) (*Mesh, error) {
	if layer == 0 && operation == 0 && subpriority == nil {
		return &s.Mesh, nil
	}
	if operation < 0 || operation != 0 && subpriority != nil {
		return nil, errors.New("choose an operation or an exclusive subpriority, not both")
	}
	plan := s.Doc.clone(false)
	refs := layerRefs(&plan)
	if layer < 1 || layer > len(refs) {
		return nil, errors.New("choose an existing terrain layer")
	}
	ref := refs[layer-1]
	target := ref.layer
	if operation > len(target.Operations) {
		return nil, errors.New("choose an existing terrain operation")
	}
	if operation != 0 || subpriority != nil {
		var prefix []Operation
		for i := range OperationOrder(target.Operations) {
			op := target.Operations[i]
			if subpriority != nil && op.Subpriority >= *subpriority {
				break
			}
			prefix = append(prefix, op)
			if i+1 == operation {
				break
			}
		}
		target.Operations, target.Children = prefix, nil
	}
	trace := buildTrace{stops: make(map[*Layer]bool)}
	for r := ref; r != nil; r = r.parent {
		trace.stops[r.layer] = true
		// A writer sees its layer input before the enclosing blends. These
		// must only attenuate the result once, during ordinary stack replay.
		if subpriority != nil && r.layer.Opacity > 0 {
			r.layer.Opacity, r.layer.Mask, r.layer.Blend = 1, "", ""
		}
	}
	m, err := evaluate(&plan, &trace)
	if err != nil {
		return nil, err
	}
	return &m, nil
}
