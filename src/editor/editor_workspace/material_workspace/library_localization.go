package material_workspace

import (
	"kaijuengine.com/localization"
	"strings"
	"sync"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
)

func presetDescription(messages *localization.Messages, id, fallback string) string {
	switch id {
	case "camera-effect":
		return messages.Label("editor.material.library.preset.camera-effect", "Full-screen pass through. Start with the previous display image.")
	case "camera-echo":
		return messages.Label("editor.material.library.preset.camera-echo", "Depth-masked feedback from the previous frame, animated by time.")
	case "rvt-writer":
		return messages.Label("editor.material.library.preset.rvt-writer", "Write surface color, world normal, roughness, specular and height into a runtime virtual texture.")
	case "rvt-receiver":
		return messages.Label("editor.material.library.preset.rvt-receiver", "Blend a surface with a runtime virtual texture near the projected material.")
	case "terrain-vt-receiver":
		return messages.Label("editor.material.library.preset.terrain-vt-receiver", "Blend a placed rock with the terrain color and roughness near contact inside a terrain projection volume.")
	case "terrain-water":
		return messages.Label("editor.material.library.preset.terrain-water", "Flowing river ripples, depth tint, whitecaps and grazing reflections from a Mesh Terrain water surface.")
	case "terrain-weights":
		return messages.Label("editor.material.library.preset.terrain-weights", "Blend rock, soil, gravel, grass, moss, snow and wetness from two Mesh Terrain weight maps.")
	case "pbr":
		return messages.Label("editor.material.library.preset.pbr", "Textured metallic, roughness, occlusion, normal and emission maps.")
	case "unlit":
		return messages.Label("editor.material.library.preset.unlit", "Texture, vertex color and artist tint without lighting.")
	case "glass":
		return messages.Label("editor.material.library.preset.glass", "Tinted transparent PBR with grazing-angle coverage.")
	case "metal":
		return messages.Label("editor.material.library.preset.metal", "Copper with directional brush marks.")
	case "plastic":
		return messages.Label("editor.material.library.preset.plastic", "Smooth cherry-red polymer.")
	case "fabric":
		return messages.Label("editor.material.library.preset.fabric", "Sapphire cloth with interlaced threads.")
	case "clear-coat":
		return messages.Label("editor.material.library.preset.clear-coat", "Lacquer approximation with a tight second glint.")
	case "toon-glass":
		return messages.Label("editor.material.library.preset.toon-glass", "Aqua glass with hard key reflections and luminous edges.")
	case "toon":
		return messages.Label("editor.material.library.preset.toon", "Three warm steps from light to shadow.")
	case "vertex-toon":
		return messages.Label("editor.material.library.preset.vertex-toon", "Keep painted mesh colors under cel shadows, highlights and a narrow rim.")
	case "painted":
		return messages.Label("editor.material.library.preset.painted", "Hard-edged reflected strokes on cel-shaded porcelain.")
	case "cel":
		return messages.Label("editor.material.library.preset.cel", "Cool graphic shadows on vermilion.")
	case "halftone":
		return messages.Label("editor.material.library.preset.halftone", "Comic print dots sized by light angle.")
	case "hatch":
		return messages.Label("editor.material.library.preset.hatch", "Diagonal pen strokes on warm paper.")
	case "water":
		return messages.Label("editor.material.library.preset.water", "Rolling foam, vertex waves and an illuminated edge.")
	case "snow":
		return messages.Label("editor.material.library.preset.snow", "Snow settling on the upper slopes of a rock.")
	case "moss":
		return messages.Label("editor.material.library.preset.moss", "Green lichen growing along stone faces.")
	case "wet":
		return messages.Label("editor.material.library.preset.wet", "Dark rain patches on glazed stone.")
	case "dust":
		return messages.Label("editor.material.library.preset.dust", "Layered grit over midnight blue paint.")
	case "rain":
		return messages.Label("editor.material.library.preset.rain", "Streaking droplets on a transparent pane.")
	case "ice":
		return messages.Label("editor.material.library.preset.ice", "Granular frost over turquoise ice.")
	case "dissolve":
		return messages.Label("editor.material.library.preset.dissolve", "Animated by the progress control, with a hot cutout edge.")
	case "hologram":
		return messages.Label("editor.material.library.preset.hologram", "Rolling cyan scan lines with an electric rim.")
	case "force-field":
		return messages.Label("editor.material.library.preset.force-field", "Pulsing lattice over a translucent force field.")
	case "heat":
		return messages.Label("editor.material.library.preset.heat", "Rippling scene color for a screen-aligned quad with screen UVs.")
	case "shield":
		return messages.Label("editor.material.library.preset.shield", "Violet energy grid crossed by scanning bands.")
	case "magic":
		return messages.Label("editor.material.library.preset.magic", "Pulsing veins of violet light on a dark core.")
	}
	return fallback
}

