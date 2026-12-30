#define LOCATION_HEAD  8
#define LOCATION_START LOCATION_HEAD + 4
#define PI             3.14159265359
#define CUBEMAP_SIDES  6

#ifdef KAIJU_PAGED_VERTEX
	#extension GL_EXT_control_flow_attributes : require
#endif

#ifndef NR_LIGHTS
	#define NR_LIGHTS 4
#endif

#ifndef MAX_LIGHTS
	#define MAX_LIGHTS 20
#endif

#ifdef LAYOUT_ALL_LIGHT_REQUIREMENTS
	#ifndef LAYOUT_FRAG_TANGENT_VIEW_POS
		#define LAYOUT_FRAG_TANGENT_VIEW_POS LAYOUT_ALL_LIGHT_REQUIREMENTS
	#endif
	#ifndef LAYOUT_FRAG_TANGENT_FRAG_POS
		#define LAYOUT_FRAG_TANGENT_FRAG_POS LAYOUT_ALL_LIGHT_REQUIREMENTS+1
	#endif
	#ifndef LAYOUT_FRAG_LIGHT_T_POS
		#define LAYOUT_FRAG_LIGHT_T_POS LAYOUT_ALL_LIGHT_REQUIREMENTS+2
	#endif
	#ifndef LAYOUT_FRAG_LIGHT_T_DIR
		#define LAYOUT_FRAG_LIGHT_T_DIR LAYOUT_ALL_LIGHT_REQUIREMENTS+6
	#endif
	#ifndef LAYOUT_FRAG_POS_LIGHT_SPACE
		#define LAYOUT_FRAG_POS_LIGHT_SPACE LAYOUT_ALL_LIGHT_REQUIREMENTS+10
	#endif
	#ifndef LAYOUT_FRAG_LIGHT_COUNT
		#define LAYOUT_FRAG_LIGHT_COUNT LAYOUT_ALL_LIGHT_REQUIREMENTS+14
	#endif
	#ifndef LAYOUT_FRAG_LIGHT_INDEXES
		#define LAYOUT_FRAG_LIGHT_INDEXES LAYOUT_ALL_LIGHT_REQUIREMENTS+15
	#endif
#endif

#ifdef FRAGMENT_SHADER
	#define FRAG_INOUT in
#elif defined(VERTEX_SHADER)
	#define FRAG_INOUT out
#elif defined(TESS_CONTROL_SHADER) || defined(TESS_EVALUATION_SHADER)
	#define FRAG_INOUT out
#elif !defined(KAIJU_GLOBALS_ONLY)
	#error "FRAG_INOUT can only be used in vertex, fragment, or tessellation shaders"
#endif

#ifdef SAMPLER_COUNT
	layout(binding = 1) uniform sampler2D textures[SAMPLER_COUNT];
#endif

#ifdef SHADOW_SAMPLERS
	layout(binding = 2) uniform sampler2D shadowMap[MAX_LIGHTS];
	layout(binding = 3) uniform samplerCube shadowCubeMap[MAX_LIGHTS];
#endif

struct Light {
	mat4 matrix[CUBEMAP_SIDES];
	vec3 position;
	vec3 direction;
};

struct PointShadow {
	vec2 point; // X,Z
	float radius;
	float strength;
};

struct LightInfo {
	vec3 position;
	float intensity;
	vec3 direction;
	float cutoff;
	vec3 ambient;
	float outerCutoff;
	vec3 diffuse;
	float constant;
	vec3 specular;
	float linear;
	float quadratic;
	float nearPlane;
	float farPlane;
	int type;
	int shadowIndex;
	float clusterRange;
	// Name the std140 padding. MoltenVK 1.4.2 counts implicit padding twice
	// and reads everything after the array from the wrong offset.
	vec2 reserved;
};

