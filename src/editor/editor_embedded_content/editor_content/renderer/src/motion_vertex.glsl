// Include after kaiju.glsl with VERTEX_SHADER and SKINNING defined and
// vec4 motionPoint(uint recordBase, uvec2 joints, vec4 eyeTime) returning
// a displaced world position. Both poses use the same mesh attributes.
layout(location = 0) out vec4 currentClip;
layout(location = 1) out vec4 previousClip;

// All offsets are vec4 indices. The first five words contain the last
// submitted camera, followed by two words per draw instance. A zero
// previous record rejects history without reading an unbound pose.
void main() {
    uint at = 5u + 2u * uint(gl_InstanceIndex);
    uvec4 header = skinData[at];
    vec4 point = motionPoint(header.x, header.zw, vec4(cameraPosition.xyz, time));
    gl_Position = projection * view * point;
    currentClip = gl_Position;
    if (header.y == 0u) {
        previousClip = vec4(0.0);
        return;
    }
    uvec2 previousJoints = uvec2(skinData[at + 1u].x, header.w);
    mat4 previousVP = skinJoint(uvec2(0u, 1u), 0);
    previousClip = previousVP * motionPoint(header.y, previousJoints, uintBitsToFloat(skinData[4]));
}