func effectDescription(messages *localization.Messages, id, fallback string) string {
	switch id {
	case "toon":
		return messages.Label("editor.material.library.effect.toon", "Discrete light bands with an adjustable shadow floor.")
	case "cel":
		return messages.Label("editor.material.library.effect.cel", "Two-tone shade with an art-directed shadow color.")
	case "highlight":
		return messages.Label("editor.material.library.effect.highlight", "Sharp reflection from the key light with a feathered edge.")
	case "rim":
		return messages.Label("editor.material.library.effect.rim", "View-dependent edge glow.")
	case "coat":
		return messages.Label("editor.material.library.effect.coat", "Glossy reflected key over the original finish.")
	case "halftone":
		return messages.Label("editor.material.library.effect.halftone", "Light-driven ink dots on a rotated screen.")
	case "hatch":
		return messages.Label("editor.material.library.effect.hatch", "Intersecting pen strokes in dark regions.")
	case "weave":
		return messages.Label("editor.material.library.effect.weave", "Warp and weft threads with alternating overpasses.")
	case "brushed":
		return messages.Label("editor.material.library.effect.brushed", "Anisotropic grain in UV space.")
	case "snow":
		return messages.Label("editor.material.library.effect.snow", "Noisy snow line on upward-facing surfaces.")
	case "moss":
		return messages.Label("editor.material.library.effect.moss", "Mottled growth with a preference for sheltered slopes.")
	case "wet":
		return messages.Label("editor.material.library.effect.wet", "Darkened patches with a sky sheen.")
	case "dust":
		return messages.Label("editor.material.library.effect.dust", "Fine grit accumulating on upward-facing surfaces.")
	case "rain":
		return messages.Label("editor.material.library.effect.rain", "Falling rain streaks on vertical UVs.")
	case "frost":
		return messages.Label("editor.material.library.effect.frost", "Crystalline grain with icy edges.")
	case "ripple":
		return messages.Label("editor.material.library.effect.ripple", "Travelling bands with broken white crests.")
	case "scan":
		return messages.Label("editor.material.library.effect.scan", "Travelling bright and dark bars.")
	case "shield":
		return messages.Label("editor.material.library.effect.shield", "Pulsating diamond grid over the surface.")
	case "magic":
		return messages.Label("editor.material.library.effect.magic", "A breathing, marbled vein of light.")
	}
	return fallback
}