// cameraPosition.w = [0=perspective, 1=orthographic]
layout(set = 0, binding = 0) readonly uniform UniformBufferObject {
	mat4 view;
	mat4 projection;
	mat4 uiView;
	mat4 uiProjection;
	vec4 cameraPosition;
	vec3 uiCameraPosition;
	float time;
	vec2 screenSize;
	int cascadeCount;
	// This fills the std140 gap before the next vec4. Older shaders
	// without this field read the same offsets for all other members.
	uint shadowOrigins;
	vec4 cascadePlaneDistances;
	Light vertLights[MAX_LIGHTS];
	LightInfo lightInfos[MAX_LIGHTS];
	// Sky radiances and controls. Mirrors the tail of GlobalShaderData.
	// Alpha components encode enabled, exposure multiplier, transmission
	// and extinction per metre respectively. sceneSun.xyz points to the sun.
	vec4 sceneSky;
	vec4 sceneHorizon;
	vec4 sceneGround;
	vec4 sceneSun;
	vec4 sceneSunRadiance;
	vec4 sceneIndirect;
	vec4 clusterParams;
	uvec4 clusterMasks[8];
 vec4 skyGrids[2];
 vec4 skyParams;
 vec4 skyTint;
 #include "reflection_uniforms.glsl"
 #include "atmosphere_uniforms.glsl"
 vec4 postRuntime;
 vec4 postGrade;
 vec4 postTint;
 vec4 postLens;
 uvec4 postCube[54];
#if defined(KAIJU_PIXEL_GRID) || defined(KAIJU_VIEWPORT_DISPLAY)
 vec4 pixelRect;
#endif
#ifdef KAIJU_VIEWPORT_DISPLAY
	vec4 viewportGrid;
	vec4 viewportScale;
	vec4 viewportColor;
	vec4 viewportBackground;
#endif
};

////////////////////////////////////////////////////////////////////////////////
// Vertex shader layouts
////////////////////////////////////////////////////////////////////////////////

// Camera depth is raw in the attachment. Use forward depth only for
// effects authored in near=0, far=1 space, never for depth reconstruction.
bool cameraReversedZ() { return projection[2][2] > 0.0; }
float cameraForwardDepth(float z) { return cameraReversedZ() ? 1.0 - z : z; }
bool cameraHasDepth(float z) { return cameraReversedZ() ? z > 0.0 : z < 1.0; }
bool cameraBehind(float z, float other) { return cameraReversedZ() ? z < other : z > other; }

#ifdef VERTEX_SHADER
	#ifdef SKINNING
		layout(set = 0, binding = 4) readonly buffer SkinnedSSBO {
			// One (first column, joint count, 0, 0) per visible instance,
			// then the packed world matrices as four columns each.
			uvec4 skinData[];
		};
	#endif

	layout (location = 0) in vec3 Position;
	layout (location = 1) in vec3 Normal;
	layout (location = 2) in vec4 Tangent;
	layout (location = 3) in vec2 UV0;
	layout (location = 4) in vec4 Color;
	layout (location = 5) in ivec4 JointIds;
	layout (location = 6) in vec4 JointWeights;
	layout (location = 7) in vec3 MorphTarget;

	#ifdef KAIJU_PAGED_VERTEX
		// SplitStaticTail aligns the absolute source word offset to a mat4.
		// Keep host loads behind a branch for cold pages only.
		layout(location = LOCATION_HEAD) in uint modelWord;
		layout(std430, set = 1, binding = 0) readonly buffer LocalModels { mat4 localModels[]; };
		layout(std430, set = 1, binding = 1) readonly buffer HostModels { mat4 hostModels[]; };
		mat4 pagedModel() {
			uint index = (modelWord & 0x7fffffffu) >> 4;
			[[branch]] if ((modelWord & 0x80000000u) != 0u) return hostModels[index];
			return localModels[index];
		}
		#define model pagedModel()
	#else
		layout(location = LOCATION_HEAD) in mat4 model;
	#endif
#endif

#ifdef LAYOUT_VERT_COLOR
	layout(location = LOCATION_START+LAYOUT_VERT_COLOR) in vec4 color;
#endif
#ifdef LAYOUT_VERT_METALLIC
	layout(location = LOCATION_START+LAYOUT_VERT_METALLIC) in float metallic;
#endif
#ifdef LAYOUT_VERT_ROUGHNESS
	layout(location = LOCATION_START+LAYOUT_VERT_ROUGHNESS) in float roughness;
#endif
#ifdef LAYOUT_VERT_EMISSIVE
	layout(location = LOCATION_START+LAYOUT_VERT_EMISSIVE) in float emissive;
#endif
#ifdef LAYOUT_VERT_METALLIC_ROUGHNESS_EMISSIVE_ALBEDO
	layout(location = LOCATION_START+LAYOUT_VERT_METALLIC_ROUGHNESS_EMISSIVE_ALBEDO) in vec4 meRoEmAo;
