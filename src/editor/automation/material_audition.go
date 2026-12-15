// Copyright (c) 2026 Brent Farris. MIT License.
package automation

import (
	"errors"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/matrix"
)

type studioSettings struct {
	Pose    *authoring.StudioPose
	Shadows bool
	Ground  *bool
}

func materialClips(b *batch, name string, a Args) (any, error) {
	if err := materialOptions(name, a, "mesh"); err != nil {
		return nil, err
	}
	key, _ := a["mesh"].(string)
	if key == "" {
		return nil, errors.New("provide a project mesh ID")
	}
	if _, err := studioMesh(b.doc, key); err != nil {
		return nil, err
	}
	rig, err := b.doc.StudioRig(key)
	if err != nil {
		return nil, err
	}
	return Args{"mesh": key, "clips": rig.Clips(), "unsupportedCubic": rig.UnsupportedClips()}, nil
}

func studioSettingsFor(a Args, prior studioSettings) (studioSettings, error) {
	if a["pose"] != nil {
		var p authoring.StudioPose
		if err := materialDecode(a["pose"], &p); err != nil {
			return prior, err
		}
		if err := p.Validate(); err != nil {
			return prior, err
		}
		prior.Pose = &p
	}
	if a["shadows"] != nil {
		if err := materialDecode(a["shadows"], &prior.Shadows); err != nil {
			return prior, err
		}
	}
	if a["ground"] != nil {
		var ground bool
		if err := materialDecode(a["ground"], &ground); err != nil {
			return prior, err
		}
		prior.Ground = &ground
	}
	return prior, nil
}

func configureStudioFrame(d *Document, f *StudioFrame, a Args, session materialSession) error {
	prior := session.study
	if session.mesh != f.Mesh {
		prior.Pose = nil
	}
	study, err := studioSettingsFor(a, prior)
	if err != nil {
		return err
	}
	f.Lighting = authoring.StudioRigLighting(study.Shadows)
	f.Board = study.Shadows
	if study.Ground != nil {
		f.Board = *study.Ground
	}
	if p := study.Pose; p != nil && *p != (authoring.StudioPose{}) {
		if p.Stage {
			return errors.New("Stage pose requires material.preview on the selected mesh in the editor")
		}
		rig, err := d.StudioRig(f.Mesh)
		if err != nil {
			return err
		}
		f.Palette, err = p.Freeze(rig, nil, matrix.Mat4Identity())
		return err
	}
	return nil
}

// An attached worker measures the exact palette captured when the request
// started. Playback may advance during the render, but a different pose
// source, paused scrub, camera or material invalidates the measurement.
func (f StudioFrame) sameStudy(now StudioFrame) bool {
	if !f.Frozen {
		now.Time = f.Time
	}
	if f.Playing && now.Playing && f.Palette != nil && now.Palette != nil {
		pose := now.Palette.Pose
		pose.Time = f.Palette.Pose.Time
		if pose == f.Palette.Pose {
			now.Palette = f.Palette
		}
	}
	return f == now
}

func (f StudioFrame) describe(a Args) {
	a["ground"], a["shadows"] = f.Board, f.Lighting.Enabled
	if f.Palette != nil {
		a["pose"] = f.Palette.Pose
	}
}
