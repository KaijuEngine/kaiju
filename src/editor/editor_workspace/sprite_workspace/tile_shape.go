package sprite_workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"maps"
	"slices"
	"strconv"

	"kaijuengine.com/engine/systems/shape2d"
	"kaijuengine.com/engine/systems/tilemap"
	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui/markup/document"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/matrix"
)

var tileKinds = []string{"rectangle", "circle", "capsule", "polygon", "edge", "chain"}

func defaultTileShape(kind string) shape2d.Shape {
	s := shape2d.Shape{Kind: kind}
	switch kind {
	case "rectangle":
		s.Size = matrix.Vec2{1, 1}
	case "circle":
		s.Radius = .5
	case "capsule":
		s.Radius = .25
		s.Height = 1
	case "polygon":
		s.Points = []matrix.Vec2{{-.5, -.5}, {.5, -.5}, {.5, .5}}
	case "edge":
		s.Points = []matrix.Vec2{{-.5, .5}, {.5, .5}}
	case "chain":
		s.Points = []matrix.Vec2{{-.5, 0}, {0, .5}, {.5, 0}}
	}
	return s
}

func (w *Workspace) refreshTileShape(tile *v.Tile) {
	key := tile.Collision
	shape, exists := w.doc.TileShapes[key]
	w.active("tileShapeNone", key == "")
	w.active("tileShapeSolid", key == "solid")
	for _, id := range []string{"tileShapePrev", "tileShapeNext"} {
		w.el(id).UI.SetDisabled(len(w.doc.TileShapes) == 0)
	}
	if key == "solid" {
		key = ""
	}
	w.field("tileShapeKey", key)
	w.el("tileShapeDelete").UI.SetDisabled(!exists)
	if !exists {
		shape = defaultTileShape("rectangle")
	}
	w.loadTileShape(shape)
}

func (w *Workspace) loadTileShape(s shape2d.Shape) {
	w.tiles.shapeKind = s.Kind
	w.text("tileShapeKind", s.Kind)
	w.field("tileShapeX", s.Center[0])
	w.field("tileShapeY", s.Center[1])
	w.field("tileShapeW", s.Size[0])
	w.field("tileShapeH", s.Size[1])
	w.field("tileShapeRadius", s.Radius)
	w.field("tileShapeHeight", s.Height)
	points, _ := json.Marshal(s.Points)
	w.field("tileShapePoints", string(points))
	w.el("tileShapeSize").UI.SetVisibility(s.Kind == "rectangle")
	w.el("tileShapeRound").UI.SetVisibility(s.Kind == "circle" || s.Kind == "capsule")
	w.el("tileShapeTall").UI.SetVisibility(s.Kind == "capsule")
	w.el("tileShapePath").UI.SetVisibility(len(s.Points) > 0)
}

func (w *Workspace) readTileShape() (shape2d.Shape, error) {
	s := shape2d.Shape{Kind: w.tiles.shapeKind}
	var err error
	number := func(field string) matrix.Float {
		value, parseErr := strconv.ParseFloat(w.input("tileShape"+field), 32)
		if parseErr != nil && err == nil {
			err = fmt.Errorf("enter a number for %s", field)
		}
		return matrix.Float(value)
	}
	s.Center = matrix.Vec2{number("X"), number("Y")}
	switch s.Kind {
	case "rectangle":
		s.Size = matrix.Vec2{number("W"), number("H")}
	case "circle", "capsule":
		s.Radius = number("Radius")
		if s.Kind == "capsule" {
			s.Height = number("Height")
		}
	default:
		var path [][]matrix.Float
		if json.Unmarshal([]byte(w.input("tileShapePoints")), &path) != nil {
			return s, errors.New("enter points like [[-0.5,0],[0.5,0]]")
		}
		for _, p := range path {
			if len(p) != 2 {
				return s, errors.New("each point needs two numbers")
			}
			s.Points = append(s.Points, matrix.Vec2{p[0], p[1]})
		}
	}
	return s, err
}

