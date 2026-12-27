package automation

var terrainDetailFields = []luaField{opt("detail", "'operation'|'source'|'raster'|'surface'|'base'|'pins'|'placements'|'topology'"), opt("layer", "integer"), opt("index", "integer"), opt("offset", "integer"), opt("limit", "integer")}

var terrainClasses = map[string][]luaField{

	"KaijuTerrainCreate":   {opt("name", "string"), opt("mesh", "string"), opt("empty", "boolean"), opt("width", "number"), opt("depth", "number"), opt("columns", "integer"), opt("rows", "integer")},
	"KaijuTerrainSample":   {opt("path", "string"), field("vertex", "integer")},
	"KaijuTerrainPick":     {opt("path", "string"), opt("index", "integer"), opt("name", "string"), opt("center", "number[]"), field("radius", "number"), opt("lasso", "boolean")},
	"KaijuTerrainTools":    {opt("tool", "string")},
	"KaijuTerrainList":     {opt("query", "string"), opt("offset", "integer"), opt("limit", "integer")},
	"KaijuPlantEdit":       {field("action", "'single'|'paint'|'move'|'erase'|'reapply'|'fill'|'reset'"), opt("center", "number[]"), opt("radius", "number"), opt("strength", "number"), opt("candidates", "integer[]")},
	"KaijuTerrainPath":     {field("path", "string")},
	"KaijuTerrainInspect":  append([]luaField{opt("path", "string")}, terrainDetailFields...),
	"KaijuTerrainDetail":   terrainDetailFields,
	"KaijuTerrainRevision": {field("revision", "string")},
	"KaijuTerrainSave":     {field("revision", "string"), opt("path", "string")},
	"KaijuTerrainPatch":    {field("revision", "string"), field("edits", "KaijuTerrainEdit[]")},
	"KaijuTerrainEdit": {field("op", "'select'|'add'|'layer'|'up'|'down'|'nest'|'unnest'|'group'|'ungroup'|'merge'|'duplicate'|'delete'|'lock'|'hide'|'tool'|'update'|'replace'|'remove'|'operation'|'foliage'|'editFoliage'|'duplicateFoliage'|'removeFoliage'|'settings'"), opt("index", "integer"), opt("action", "string"), opt("name", "string"), opt("opacity", "number"), opt("hidden", "boolean"), opt("locked", "boolean"),
		opt("label", "string"), opt("targetLabel", "string"), opt("clear", "string[]"), opt("inputEdits", "KaijuTerrainInputEdit[]"),
		opt("blend", "'normal'|'raise'|'lower'"), opt("invertMask", "boolean"), opt("sectionsX", "integer"), opt("sectionsY", "integer"), opt("sectionsZ", "integer"), opt("maxTriangles", "integer"),
		opt("image", "string"), opt("r16Width", "integer"), opt("r16Height", "integer"), opt("edit", "KaijuPlantEdit"),
		opt("material", "string"), opt("collision", "boolean"), opt("species", "KaijuTerrainSpecies"), opt("tool", "string"), opt("mesh", "string"), opt("texture", "string"),
		opt("center", "number[]"), opt("normal", "number[]"), opt("delta", "number[]"), opt("size", "number[]"), opt("rotation", "number[]"), opt("scale", "number[]"),
		opt("radius", "number"), opt("strength", "number"), opt("falloff", "number"), opt("value", "number"), opt("frequency", "number"), opt("seed", "integer"), opt("iterations", "integer"),
		opt("segments", "integer"), opt("segmentsX", "integer"), opt("segmentsZ", "integer"), opt("otherSection", "integer"), opt("section", "integer"), opt("mode", "string"), opt("mask", "string"), opt("channel", "string"), opt("color", "number[]"),
		opt("cutter", "'box'|'cylinder'|'sphere'|'capsule'"), opt("points", "number[][]"), opt("raster", "KaijuTerrainRaster"), opt("source", "KaijuTerrainMesh"), opt("brush", "KaijuTerrainBrush")},
	"KaijuTerrainInputEdit": {
		field("kind", "'vertex'|'face'|'sample'|'pivot'|'duplicateVertex'|'removeVertex'|'addFace'|'removeFace'|'addChannel'|'removeChannel'|'recalculateNormals'"),
		opt("index", "integer"), opt("position", "number[]"), opt("normal", "number[]"), opt("normalGroup", "integer"),
		opt("uv", "number[]"), opt("color", "number[]"), opt("channel", "string"), opt("value", "number"),
		opt("pivot", "number[]"), opt("corners", "integer[]"), opt("section", "integer"),
	},
	"KaijuTerrainRaster": {field("width", "integer"), field("height", "integer"), field("values", "number[]")},
	"KaijuTerrainMesh":   {field("positions", "number[][]"), field("indices", "integer[]"), opt("sections", "integer[]"), opt("colors", "number[][]"), opt("weights", "table<string, number[]>"), opt("normals", "number[][]"), opt("normalGroups", "integer[]"), opt("pivot", "number[]"), opt("uvs", "number[][]")},
	"KaijuTerrainBrush": {opt("connected", "boolean"), opt("hitFace", "integer"), opt("profile", "string"), opt("invertMask", "boolean"), opt("planeOrigin", "number[]"), opt("sphereCenter", "number[]"), opt("snap", "number"),
		opt("side", "string"), opt("slope", "number"), opt("erosionBias", "number"), opt("smoothingBlend", "number"), opt("channels", "string"), opt("action", "string"), opt("name", "string")},
	"KaijuTerrainSpecies": {opt("mesh", "string"), opt("name", "string"), opt("material", "string"), opt("mask", "string"), opt("density", "number"), opt("spacing", "number"),
		opt("minSlope", "number"), opt("maxSlope", "number"), opt("minHeight", "number"), opt("maxHeight", "number"), opt("minScale", "number"), opt("maxScale", "number"),
		opt("offset", "number"), opt("seed", "integer"), opt("alignNormal", "boolean"), opt("randomYaw", "boolean"), opt("hidden", "boolean")},
}
