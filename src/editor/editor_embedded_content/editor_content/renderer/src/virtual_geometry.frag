#version 460
layout(push_constant) uniform Patch {
    vec4 color;
    mat4 rasterToWorld;
} patchData;
layout(location = 0) out vec4 outColor;
layout(location = 1) out vec4 outPosition;
layout(location = 2) out vec4 outNormal;

void main() {
    // The original vertex shader's varyings depend on the material. Undo
    // perspective division here so every variant supplies a real surface.
    vec3 world = (patchData.rasterToWorld * vec4(gl_FragCoord.xyz / gl_FragCoord.w, 1)).xyz;
    vec3 face = cross(dFdy(world), dFdx(world));
    outColor = patchData.color;
    // Same occupied bit as processGBuffer. Empty pixels receive sky fog and grid.
    outPosition = vec4(world, uintBitsToFloat(0x40000000u));
    outNormal = vec4(face * inversesqrt(max(dot(face, face), 1e-30)), 0);
}
