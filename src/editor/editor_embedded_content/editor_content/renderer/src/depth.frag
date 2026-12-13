#version 460
#ifdef MASKED
layout(binding = 1) uniform sampler2D textures[1];
layout(location = 0) in vec3 uvAlpha;
#endif

void main() {
#ifdef MASKED
	if (texture(textures[0], uvAlpha.xy).a * uvAlpha.z < 0.5) discard;
#endif
}
