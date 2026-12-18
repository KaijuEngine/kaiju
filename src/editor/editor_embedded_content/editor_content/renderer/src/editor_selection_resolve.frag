#version 450

layout(input_attachment_index = 0, binding = 0) uniform usubpassInput selection;
layout(location = 0) out vec4 outPosition;

void main() {
	uint flags = subpassLoad(selection).r;
	if (flags == 0u) discard;
	// The pipeline writes only the flag channel of opaque.position.
	outPosition = vec4(0.0, 0.0, 0.0, uintBitsToFloat(flags));
}
