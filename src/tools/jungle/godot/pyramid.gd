extends Node3D

# Matched input for src/integration_testing/integration_test_jungle_ruins.go.
const ZIP_SHA := "f6b44e81af0515161eb9e2a5cf6f7c24bb82beda439fb8e82c4e5ad479881bee"
const MODEL := "Pyramid_EmitterShell"
const TRIANGLES := 303580
const WARMUP := 120
const FRAMES := 360
const SIZE := Vector2i(1280, 720)
const SUN_ENERGY := 4.0 / PI

var root := OS.get_environment("KAIJU_JUNGLE").replace("\\", "/")
var output := OS.get_environment("KAIJU_JUNGLE_OUTPUT").replace("\\", "/")
var camera := Camera3D.new()
var center: Vector3
var frame := -WARMUP
var last_usec: int
var first_draw: int
var samples := PackedInt64Array()


func linked(nodes: Dictionary, source: Dictionary, socket: String, port: String) -> Dictionary:
	var link = source.get("inputs", {}).get(socket)
	if link is Dictionary and link.get("output") == port:
		return nodes.get(link.node, {})
	return {}


func texture_for(node: Dictionary) -> ImageTexture:
	var path: String = node.get("path", "")
	if node.get("type") != "TEX_IMAGE" or not path.begins_with("JungleRuins/textures/Pyramid/") \
			or path != path.simplify_path() or path.contains("\\"):
		return null
	var image := Image.load_from_file(root.path_join(path))
	if image == null or image.is_empty():
		return null
	image.convert(Image.FORMAT_RGBA8)
	if image.generate_mipmaps() != OK:
		return null
	return ImageTexture.create_from_image(image)


func pbr(material: Dictionary) -> StandardMaterial3D:
	var nodes := {}
	var active := {}
	for node in material.nodes:
		nodes[node.name] = node
		if node.type == "OUTPUT_MATERIAL" and node.get("is_active_output", false):
			active = node
	var shader := linked(nodes, active, "Surface", "BSDF")
	var normal := linked(nodes, shader, "Normal", "Normal")
	# This particular asset has zero metallic and no alpha or emission maps.
	if shader.get("type") != "BSDF_PRINCIPLED" or shader.inputs.Metallic != 0 \
			or material.alphaLinked or normal.get("space") != "TANGENT":
		return null
	var m := StandardMaterial3D.new()
	m.albedo_texture = texture_for(linked(nodes, shader, "Base Color", "Color"))
	m.normal_enabled = true
	m.normal_texture = texture_for(linked(nodes, normal, "Color", "Color"))
	m.roughness_texture_channel = BaseMaterial3D.TEXTURE_CHANNEL_RED
	m.roughness_texture = texture_for(linked(nodes, shader, "Roughness", "Color"))
	if not (m.albedo_texture and m.normal_texture and m.roughness_texture):
		return null
	return m


func load_pyramid() -> ArrayMesh:
	var manifest = JSON.parse_string(FileAccess.get_file_as_string(root.path_join("scene.json")))
	if not manifest is Dictionary or manifest.get("version") != 1 \
			or manifest.get("sourceSHA256") != ZIP_SHA or not manifest.blender.begins_with("5.3."):
		return null
	var mesh := {}
	for item in manifest.meshes:
		if item.name == MODEL:
			mesh = item
			break
	if mesh.get("triangles") != TRIANGLES or mesh.sections.size() != 19 or mesh.uvLayers.is_empty():
		return null
	var file := FileAccess.open(root.path_join("meshes.bin"), FileAccess.READ)
	if file == null:
		return null
	var stride: int = 6 + 2 * mesh.uvLayers.size()
	var words := int(mesh.corners) * stride
	file.seek(int(mesh.offset))
	var data := file.get_buffer(words * 4).to_float32_array()
	var indices := file.get_buffer(TRIANGLES * 12).to_int32_array()
	if data.size() != words or indices.size() != TRIANGLES * 3:
		return null
	center = (Vector3(mesh.low[0], mesh.low[1], mesh.low[2]) + Vector3(mesh.high[0], mesh.high[1], mesh.high[2])) * 0.5
	var result := ArrayMesh.new()
	var start := 0
	for section in mesh.sections:
		var end := start + 3 * int(section.triangles)
		var material := pbr(manifest.materials[int(section.material)])
		if not material or end <= start or end > indices.size():
			return null
		var surface := SurfaceTool.new()
		surface.begin(Mesh.PRIMITIVE_TRIANGLES)
		surface.set_material(material)
		# Godot uses clockwise front faces. Reverse winding, keep split normals
		# and invert the first UV layer's V exactly as jungle.Scene.Geometry.
		for i in range(start, end, 3):
			for j in range(i + 2, i - 1, -1):
				var at := indices[j] * stride
				if at < 0 or at + stride > words:
					return null
				surface.set_normal(Vector3(data[at + 3], data[at + 4], data[at + 5]))
				surface.set_uv(Vector2(data[at + 6], 1.0 - data[at + 7]))
				surface.add_vertex(Vector3(data[at], data[at + 1], data[at + 2]))
		surface.generate_tangents()
		surface.index()
		surface.commit(result)
		start = end
	if start != indices.size() or result.get_surface_count() != 19:
		return null
	return result


