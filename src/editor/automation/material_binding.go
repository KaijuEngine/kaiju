package automation

import (
	"fmt"
	"kaijuengine.com/automation/session"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
)

var bindingMethods = []method{
	table("material.bind", session.Edit, "kaiju.material.bind{entity=e.id,response='charge',component='game.Magic',field='Power',min=0,max=100} maps a component on this mesh to a saved gameplay input. Omit min/max for direct values or pass remove=true with entity and response to unbind.", bindMaterialResponse),
}

func bindMaterialResponse(b *batch, _ string, a Args) (any, error) {
	var options struct {
		Entity, Response, Component, Field, Revision string
		Min, Max                                     *matrix.Float
		Remove                                       bool
	}
	if err := materialDecode(a, &options); err != nil {
		return nil, err
	}
	if options.Entity == "" || options.Response == "" {
		return nil, fmt.Errorf("provide entity and response")
	}
	link := response.Binding{Response: options.Response, Component: options.Component, Field: options.Field}
	if options.Min != nil || options.Max != nil {
		if options.Min == nil || options.Max == nil {
			return nil, fmt.Errorf("provide both min and max")
		}
		link.Range = &[2]matrix.Float{*options.Min, *options.Max}
	}
	if !options.Remove && b.doc.Bindings == nil {
		if err := b.loadSchemas(); err != nil {
			return nil, err
		}
		b.doc.Bindings = b.schemas
		defer func() { b.doc.Bindings = nil }()
	}
	return b.doc.BindResponse(options.Entity, options.Revision, link, options.Remove)
}
