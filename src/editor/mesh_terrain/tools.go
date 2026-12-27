package mesh_terrain

import "slices"

// Tool IDs are persisted in terrain documents and used by Lua.
type Tool struct {
	Group string `json:"group"`
	ID    string `json:"id"`
	Name  string `json:"name"`
}

var palette = []Tool{
	{"Create", "rectangle", "Rectangle"},
	{"Create", "heightmap", "Import Heightmap"},
	{"Create", "drawSpline", "Draw Spline"},
	{"Create", "pattern", "Pattern"},
	{"Edit", "convert", "Convert Mesh"},
	{"Edit", "expand", "Expand"},
	{"Edit", "split", "Split"},
	{"Edit", "stitch", "Stitch"},
	{"Edit", "merge", "Merge"},
	{"Edit", "resection", "Resection"},
	{"Edit", "pivot", "Edit Pivot"},
	{"Edit", "transform", "Bake Transform"},
	{"Edit", "editAttributes", "Edit Attributes"},
	{"Edit", "duplicate", "Duplicate"},
	{"Sculpt", "offset", "SculptN"},
	{"Sculpt", "move", "Move"},
	{"Sculpt", "smooth", "Smooth"},
	{"Sculpt", "pinch", "Pinch"},
	{"Sculpt", "flatten", "Flatten"},
	{"Sculpt", "erase", "Erase"},
	{"Sculpt", "heightSculpt", "Height Sculpt"},
	{"Sculpt", "heightSmooth", "Height Smooth"},
	{"Sculpt", "heightFlatten", "Height Flatten"},
	{"Sculpt", "slopeErode", "Slope Erode"},
	{"Sculpt", "inflate", "Inflate"},
	{"Sculpt", "pull", "Pull"},
	{"Sculpt", "pullSharp", "Pull Sharp"},
	{"Sculpt", "twist", "Twist"},
	{"Sculpt", "scale", "Scale"},
	{"Sculpt", "smoothFill", "Smooth Fill"},
	{"Sculpt", "planeBrush", "Plane"},
	{"Sculpt", "sculptView", "Sculpt View"},
	{"Sculpt", "sculptMax", "Sculpt Max"},
	{"Paint", "paint", "Attribute Paint"},
	{"Paint", "vertexPaint", "Vertex Paint"},
	{"Paint", "paintSmooth", "Smooth Paint"},
	{"Paint", "paintErase", "Erase Paint"},
	{"Paint", "attribute", "Attribute Editor"},
	{"Modifiers", "mesh", "Mesh"},
	{"Modifiers", "texture", "Texture"},
	{"Modifiers", "spline", "Spline"},
	{"Modifiers", "water", "Water"},
	{"Modifiers", "brush", "Brush"},
	{"Modifiers", "noise", "Noise"},
	{"Modifiers", "boolean", "Boolean"},
	{"Modifiers", "remesh", "Remesh"},
	{"Modifiers", "splineRemesh", "Spline Remesh"},
	{"Modifiers", "lattice", "Lattice"},
	{"Modifiers", "patch", "Patch"},
	{"Shapes", "box", "Box"},
	{"Shapes", "sphere", "Sphere"},
	{"Shapes", "cylinder", "Cylinder"},
	{"Shapes", "capsule", "Capsule"},
	{"Shapes", "cone", "Cone"},
	{"Shapes", "torus", "Torus"},
	{"Shapes", "plane", "Rectangle"},
	{"Shapes", "disc", "Disc"},
	{"Shapes", "arrow", "Arrow"},
	{"Shapes", "stairs", "Stairs"},
}

func Tools() []Tool { return slices.Clone(palette) }

func toolGroup(id string) string {
	if id == "pcgWrite" {
		return "Modifiers"
	}
	for _, t := range palette {
		if t.ID == id {
			return t.Group
		}
	}
	return ""
}
