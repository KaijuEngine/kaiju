/******************************************************************************/
/* project_custom_content_serializers.go                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package project

import (
	"bytes"
	"encoding/json"
	"fmt"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/engine/assets/content_archive"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	effect "kaijuengine.com/engine_entity_data/engine_entity_data_effect"
	light2d "kaijuengine.com/engine_entity_data/engine_entity_data_light2d"
	body2d "kaijuengine.com/engine_entity_data/engine_entity_data_physics2d"
	shape "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

// The inspector and a target build may use different build constraints.
// Keep each archive tied to its own discovery snapshot.
type stageBindings map[string]*codegen.GeneratedType

func bindingsByID(bindings []codegen.GeneratedType) stageBindings {
	index := make(stageBindings, len(bindings))
	for i := range bindings {
		index[bindings[i].RegisterKey] = &bindings[i]
	}
	return index
}

func (bindings stageBindings) stageArchiveSerializer(reader content_archive.FileReader, rawData []byte) ([]byte, error) {
	var ss stages.StageJson
	if err := json.Unmarshal(rawData, &ss); err != nil {
		return rawData, err
	}
	if err := CheckStageReferences(ss).Err(); err != nil {
		return rawData, fmt.Errorf("stage %q: %w", ss.Id, err)
	}
	s := stages.Stage{}
	s.FromMinimized(ss)
	// A reachable sprite asset can still have a deleted region. Resolve each
	// sheet once, including when hundreds of entities use the same artwork.
	sheets := make(map[string]visual2d.SpriteDocument)
	materials := make(map[string]*rendering.MaterialData)
	validateMaterial := func(id string, inputs sprite.Overrides) error {
		if id == "" {
			return nil
		}
		if reader == nil {
			return fmt.Errorf("missing asset reader for sprite material %q", id)
		}
		if materials[id] == nil {
			raw, err := reader.Read(id)
			if err != nil {
				return err
			}
			var m rendering.MaterialData
			if err = json.Unmarshal(raw, &m); err != nil {
				return err
			}
			materials[id] = &m
		}
		return inputs.ValidateMaterial(materials[id])
	}
	var removeUnpackedDataBindings func(desc *stages.EntityDescription, parentGrid bool) error
	removeUnpackedDataBindings = func(desc *stages.EntityDescription, parentGrid bool) error {
		hasGrid, hasLayer := false, false
		var tileCollider *grid.TileColliderEntityData
		var region *shape.ShapeEntityData
		var body *body2d.BodyEntityData
		var light *light2d.Light2DEntityData
		var caster *light2d.Occluder2DEntityData
		var tileDoc visual2d.SpriteDocument
		var tileCells tilemap.Cells
		for _, binding := range desc.DataBinding {
			g, ok := bindings[binding.RegistraionKey]
			if !ok {
				return fmt.Errorf("stage %q entity %q (%s): unresolved binding %q",
					s.Id, desc.Name, desc.Id, binding.RegistraionKey)
			}
			var de entity_data_binding.EntityDataEntry
			if err := de.LoadSaved(*g, binding.Version, binding.Fields, false); err != nil {
				return fmt.Errorf("stage %q entity %q (%s) binding %q: %w",
					s.Id, desc.Name, desc.Id, binding.RegistraionKey, err)
			}
			switch data := de.BoundData.(type) {
			case *shape.ShapeEntityData:
				if region != nil {
					return fmt.Errorf("stage %q entity %q has multiple shapes", s.Id, desc.Id)
				}
				region = data
			case *body2d.BodyEntityData:
				if body != nil {
					return fmt.Errorf("stage %q entity %q has multiple bodies", s.Id, desc.Id)
				}
				body = data
			case *light2d.Light2DEntityData:
				if light != nil {
					return fmt.Errorf("stage %q entity %q has multiple 2D lights", s.Id, desc.Id)
				}
				light = data
			case *light2d.Occluder2DEntityData:
				if caster != nil {
					return fmt.Errorf("stage %q entity %q has multiple 2D occluders", s.Id, desc.Id)
				}
				caster = data
			case *effect.EffectEntityData:
				if data.Ordered2D {
					if reader == nil {
						return fmt.Errorf("missing asset reader for effect %q", data.Id)
					}
					if err := data.Validate2D(reader.Read); err != nil {
						return fmt.Errorf("stage %q entity %q effect: %w", s.Id, desc.Id, err)
					}
				}
			case *grid.GridEntityData:
				if hasGrid {
					return fmt.Errorf("stage %q entity %q has multiple grids", s.Id, desc.Id)
				}
				if err := data.Validate(); err != nil {
					return fmt.Errorf("stage %q entity %q grid: %w", s.Id, desc.Id, err)
				}
				hasGrid = true
			case *grid.TileColliderEntityData:
				if tileCollider != nil {
					return fmt.Errorf("stage %q entity %q has multiple tile colliders", s.Id, desc.Id)
				}
				tileCollider = data
			case *grid.LayerEntityData:
				if hasLayer {
					return fmt.Errorf("stage %q entity %q has multiple tile layers", s.Id, desc.Id)
				}
				if !parentGrid {
					return fmt.Errorf("stage %q entity %q tile layer requires a grid parent", s.Id, desc.Id)
				}
				if reader == nil {
					return fmt.Errorf("missing asset reader for tileset %q", data.Tileset)
				}
				var err error
				tileDoc, tileCells, err = data.Resolve(reader.Read)
				if err != nil {
					return fmt.Errorf("stage %q entity %q tile layer: %w", s.Id, desc.Id, err)
				}
				inputs, err := data.Overrides(tileDoc)
				if err == nil {
					err = validateMaterial(string(data.Material), inputs)
				}
				if err != nil {
					return fmt.Errorf("stage %q entity %q tile material: %w", s.Id, desc.Id, err)
				}
				hasLayer = true
			case *renderer.SpriteRendererEntityData:
				id := string(data.Sprite)
				doc, ok := sheets[id]
				if !ok && id != "" {
					if reader == nil {
						return fmt.Errorf("missing asset reader for sprite %q", id)
					}
					var err error
					doc, err = data.Source(reader.Read)
					if err != nil {
						return fmt.Errorf("stage %q entity %q sprite %q: %w", s.Id, desc.Id, id, err)
					}
					sheets[id] = doc
				}
				if id != "" {
					switch {
					case data.Clip != "":
						if _, ok := doc.Clip(data.Clip); !ok {
							return fmt.Errorf("stage %q entity %q sprite %q: missing clip %q", s.Id, desc.Id, id, data.Clip)
						}
					case data.Region == "" && len(doc.Layers) > 0:
						if _, err := doc.ResolveLayers(data.Variation, data.Layer); err != nil {
							return fmt.Errorf("stage %q entity %q sprite %q: %w", s.Id, desc.Id, id, err)
						}
					case data.Region != "" || len(doc.Regions) != 1:
						if _, ok := doc.Region(data.Region); !ok {
							return fmt.Errorf("stage %q entity %q sprite %q: missing region %q", s.Id, desc.Id, id, data.Region)
						}
					}
				}
				if err := data.ValidateRig(doc); err != nil {
					return fmt.Errorf("stage %q entity %q sprite rig: %w", s.Id, desc.Id, err)
				}
				inputs, err := data.Overrides(doc)
				if err == nil {
					err = validateMaterial(string(data.Material), inputs)
				}
				if err != nil {
					return fmt.Errorf("stage %q entity %q sprite material: %w", s.Id, desc.Id, err)
				}
			}
			desc.RawDataBinding = append(desc.RawDataBinding, de.BoundData)
		}
		if err := ValidateShapes(region, body, tileCollider != nil); err != nil {
			return fmt.Errorf("stage %q entity %q: %w", s.Id, desc.Id, err)
		}
		if err := light2d.Validate(light, caster, region); err != nil {
			return fmt.Errorf("stage %q entity %q: %w", s.Id, desc.Id, err)
		}
		if tileCollider != nil {
			if !hasLayer {
				return fmt.Errorf("stage %q entity %q tile collider requires a tile layer", s.Id, desc.Id)
			}
			if err := grid.ValidateCollider(*tileCollider, tileDoc, tileCells); err != nil {
				return fmt.Errorf("stage %q entity %q tile collider: %w", s.Id, desc.Id, err)
			}
		}
		desc.DataBinding = make([]stages.EntityDataBinding, 0)
		if len(desc.ShaderData) > 0 && desc.Material != "" {
			if err := packShaderFields(reader, desc); err != nil {
				return fmt.Errorf("stage %q entity %q (%s) shader data: %w", s.Id, desc.Name, desc.Id, err)
			}
		}
		for i := range desc.Children {
			if err := removeUnpackedDataBindings(&desc.Children[i], hasGrid); err != nil {
				return err
			}
		}
		return nil
	}
	for i := range s.Entities {
		if err := removeUnpackedDataBindings(&s.Entities[i], false); err != nil {
			return rawData, err
		}
	}
	stream := bytes.NewBuffer(rawData)
	stream.Reset()
	err := pod.NewEncoder(stream).Encode(s)
	return stream.Bytes(), err
}

// ValidateShapes checks the complete component set independently of binding order.
func ValidateShapes(region *shape.ShapeEntityData, body *body2d.BodyEntityData, tileCollider bool) error {
	if region == nil {
		if body != nil {
			return fmt.Errorf("body2d requires shape2d")
		}
		return nil
	}
	s, err := region.Shape()
	if err != nil {
		return err
	}
	if body == nil {
		return nil
	}
	if tileCollider {
		return fmt.Errorf("body2d cannot share an entity with a tile collider")
	}
	return body.ValidateShape(s)
}

// JSON numbers and arrays need their concrete types before POD serialization.
// Use the same schema, defaults and conversions as the game and stage editor.
func packShaderFields(reader content_archive.FileReader, desc *stages.EntityDescription) error {
	if reader == nil {
		return fmt.Errorf("missing asset reader for material %q", desc.Material)
	}
	read := func(key string, dst any) error {
		raw, err := reader.Read(key)
		if err != nil {
			return fmt.Errorf("read %q: %w", key, err)
		}
		return json.Unmarshal(raw, dst)
	}
	var mat rendering.MaterialData
	if err := read(desc.Material, &mat); err != nil {
		return err
	}
	var shader rendering.ShaderData
	if mat.Program != nil {
		if err := mat.ValidateProgram(); err != nil {
			return err
		}
		shader = mat.Program.Surface.Shader
	} else if err := read(mat.Shader, &shader); err != nil {
		return err
	}
	draw := shader_data_registry.CreateForData(shader.Compile())
	if err := stages.ApplyShaderData(draw, desc.ShaderData); err != nil {
		return err
	}
	desc.ShaderData = stages.DescribeShaderData(draw)
	return nil
}