func opDescription(messages *localization.Messages, id, fallback string) string {
	switch id {
	case "abs":
		return messages.Label("editor.material.library.op.abs", "Component-wise absolute value.")
	case "add":
		return messages.Label("editor.material.library.op.add", "Add components or translate a position.")
	case "and":
		return messages.Label("editor.material.library.op.and", "True when both inputs are true.")
	case "atan2":
		return messages.Label("editor.material.library.op.atan2", "Signed angle from the positive X axis in radians. Returns zero at the origin.")
	case "camera_depth":
		return messages.Label("editor.material.library.op.camera_depth", "Linear eye depth in world units at the original opaque pixel. Sky returns zero.")
	case "checker":
		return messages.Label("editor.material.library.op.checker", "Alternating unit squares of zero and one.")
	case "clamp":
		return messages.Label("editor.material.library.op.clamp", "Limit components to the ordered bounds.")
	case "color":
		return messages.Label("editor.material.library.op.color", "Make linear RGB from three channels.")
	case "cos":
		return messages.Label("editor.material.library.op.cos", "Cosine of angles in radians.")
	case "cross":
		return messages.Label("editor.material.library.op.cross", "Right-handed perpendicular vector.")
	case "ddx":
		return messages.Label("editor.material.library.op.ddx", "Screen-space horizontal derivative.")
	case "ddy":
		return messages.Label("editor.material.library.op.ddy", "Screen-space vertical derivative.")
	case "decode_normal":
		return messages.Label("editor.material.library.op.decode_normal", "Decode a tangent-space normal from a data texture sample.")
	case "decode_object_normal":
		return messages.Label("editor.material.library.op.decode_object_normal", "Decode an object-space normal from a data texture sample.")
	case "div":
		return messages.Label("editor.material.library.op.div", "Divide by nonzero components or by a scalar.")
	case "dot":
		return messages.Label("editor.material.library.op.dot", "Inner product of vectors in matching spaces.")
	case "equal":
		return messages.Label("editor.material.library.op.equal", "Test for exact equality.")
	case "exp":
		return messages.Label("editor.material.library.op.exp", "Natural exponential of each component.")
	case "floor":
		return messages.Label("editor.material.library.op.floor", "Round down to integral values.")
	case "fract":
		return messages.Label("editor.material.library.op.fract", "Distance above the next lower or equal integer.")
	case "frame_delta":
		return messages.Label("editor.material.library.op.frame_delta", "Elapsed shader seconds since the previous frame. Zero on reset.")
	case "fresnel":
		return messages.Label("editor.material.library.op.fresnel", "View-dependent rim mask with an adjustable exponent.")
	case "fwidth":
		return messages.Label("editor.material.library.op.fwidth", "Sum of the absolute screen derivatives.")
	case "gradient":
		return messages.Label("editor.material.library.op.gradient", "Horizontal gradient clamped to zero through one.")
	case "greater":
		return messages.Label("editor.material.library.op.greater", "Test whether a exceeds b.")
	case "history_color":
		return messages.Label("editor.material.library.op.history_color", "Previous frame's complete camera stack at this UV. Falls back to previous_pass when history is invalid.")
	case "history_valid":
		return messages.Label("editor.material.library.op.history_valid", "True when a previous frame is available for this view.")
	case "index":
		return messages.Label("editor.material.library.op.index", "Global invocation X index as a float.")
	case "length":
		return messages.Label("editor.material.library.op.length", "Euclidean vector length.")
	case "less":
		return messages.Label("editor.material.library.op.less", "Test whether a is less than b.")
	case "light":
		return messages.Label("editor.material.library.op.light", "Incident light direction and intensity.")
	case "light_direction":
		return messages.Label("editor.material.library.op.light_direction", "World-space direction toward the light.")
	case "light_intensity":
		return messages.Label("editor.material.library.op.light_intensity", "Linear RGB light intensity.")
	case "log":
		return messages.Label("editor.material.library.op.log", "Natural logarithm of positive components.")
	case "luminance":
		return messages.Label("editor.material.library.op.luminance", "Rec. 709 luminance of a linear color.")
	case "make_uv":
		return messages.Label("editor.material.library.op.make_uv", "Make texture coordinates from two scalars.")
	case "max":
		return messages.Label("editor.material.library.op.max", "Component-wise maximum.")
	case "min":
		return messages.Label("editor.material.library.op.min", "Component-wise minimum.")
	case "mix":
		return messages.Label("editor.material.library.op.mix", "Linear interpolation by a scalar weight.")
	case "mul":
		return messages.Label("editor.material.library.op.mul", "Multiply components, scale a vector or apply a matrix.")
	case "noise":
		return messages.Label("editor.material.library.op.noise", "Smooth two-dimensional lattice value noise.")
	case "normal":
		return messages.Label("editor.material.library.op.normal", "World-space surface normal.")
	case "normalize":
		return messages.Label("editor.material.library.op.normalize", "Unit vector along a nonzero direction.")
	case "not":
		return messages.Label("editor.material.library.op.not", "Reverse a boolean.")
	case "object_normal":
		return messages.Label("editor.material.library.op.object_normal", "Unit mesh normal before skinning and world transforms. Multiply by a distance to offset position.")
	case "one_minus":
		return messages.Label("editor.material.library.op.one_minus", "Subtract each component from one.")
	case "or":
		return messages.Label("editor.material.library.op.or", "True when at least one input is true.")
	case "pixel_size":
		return messages.Label("editor.material.library.op.pixel_size", "One pixel in normalized screen coordinates.")
	case "polar_uv":
		return messages.Label("editor.material.library.op.polar_uv", "Around (0.5, 0.5), U is the angle in turns plus 0.5 and V is the distance from the center.")
	case "position":
		return messages.Label("editor.material.library.op.position", "Object-space mesh position.")
	case "pow":
		return messages.Label("editor.material.library.op.pow", "Raise each nonnegative base to its exponent.")
	case "previous_pass":
		return messages.Label("editor.material.library.op.previous_pass", "Bilinear display RGB from the preceding camera pass. Coordinates clamp at edges.")
	case "project":
		return messages.Label("editor.material.library.op.project", "Transform a world position to homogeneous clip space.")
	case "reflect":
		return messages.Label("editor.material.library.op.reflect", "Reflect an incident ray around a unit normal.")
	case "refract":
		return messages.Label("editor.material.library.op.refract", "Refract an incoming ray using the ratio of refractive indices.")
	case "rgb":
		return messages.Label("editor.material.library.op.rgb", "Interpret the first three components as linear RGB.")
	case "rotate_uv":
		return messages.Label("editor.material.library.op.rotate_uv", "Rotate coordinates around (0.5, 0.5).")
	case "rvt_attributes":
		return messages.Label("editor.material.library.op.rvt_attributes", "Sample runtime virtual texture attributes. Decode XY with RVT Normal. Z is roughness and W is specular.")
	case "rvt_extra":
		return messages.Label("editor.material.library.op.rvt_extra", "Sample a runtime virtual texture's mask in X and normalized displacement in Y.")
	case "rvt_normal":
		return messages.Label("editor.material.library.op.rvt_normal", "Decode the world normal in an RVT Attributes sample.")
	case "rvt_sample":
		return messages.Label("editor.material.library.op.rvt_sample", "Sample runtime virtual texture color in RGB and world height in W. Check RVT Valid before blending.")
	case "rvt_valid":
		return messages.Label("editor.material.library.op.rvt_valid", "One for a covered point inside the volume, zero for a miss.")
	case "rvt_world_normal":
		return messages.Label("editor.material.library.op.rvt_world_normal", "Normalize a world-space vector for the RVT or surface normal output.")
	case "sample":
		return messages.Label("editor.material.library.op.sample", "Sample with implicit screen derivatives.")
	case "sample_level":
		return messages.Label("editor.material.library.op.sample_level", "Sample at an explicit mip level.")
	case "saturate":
		return messages.Label("editor.material.library.op.saturate", "Clamp components to zero through one.")
	case "scale_normal_map":
		return messages.Label("editor.material.library.op.scale_normal_map", "Adjust tangent-space X and Y before decoding.")
	case "scene_color":
		return messages.Label("editor.material.library.op.scene_color", "Read linear scene color at screen coordinates.")
	case "scene_depth":
		return messages.Label("editor.material.library.op.scene_depth", "Read scene depth at screen coordinates.")
	case "screen_uv":
		return messages.Label("editor.material.library.op.screen_uv", "Normalized pixel center. Top left is (0,0).")
	case "select":
		return messages.Label("editor.material.library.op.select", "Choose between two evaluated values of the same type.")
	case "sin":
		return messages.Label("editor.material.library.op.sin", "Sine of angles in radians.")
	case "smoothstep":
		return messages.Label("editor.material.library.op.smoothstep", "Smooth transition from zero to one between increasing edges.")
	case "sqrt":
		return messages.Label("editor.material.library.op.sqrt", "Square root of nonnegative components.")
	case "srgb_to_linear":
		return messages.Label("editor.material.library.op.srgb_to_linear", "Convert sRGB channels from a raw texture to linear RGB.")
	case "step":
		return messages.Label("editor.material.library.op.step", "One where value reaches or exceeds edge, zero otherwise.")
	case "sub":
		return messages.Label("editor.material.library.op.sub", "Subtract components or find a displacement.")
	case "surface":
		return messages.Label("editor.material.library.op.surface", "Combine shaded linear RGB with opacity.")
	case "time":
		return messages.Label("editor.material.library.op.time", "Elapsed time in seconds.")
	case "transform_normal":
		return messages.Label("editor.material.library.op.transform_normal", "Apply a tangent-to-world basis and normalize.")
	case "transform_position":
		return messages.Label("editor.material.library.op.transform_position", "Transform an object position to world space.")
	case "transform_uv":
		return messages.Label("editor.material.library.op.transform_uv", "Scale, rotate about the origin and offset texture coordinates.")
	case "uv":
		return messages.Label("editor.material.library.op.uv", "Primary mesh texture coordinates.")
	case "uv1":
		return messages.Label("editor.material.library.op.uv1", "Secondary mesh texture coordinates. Interpolate for fragment sampling.")
	case "vec2":
		return messages.Label("editor.material.library.op.vec2", "Make a two-component vector.")
	case "vec3":
		return messages.Label("editor.material.library.op.vec3", "Make a three-component vector.")
	case "vec4":
		return messages.Label("editor.material.library.op.vec4", "Make a four-component vector.")
	case "vertex_color":
		return messages.Label("editor.material.library.op.vertex_color", "Mesh vertex tint and opacity.")
	case "view":
		return messages.Label("editor.material.library.op.view", "World-space direction toward the viewer.")
	case "w":
		return messages.Label("editor.material.library.op.w", "Extract component w.")
	case "world_position":
		return messages.Label("editor.material.library.op.world_position", "World position of the surface. Vertex reads the transformed input. Fragment reads the displaced surface.")
	case "x":
		return messages.Label("editor.material.library.op.x", "Extract component x.")
	case "xyz":
		return messages.Label("editor.material.library.op.xyz", "Extract the first three raw components, dropping semantic information.")
	case "y":
		return messages.Label("editor.material.library.op.y", "Extract component y.")
	case "z":
		return messages.Label("editor.material.library.op.z", "Extract component z.")
	}
	return fallback
}

