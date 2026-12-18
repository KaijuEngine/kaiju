package engine_entity_data_tilemap

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/systems/physics2d"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

// TileColliderEntityData attaches to the same entity as a Tile Layer.
// Choose CollisionOnly for a separately painted, invisible collision map.
type TileColliderEntityData struct {
	CollisionOnly bool   `tip:"Hide the tile artwork in Stage and Play. Show outlines in Paint Tiles."`
	Layer         uint32 `default:"1" tip:"Collision layer bits. Independent of visual sorting."`
	Mask          uint32 `default:"4294967295" tip:"Which body layers may interact with this map."`
	Trigger       bool   `tip:"Report overlaps without blocking motion."`
	OneWay        bool   `tip:"Allow crossing platforms from below."`
}

func init()                      { engine.RegisterEntityData(TileColliderEntityData{}) }
func ColliderBindingKey() string { return pod.QualifiedNameForLayout(TileColliderEntityData{}) }
func (TileColliderEntityData) EntityDataInitPhase() engine.EntityDataPhase {
	// Register before the layer so collision-only maps allocate no artwork.
	return engine.EntityDataPhaseDefault
}

func (d TileColliderEntityData) settings() physics2d.Settings {
	s := physics2d.DefaultSettings()
	s.Layer, s.Mask, s.Trigger, s.OneWay = d.Layer, d.Mask, d.Trigger, d.OneWay
	return s
}

func ValidateCollider(d TileColliderEntityData, doc visual2d.SpriteDocument, cells tilemap.Cells) error {
	if err := d.settings().Validate(); err != nil {
		return err
	}
	if err := cells.Validate(doc); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, cell := range cells {
		if seen[cell.Tile] {
			continue
		}
		seen[cell.Tile] = true
		tile, _ := doc.Tile(cell.Tile)
		if tile.Collision == "" || tile.Collision == "solid" {
			continue
		}
		if _, ok := doc.TileShapes[tile.Collision]; !ok {
			return fmt.Errorf("tile %q references missing collision shape %q", tile.Name, tile.Collision)
		}
	}
	return nil
}

type ColliderStats struct {
	Cells         int  `json:"cells"`
	Chunks        int  `json:"chunks"`
	Rebuilt       int  `json:"rebuilt"`
	Contours      int  `json:"contours"`
	Holes         int  `json:"holes"`
	Edges         int  `json:"edges"`
	CollisionOnly bool `json:"collisionOnly"`
}

type Collider struct {
	settings TileColliderEntityData
	pages    map[tilemap.Coord]collisionPage
	outlines []physics2d.Contour
	stats    ColliderStats
	body     *physics2d.Body
	release  func()
	world    matrix.Mat4
}

func (l *Layer) collisionOnly() bool     { return l.collider != nil && l.collider.settings.CollisionOnly }
func (c *Collider) Stats() ColliderStats { return c.stats }

// Outlines are read-only and valid until the next edit.
func (c *Collider) Outlines() []physics2d.Contour { return c.outlines }
func (l *Layer) Collider() *Collider              { return l.collider }
func ColliderFor(e *engine.Entity) *Collider {
	if l := LayerFor(e); l != nil {
		return l.collider
	}
	return nil
}

func (d TileColliderEntityData) Init(e *engine.Entity, _ *engine.Host) {
	e.AddNamedData(ColliderBindingKey(), d)
}

func (c *Collider) bind(e *engine.Entity, h *engine.Host) {
	d := c.settings
	world := e.Transform.WorldMatrix()
	body, err := h.Physics2D().Add(string(e.Id()), d.settings(), transformContours(c.outlines, world))
	if err != nil {
		slog.Error("tile collision", "entity", e.Name(), "error", err)
		return
	}
	c.world, c.body = world, body

	sync := func() {
		body.Enabled = e.IsActive()
		next := e.Transform.WorldMatrix()
		if next != c.world {
			if err := body.Replace(transformContours(c.outlines, next)); err != nil {
				body.Enabled = false
				slog.Warn("transforming tile collision", "entity", e.Name(), "error", err)
				return
			}
			c.world = next
		}
	}
	sync()
	body.BeforeStep = sync
	activate := e.OnActivate.Add(sync)
	deactivate := e.OnDeactivate.Add(func() { body.Enabled = false })
	c.release = func() {
		e.OnActivate.Remove(activate)
		e.OnDeactivate.Remove(deactivate)
		if h.Physics2D().Body(body.ID) == body {
			h.Physics2D().Remove(body.ID)
		}
		body.BeforeStep = nil
		c.body = nil
		c.release = nil
	}
}

func transformContours(src []physics2d.Contour, world matrix.Mat4) []physics2d.Contour {
	origin := world.TransformPoint(matrix.Vec3{}).AsVec2()
	x := world.TransformPoint(matrix.Vec3{1, 0, 0}).AsVec2().Subtract(origin)
	y := world.TransformPoint(matrix.Vec3{0, 1, 0}).AsVec2().Subtract(origin)
	reflected := x[0]*y[1]-x[1]*y[0] < 0
	result := make([]physics2d.Contour, len(src))
	for i, c := range src {
		points := make([]matrix.Vec2, len(c.Points))
		for j, p := range c.Points {
			points[j] = world.TransformPoint(matrix.Vec3{p[0], p[1], 0}).AsVec2()
		}
		if reflected && c.Closed {
			slices.Reverse(points)
		}
		result[i] = physics2d.Contour{Points: points, Closed: c.Closed}
	}
	return result
}

// ConfigureCollider sets up the geometry for the next Refresh. Only the
// runtime layer initialization binds a body to the physics world.
func (l *Layer) ConfigureCollider(d *TileColliderEntityData) error {
	if l.collider != nil && l.collider.body != nil {
		return errors.New("runtime collider already initialized")
	}
	if d == nil {
		l.collider = nil
		return nil
	}
	if err := d.settings().Validate(); err != nil {
		return err
	}
	if l.collider == nil || l.collider.settings != *d {
		l.collider = &Collider{settings: *d}
	}
	return nil
}
