package automation

var terrainClasses = map[string][]luaField{

	"KaijuTerrainCreate":   {opt("name", "string"), opt("mesh", "string"), opt("empty", "boolean"), opt("width", "number"), opt("depth", "number"), opt("columns", "integer"), opt("rows", "integer")},
	"KaijuTerrainSample":   {opt("path", "string"), field("vertex", "integer")},
	"KaijuTerrainPick":     {opt("path", "string"), field("index", "integer"), opt("center", "number[]"), field("radius", "number"), opt("lasso", "boolean")},
	"KaijuPlantEdit":       {field("action", "'single'|'paint'|'move'|'erase'|'reapply'|'fill'"), opt("center", "number[]"), opt("radius", "number"), opt("strength", "number"), opt("candidates", "integer[]")},
	"KaijuTerrainPath":     {field("path", "string")},
	"KaijuTerrainInspect":  {opt("path", "string")},
	"KaijuTerrainRevision": {field("revision", "string")},
	"KaijuTerrainSave":     {field("revision", "string"), opt("path", "string")},
	"KaijuTerrainPatch":    {field("revision", "string"), field("edits", "KaijuTerrainEdit[]")},
	"KaijuTerrainEdit": {field("op", "string"), opt("index", "integer"), opt("action", "string"), opt("name", "string"), opt("opacity", "number"), opt("hidden", "boolean"), opt("locked", "boolean"),
		opt("blend", "'normal'|'raise'|'lower'"), opt("invertMask", "boolean"), opt("sectionsX", "integer"), opt("sectionsY", "integer"), opt("sectionsZ", "integer"), opt("maxTriangles", "integer"),
		opt("image", "string"), opt("r16Width", "integer"), opt("r16Height", "integer"), opt("edit", "KaijuPlantEdit"),
		opt("material", "string"), opt("collision", "boolean"), opt("species", "KaijuTerrainSpecies"), opt("tool", "string"), opt("mesh", "string"), opt("texture", "string"),
		opt("center", "number[]"), opt("normal", "number[]"), opt("delta", "number[]"), opt("size", "number[]"), opt("rotation", "number[]"), opt("scale", "number[]"),
		opt("radius", "number"), opt("strength", "number"), opt("falloff", "number"), opt("value", "number"), opt("frequency", "number"), opt("seed", "integer"), opt("iterations", "integer"),
		opt("segments", "integer"), opt("segmentsX", "integer"), opt("segmentsZ", "integer"), opt("otherSection", "integer"), opt("section", "integer"), opt("mode", "string"), opt("mask", "string"), opt("channel", "string"), opt("color", "number[]"),
		opt("cutter", "'box'|'cylinder'|'sphere'|'capsule'"), opt("points", "number[][]"), opt("raster", "table"), opt("source", "table"), opt("brush", "KaijuTerrainBrush")},
	"KaijuTerrainBrush": {opt("connected", "boolean"), opt("hitFace", "integer"), opt("profile", "string"), opt("invertMask", "boolean"), opt("planeOrigin", "number[]"), opt("sphereCenter", "number[]"), opt("snap", "number"),
		opt("side", "string"), opt("slope", "number"), opt("erosionBias", "number"), opt("smoothingBlend", "number"), opt("channels", "string"), opt("action", "string"), opt("name", "string")},
	"KaijuTerrainSpecies": {opt("mesh", "string"), opt("name", "string"), opt("material", "string"), opt("mask", "string"), opt("density", "number"), opt("spacing", "number"),
		opt("minSlope", "number"), opt("maxSlope", "number"), opt("minHeight", "number"), opt("maxHeight", "number"), opt("minScale", "number"), opt("maxScale", "number"),
		opt("offset", "number"), opt("seed", "integer"), opt("alignNormal", "boolean"), opt("randomYaw", "boolean"), opt("hidden", "boolean")},
}