func libraryHint(messages *localization.Messages, text string) string {
	switch text {
	case "Stores a normalized displacement on Extended layouts. The receiver controls its scale in world units.":
		return messages.Label("editor.material.library.hint.displacement", "Stores a normalized displacement on Extended layouts. The receiver controls its scale in world units.")
	case "Offsets the projected height along world Y. A positive offset moves the contact upward.":
		return messages.Label("editor.material.library.hint.elevation", "Offsets the projected height along world Y. A positive offset moves the contact upward.")
	case "Higher values thin the opaque outline.":
		return messages.Label("editor.material.library.hint.falloff", "Higher values thin the opaque outline.")
	case "Displace the mesh along its local Y axis.":
		return messages.Label("editor.material.library.hint.height", "Displace the mesh along its local Y axis.")
	case "Move the boundary between light and shade.":
		return messages.Label("editor.material.library.hint.layer.cel.edge", "Move the boundary between light and shade.")
	case "Higher values tighten the reflection.":
		return messages.Label("editor.material.library.hint.layer.coat.power", "Higher values tighten the reflection.")
	case "Let the coating spread onto steeper slopes.":
		return messages.Label("editor.material.library.hint.layer.dust.coverage", "Let the coating spread onto steeper slopes.")
	case "Increase to fit more marks per UV tile.":
		return messages.Label("editor.material.library.hint.layer.halftone.scale", "Increase to fit more marks per UV tile.")
	case "Soften the edge of the painted stroke.":
		return messages.Label("editor.material.library.hint.layer.highlight.softness", "Soften the edge of the painted stroke.")
	case "Use a negative speed to reverse the rain.":
		return messages.Label("editor.material.library.hint.layer.rain.speed", "Use a negative speed to reverse the rain.")
	case "Higher values narrow the glow.":
		return messages.Label("editor.material.library.hint.layer.rim.power", "Higher values narrow the glow.")
	case "Reverse direction with a negative value.":
		return messages.Label("editor.material.library.hint.layer.ripple.speed", "Reverse direction with a negative value.")
	case "Set to zero to freeze the moving bars.":
		return messages.Label("editor.material.library.hint.layer.scan.speed", "Set to zero to freeze the moving bars.")
	case "The number of light steps, rounded down.":
		return messages.Label("editor.material.library.hint.layer.toon.bands", "The number of light steps, rounded down.")
	case "Keep dark regions readable in shadow.":
		return messages.Label("editor.material.library.hint.layer.toon.shadow", "Keep dark regions readable in shadow.")
	case "Scales contact blending on Extended layouts. Zero hides the projection and one gives full coverage.":
		return messages.Label("editor.material.library.hint.mask", "Scales contact blending on Extended layouts. Zero hides the projection and one gives full coverage.")
	case "Increase to dissolve more of the surface.":
		return messages.Label("editor.material.library.hint.progress", "Increase to dissolve more of the surface.")
	case "Writes specular reflectance to Surface and Extended layouts. Read it from the receiver's Specular node.":
		return messages.Label("editor.material.library.hint.specular", "Writes specular reflectance to Surface and Extended layouts. Read it from the receiver's Specular node.")
	case "Sets the maximum fraction of projected color, roughness and normal to blend at contact.":
		return messages.Label("editor.material.library.hint.vtAmount", "Sets the maximum fraction of projected color, roughness and normal to blend at contact.")
	case "Offsets the blend height by the projected displacement times this distance in world units. Geometry stays in place.":
		return messages.Label("editor.material.library.hint.vtScale", "Offsets the blend height by the projected displacement times this distance in world units. Geometry stays in place.")
	}
	return text
}

