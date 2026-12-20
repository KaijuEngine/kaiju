package automation

import (
	"sync"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/ui/kui"
)

// StudioSampleData seeds a new preview, never an existing draft or replay.
// Prefer real examples from the first pinned scenario for required fields.
func StudioSampleData(project *authoring.Document, screen *authoring.StudioDocument) (Args, error) {
	doc, err := kui.Parse(screen.Source())
	if err != nil {
		return nil, err
	}
	texture := sync.OnceValue(func() string {
		var path, id string
		for _, cc := range project.Cache.List() {
			if cc.Config.Type == "Texture" && !cc.Virtual && !cc.Missing && (id == "" || cc.Path < path) {
				path, id = cc.Path, cc.Id()
			}
		}
		return id
	})
	data := doc.SampleData(texture)
	if screen.ID() != "" && len(doc.Props) > 0 {
		suite, err := LoadStudioSuite(project.Files, screen.ID())
		if err == nil && len(suite.Scenarios) > 0 {
			for _, p := range doc.Props {
				if v, ok := suite.Scenarios[0].Data[p.Name]; ok && p.Default == nil {
					data[p.Name] = v
				}
			}
		}
	}
	return data, nil
}