#endif
#ifdef LAYOUT_VERT_LIGHT_IDS
	layout(location = LOCATION_START+LAYOUT_VERT_LIGHT_IDS) in int lightIds[NR_LIGHTS];
#endif
#ifdef LAYOUT_VERT_UVS
	layout(location = LOCATION_START+LAYOUT_VERT_UVS) in vec4 uvs;
#endif
#ifdef LAYOUT_VERT_FLAGS
	layout(location = LOCATION_START+LAYOUT_VERT_FLAGS) in uint flags;
#endif
#ifdef LAYOUT_VERT_FRUSTUM_PROJECTION
	layout(location = LOCATION_START+LAYOUT_VERT_FRUSTUM_PROJECTION) in mat4 frustumProjection;
#endif

#ifdef LAYOUT_FRAG_COLOR
	layout(location = LAYOUT_FRAG_COLOR) FRAG_INOUT vec4 fragColor;
#endif
#ifdef LAYOUT_FRAG_POS
	layout(location = LAYOUT_FRAG_POS) FRAG_INOUT vec3 fragPos;
#endif
#ifdef LAYOUT_FRAG_TEX_COORDS
	layout(location = LAYOUT_FRAG_TEX_COORDS) FRAG_INOUT vec2 fragTexCoords;
#endif
#ifdef LAYOUT_FRAG_VIEW_DIR
	layout(location = LAYOUT_FRAG_VIEW_DIR) FRAG_INOUT vec3 fragViewDir;
#endif
#ifdef LAYOUT_FRAG_NORMAL
	layout(location = LAYOUT_FRAG_NORMAL) FRAG_INOUT vec3 fragNormal;
#endif
#ifdef LAYOUT_FRAG_TANGENT_VIEW_POS
	layout(location = LAYOUT_FRAG_TANGENT_VIEW_POS) FRAG_INOUT vec3 fragTangentViewPos;
#endif
#ifdef LAYOUT_FRAG_TANGENT_FRAG_POS
	layout(location = LAYOUT_FRAG_TANGENT_FRAG_POS) FRAG_INOUT vec3 fragTangentFragPos;
#endif
#ifdef LAYOUT_FRAG_LIGHT_COUNT
	layout(location = LAYOUT_FRAG_LIGHT_COUNT) FRAG_INOUT flat int fragLightCount;
#endif
#ifdef LAYOUT_FRAG_LIGHT_T_POS
	layout(location = LAYOUT_FRAG_LIGHT_T_POS) FRAG_INOUT vec3 fragLightTPos[NR_LIGHTS];
#endif
#ifdef LAYOUT_FRAG_LIGHT_T_DIR
	layout(location = LAYOUT_FRAG_LIGHT_T_DIR) FRAG_INOUT vec3 fragLightTDir[NR_LIGHTS];
#endif
#ifdef LAYOUT_FRAG_POS_LIGHT_SPACE
	layout(location = LAYOUT_FRAG_POS_LIGHT_SPACE) FRAG_INOUT vec4 fragPosLightSpace[NR_LIGHTS];
#endif
#ifdef LAYOUT_FRAG_LIGHT_INDEXES
	layout(location = LAYOUT_FRAG_LIGHT_INDEXES) FRAG_INOUT flat int fragLightIndexes[NR_LIGHTS];
#endif
#ifdef LAYOUT_FRAG_METALLIC
	layout(location = LAYOUT_FRAG_METALLIC) FRAG_INOUT float fragMetallic;
#endif
#ifdef LAYOUT_FRAG_ROUGHNESS
	layout(location = LAYOUT_FRAG_ROUGHNESS) FRAG_INOUT float fragRoughness;
#endif
#ifdef LAYOUT_FRAG_EMISSIVE
	layout(location = LAYOUT_FRAG_EMISSIVE) FRAG_INOUT float fragEmissive;
#endif
#ifdef LAYOUT_FRAG_FLAGS
	layout(location = LAYOUT_FRAG_FLAGS) FRAG_INOUT flat uint fragFlags;
#endif
#ifdef LAYOUT_FRAG_WORLD_POS
	layout(location = LAYOUT_FRAG_WORLD_POS) FRAG_INOUT vec3 fragWorldPos;
#endif

#ifdef FRAGMENT_SHADER
	layout(location = 0) out vec4 outColor;
	#ifdef OIT
		layout(location = 1) out float reveal;
	#elif defined(HAS_GBUFFER)
		layout(location = 1) out vec4 outPosition;
		layout(location = 2) out vec4 outNormal;
	#endif