func libraryTerm(messages *localization.Messages, text string) string {
	switch text {
	case "Camera Effect":
		return messages.Label("editor.material.controls.cameraEffect", "Camera Effect")
	case "Camera":
		return messages.Label("editor.vfx.camera", "Camera")
	case "Depth Echo":
		return messages.Label("editor.material.library.term.DepthEcho", "Depth Echo")
	case "RVT Output":
		return messages.Label("editor.material.library.term.RVTOutput", "RVT Output")
	case "Environment":
		return messages.Label("editor.stage.environment", "Environment")
	case "RVT Sample":
		return messages.Label("editor.material.library.term.RVTSample", "RVT Sample")
	case "Mesh Terrain Receiver":
		return messages.Label("editor.material.library.term.MeshTerrainReceiver", "Mesh Terrain Receiver")
	case "Mesh Terrain Water":
		return messages.Label("editor.material.library.term.MeshTerrainWater", "Mesh Terrain Water")
	case "Mesh Terrain Weights":
		return messages.Label("editor.material.library.term.MeshTerrainWeights", "Mesh Terrain Weights")
	case "Standard":
		return messages.Label("editor.settings.standard", "Standard")
	case "Unlit":
		return messages.Label("editor.vfx.unlit", "Unlit")
	case "Glass":
		return messages.Label("editor.material.library.term.Glass", "Glass")
	case "Metal":
		return messages.Label("editor.material.library.term.Metal", "Metal")
	case "Plastic":
		return messages.Label("editor.material.library.term.Plastic", "Plastic")
	case "Fabric":
		return messages.Label("editor.material.library.term.Fabric", "Fabric")
	case "Clear Coat":
		return messages.Label("editor.material.library.term.ClearCoat", "Clear Coat")
	case "Toon Glass":
		return messages.Label("editor.material.library.term.ToonGlass", "Toon Glass")
	case "Stylized":
		return messages.Label("editor.material.library.term.Stylized", "Stylized")
	case "Toon Lighting":
		return messages.Label("editor.material.library.term.ToonLighting", "Toon Lighting")
	case "Vertex Color Toon":
		return messages.Label("editor.material.library.term.VertexColorToon", "Vertex Color Toon")
	case "Painted Highlight":
		return messages.Label("editor.material.library.term.PaintedHighlight", "Painted Highlight")
	case "Cel Shading":
		return messages.Label("editor.material.library.term.CelShading", "Cel Shading")
	case "Halftone":
		return messages.Label("editor.material.library.term.Halftone", "Halftone")
	case "Cross Hatching":
		return messages.Label("editor.material.library.term.CrossHatching", "Cross Hatching")
	case "Stylized Water":
		return messages.Label("editor.material.library.term.StylizedWater", "Stylized Water")
	case "Snow":
		return messages.Label("editor.material.library.term.Snow", "Snow")
	case "Moss":
		return messages.Label("editor.material.library.term.Moss", "Moss")
	case "Wetness":
		return messages.Label("editor.material.library.term.Wetness", "Wetness")
	case "Dust":
		return messages.Label("editor.material.library.term.Dust", "Dust")
	case "Rain":
		return messages.Label("editor.material.library.term.Rain", "Rain")
	case "Ice":
		return messages.Label("editor.material.library.term.Ice", "Ice")
	case "Dissolve":
		return messages.Label("editor.material.library.term.Dissolve", "Dissolve")
	case "Effects":
		return messages.Label("editor.stage.effects", "Effects")
	case "Hologram":
		return messages.Label("editor.material.library.term.Hologram", "Hologram")
	case "Force Field":
		return messages.Label("editor.material.library.term.ForceField", "Force Field")
	case "Heat Distortion":
		return messages.Label("editor.material.library.term.HeatDistortion", "Heat Distortion")
	case "Energy Shield":
		return messages.Label("editor.material.library.term.EnergyShield", "Energy Shield")
	case "Magical Emission":
		return messages.Label("editor.material.library.term.MagicalEmission", "Magical Emission")
	case "Toon lighting":
		return messages.Label("editor.material.library.term.Toonlighting", "Toon lighting")
	case "Lighting":
		return messages.Label("editor.vfx.lighting", "Lighting")
	case "Cel shadows":
		return messages.Label("editor.material.library.term.Celshadows", "Cel shadows")
	case "Painted highlight":
		return messages.Label("editor.material.library.term.Paintedhighlight", "Painted highlight")
	case "Fresnel rim":
		return messages.Label("editor.material.library.term.Fresnelrim", "Fresnel rim")
	case "Clear coat":
		return messages.Label("editor.material.library.term.Clearcoat", "Clear coat")
	case "Print":
		return messages.Label("editor.material.library.term.Print", "Print")
	case "Cross hatching":
		return messages.Label("editor.material.library.term.Crosshatching", "Cross hatching")
	case "Fabric weave":
		return messages.Label("editor.material.library.term.Fabricweave", "Fabric weave")
	case "Surface":
		return messages.Label("editor.studio.surface", "Surface")
	case "Brushed finish":
		return messages.Label("editor.material.library.term.Brushedfinish", "Brushed finish")
	case "Weather":
		return messages.Label("editor.material.library.term.Weather", "Weather")
	case "Frost":
		return messages.Label("editor.material.library.term.Frost", "Frost")
	case "Water ripples":
		return messages.Label("editor.material.library.term.Waterripples", "Water ripples")
	case "Motion":
		return messages.Label("editor.vfx.motion", "Motion")
	case "Scan lines":
		return messages.Label("editor.material.library.term.Scanlines", "Scan lines")
	case "Energy lattice":
		return messages.Label("editor.material.library.term.Energylattice", "Energy lattice")
	case "Magical emission":
		return messages.Label("editor.material.library.term.Magicalemission", "Magical emission")
	case "Smoothness":
		return messages.Label("editor.terrain.smoothness", "Smoothness")
	case "Curve":
		return messages.Label("editor.material.library.term.Curve", "Curve")
	case "End":
		return messages.Label("editor.timeline.end", "End")
	case "Middle":
		return messages.Label("editor.studio.middle", "Middle")
	case "Middle position":
		return messages.Label("editor.material.library.term.Middleposition", "Middle position")
	case "Start":
		return messages.Label("editor.vfx.start", "Start")
	case "Gradient":
		return messages.Label("editor.material.library.term.Gradient", "Gradient")
	case "Absorption depth":
		return messages.Label("editor.material.library.term.Absorptiondepth", "Absorption depth")
	case "Water":
		return messages.Label("editor.terrain.water", "Water")
	case "Soil, Gravel, Grass, Moss":
		return messages.Label("editor.material.library.term.SoilGravelGrassMoss", "Soil, Gravel, Grass, Moss")
	case "Terrain":
		return messages.Label("editor.terrain.terrain", "Terrain")
	case "Snow, Wetness":
		return messages.Label("editor.material.library.term.SnowWetness", "Snow, Wetness")
	case "Base color":
		return messages.Label("editor.material.library.term.Basecolor", "Base color")
	case "Base Color and Alpha":
		return messages.Label("editor.material.library.term.BaseColorandAlpha", "Base Color and Alpha")
	case "Flow multiplier":
		return messages.Label("editor.material.library.term.Flowmultiplier", "Flow multiplier")
	case "Waves":
		return messages.Label("editor.material.library.term.Waves", "Waves")
	case "Wet reflectance":
		return messages.Label("editor.material.library.term.Wetreflectance", "Wet reflectance")
	case "Deep water":
		return messages.Label("editor.material.library.term.Deepwater", "Deep water")
	case "Deep opacity":
		return messages.Label("editor.material.library.term.Deepopacity", "Deep opacity")
	case "Displacement":
		return messages.Label("editor.material.library.term.Displacement", "Displacement")
	case "Dry roughness":
		return messages.Label("editor.material.library.term.Dryroughness", "Dry roughness")
	case "Height offset":
		return messages.Label("editor.material.library.term.Heightoffset", "Height offset")
	case "Emission Scale":
		return messages.Label("editor.material.library.term.EmissionScale", "Emission Scale")
	case "Emission":
		return messages.Label("editor.vfx.emission", "Emission")
	case "Edge density":
		return messages.Label("editor.material.library.term.Edgedensity", "Edge density")
	case "Body":
		return messages.Label("editor.material.library.term.Body", "Body")
	case "Feedback":
		return messages.Label("editor.material.library.term.Feedback", "Feedback")
	case "Burn line":
		return messages.Label("editor.material.library.term.Burnline", "Burn line")
	case "Whitecaps":
		return messages.Label("editor.material.library.term.Whitecaps", "Whitecaps")
	case "Fresnel exponent":
		return messages.Label("editor.material.library.term.Fresnelexponent", "Fresnel exponent")
	case "Foam tint":
		return messages.Label("editor.material.library.term.Foamtint", "Foam tint")
	case "Grass":
		return messages.Label("editor.material.library.term.Grass", "Grass")
	case "Gravel":
		return messages.Label("editor.material.library.term.Gravel", "Gravel")
	case "Wave height":
		return messages.Label("editor.material.library.term.Waveheight", "Wave height")
	case "Contrast":
		return messages.Label("editor.stage.contrast", "Contrast")
	case "Grain":
		return messages.Label("editor.material.library.term.Grain", "Grain")
	case "Terminator":
		return messages.Label("editor.material.library.term.Terminator", "Terminator")
	case "Shadow tint":
		return messages.Label("editor.material.library.term.Shadowtint", "Shadow tint")
	case "Gloss":
		return messages.Label("editor.material.library.term.Gloss", "Gloss")
	case "Reflection":
		return messages.Label("editor.material.library.term.Reflection", "Reflection")
	case "Accumulation":
		return messages.Label("editor.material.library.term.Accumulation", "Accumulation")
	case "Dust tint":
		return messages.Label("editor.material.library.term.Dusttint", "Dust tint")
	case "Patch frequency":
		return messages.Label("editor.material.library.term.Patchfrequency", "Patch frequency")
	case "Frost tint":
		return messages.Label("editor.material.library.term.Frosttint", "Frost tint")
	case "Ink":
		return messages.Label("editor.material.library.term.Ink", "Ink")
	case "Density":
		return messages.Label("editor.vfx.density", "Density")
	case "Feather":
		return messages.Label("editor.material.library.term.Feather", "Feather")
	case "Width":
		return messages.Label("editor.terrain.width", "Width")
	case "Marbling":
		return messages.Label("editor.material.library.term.Marbling", "Marbling")
	case "Pulse":
		return messages.Label("editor.material.library.term.Pulse", "Pulse")
	case "Radiance":
		return messages.Label("editor.material.library.term.Radiance", "Radiance")
	case "Moss tint":
		return messages.Label("editor.material.library.term.Mosstint", "Moss tint")
	case "Drops":
		return messages.Label("editor.material.library.term.Drops", "Drops")
	case "Fall speed":
		return messages.Label("editor.material.library.term.Fallspeed", "Fall speed")
	case "Intensity":
		return messages.Label("editor.vfx.intensity", "Intensity")
	case "Falloff":
		return messages.Label("editor.terrain.falloff", "Falloff")
	case "Rim tint":
		return messages.Label("editor.material.library.term.Rimtint", "Rim tint")
	case "Flow":
		return messages.Label("editor.terrain.flow", "Flow")
	case "Foam":
		return messages.Label("editor.material.library.term.Foam", "Foam")
	case "Frequency":
		return messages.Label("editor.vfx.frequency", "Frequency")
	case "Scan speed":
		return messages.Label("editor.material.library.term.Scanspeed", "Scan speed")
	case "Cells":
		return messages.Label("editor.vfx.cells", "Cells")
	case "Lattice":
		return messages.Label("editor.terrain.lattice", "Lattice")
	case "Clump size":
		return messages.Label("editor.material.library.term.Clumpsize", "Clump size")
	case "Fresh snow":
		return messages.Label("editor.material.library.term.Freshsnow", "Fresh snow")
	case "Bands":
		return messages.Label("editor.material.library.term.Bands", "Bands")
	case "Shadow floor":
		return messages.Label("editor.material.library.term.Shadowfloor", "Shadow floor")
	case "Darkening":
		return messages.Label("editor.material.library.term.Darkening", "Darkening")
	case "Sky sheen":
		return messages.Label("editor.material.library.term.Skysheen", "Sky sheen")
	case "Sampling":
		return messages.Label("editor.lighting.sampling", "Sampling")
	case "Mask":
		return messages.Label("editor.terrain.mask", "Mask")
	case "Metallic":
		return messages.Label("editor.material.library.term.Metallic", "Metallic")
	case "Normal":
		return messages.Label("editor.vfx.normal", "Normal")
	case "Occlusion":
		return messages.Label("editor.choices.occlusion", "Occlusion")
	case "Opacity":
		return messages.Label("editor.vfx.opacity", "Opacity")
	case "Occlusion, Roughness, Metallic":
		return messages.Label("editor.material.library.term.OcclusionRoughnessMetallic", "Occlusion, Roughness, Metallic")
	case "Progress":
		return messages.Label("editor.studio.infoProgress", "Progress")
	case "Depth range":
		return messages.Label("editor.material.library.term.Depthrange", "Depth range")
	case "Rock":
		return messages.Label("editor.material.library.term.Rock", "Rock")
	case "Rock roughness":
		return messages.Label("editor.material.library.term.Rockroughness", "Rock roughness")
	case "Contact":
		return messages.Label("editor.choices.contact", "Contact")
	case "Roughness":
		return messages.Label("editor.material.library.term.Roughness", "Roughness")
	case "Shallow water":
		return messages.Label("editor.material.library.term.Shallowwater", "Shallow water")
	case "Horizon tint":
		return messages.Label("editor.material.library.term.Horizontint", "Horizon tint")
	case "Soil":
		return messages.Label("editor.material.library.term.Soil", "Soil")
	case "Specular":
		return messages.Label("editor.material.library.term.Specular", "Specular")
	case "Distortion":
		return messages.Label("editor.vfx.distortion", "Distortion")
	case "Ripple strength":
		return messages.Label("editor.material.library.term.Ripplestrength", "Ripple strength")
	case "Terrain roughness":
		return messages.Label("editor.material.library.term.Terrainroughness", "Terrain roughness")
	case "Tint":
		return messages.Label("editor.material.library.term.Tint", "Tint")
	case "Page table":
		return messages.Label("editor.material.library.term.Pagetable", "Page table")
	case "Projection volume":
		return messages.Label("editor.material.library.term.Projectionvolume", "Projection volume")
	case "Terrain color and height":
		return messages.Label("editor.material.library.term.Terraincolorandheight", "Terrain color and height")
	case "Blend amount":
		return messages.Label("editor.material.library.term.Blendamount", "Blend amount")
	case "Blend distance":
		return messages.Label("editor.material.library.term.Blenddistance", "Blend distance")
	case "World maximum":
		return messages.Label("editor.material.library.term.Worldmaximum", "World maximum")
	case "World minimum":
		return messages.Label("editor.material.library.term.Worldminimum", "World minimum")
	case "Displacement scale":
		return messages.Label("editor.material.library.term.Displacementscale", "Displacement scale")
	case "Wet roughness":
		return messages.Label("editor.material.library.term.Wetroughness", "Wet roughness")
	case "Wind drift":
		return messages.Label("editor.material.library.term.Winddrift", "Wind drift")
	case "RVT Attributes":
		return messages.Label("editor.material.library.term.RVTAttributes", "RVT Attributes")
	case "RVT Extra":
		return messages.Label("editor.material.library.term.RVTExtra", "RVT Extra")
	case "World height":
		return messages.Label("editor.material.library.term.Worldheight", "World height")
	case "World normal":
		return messages.Label("editor.material.library.term.Worldnormal", "World normal")
	case "World position":
		return messages.Label("editor.material.library.term.Worldposition", "World position")
	case "Coverage":
		return messages.Label("editor.choices.coverage", "Coverage")
	case "Math":
		return messages.Label("editor.material.library.term.Math", "Math")
	case "Logic":
		return messages.Label("editor.material.library.term.Logic", "Logic")
	case "Trigonometry":
		return messages.Label("editor.material.library.term.Trigonometry", "Trigonometry")
	case "Patterns":
		return messages.Label("editor.material.library.term.Patterns", "Patterns")
	case "Color":
		return messages.Label("editor.vfx.color", "Color")
	case "Vector":
		return messages.Label("editor.vfx.vector", "Vector")
	case "Texture":
		return messages.Label("editor.vfx.texture", "Texture")
	case "Gradients":
		return messages.Label("editor.material.library.term.Gradients", "Gradients")
	case "Compute":
		return messages.Label("editor.material.library.term.Compute", "Compute")
	case "Interpolation":
		return messages.Label("editor.material.library.term.Interpolation", "Interpolation")
	case "Noise":
		return messages.Label("editor.terrain.noise", "Noise")
	case "Geometry":
		return messages.Label("editor.material.library.term.Geometry", "Geometry")
	case "Coordinates":
		return messages.Label("editor.material.library.term.Coordinates", "Coordinates")
	case "Transmission":
		return messages.Label("editor.field.transmission", "Transmission")
	case "Runtime Virtual Texture":
		return messages.Label("editor.content.runtimeVirtualTexture", "Runtime Virtual Texture")
	case "Scene":
		return messages.Label("editor.material.library.term.Scene", "Scene")
	case "Time":
		return messages.Label("editor.studio.time", "Time")
	case "Material":
		return messages.Label("editor.terrain.material", "Material")
	case "Baked GI":
		return messages.Label("editor.gi", "Baked GI")
	case "Mesh Terrain weights":
		return messages.Label("editor.material.library.term.MeshTerrainweights", "Mesh Terrain weights")
	case "Ramps":
		return messages.Label("editor.material.library.term.Ramps", "Ramps")
	case "Constants":
		return messages.Label("editor.material.library.term.Constants", "Constants")
	case "Use parameter":
		return messages.Label("editor.material.library.term.Useparameter", "Use parameter")
	case "New parameter":
		return messages.Label("editor.material.library.term.Newparameter", "New parameter")
	case "Project":
		return messages.Label("editor.studio.project", "Project")
	case "Vertex":
		return messages.Label("editor.terrain.vertex", "Vertex")
	case "Functions":
		return messages.Label("editor.matControls.functions", "Functions")
	case "Texture from Content":
		return messages.Label("editor.material.library.term.TexturefromContent", "Texture from Content")
	case "Import from material":
		return messages.Label("editor.material.library.term.Importfrommaterial", "Import from material")
	}
	return text
}

