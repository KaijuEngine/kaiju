package engine_entity_data_material

import (
	"errors"
	"log/slog"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/matrix"
)

// RVTVolume gives all meshes referencing Asset a single world-space projection.
type RVTVolume struct {
	HidePrimitives bool           `tip:"Hide writers with Main Pass set to from-volume while this projection is active."`
	Asset          content_id.RVT `tip:"Runtime Virtual Texture asset shared by writer and receiver meshes in this Stage."`
	Minimum        matrix.Vec3    `default:"-32,-16,-32" tip:"Lower world-space XYZ corner of the runtime virtual texture."`
	Maximum        matrix.Vec3    `default:"32,16,32" tip:"Upper world-space XYZ corner of the runtime virtual texture."`
	Enabled        bool           `default:"true" tip:"Enable this projection at load time. Only one active volume per asset is allowed."`
}

func init()                { engine.RegisterEntityData(RVTVolume{}) }
func RVTVolumeKey() string { return pod.QualifiedNameForLayout(RVTVolume{}) }
func DefaultRVTVolume() RVTVolume {
	return RVTVolume{Minimum: matrix.Vec3{-32, -16, -32}, Maximum: matrix.Vec3{32, 16, 32}, Enabled: true}
}

func (c RVTVolume) Validate() error {
	if !c.Enabled {
		return nil
	}
	if strings.TrimSpace(string(c.Asset)) == "" {
		return errors.New("assign a Runtime Virtual Texture asset to the volume")
	}
	for i, lo := range c.Minimum {
		if !(lo < c.Maximum[i]) || matrix.IsInf(lo, 0) || matrix.IsInf(c.Maximum[i], 0) {
			return errors.New("RVT volume requires finite, increasing bounds on every axis")
		}
	}
	return nil
}

func (c RVTVolume) Init(e *engine.Entity, host *engine.Host) {
	if c.Enabled {
		if _, err := AttachRVTVolume(host, e, c); err != nil {
			slog.Error("Runtime virtual texture volume setup failed", "asset", c.Asset, "error", err)
		}
	}
}
