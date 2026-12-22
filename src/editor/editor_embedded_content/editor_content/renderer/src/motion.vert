#version 450
#include "inc_vertex.inl"
#include "inc_ui_paint.inl"

// See packVertex in engine/motion/gpu.go. Only the clip intersections,
// path coverage, UVs and gradient coordinates need interpolation.
layout(location=0) out vec3 local;
layout(location=1) out vec2 gradient;
layout(location=2) flat out vec3 mode;
layout(location=3) flat out vec4 fillA;
layout(location=4) flat out vec4 fillB;
layout(location=5) flat out vec4 shape;
layout(location=6) flat out float blur;
layout(location=7) out vec2 paintPoint;

void main() {
	vec4 point = uiPaintModel(model) * vec4(Position.x, -Position.y, 0, 1);
	paintPoint = point.xy;
	gl_Position = uiProjection * uiView * point;
	local = vec3(UV0, Position.z);
	gradient = MorphTarget.xy;
	blur = MorphTarget.z;
	fillA = Color;
	fillB = Tangent;
	shape = JointWeights;
	mode = Normal;
}
