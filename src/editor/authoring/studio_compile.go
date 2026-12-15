package authoring

import "kaijuengine.com/engine/ui/kui"

// Compile validates both the project snapshot and data-dependent references.
// Use the returned immutable markup for captures, never re-read the source.
func (s *StudioDocument) Compile(d *Document, data map[string]any) (*kui.Result, error) {
	if err := s.Check(d); err != nil {
		return nil, err
	}
	result, err := kui.Compile(s.Source(), data, s.Resolve)
	if err != nil {
		return nil, err
	}
	if err := s.CheckAssets(d, result.Assets); err != nil {
		return nil, err
	}
	return result, nil
}