#endif

////////////////////////////////////////////////////////////////////////////////
// Vertex shader helper functions
////////////////////////////////////////////////////////////////////////////////

#ifdef VERTEX_SHADER
	vec3 transformPoint(mat4 mat, vec3 point) {
		vec4 pt0 = vec4(point.xyz, 1.0);
		vec4 res = mat * pt0;
		vec3 v3 = res.xyz;
		return v3 / -res.w;
	}

	#ifdef SKINNING
	#include "skin_matrix.glsl"
	#endif

	mat4 skinMatrix() {
	#ifdef SKINNING
		return skinMatrix(skinData[gl_InstanceIndex].xy);
	#else
		return mat4(1.0);
	#endif
	}

	vec4 skinWorldPosition() {
		return skinMatrix() * vec4(Position, 1.0);
	}

	vec4 worldPosition() {
	#ifdef SKINNING
		return skinWorldPosition();
	#else
		return model * vec4(Position, 1.0);
	#endif
	}

	void calcVertexLightInformation() {
	#if defined(LAYOUT_FRAG_LIGHT_COUNT) && defined(LAYOUT_FRAG_LIGHT_T_POS) && defined(LAYOUT_FRAG_LIGHT_T_DIR) && defined(LAYOUT_FRAG_POS_LIGHT_SPACE) && defined(LAYOUT_FRAG_LIGHT_INDEXES) && defined(LAYOUT_FRAG_LIGHT_COUNT) && defined(LAYOUT_FRAG_TANGENT_VIEW_POS) && defined(LAYOUT_FRAG_TANGENT_FRAG_POS) && defined(LAYOUT_FRAG_NORMAL)
		mat3 nmlMat = transpose(inverse(mat3(model)));
		vec3 N = normalize(nmlMat * Normal);
		vec3 T = nmlMat * Tangent.xyz;
		if (dot(T, T) <= 0.00000001) {
			vec3 up = abs(N.z) < 0.999 ? vec3(0.0, 0.0, 1.0) : vec3(0.0, 1.0, 0.0);
			T = normalize(cross(up, N));
		} else {
			T = normalize(T);
			// re-orthogonalize T with respect to N
			T = normalize(T - dot(T, N) * N);
		}
		// then retrieve perpendicular vector B with the cross product of T and N
		vec3 B = cross(N, T) * (Tangent.w < 0.0 ? -1.0 : 1.0);
		mat3 TBN = transpose(mat3(T, B, N));
		fragLightCount = 0;
		for (int i = 0; i < NR_LIGHTS; ++i) {
			int idx = lightIds[i];
			if (idx < 0) {
				continue;
			}
			idx = min(idx, MAX_LIGHTS - 1);
			fragLightTPos[fragLightCount] = TBN * vertLights[idx].position;
			fragLightTDir[fragLightCount] = TBN * normalize(vertLights[idx].direction);
			//vec4 fragPosViewSpace = view * vec4(fragPos, 1.0);
			//float depthValue = abs(fragPosViewSpace.z);
			//int layer = -1;
			//for (int i = 0; i < cascadeCount; ++i) {
			//	if (depthValue < cascadePlaneDistances[i]) {
			//		layer = i;
			//		break;
			//	}
			//}
			//if (layer == -1) {
			//	layer = cascadeCount;
			//}
			fragPosLightSpace[fragLightCount] = vertLights[idx].matrix[0] * vec4(fragPos, 1.0);
			fragLightIndexes[fragLightCount] = idx;
			fragLightCount++;
		}
		fragTangentViewPos = TBN * cameraPosition.xyz;
		fragTangentFragPos = TBN * fragPos;
		fragNormal = N;
	#endif
	}

	void writeTexCoords() {
		#ifdef LAYOUT_FRAG_TEX_COORDS
			#ifdef LAYOUT_VERT_UVS
				vec2 uv = UV0;
				uv *= uvs.zw;
				uv.y += (1.0 - uvs.w) - uvs.y;
				uv.x += uvs.x;
				fragTexCoords = uv;
			#else
				fragTexCoords = UV0;
			#endif
		#endif
	}

	void writeStandardUIPosition() {
		vec4 wp = worldPosition();
		gl_Position = uiProjection * uiView * wp;
	}

	void writeStandardPosition() {
	#ifdef BILLBOARD
		vec4 centerWorld = model * vec4(0.0, 0.0, 0.0, 1.0);
		vec3 camRight = vec3(view[0].x, view[1].x, view[2].x);
		vec3 camUp    = vec3(view[0].y, view[1].y, view[2].y);
		vec3 offset = camRight * Position.x + camUp * Position.y;
		vec4 worldPos = centerWorld + vec4(offset, 0.0);
		vec4 camSpace = view * worldPos;
		#ifdef LAYOUT_FRAG_WORLD_POS
			fragWorldPos = camSpace.xyz;
		#endif
		#ifdef LAYOUT_FRAG_POS
			fragPos = camSpace.xyz;
		#endif
		gl_Position = projection * camSpace;
	#else
		vec4 wp = worldPosition();
		#ifdef LAYOUT_FRAG_WORLD_POS
			fragWorldPos = wp.xyz;
		#endif
		#ifdef LAYOUT_FRAG_POS
			fragPos = wp.xyz;
		#endif
		gl_Position = projection * view * wp;
	#endif
	}
