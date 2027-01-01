// Copyright (c) 2015-present Brent Farris. MIT License.

package framework

import (
	"fmt"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// MorphWeight is a named Stage override. The ordinal is used only for
// unnamed or duplicate targets.
type MorphWeight struct {
	Name   string       `tip:"Shape key name from the mesh, or its numbered fallback."`
	Weight matrix.Float `tip:"Absolute weight. Zero restores the basis and one applies the full shape."`
}

func MorphDefaults(targets []rendering.MorphTarget) []MorphWeight {
	names := make(map[string]int)
	for _, t := range targets {
		names[t.Name]++
	}
	out := make([]MorphWeight, len(targets))
	for i, t := range targets {
		name := t.Name
		if name == "" || names[name] > 1 {
			name = fmt.Sprintf("%s#%d", name, i+1)
		}
		out[i] = MorphWeight{name, t.DefaultWeight}
	}
	return out
}

// MorphPose keeps overrides independent of target order across reimports.
// An animated channel replaces the vector for the duration of the clip.
type MorphPose struct {
	cache         *rendering.MeshCache
	mesh          *rendering.Mesh
	rest, sampled []matrix.Float
}

func NewMorphPose(cache *rendering.MeshCache, mesh *rendering.Mesh, values []MorphWeight) MorphPose {
	if !mesh.HasMorphs() {
		return MorphPose{}
	}
	pose := MorphPose{cache: cache, mesh: mesh, rest: RestMorphWeights(mesh.MorphTargets(), values)}
	pose.Reset()
	return pose
}

// RestMorphWeights resolves inspector overrides for live and offline previews.
func RestMorphWeights(targets []rendering.MorphTarget, values []MorphWeight) []matrix.Float {
	defaults := MorphDefaults(targets)
	rest := make([]matrix.Float, len(defaults))
	for i, t := range defaults {
		rest[i] = t.Weight
		for _, v := range values {
			if t.Name == v.Name {
				rest[i] = v.Weight
			}
		}
	}
	return rest
}

func (p *MorphPose) Valid() bool { return p.mesh != nil }

func (p *MorphPose) Reset() {
	if p.mesh != nil {
		_ = p.cache.SetMorphWeights(p.mesh, p.rest)
	}
}

func (p *MorphPose) Apply(a *SkinAnimation) {
	if p.mesh == nil {
		return
	}
	p.sampled = a.SampleWeights(p.sampled)
	if len(p.sampled) == len(p.rest) {
		_ = p.cache.SetMorphWeights(p.mesh, p.sampled)
	}
}