// Only translate captions that still match stock metadata for this identifier.
// A renamed control, a new description and a user-defined group remain verbatim.
// Cache the English identity, never localized values or editable documents.
type libraryIdentity struct {
	params map[[3]string]bool
	nodes  map[[2]string]bool
}

var libraryDefaults = sync.OnceValue(func() libraryIdentity {
	defaults := libraryIdentity{params: map[[3]string]bool{}, nodes: map[[2]string]bool{}}
	remember := func(doc m.Document) {
		for _, p := range doc.Parameters {
			for kind, text := range map[string]string{"label": p.Label, "group": p.Group, "description": p.Description} {
				if text != "" {
					defaults.params[[3]string{p.ID, kind, text}] = true
				}
			}
		}
		for _, n := range doc.Nodes {
			if n.Label != "" {
				defaults.nodes[[2]string{n.ID, n.Label}] = true
			}
		}
		for _, f := range doc.Functions {
			if f.Label != "" {
				defaults.nodes[[2]string{f.ID, f.Label}] = true
			}
		}
	}
	for _, preset := range ms.Presets() {
		if doc, err := ms.NewPreset(preset.ID); err == nil {
			remember(doc)
		}
	}
	for _, effect := range ms.Effects() {
		d := m.StockUnlit()
		if ms.AddLayer(&d, effect.ID) == nil {
			remember(d)
		}
	}
	for _, color := range []bool{true, false} {
		d := m.StockUnlit()
		if _, err := ms.AddRamp(&d, color); err == nil {
			remember(d)
		}
	}
	return defaults
})

func libraryID(id string) string {
	parts := strings.Split(id, ".")
	switch {
	case len(parts) > 1 && parts[0] == "layer":
		parts[1] = strings.TrimRight(parts[1], "0123456789")
	case strings.HasPrefix(id, "Gradient") || strings.HasPrefix(id, "Curve"):
		parts[0] = strings.TrimRight(parts[0], "0123456789")
	}
	return strings.Join(parts, ".")
}
func libraryParameter(messages *localization.Messages, id, kind, value string) string {
	if value == "" || !libraryDefaults().params[[3]string{libraryID(id), kind, value}] {
		return value
	}
	if kind == "description" {
		return libraryHint(messages, value)
	}
	return libraryTerm(messages, value)
}
func (w *Workspace) libraryName(id, name string) string {
	if name == "" || !libraryDefaults().nodes[[2]string{libraryID(id), name}] {
		return name
	}
	return libraryTerm(w.messages(), name)
}
func (w *Workspace) groupName(group string) string {
	for _, p := range w.state.Doc.Parameters {
		if p.Group == group && libraryDefaults().params[[3]string{libraryID(p.ID), "group", group}] {
			return libraryTerm(w.messages(), group)
		}
	}
	return group
}
