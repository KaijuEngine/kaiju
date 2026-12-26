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
	layout(binding = 2) uniform sampler2D shadowMap[3];
	layout(binding = 3) uniform samplerCube shadowCubeMap[2];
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
		float weight = clamp(pow(min(1.0, inColor.a * 10.0) + 0.01, 3.0) * 1e8 * pow(1.0 - gl_FragCoord.z * 0.9, 3.0), 1e-2, 3e3);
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
		#ifdef KAIJU_OPAQUE
		vec3 receiverPlane;
		vec2 receiverGradient;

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
			vec2 pixel = clamp(coords.xy * size, vec2(2), size - 2.0) - 0.5;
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
			#ifdef KAIJU_OPAQUE
			// Compare each opaque tap at its own point on the receiver.
			// A single centre depth stripes large planes under a low sun.
			vec2 dz = receiverGradient / size;
			taps -= vec4(dz.y, dz.x + dz.y, dz.x, 0.0) - dot(weight, dz);
			#endif
			return shadowBilinearPCF(taps, coords.z - bias, weight);
		}

		float sampleCascade(vec3 normal, vec3 lightDir, mat4 lightMatrix, sampler2D depthMap, int layer) {
			vec3 coords = (lightMatrix * vec4(fragPos, 1.0)).xyz;
			coords.xy = coords.xy * 0.5 + 0.5;
			if (any(lessThan(coords, vec3(0))) || any(greaterThan(coords, vec3(1)))) return 0.0;

			// Convert one shadow texel to normalized depth via the orthographic
			// scales. Limit slope bias on nearly grazing leaves.
			mat3 axes = transpose(mat3(lightMatrix));
			float scale = 2.0 * length(axes[2]) / max(length(axes[0]), 1e-6);
			float cosine = clamp(dot(normal, lightDir), 0.0, 1.0);
			float slope = scale * (0.25 + 1.5 * (1.0 - cosine));
			#ifdef KAIJU_OPAQUE
			vec3 plane = vec3(dot(receiverPlane, normalize(axes[0])),
				dot(receiverPlane, normalize(axes[1])), dot(receiverPlane, normalize(axes[2])));
			receiverGradient = -scale * plane.xy * sign(plane.z) / max(abs(plane.z), 0.125);
			#endif
			uint base = shadowOrigins >> (10 * layer);
			vec2 origin = vec2(base & 31u, (base >> 5u) & 31u) / 32.0;
			#ifdef KAIJU_OPAQUE
			if (layer == 0 && cascadeCount == 3) return closeCascadePCF(coords, slope, origin);
			#endif
			return cascadePCF(depthMap, coords, slope, origin);
		}

		float cascadeBlend(float depth, float start, float end) {
			float width = (end - start) * -cascadePlaneDistances.w;
			return width > 0.0 ? smoothstep(end - width, end, depth) : 0.0;
		}

		float directShadowCalculation(vec3 normal, vec3 lightDir, int lightIdx, int shadowIndex) {
			float depth = -(view * vec4(fragPos, 1.0)).z;
			// The directional light owns slots 0..cascadeCount-1. Keep each
			// split, projection and sampler together. On Adreno 660 the
			// loop-selected layer could return full sun behind a blocker
			// even when both adjacent cascades correctly read as shadowed.
			if (shadowIndex != 0 || depth < 0.0 || cascadeCount < 1) return 0.0;
			vec3 ends = cascadePlaneDistances.xyz;
			if (depth <= ends.x) {
				float s = sampleCascade(normal, lightDir, vertLights[lightIdx].matrix[0], shadowMap[0], 0);
				float t = cascadeBlend(depth, 0.0, ends.x);
				if (t == 0.0) return s;
				float next = cascadeCount > 1 ?
					sampleCascade(normal, lightDir, vertLights[lightIdx].matrix[1], shadowMap[1], 1) : 0.0;
				return mix(s, next, t);
			}
			if (cascadeCount < 2) return 0.0;
			if (depth <= ends.y) {
				float s = sampleCascade(normal, lightDir, vertLights[lightIdx].matrix[1], shadowMap[1], 1);
				float t = cascadeBlend(depth, ends.x, ends.y);
				if (t == 0.0) return s;
				float next = cascadeCount > 2 ?
					sampleCascade(normal, lightDir, vertLights[lightIdx].matrix[2], shadowMap[2], 2) : 0.0;
				return mix(s, next, t);
			}
			if (cascadeCount < 3 || depth > ends.z) return 0.0;
			float s = sampleCascade(normal, lightDir, vertLights[lightIdx].matrix[2], shadowMap[2], 2);
			return s * (1.0 - cascadeBlend(depth, ends.y, ends.z));
		}

		// The selected light can vary within a draw. Dispatch only the
		// descriptor operation to a constant slot, keeping one PCF loop per
		// light type. Shadow maps have one level, so no implicit gradients
		// are needed inside the potentially divergent switch.
		// The shadow index selects a published map, independently of the
		// scene light index. Keep the three cascade and two point slots
		// consistent with the renderer's physical allocations.
		#define KAIJU_SHADOW_SLOTS(OP) OP(0) OP(1) OP(2)

		ivec2 spotShadowSize(int slot) {
			#define KAIJU_SIZE(i) case i: return textureSize(shadowMap[i], 0);
			switch (slot) {
				KAIJU_SHADOW_SLOTS(KAIJU_SIZE)
				default: return ivec2(1);
			}
			#undef KAIJU_SIZE
		}

		float spotShadowDepth(int slot, vec2 uv) {
			#define KAIJU_SPOT(i) case i: return textureLod(shadowMap[i], uv, 0.0).r;
			switch (slot) {
				KAIJU_SHADOW_SLOTS(KAIJU_SPOT)
				default: return 1.0;
			}
			#undef KAIJU_SPOT
		}

		float pointShadowDepth(int slot, vec3 direction) {
			#define KAIJU_POINT(i) case i: return textureLod(shadowCubeMap[i], direction, 0.0).r;
			switch (slot) {
				KAIJU_POINT(0) KAIJU_POINT(1)
				default: return 1.0;
			}
			#undef KAIJU_POINT
		}
		#undef KAIJU_SHADOW_SLOTS

		float spotShadowCalculation(vec4 fragPosLightSpace, vec3 normal, vec3 lightDir, float near, float far, int lightIdx) {
			if (lightIdx < 0 || lightIdx >= MAX_LIGHTS) return 0.0;
			// Perform perspective divide
			vec3 projCoords = fragPosLightSpace.xyz / fragPosLightSpace.w;
			// Transform to [0,1] range
			projCoords.xy = projCoords.xy * 0.5 + 0.5;

			// Get depth of current fragment from light's perspective
			float currentDepth = LinearizeDepth(projCoords.z, near, far) / far;

			float bias = max(0.001 * (1.0 - dot(normal, lightDir)), 0.001);
			float slopeScale = max(0.005 * (1.0 - dot(normal, lightDir)), 0.002);
			float dzdx = dFdx(projCoords.z);
			float dzdy = dFdy(projCoords.z);
			float depthSlope = max(abs(dzdx), abs(dzdy));
			bias += slopeScale * depthSlope;
			bias = clamp(bias, 0.0001, 0.005);

			float shadow = 0.0;
			int samples = 16;
			vec2 texelSize = 1.0 / vec2(spotShadowSize(lightIdx));
			for(int i = 0; i < samples; ++i) {
				vec2 offset = poissonDisk[i] * texelSize * 1.5;  // Tune radius (1.0-2.0) for penumbra
				float pcfDepth = spotShadowDepth(lightIdx, projCoords.xy + offset);
				shadow += (currentDepth - bias) > pcfDepth ? 1.0 : 0.0;
			}
			shadow /= float(samples);
			
			if (projCoords.z > 1.0) {
				shadow = 0.0;
			}
			return shadow;
		}

		#ifdef KAIJU_POINT_PLANE
		#ifndef KAIJU_OPAQUE
		vec3 receiverPlane;
		#endif
		// Work in cyclic order (minor, minor, major) in the reflected
		// cube basis. Signed permutations preserve the square texel grid.
		vec3 pointCubeOrder(vec3 q, int axis) {
			return axis == 0 ? q.yzx : (axis == 1 ? q.zxy : q);
		}
		float pointPlaneTap(int slot, int axis, vec3 q, vec3 plane, float height,
				float nearPlane, float farPlane, float centre) {
			// Across a seam the overflowing component becomes the major
			// axis. Use the adjacent face's *actual* first texel centre.
			const float edge = 1.0 - 1.0/512.0;
			if (abs(q.x) > 1.0) {
				q.x = sign(q.x);
				q.z *= edge;
			} else if (abs(q.y) > 1.0) {
				q.y = sign(q.y);
				q.z *= edge;
			}
			float slope = dot(plane,q);
			float depth = centre;
			if (abs(slope) > 1e-5) {
				float hit = height/slope;
				if (hit > nearPlane && hit < farPlane) depth=hit;
			}
			float z = farPlane/(farPlane-nearPlane)*(1.0-nearPlane/depth);
			vec3 direction = axis == 0 ? q.zxy : (axis == 1 ? q.yzx : q);
			return z - 1.5/65535.0 > pointShadowDepth(slot,direction) ? 1.0 : 0.0;
		}
		float pointPlaneShadow(int slot, vec3 delta, float major, float nearPlane, float farPlane) {
			const vec3 reflectY = vec3(1.,-1.,1.);
			int axis = abs(delta.x)==major ? 0 : (abs(delta.y)==major ? 1 : 2);
			vec3 d = pointCubeOrder(delta*reflectY,axis);
			vec3 plane = pointCubeOrder(receiverPlane*reflectY,axis);
			float h = dot(plane,d);
			vec2 p = d.xy*(256./major) + 255.5;
			vec2 low = floor(p);
			vec2 f = p-low;
			vec2 a = (low-255.5)/256.;
			vec2 b = a+1./256.;
			vec4 w = vec4(1.-f.x,f.x,1.-f.x,f.x)*vec4(1.-f.y,1.-f.y,f.y,f.y);
			// The fourth corner in an unfolded 2x2 block has no cube
			// texel. Share its weight among the three actual corners.
			vec4 outside = vec4(greaterThan(abs(vec4(a,b)),vec4(1.)));
			vec4 corner = outside.xzxz*outside.yyww;
			w = (w+dot(corner,w)/3.)*(1.-corner);
			float side = sign(d.z);
			vec4 taps = vec4(
				pointPlaneTap(slot,axis,vec3(a,side),plane,h,nearPlane,farPlane,major),
				pointPlaneTap(slot,axis,vec3(b.x,a.y,side),plane,h,nearPlane,farPlane,major),
				pointPlaneTap(slot,axis,vec3(a.x,b.y,side),plane,h,nearPlane,farPlane,major),
				pointPlaneTap(slot,axis,vec3(b,side),plane,h,nearPlane,farPlane,major));
			return clamp(dot(w,taps),0.,1.);
		}
		#endif

		float pointShadowCalculation(vec3 fragPos, vec3 lightPos, float nearPlane, float farPlane,
				int lightIdx, vec3 normal) {
			if (lightIdx < 0 || lightIdx >= MAX_LIGHTS) return 0.0;
			vec3 delta = fragPos - lightPos;
			vec3 d = abs(delta);
			float major = max(max(d.x, d.y), d.z);
			if (major <= nearPlane || major >= farPlane) return 0.0;
			#ifdef KAIJU_POINT_PLANE
			if (dot(receiverPlane,receiverPlane)>0.5) {
				#ifdef KAIJU_POINT_HORIZON
				// The caller flips the shading normal for transmitted light.
				// Match that side even when the derivative cross is reversed.
				vec3 ng = faceforward(receiverPlane,-normal,receiverPlane);
				float area = dot(ng,-delta);
				if (area <= 0.) return 1.;
				// Bound the terminator by the projected geometric area.
				// Hermite transition with unit slope at 0 and flat at 1.
				float projected = dot(normal,-delta)*dot(ng,normal);
				float x = area/max(area,projected);
				float horizon = x*(1.+x*(1.-x));
				return 1.-horizon*(1.-pointPlaneShadow(lightIdx,delta,major,nearPlane,farPlane));
				#else
				return pointPlaneShadow(lightIdx,delta,major,nearPlane,farPlane);
				#endif
			}
			#endif
			// The six perspective depth passes store major-axis depth.
			// Match their reflected Y basis and positive-height viewport.
			float facing = clamp(dot(-normalize(delta), normal), 0.0, 1.0);
			float slope = sqrt(max(0.0, 1.0 - facing * facing)) / max(0.15, facing);
			float biased = major * (1.0 - (0.35 + slope) / 512.0);
			float z = (farPlane / (farPlane - nearPlane)) * (1.0 - nearPlane / biased);
			float sampleZ = pointShadowDepth(lightIdx, delta * vec3(1.0, -1.0, 1.0));
			return z - 1.5 / 65535.0 > sampleZ ? 1.0 : 0.0;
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
