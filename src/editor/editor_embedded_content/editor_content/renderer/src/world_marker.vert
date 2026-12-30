#version 460

#include "inc_vertex.inl"

layout(location = 12) in vec4 color;
layout(location = 13) in vec4 style;
layout(location = 14) in uint pickID;

layout(location = 0) out vec2 uv;
layout(location = 1) flat out vec4 markerStyle;
layout(location = 2) flat out vec4 tint;
#ifdef MARKER_PICK
layout(location = 3) flat out uint id;
#endif

void main() {
	// Give the selection ring room outside the icon without shrinking
	// the glyph or increasing overdraw on ordinary markers.
	float extent = (int(style.w) & 1) != 0 ? 1.35 : 1.0;
	uv = (UV0 - 0.5) * extent + 0.5;
	markerStyle = style;
	tint = color;
	vec4 center = projection * view * model[3];
#ifdef MARKER_PICK
	id = pickID;
	// Keep the normal clip limits. Clickable see-through markers sort
	// ahead of scene geometry while preserving their relative depths.
	if (style.z < 1.5 && center.z >= 0.0 && center.z <= center.w)
		center.z = cameraReversedZ() ? mix(center.w, center.z, 0.001) : center.z * 0.001;
#endif
	// Pixel offsets are relative to this camera's target, including split
	// panes. Multiplying by W cancels perspective division for the icon.
	center.xy += vec2(Position.x, -Position.y) * (2.0 * extent * style.y / screenSize) * center.w;
	gl_Position = center;
}
