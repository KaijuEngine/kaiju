#version 450

layout(location = 0) in vec4 fragColor;
layout(location = 1) in vec4 fragBGColor;
layout(location = 2) in vec2 fragTexCoord;
layout(location = 3) in vec2 fragPxRange;
layout(location = 4) in vec2 fragTexRange;

layout(binding = 1) uniform sampler2D texSampler;

#ifdef WORLD_TEXT
#define FRAGMENT_SHADER
#include "kaiju.glsl"
#endif
#ifndef WORLD_TEXT
layout(location = 0) out vec4 outColor;
#ifdef OIT
#include "inc_default.inl"
layout(location = 1) out float reveal;
#endif
#endif

float median(float r, float g, float b) {
	return max(min(r, g), min(max(r, g), b));
}

float screenPxRange() {
	vec2 texSize = vec2(textureSize(texSampler, 0));
	vec2 unitRange = fragPxRange / texSize;
	vec2 screenTexSize = vec2(1.0) / max(fwidth(fragTexCoord), vec2(0.000001));
	return max(0.5 * dot(unitRange, screenTexSize), 1.0);
}

#ifdef CSS_PAINT
layout(location=5) in vec2 paintPoint;
#include "inc_ui_paint.inl"
#endif

void main() {
#ifdef CSS_PAINT
	if (uiPaintClipped(paintPoint)) discard;
#endif
#ifdef WORLD_TEXT
	vec3 msdfColor = texture(texSampler, fragTexCoord).rgb;
	float dist = median(msdfColor.r, msdfColor.g, msdfColor.b) - 0.5;
	float opacity = clamp(dist * screenPxRange() + 0.5, 0.0, 1.0);
#else
	// Sample the original distance field, without filtering across a
	// minified footprint. A zero range identifies a device-pixel mask.
	vec4 glyph = textureLod(texSampler, fragTexCoord, 0.0);
	float dist = median(glyph.r, glyph.g, glyph.b) - 0.5;
	float opacity = fragPxRange.x == 0.0 ? glyph.a :
		clamp(dist * screenPxRange() + 0.5, 0.0, 1.0);
	// Steepen the middle of the coverage ramp while retaining faint
	// strokes and the original half-coverage contour.
	opacity = mix(opacity, smoothstep(0.0, 1.0, opacity), 0.5);
#endif

	// A negative background alpha marks opaque cutout text. Discard the quad
	// outside the MSDF glyph boundary and write a fully opaque foreground pixel
	// inside it. This keeps text opaque even when its parent is transparent.
	if (fragBGColor.a < 0.0) {
		if (opacity < 0.5) {
			discard;
		}
#ifdef WORLD_TEXT
		processFinalColor(vec4(fragColor.rgb, 1.0));
#else
		outColor = vec4(fragColor.rgb, 1.0);
#endif
		return;
	}

#ifndef WORLD_TEXT
	// UI blending works on display-encoded colors. Light strokes lose
	// apparent weight on dark panels, particularly at small sizes. Lift
	// partial coverage for bright ink, keeping both endpoints and the
	// cutout threshold above intact.
	float brightness = dot(fragColor.rgb, vec3(0.2126, 0.7152, 0.0722));
	opacity += 0.9 * smoothstep(0.25, 1.0, brightness) * opacity * (1.0 - opacity);
#endif
	vec4 unWeightedColor = mix(fragBGColor, fragColor, opacity);
#ifdef CSS_PAINT
	if (fragBGColor.a <= 0.0) unWeightedColor = vec4(fragColor.rgb, fragColor.a * opacity);
#endif
#ifdef WORLD_TEXT
	// Match the scene accumulation scale even when mixed with PBR.
	processFinalColor(unWeightedColor);
#else
#include "inc_fragment_oit_block.inl"
#endif
}
