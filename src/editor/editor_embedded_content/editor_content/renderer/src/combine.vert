#version 460

#include "inc_vertex.inl"

layout(location = LOCATION_START) in vec4 color;

layout(location = 0) out vec4 fragColor;
layout(location = 1) out vec2 fragTexCoords;
layout(location = 2) flat out vec4 cameraArea;

void main() {
	fragColor = Color * color;
	fragTexCoords = UV0;
	cameraArea = vec4(model[3].xy, model[0][0], model[1][1]);
	vec3 pos = vec3(Position.x, -Position.y, Position.z) * 2.0;
	gl_Position = vec4(pos, 1.0);
}
