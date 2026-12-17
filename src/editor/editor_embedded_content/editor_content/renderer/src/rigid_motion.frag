#version 460

layout(location=0) in vec4 currentClip;
layout(location=1) in vec4 previousClip;
layout(location=0) out vec4 motion;

void main() {
	// Both projections include their own jitter. A zero previous matrix
	// marks a new placement. Zero clear values mean camera motion only.
	if (previousClip.w <= 0.0) {
		motion = vec4(0, 0, 0, -1);
		return;
	}
	vec2 delta = (previousClip.xy / previousClip.w - currentClip.xy / currentClip.w) * 0.5;
	motion = vec4(delta, previousClip.w, 1.0);
}
