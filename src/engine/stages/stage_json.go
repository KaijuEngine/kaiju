package stages

import (
	"encoding/json"
	"errors"
	"fmt"
)

// DecodeJSON applies the same checks to live and offline editor loads.
// FromMinimized assumes valid indices and edits require unambiguous IDs.
func DecodeJSON(data []byte) (Stage, error) {
	var s Stage
	var raw *StageJson
	if err := json.Unmarshal(data, &raw); err != nil {
		return s, err
	}
	if raw == nil {
		return s, errors.New("expected stage document")
	}
	if err := validateStage(*raw); err != nil {
		return s, err
	}
	s.FromMinimized(*raw)
	return s, nil
}

func validateStage(s StageJson) error {
	seen := map[string]bool{}
	var check func([]EntityDescriptionJson) error
	check = func(list []EntityDescriptionJson) error {
		for _, e := range list {
			if e.Id == "" || seen[e.Id] {
				return fmt.Errorf("missing or duplicate entity id %q", e.Id)
			}
			seen[e.Id] = true
			if e.Mesh < 0 || e.Mesh >= len(s.Meshes) || e.Material < 0 || e.Material >= len(s.Materials) {
				return fmt.Errorf("invalid mesh or material index on %s", e.Id)
			}
			for _, i := range e.Textures {
				if i < 0 || i >= len(s.Textures) {
					return fmt.Errorf("invalid texture index on %s", e.Id)
				}
			}
			if err := check(e.Children); err != nil {
				return err
			}
		}
		return nil
	}
	return check(s.Entities)
}
