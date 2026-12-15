// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"kaijuengine.com/matrix"
)

// ProbeResult stores the closest non-discarded fragment separately from the
// tone mapped display color (which includes all transparent surfaces).
type ProbeResult struct {
	Hit          bool              `json:"hit"`
	UV           matrix.Vec2       `json:"uv"`
	Position     matrix.Vec3       `json:"position"`
	Normal       matrix.Vec3       `json:"normal"`
	View         matrix.Vec3       `json:"view"`
	Light        matrix.Vec3       `json:"light"`
	Tangent      matrix.Vec3       `json:"tangent"`
	Handedness   matrix.Float      `json:"handedness"`
	Diffuse      matrix.Float      `json:"diffuse"`
	Highlight    matrix.Float      `json:"highlight"`
	Rim          matrix.Float      `json:"rim"`
	Roughness    matrix.Float      `json:"roughness"`
	Metallic     matrix.Float      `json:"metallic"`
	Occlusion    matrix.Float      `json:"occlusion"`
	Transmission matrix.Float      `json:"transmission"`
	HDR          matrix.Vec4       `json:"hdr"`
	Display      matrix.Vec4       `json:"display"`
	Value        []matrix.Float    `json:"value,omitempty"`
	Origin       string            `json:"origin,omitempty"`
	Origins      []string          `json:"origins,omitempty"`
	Dependencies []string          `json:"dependencies,omitempty"`
	Type         string            `json:"type,omitempty"`
	Differences  []LayerDifference `json:"differences,omitempty"`
}

type LayerDifference struct {
	Layer        string      `json:"layer"`
	Path         string      `json:"path"`
	Dependencies []string    `json:"dependencies,omitempty"`
	DisplayDelta matrix.Vec4 `json:"displayDelta"`
}

type GPUProfile struct {
	Supported     bool                   `json:"supported"`
	Reason        string                 `json:"reason,omitempty"`
	Frames        int                    `json:"frames"`
	DroppedPasses int                    `json:"droppedPasses"`
	Skipped       int                    `json:"skipped"`
	MedianMS      float64                `json:"medianMS"`
	P95MS         float64                `json:"p95MS"`
	Passes        map[string]PassTimings `json:"passes,omitempty"`
}
type PassTimings struct {
	Samples  int     `json:"samples"`
	MedianMS float64 `json:"medianMS"`
	P95MS    float64 `json:"p95MS"`
}
