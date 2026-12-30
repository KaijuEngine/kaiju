#version 460
#include "inc_default.inl"

layout(binding = 1) uniform sampler2D atlas[1];
layout(location = 0) in vec2 uv;
layout(location = 1) flat in vec4 markerStyle;
layout(location = 2) flat in vec4 tint;
#ifdef MARKER_PICK
layout(location = 3) flat in uint id;
layout(location = 0) out uint outID;
#else
layout(input_attachment_index = 0, binding = 2) uniform subpassInput opaqueDepth;
layout(location = 0) out vec4 outColor;
#endif

void main() {
	// A 128px cell encodes +/-16 texels. Negative distances lie outside.
	float size = markerStyle.y;
	vec2 cell = clamp(uv, vec2(0.5 / 128.0), vec2(1.0 - 0.5 / 128.0));
	float columns = float(textureSize(atlas[0], 0).x) / 128.0;
	vec2 coord = vec2((cell.x + markerStyle.x) / columns, cell.y);
	float dist = (textureLod(atlas[0], coord, 0.0).r - 0.5) * (size * 0.25);
	float edge = dist + max(1.0, size / 24.0);
	int state = int(markerStyle.w);
	bool selected = (state & 1) != 0;
	float ring = selected ? max(0.8, size * 0.035) - abs(length(uv - 0.5) * size - size * 0.55) : -2.0;
#ifdef MARKER_PICK
	if (id == 0u || max(edge,ring) < 0.0 || tint.a <= 0.0) discard;
	outID = id;
#else
	float alpha = smoothstep(-0.65, 0.65, max(edge,ring)) * tint.a;
	if (alpha <= 0.0) discard;
	if (markerStyle.z > 0.5 && cameraBehind(gl_FragCoord.z, subpassLoad(opaqueDepth).x)) {
		if (markerStyle.z > 1.5) discard;
		alpha *= 0.25;
	}
	vec3 accent = vec3(1.0, 0.42, 0.18);
	vec3 fill = (state & 2) != 0 ? accent : tint.rgb;
	vec3 rgb = mix(vec3(0.028, 0.038, 0.055), fill, smoothstep(-0.54, 0.54, dist));
	outColor = vec4(ring > edge ? accent : rgb, alpha);
#endif
}
