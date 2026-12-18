package engine_entity_data_sprite

import (
	"encoding/json"
	"errors"
	"fmt"

	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/matrix"
)

// RigOptions converts the Stage binding to an evaluator request. Time is
// the authored starting sample, independent of the live animation clock.
func (d SpriteRendererEntityData) RigOptions() (visual2d.RigOptions, error) {
	o := visual2d.RigOptions{Clip: d.RigClip, Pose: d.RigPose, Time: float64(d.RigTime), BlendClip: d.RigBlendClip, Blend: matrix.Float(d.RigBlend), AdditiveClip: d.RigAdditiveClip, Additive: matrix.Float(d.RigAdditive)}
	if !(d.RigSpeed >= 0) || matrix.IsInf(d.RigSpeed, 0) || !(o.Time >= 0) || matrix.IsInf(o.Time, 0) {
		return o, errors.New("rig time and speed must be finite and nonnegative")
	}
	if d.RigParameters != "" {
		var data map[string]*matrix.Float
		if err := json.Unmarshal([]byte(d.RigParameters), &data); err != nil || data == nil {
			return o, errors.New("RigParameters must be a JSON object of numeric values")
		}
		o.Parameters = make(map[string]matrix.Float, len(data))
		for k, v := range data {
			if v == nil {
				return o, fmt.Errorf("expected numeric rig parameter %q", k)
			}
			o.Parameters[k] = *v
		}
	}
	return o, nil
}

func (d SpriteRendererEntityData) rigRequest(doc visual2d.SpriteDocument) (visual2d.RigOptions, error) {
	o, err := d.RigOptions()
	if err != nil {
		return o, err
	}
	requested := o.Clip != "" || o.Pose != "" || o.BlendClip != "" || o.AdditiveClip != "" || len(o.Parameters) > 0 || o.Time != 0 || o.Blend != 0 || o.Additive != 0 || d.RigSpeed != 0 && d.RigSpeed != 1
	if requested && doc.Rig == nil {
		return o, errors.New("rig settings require a sprite with a rig")
	}
	if requested && d.Clip != "" {
		return o, errors.New("frame clips and rig animation cannot run on the same sprite")
	}
	if doc.Rig != nil && (d.DrawMode == DrawModeNineSlice || d.RepeatX || d.RepeatY) {
		region := d.Region
		if region == "" && len(doc.Regions) == 1 {
			region = doc.Regions[0].ID
		}
		if _, ok := doc.Rig.MeshFor("", region); ok {
			return o, errors.New("rig meshes require a nonrepeating Simple or Fit sprite")
		}
	}
	return o, nil
}

func (d SpriteRendererEntityData) RigSample(doc visual2d.SpriteDocument) (visual2d.RigSample, error) {
	o, err := d.rigRequest(doc)
	if err != nil || doc.Rig == nil {
		return visual2d.RigSample{}, err
	}
	return doc.Rig.Sample(o)
}

func (d SpriteRendererEntityData) ValidateRig(doc visual2d.SpriteDocument) error {
	if err := doc.Rig.Validate(doc); err != nil {
		return err
	}
	_, err := d.RigSample(doc)
	return err
}

func (d SpriteRendererEntityData) bindRigMesh(doc visual2d.SpriteDocument, sample visual2d.RigSample, part *sprite.Part, region string, frame visual2d.Frame, size matrix.Vec2i) error {
	mesh, ok := doc.Rig.MeshFor(part.Layer, region)
	if !ok {
		return nil
	}
	if d.DrawMode == DrawModeNineSlice || d.RepeatX || d.RepeatY {
		return errors.New("rig meshes require a nonrepeating Simple or Fit sprite")
	}
	return part.BindMesh(mesh, frame, size, sample.Meshes[mesh.ID])
}
