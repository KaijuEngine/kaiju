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
	Clip          string                 `json:"clip,omitempty"`
	PoseTime      float64                `json:"poseTime,omitempty"`
	StagePose     bool                   `json:"stagePose,omitempty"`
	Shadows       bool                   `json:"shadows"`
	Ground        bool                   `json:"ground"`
	Device        string                 `json:"device"`
	Driver        uint32                 `json:"driverVersion"`
	Requested     int                    `json:"requestedFrames"`
	Warmup        int                    `json:"warmupFrames"`
	Mesh          string                 `json:"mesh"`
	Width         int                    `json:"width"`
	Height        int                    `json:"height"`
	Time          matrix.Float           `json:"time"`
	Supported     bool                   `json:"supported"`
	Reason        string                 `json:"reason,omitempty"`
	Frames        int                    `json:"frames"`
	DroppedPasses int                    `json:"droppedPasses"`
	Skipped       int                    `json:"skipped"`
	MedianMS      float64                `json:"medianMS"`
	MADMS         float64                `json:"madMS"`
	P95MS         float64                `json:"p95MS"`
	Passes        map[string]PassTimings `json:"passes,omitempty"`
	Comparison    *LayerProfile          `json:"comparison,omitempty"`
}
type PassTimings struct {
	Samples  int     `json:"samples"`
	MedianMS float64 `json:"medianMS"`
	MADMS    float64 `json:"madMS"`
	P95MS    float64 `json:"p95MS"`
}
