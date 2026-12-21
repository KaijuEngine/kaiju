/******************************************************************************/
/* spawn_template.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package framework

import (
	"encoding/json"
	"log/slog"

	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
)

// SpawnTemplate loads an entity template asset identified by `id` from the
// host's asset database, deserializes it into a `stages.EntityDescription`
// (using JSON on desktop debug builds or the archive deserializer in other
// builds), and creates a new entity configured from that description. If
// `parent` is non-nil the new entity will be parented to it. The created
// entity is initialized via `stages.SetupEntityFromDescription` and returned,
// or an error is returned if the asset cannot be read or deserialized.
func SpawnTemplate(id string, host *engine.Host, parent *engine.Entity) (*engine.Entity, error) {
	return spawnTemplate(id, host, parent, nil)
}

func spawnTemplate(id string, host *engine.Host, parent *engine.Entity, override func(*stages.EntityDescription)) (*engine.Entity, error) {
	data, err := host.AssetDatabase().Read(id)
	if err != nil {
		return nil, err
	}
	var desc stages.EntityDescription
	if build.Debug && !klib.IsMobile() {
		err = json.Unmarshal(data, &desc)
	} else {
		desc, err = stages.EntityDescriptionArchiveDeserializer(data)
	}
	if err != nil {
		slog.Error("failed to deserialize the template data", "template", id, "error", err)
		return nil, err
	}
	stages.RegenerateEntityIdsAndRewriteReferences(&desc)
	if override != nil {
		override(&desc)
	}
	return spawnTemplateEntities(host, parent, &desc)
}

// SpawnTemplateWithTransform loads an entity template asset identified by
// `id` and applies the parent and local transform before binding components.
//
// Parameters:
//   - id: template asset id to load from the host's asset database
//   - host: the engine host used to create the entity and read assets
//   - parent: optional parent entity to attach the new entity to
//   - pos, rot, scale: transform components applied to the new entity
//
// Returns the newly created entity or a non-nil error if the template
// could not be read or deserialized.
func SpawnTemplateWithTransform(id string, host *engine.Host, parent *engine.Entity, pos, rot, scale matrix.Vec3) (*engine.Entity, error) {
	return spawnTemplate(id, host, parent, func(d *stages.EntityDescription) {
		d.Position, d.Rotation, d.Scale = pos, rot, scale
	})
}

func spawnTemplateEntities(host *engine.Host, parent *engine.Entity, desc *stages.EntityDescription) (*engine.Entity, error) {
	stage := stages.Stage{Entities: []stages.EntityDescription{*desc}}
	res := stage.LoadUnder(host, parent)
	if len(res.Roots) == 0 {
		return nil, nil
	}
	return res.Roots[0], nil
}
