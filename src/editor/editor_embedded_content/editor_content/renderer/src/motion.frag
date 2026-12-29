#version 450
#include "inc_ui_paint.inl"

layout(location=0) in vec3 local;
layout(location=1) in vec2 gradient;
layout(location=2) flat in vec3 mode;
layout(location=3) flat in vec4 fillA;
layout(location=4) flat in vec4 fillB;
layout(location=5) flat in vec4 shape;
layout(location=6) flat in float blur;
layout(location=7) in vec2 paintPoint;
layout(binding=1) uniform sampler2D texSampler;
layout(location=0) out vec4 outColor;

float shapeDistance(vec2 p, bool ellipse) {
	vec2 extent = shape.xy;
	if (ellipse) {
		// First-order distance to the ellipse, exact for a circle.
		vec2 q = p / extent;
		float k = length(q);
		return k == 0 ? -min(extent.x, extent.y) : k * (k - 1) / length(q / extent);
	}
	vec2 q = abs(p) - extent + shape.z;
	return length(max(q, 0)) + min(max(q.x, q.y), 0) - shape.z;
}

// Mirror Kaiju's UI text coverage, including small device-pixel glyphs.
float glyphCoverage(vec2 uv, vec3 ink) {
	vec4 glyph = textureLod(texSampler, uv, 0);
	float opacity = glyph.a;
	if (shape.x != 0) {
		float median = max(min(glyph.r, glyph.g), min(max(glyph.r, glyph.g), glyph.b));
		vec2 unitRange = shape.xy / vec2(textureSize(texSampler, 0));
		vec2 pixels = 1.0 / max(fwidth(uv), vec2(0.000001));
		float range = max(0.5 * dot(unitRange, pixels), 1.0);
		opacity = clamp((median - 0.5) * range + 0.5, 0, 1);
	}
	opacity = mix(opacity, smoothstep(0, 1, opacity), 0.5);
	float light = dot(ink, vec3(0.2126, 0.7152, 0.0722));
	return opacity + 0.9 * smoothstep(0.25, 1, light) * opacity * (1 - opacity);
}

void main() {
	if (uiPaintClipped(paintPoint)) discard;
	float t = mode.y == 2 ? length(gradient) : gradient.x;
	vec4 color = mode.y == 0 ? fillA : mix(fillA, fillB, clamp(t, 0, 1));
	if (mode.x == 1 || mode.x == 2) {
		float d = shapeDistance(local.xy, mode.x == 2);
		float aa = max(length(vec2(dFdx(d), dFdy(d))), 1e-6);
		if (shape.w > 0) d = abs(d) - 0.5 * shape.w;
		if (blur > 0) {
			float distance = max(d, 0) / blur;
			color.a *= exp(-0.5 * distance * distance);
		} else {
			color.a *= clamp(0.5 - d / aa, 0, 1);
		}
	} else if (mode.x == 3) {
		// Generated images and premultiplied RGBA variants are filtered
		// before tinting. The UI blend applies source alpha afterwards.
		vec4 image = texture(texSampler, local.xy);
		if (shape.x != 0 && image.a > 0) image.rgb /= image.a;
		color *= image;
	} else if (mode.x == 4) {
		color.a *= glyphCoverage(local.xy, color.rgb);
	}
	color.a *= local.z;
	// Multiply uses DstColor * premultiplied source + (1 - alpha) * destination.
	if (mode.z == 2) color.rgb *= color.a;
	outColor = color;
}