func (w *Workspace) tileShapeAction(e *document.Element) {
	if w.model == nil || w.mode != "tileset" {
		return
	}
	d := w.model.Document()
	tile := w.tiles.selected(&d)
	if tile == nil {
		return
	}
	key := w.input("tileShapeKey")
	id := e.Attribute("id")
	switch id {
	case "tileShapes":
		w.tiles.collision = true
		w.tiles.terrain.rules = false
		w.status("Cell coordinates run from -0.5 to 0.5 with Y up. Apply updates all tiles sharing the key.")
		w.refresh()
		return
	case "tileShapeKind":
		i := slices.Index(tileKinds, w.tiles.shapeKind)
		w.loadTileShape(defaultTileShape(tileKinds[(i+1)%len(tileKinds)]))
		return
	case "tileShapeNone":
		tile.Collision = ""
	case "tileShapeSolid":
		tile.Collision = "solid"
	case "tileShapeNext", "tileShapePrev":
		keys := slices.Sorted(maps.Keys(d.TileShapes))
		if len(keys) == 0 {
			return
		}
		i := slices.Index(keys, tile.Collision)
		if id == "tileShapePrev" {
			i = max(0, i) + len(keys) - 1
		} else {
			i++
		}
		tile.Collision = keys[i%len(keys)]
	case "tileShapeApply":
		if key == "" || key == "solid" {
			w.status("Enter a new shape key or choose Full cell.")
			return
		}
		shape, err := w.readTileShape()
		if err != nil {
			w.report(err)
			return
		}
		if d.TileShapes == nil {
			d.TileShapes = map[string]shape2d.Shape{}
		}
		if _, ok := d.TileShapes[key]; ok && key != tile.Collision {
			w.status("Choose this existing shape with Use shape before editing it.")
			return
		}
		d.TileShapes[key] = shape
		tile.Collision = key
	case "tileShapeDelete":
		if key != tile.Collision {
			return
		}
		for _, other := range d.Tiles {
			if other.ID != tile.ID && other.Collision == key {
				w.status("Still used by " + other.Name + ". Choose None to detach just this tile.")
				return
			}
		}
		delete(d.TileShapes, key)
		tile.Collision = ""
	default:
		return
	}
	if err := w.model.Edit(d); err != nil {
		w.report(err)
		return
	}
	w.status("Collision updated. Use Save to write the sprite document.")
	w.refresh()
}

func (w *Workspace) paintTileShape(dst *image.RGBA, tile v.Tile, size matrix.Vec2) {
	cfg := grid.GridEntityData{CellSize: size}
	state := &w.tiles
	loop, err := cfg.TileOutline(w.doc, tilemap.Cell{Tile: tile.ID, Rotation: state.turns * 90, FlipX: state.flipX, FlipY: state.flipY})
	if err != nil {
		return
	}
	screen := func(p matrix.Vec2) matrix.Vec2 { return w.view.screen(matrix.Vec2{p[0], size[1] - p[1]}) }
	for i, p := range loop.Points {
		if !loop.Closed && i+1 == len(loop.Points) {
			break
		}
		a, b := screen(p), screen(loop.Points[(i+1)%len(loop.Points)])
		canvasLine(dst, a, b, color.RGBA{83, 255, 121, 255}, 1)
	}
}

func canvasLine(dst *image.RGBA, a, b matrix.Vec2, tint color.RGBA, half int) {
	delta := b.Subtract(a)
	axis := 0
	if matrix.Abs(delta[1]) > matrix.Abs(delta[0]) {
		axis = 1
	}
	if delta[axis] == 0 {
		return
	}
	// Walk only pixels on screen, even for highly magnified frames.
	end := min(pixel(max(a[axis], b[axis])), []int{dst.Bounds().Dx(), dst.Bounds().Dy()}[axis])
	for j := max(0, pixel(min(a[axis], b[axis]))); j <= end; j++ {
		q := a.Add(delta.Scale((matrix.Float(j) - a[axis]) / delta[axis]))
		x, y := pixel(q[0]), pixel(q[1])
		if half == 0 {
			dst.SetRGBA(x, y, tint)
		} else {
			fill(dst, image.Rect(x-half, y-half, x+half+1, y+half+1), tint)
		}
	}
}