#endif

////////////////////////////////////////////////////////////////////////////////
// Fragment shader helper functions
////////////////////////////////////////////////////////////////////////////////
#if defined(FRAGMENT_SHADER) || defined(KAIJU_CAMERA_COMPUTE)
	vec3 pbrSrgbToLinear(vec3 color) {
		color = max(color, vec3(0.0));
		// Base color and emission use sRGB bytes in UNORM textures.
		return mix(pow((color + 0.055) / 1.055, vec3(2.4)), color / 12.92,
			lessThanEqual(color, vec3(0.04045)));
	}

	vec3 pbrLinearToSrgb(vec3 color) {
		vec3 c = max(color, vec3(0.0));
		return mix(1.055 * pow(c, vec3(1.0 / 2.4)) - 0.055,
			12.92 * c, lessThanEqual(c, vec3(0.0031308)));
	}

	vec3 pbrAcesTonemap(vec3 color) {
		vec3 x = clamp(color, vec3(0.0), vec3(65504.0));
		return clamp((x * (2.51 * x + 0.03)) / (x * (2.43 * x + 0.59) + 0.14), 0.0, 1.0);
	}

#endif
#ifdef FRAGMENT_SHADER
	const vec2 poissonDisk[16] = vec2[](
		vec2(-0.94201624, -0.39906216),
		vec2(0.94558609, -0.76890725),
		vec2(-0.094184101, -0.92938870),
		vec2(0.34495938, 0.29387760),
		vec2(-0.91588581, 0.45771432),
		vec2(-0.81544232, -0.87912464),
		vec2(-0.38277543, 0.27676845),
		vec2(0.97484398, 0.75648379),
		vec2(0.44323325, -0.97511554),
		vec2(0.53742981, -0.47373420),
		vec2(-0.26496911, -0.41893023),
		vec2(0.79197514, 0.19090188),
		vec2(-0.24188840, 0.99706507),
		vec2(-0.81409955, 0.91437590),
		vec2(0.19984126, 0.78641367),
		vec2(0.14383161, -0.14100790)
	);

	// array of offset direction for sampling
	const vec3 pointSamplingDiskGrid[20] = vec3[] (
		vec3(1, 1,  1), vec3( 1, -1,  1), vec3(-1, -1,  1), vec3(-1, 1,  1),
		vec3(1, 1, -1), vec3( 1, -1, -1), vec3(-1, -1, -1), vec3(-1, 1, -1),
		vec3(1, 1,  0), vec3( 1, -1,  0), vec3(-1, -1,  0), vec3(-1, 1,  0),
		vec3(1, 0,  1), vec3(-1,  0,  1), vec3( 1,  0, -1), vec3(-1, 0, -1),
		vec3(0, 1,  1), vec3( 0, -1,  1), vec3( 0, -1, -1), vec3( 0, 1, -1)
	);

	#ifdef HAS_GBUFFER
		void processGBuffer(vec3 nml) {
		#ifndef OIT
			outPosition = vec4(fragPos, uintBitsToFloat(fragFlags | 0x40000000u));
			outNormal = vec4(nml, 0.0);
		#endif
		}
	#endif

	void processFinalColor(vec4 inColor) {
	#ifdef OIT
		reveal = inColor.a;
		if (reveal < 0.001) {
			discard;
		}
		float weight = clamp(pow(min(1.0, inColor.a * 10.0) + 0.01, 3.0) * 1e8 * pow(1.0 - cameraForwardDepth(gl_FragCoord.z) * 0.9, 3.0), 1e-2, 3e3);
		// Common scaling cancels in the resolve and leaves FP16 headroom
		// for bright surfaces behind multiple layers of transparency.
		if (sceneSky.w > 0.0) weight *= 1.0 / 3000.0;
		outColor = vec4(inColor.rgb * inColor.a, inColor.a) * weight;
	#else
		if (inColor.a < (1.0 - 0.001)) {
			discard;
		}
		outColor = inColor;
	#endif
	}

	float LinearizeDepth(float depth, float near, float far) {
		float z = depth * 2.0 - 1.0; // Back to NDC 
		return (2.0 * near * far) / (far + near - z * (far - near));
	}

	vec3 fresnelSchlick(float cosTheta, vec3 F0) {
		return F0 + (1.0 - F0) * pow(max(1.0 - cosTheta, 0.0), 5.0);
	}

	float distributionGGX(vec3 N, vec3 H, float fragRoughness) {
		float a      = fragRoughness*fragRoughness;
		float a2     = a*a;
		float NdotH  = max(dot(N, H), 0.0);
		float NdotH2 = NdotH*NdotH;
		float num   = a2;
		float denom = (NdotH2 * (a2 - 1.0) + 1.0);
		denom = PI * denom * denom;
		return num / denom;
	}

	float geometrySchlickGGX(float NdotV, float fragRoughness) {
		float r = (fragRoughness + 1.0);
		float k = (r*r) / 8.0;
		float num   = NdotV;
		float denom = NdotV * (1.0 - k) + k;
		return num / denom;
	}

	float geometrySmith(vec3 N, vec3 V, vec3 L, float fragRoughness) {
		float NdotV = max(dot(N, V), 0.0);
		float NdotL = max(dot(N, L), 0.0);
		float ggx2  = geometrySchlickGGX(NdotV, fragRoughness);
		float ggx1  = geometrySchlickGGX(NdotL, fragRoughness);
		return ggx1 * ggx2;
	}

	#ifdef SHADOW_SAMPLERS
		// Bilinear PCF compares four actual depths, avoiding interpolation
		// between unrelated foreground and background depths on foliage.
		#include "shadow_filter.glsl"
		#if defined(KAIJU_RECEIVER_PLANE) || defined(KAIJU_OPAQUE)
		vec3 receiverPlane;
		vec2 receiverGradient;
		vec2 receiverOffset;

		// Evaluate before alpha rejection or light-dependent control flow.
		// Interpolated and normal-mapped normals do not describe the depth
		// slope of the triangle that was rasterized into the shadow map.
		void setShadowReceiverPlane(vec3 dx, vec3 dy) {
			vec3 face = cross(dx, dy);
			receiverPlane = face * inversesqrt(max(dot(face, face), 1e-30));
		}
		#endif

		#ifdef KAIJU_OPAQUE
		// The four depths in a gather are ordered (01, 11, 10, 00).
		// Shift the receiver plane to the first texel of each 2x2 block.
		float closeShadowBlock(vec2 uv, vec2 texel, vec2 offset, vec4 reference,
				vec2 dz, vec2 wx, vec2 wy) {
			vec4 taps = textureGather(shadowMap[0], uv + offset * texel);
			vec4 hits = vec4(lessThan(taps, reference + dot(offset, dz)));
			return dot(hits, wx.xyyx * wy.yyxx);
		}

		float closeCascadePCF(vec3 coords, float depthSlope, vec2 origin) {
			vec2 size = vec2(textureSize(shadowMap[0], 0));
			vec2 texel = 1.0 / size;
			// Keep all 16 taps inside the logical map before ring wrapping.
			vec2 pixel = clamp(coords.xy * size + receiverOffset, vec2(2), size - 2.0) - 0.5;
			vec2 uv = (floor(pixel) + 1.0) * texel + origin;
			vec2 f = fract(pixel);
			vec2 dz = receiverGradient * texel;
			float bias = 1.5 / 65535.0 + depthSlope * texel.x;
			vec4 ref = coords.z - bias - dot(f, dz) + vec4(dz.y, dz.x + dz.y, dz.x, 0.0);

			// Bilinearly translate a [1 2 1] tent along each axis. Both
			// sets of weights sum to four regardless of sub-texel position.
			vec4 x = vec4(1.0 - f.x, 2.0 - f.x, 1.0 + f.x, f.x);
			vec4 y = vec4(1.0 - f.y, 2.0 - f.y, 1.0 + f.y, f.y);
			return (
				closeShadowBlock(uv, texel, vec2(-1,-1), ref, dz, x.xy, y.xy) +
				closeShadowBlock(uv, texel, vec2( 1,-1), ref, dz, x.zw, y.xy) +
				closeShadowBlock(uv, texel, vec2(-1, 1), ref, dz, x.xy, y.zw) +
				closeShadowBlock(uv, texel, vec2( 1, 1), ref, dz, x.zw, y.zw)
			) / 16.0;
		}
		#endif
		float cascadePCF(sampler2D depthMap, vec3 coords, float depthSlope, vec2 origin) {
			vec2 size = vec2(textureSize(depthMap, 0));
			#if defined(KAIJU_RECEIVER_PLANE) || defined(KAIJU_OPAQUE)
			coords.xy += receiverOffset / size;
			#endif
			vec2 uv = clamp(coords.xy, 1.0 / size, 1.0 - 1.0 / size);
			vec2 pixel = uv * size - 0.5;
			vec2 weight = fract(pixel);
			// Gather at the centre of the selected four texels. Hardware
			// rounding near a texel boundary can otherwise shift the
			// footprint by one while our bilinear weights stay unchanged.
			uv = (floor(pixel) + 1.0) / size;
			float bias = 1.5 / 65535.0 + depthSlope / size.x;
			// Clamp in logical space. The repeat sampler then wraps each of
			// the four taps independently at the physical attachment seam.
			vec4 taps = textureGather(depthMap, uv + origin);
			#if defined(KAIJU_RECEIVER_PLANE) || defined(KAIJU_OPAQUE)
			// Compare all four taps at their texel centres on the receiver.
			// This applies even when alpha prevents early depth testing.
			vec2 dz = receiverGradient / size;
			taps -= vec4(dz.y, dz.x + dz.y, dz.x, 0.0) - dot(weight, dz);
			#endif
			return shadowBilinearPCF(taps, coords.z - bias, weight);
		}

		float sampleCascade(vec3 normal, vec3 lightDir, int lightIdx, int shadowIndex, int layer) {
			mat4 lightMatrix = vertLights[lightIdx].matrix[layer];
			vec3 coords = (lightMatrix * vec4(fragPos, 1.0)).xyz;
			coords.xy = coords.xy * 0.5 + 0.5;
			if (any(lessThan(coords, vec3(0))) || any(greaterThan(coords, vec3(1)))) return 0.0;

			// Convert one shadow texel to normalized depth via the orthographic
			// scales. Limit slope bias on nearly grazing leaves.
			mat3 axes = transpose(mat3(lightMatrix));
			float scale = 2.0 * length(axes[2]) / max(length(axes[0]), 1e-6);
			float cosine = clamp(dot(normal, lightDir), 0.0, 1.0);
			float slope = scale * (0.25 + 1.5 * (1.0 - cosine));
			#if defined(KAIJU_RECEIVER_PLANE) || defined(KAIJU_OPAQUE)
			vec3 plane = vec3(dot(receiverPlane, normalize(axes[0])),
				dot(receiverPlane, normalize(axes[1])), dot(receiverPlane, normalize(axes[2])));
			receiverGradient = -scale * plane.xy * sign(plane.z) / max(abs(plane.z), 0.125);
			// Near a silhouette the plane becomes parallel to the light ray.
			// Move the footprint out along the projected normal by at most
			// one texel where the bounded gradient cannot follow the surface.
			receiverOffset = plane.xy * sign(dot(receiverPlane, normal)) *
				(1.0 - smoothstep(0.0, 0.25, abs(plane.z)));
			#endif
			// Cascade choice varies within a draw. Keep descriptor indices
			// constant so devices without nonuniform indexing can use CSM.
			uint base = shadowOrigins >> (10 * layer);
			vec2 origin = vec2(base & 31u, (base >> 5u) & 31u) / 32.0;
			switch (shadowIndex + layer) {
				case 0:
					#ifdef KAIJU_OPAQUE
					if (cascadeCount == 3) return closeCascadePCF(coords, slope, origin);
					#endif
					return cascadePCF(shadowMap[0], coords, slope, origin);
				case 1: return cascadePCF(shadowMap[1], coords, slope, origin);
				case 2: return cascadePCF(shadowMap[2], coords, slope, origin);
				default: return 0.0;
			}
		}

		float directShadowCalculation(vec3 normal, vec3 lightDir, int lightIdx, int shadowIndex) {
			float depth = -(view * vec4(fragPos, 1.0)).z;
			int count = min(cascadeCount, 3);
			int layer = 0;
			while (layer < count && depth > cascadePlaneDistances[layer]) ++layer;
			if (layer >= count || depth < 0.0) return 0.0;
			float shadow = sampleCascade(normal, lightDir, lightIdx, shadowIndex, layer);
			float fraction = -cascadePlaneDistances.w;
			if (fraction <= 0.0) return shadow;
			float end = cascadePlaneDistances[layer];
			float start = layer == 0 ? 0.0 : cascadePlaneDistances[layer-1];
			float fade = end - (end - start) * fraction;
			if (depth <= fade) return shadow;
			float next = layer+1 < count ? sampleCascade(normal, lightDir, lightIdx, shadowIndex, layer+1) : 0.0;
			return mix(shadow, next, smoothstep(fade, end, depth));
		}

		float spotShadowCalculation(vec4 fragPosLightSpace, vec3 normal, vec3 lightDir, float near, float far, int lightIdx) {
			// Perform perspective divide
			vec3 projCoords = fragPosLightSpace.xyz / fragPosLightSpace.w;
			// Transform to [0,1] range
			projCoords.xy = projCoords.xy * 0.5 + 0.5;

			// Get closest depth value from light's perspective
			// (using [0,1] range fragPosLight as coords)
			float closestDepth = texture(shadowMap[lightIdx], projCoords.xy).r;

			// Get depth of current fragment from light's perspective
			float currentDepth = projCoords.z;

			closestDepth = LinearizeDepth(closestDepth, near, far) / far;
			currentDepth = LinearizeDepth(currentDepth, near, far) / far;

			float bias = max(0.001 * (1.0 - dot(normal, lightDir)), 0.001);
			float slopeScale = max(0.005 * (1.0 - dot(normal, lightDir)), 0.002);
			float dzdx = dFdx(projCoords.z);
			float dzdy = dFdy(projCoords.z);
			float depthSlope = max(abs(dzdx), abs(dzdy));
			bias += slopeScale * depthSlope;
			bias = clamp(bias, 0.0001, 0.005);

			float shadow = 0.0;
			int samples = 16;
			vec2 texelSize = 1.0 / vec2(textureSize(shadowMap[lightIdx], 0));
			for(int i = 0; i < samples; ++i) {
				vec2 offset = poissonDisk[i] * texelSize * 1.5;  // Tune radius (1.0-2.0) for penumbra
				float pcfDepth = texture(shadowMap[lightIdx], projCoords.xy + offset).r;
				shadow += (currentDepth - bias) > pcfDepth ? 1.0 : 0.0;
			}
			shadow /= float(samples);
			
			if (projCoords.z > 1.0) {
				shadow = 0.0;
			}
			return shadow;
		}

		float pointShadowCalculation(vec3 fragPos, vec3 lightPos, float far, int lightIdx, vec3 normal) {
			vec3 delta = fragPos - lightPos;
			float currentDepth = length(delta);
			float shadow = 0.0;
			//float bias = 0.15;
			float bias = 0.15 + (1.0 - dot(normalize(delta), normal)) * 0.1;
			int samples = 20;
			float diskRadius = (currentDepth / far) / 25.0;
			for (int i = 0; i < samples; ++i) {
				float closestDepth = texture(shadowCubeMap[lightIdx], delta + pointSamplingDiskGrid[i] * diskRadius).r;
				closestDepth *= far;   // undo mapping [0;1]
				if ((currentDepth - bias) > closestDepth)
					shadow += 1.0;
			}
			shadow /= float(samples);
			return shadow;
		}
	#endif
#endif

vec2 vec2Round(vec2 v) {
	return vec2(round(v.x), round(v.y));
}

vec3 vec3Round(vec3 v) {
	return vec3(round(v.x), round(v.y), round(v.z));
}

vec4 vec4Round(vec4 v) {
	return vec4(round(v.x), round(v.y), round(v.z), round(v.w));
}
