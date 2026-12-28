package engine_entity_data_material

import (
	"errors"
	"log/slog"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/terrainvt"
)

// TerrainVT joins this Stage mesh to a named world-space terrain texture.
// Writers and receivers are independent roles on the same entity.
type TerrainVT struct {
	GeneratedSource string         `tip:"Identifies the terrain source that manages this writer. Leave empty on manually added components."`
	Asset           content_id.RVT `tip:"Select an RVT asset to use its Stage volume instead of the component name and bounds."`
	WriterAsset2    content_id.RVT `tip:"Also write this mesh to this runtime virtual texture. The receiver samples the primary asset."`
	WriterAsset3    content_id.RVT `tip:"Optional third runtime virtual texture for this writer."`
	WriterAsset4    content_id.RVT `tip:"Optional fourth runtime virtual texture for this writer."`
	Volume          string         `default:"Terrain" tip:"Name shared by terrain writers and materials that receive the same virtual texture."`
	Writer          bool           `tip:"Project this Stage mesh into the shared terrain texture."`
	MainPass        string         `default:"always" options:"always,never,from-volume" tip:"Show the writer mesh, hide it, or let the active RVT volume decide. This does not disable collision or projection."`
	SortPriority    int            `tip:"Higher writer priorities overlay lower priorities. Within a priority the highest surface wins. Range -32768 to 32767."`
	SkipMips        int            `tip:"Skip zero to seven coarsest projection levels when Min Coverage is zero."`
	MinCoverage     int            `tip:"At 1 to 7, omit this writer when its projected diameter is below 2 raised to this value in texels. Overrides Skip Mips. Zero disables the coverage test."`
	Receiver        bool           `default:"true" tip:"Bind the dynamic terrain texture to this mesh's compatible material during Play."`
	Minimum         matrix.Vec3    `default:"-32,-16,-32" tip:"Lower world-space XYZ corner of the shared volume. Match this value on every participant."`
	Maximum         matrix.Vec3    `default:"32,16,32" tip:"Upper world-space XYZ corner of the shared volume. Each component must exceed Minimum."`
	Enabled         bool           `default:"true" tip:"Enable this mesh's writer and receiver roles when Play starts."`
}

func init()                { engine.RegisterEntityData(TerrainVT{}) }
func TerrainVTKey() string { return pod.QualifiedNameForLayout(TerrainVT{}) }

func (c TerrainVT) WritesTerrainVT() bool { return c.Writer && c.Enabled }
func (c TerrainVT) WriterSettings() terrainvt.WriterSettings {
	return terrainvt.WriterSettings{SortPriority: c.SortPriority, SkipMips: c.SkipMips, MinCoverage: c.MinCoverage}
}
func (c TerrainVT) UsesDynamicTextures() bool { return c.Enabled && c.Receiver }

func DefaultTerrainVT() TerrainVT {
	return TerrainVT{Volume: "Terrain", MainPass: "always", Receiver: true, Enabled: true, Minimum: matrix.Vec3{-32, -16, -32}, Maximum: matrix.Vec3{32, 16, 32}}
}

func (c TerrainVT) WriterAssets() [4]content_id.RVT {
	return [4]content_id.RVT{c.Asset, c.WriterAsset2, c.WriterAsset3, c.WriterAsset4}
}

func (c TerrainVT) Validate() error {
	if !c.Enabled {
		return nil
	}
	if !c.Writer && !c.Receiver {
		return errors.New("enable Writer or Receiver, or disable the terrain virtual texture component")
	}
	assets := c.WriterAssets()
	for i, id := range assets {
		if i == 0 || id == "" {
			continue
		}
		if !c.Writer || c.Asset == "" {
			return errors.New("additional RVT outputs need a writer and a primary asset")
		}
		for _, prev := range assets[:i] {
			if id == prev {
				return errors.New("each RVT writer target must be distinct")
			}
		}
	}
	switch c.MainPass {
	case "", "always", "never", "from-volume":
	default:
		return errors.New("RVT main pass must be always, never or from-volume")
	}
	if err := c.WriterSettings().Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(string(c.Asset)) != "" {
		return nil
	}
	if strings.TrimSpace(c.Volume) == "" {
		return errors.New("terrain virtual texture requires a volume name")
	}
	for i, lower := range c.Minimum {
		if !(lower < c.Maximum[i]) || matrix.IsInf(lower, 0) || matrix.IsInf(c.Maximum[i], 0) {
			return errors.New("terrain virtual texture requires finite, increasing bounds on every axis")
		}
	}
	return nil
}

func (c TerrainVT) Init(e *engine.Entity, host *engine.Host) {
	if !c.Enabled {
		return
	}
	err := c.Validate()
	if err == nil {
		err = BindTerrainVT(host, e, c)
	}
	if err != nil {
		slog.Error("Terrain virtual texture setup failed", "volume", c.Volume, "error", err)
	}
}
