#version 460
#define VERTEX_SHADER

#include "kaiju.glsl"

layout(push_constant) uniform Push {
    int CascadeIndex;
};

layout(location = LOCATION_START) in int lightIndex;
#ifdef MASKED
layout(location = LOCATION_START + 1) in float opacity;
layout(location = 0) out vec3 uvAlpha;
#endif

void main() {
#ifdef MASKED
	uvAlpha = vec3(UV0, Color.a * opacity);
#endif
	if (lightIndex < 0 || lightIndex >= MAX_LIGHTS) {
		gl_Position = vec4(2.0, 2.0, 2.0, 1.0);
		return;
	}
	mat4 fragLightSpaceMatrix = vertLights[lightIndex].matrix[CascadeIndex];
#ifdef SKINNING
	gl_Position = fragLightSpaceMatrix * skinWorldPosition();
#elif defined(KAIJU_PAGED_VERTEX)
	// Transform one position instead of composing two matrices per vertex.
	gl_Position = fragLightSpaceMatrix * (model * vec4(Position, 1.0));
#else
    gl_Position = fragLightSpaceMatrix * model * vec4(Position, 1.0);
#endif
}