func pose(i: int) -> void:
	var a := deg_to_rad(float(i) + 30.0)
	camera.position = center + Vector3(sin(a) * 64.0, 17.0, cos(a) * 64.0)
	camera.look_at(center)


func _ready() -> void:
	set_process(false)
	if not root.is_absolute_path() or not output.is_absolute_path() or DirAccess.make_dir_recursive_absolute(output) != OK:
		push_error("Set KAIJU_JUNGLE and KAIJU_JUNGLE_OUTPUT to absolute paths.")
		get_tree().quit(1)
		return
	var pyramid := MeshInstance3D.new()
	pyramid.mesh = load_pyramid()
	if not pyramid.mesh or not RenderingServer.get_rendering_device():
		push_error("The Blender 5.3 pyramid asset and a Vulkan renderer are required.")
		get_tree().quit(1)
		return
	add_child(pyramid)
	var sun := DirectionalLight3D.new()
	add_child(sun)
	sun.look_at(Vector3(-0.7, -1, -0.45))
	sun.light_energy = SUN_ENERGY
	sun.shadow_enabled = true
	sun.directional_shadow_mode = DirectionalLight3D.SHADOW_PARALLEL_4_SPLITS
	sun.directional_shadow_max_distance = 180
	var env := Environment.new()
	env.background_mode = Environment.BG_COLOR
	# Godot tone maps the background too. Approximate Kaiju's display-space clear.
	env.background_color = Color(0.30, 0.37, 0.44)
	env.ambient_light_source = Environment.AMBIENT_SOURCE_COLOR
	env.ambient_light_color = Color(0.25, 0.27, 0.31).linear_to_srgb()
	env.tonemap_mode = Environment.TONE_MAPPER_ACES
	env.tonemap_exposure = 0.69
	camera.environment = env
	camera.fov = 43.0
	camera.near = 0.1
	camera.far = 180.0
	add_child(camera)
	camera.make_current()
	pose(0)
	samples.resize(FRAMES * 2)
	set_process(true)


func summary(times: PackedInt64Array) -> Dictionary:
	times.sort()
	var result := {"Frames": times.size(), "MaxMS": times[-1] / 1000.0}
	for p in [50, 95, 99, 99.9]:
		var key := "MedianMS" if p == 50 else "P" + str(p).replace(".", "") + "MS"
		result[key] = times[ceili(p * times.size() / 100.0) - 1] / 1000.0
	return result


func _process(_delta: float) -> void:
	var now := Time.get_ticks_usec()
	if frame == 0:
		first_draw = Engine.get_frames_drawn()
	elif frame > 0 and frame <= FRAMES * 2:
		samples[frame - 1] = now - last_usec
	last_usec = now
	if frame >= FRAMES and frame < FRAMES * 2:
		pose(frame - FRAMES)
	elif frame == FRAMES * 2:
		if Engine.get_frames_drawn() - first_draw != FRAMES * 2:
			push_error("Skipped draws during the measured interval")
			get_tree().quit(1)
			return
		pose(0)
	elif frame == FRAMES * 2 + 8:
		set_process(false)
		if not save_results():
			push_error("Could not capture the 1280 x 720 pyramid or write results")
			get_tree().quit(1)
			return
		get_tree().quit()
	frame += 1


func save_results() -> bool:
	var visible := get_viewport().get_render_info(Viewport.RENDER_INFO_TYPE_VISIBLE, Viewport.RENDER_INFO_PRIMITIVES_IN_FRAME)
	var shadows := get_viewport().get_render_info(Viewport.RENDER_INFO_TYPE_SHADOW, Viewport.RENDER_INFO_PRIMITIVES_IN_FRAME)
	if visible != TRIANGLES or shadows < TRIANGLES:
		push_error("Incomplete pyramid draw: %d visible, %d shadow primitives" % [visible, shadows])
		return false
	var image := get_viewport().get_texture().get_image()
	if not image or image.get_size() != SIZE or DisplayServer.window_get_vsync_mode() != DisplayServer.VSYNC_MAILBOX:
		return false
	if image.save_png(output.path_join("godot-pyramid.png")) != OK:
		return false
	var report := {
		"Engine": Engine.get_version_info().string,
		"GPU": RenderingServer.get_video_adapter_name(),
		"VisiblePrimitives": visible, "ShadowPrimitives": shadows,
		"SourceSHA256": ZIP_SHA, "Model": MODEL, "Triangles": TRIANGLES, "Sections": 19,
		"Width": SIZE.x, "Height": SIZE.y, "Warmup": WARMUP,
		"FOV": camera.fov, "Near": camera.near, "Far": camera.far,
		"Mailbox": true, "TAA": get_viewport().use_taa, "MSAA": get_viewport().msaa_3d,
		"ShadowSplits": 4, "SunEnergy": SUN_ENERGY, "Exposure": camera.environment.tonemap_exposure,
		"ShadowAtlas": ProjectSettings.get_setting("rendering/lights_and_shadows/directional_shadow/size"),
		"Idle": summary(samples.slice(0, FRAMES)), "Orbit": summary(samples.slice(FRAMES)),
		"WallSamplesUS": Array(samples),
	}
	var file := FileAccess.open(output.path_join("godot-pyramid.json"), FileAccess.WRITE)
	if not file:
		return false
	file.store_string(JSON.stringify(report, "\t"))
	file.close()
	print("Godot Jungle pyramid wall times (ms) ", report.Idle, " ", report.Orbit)
	return true
