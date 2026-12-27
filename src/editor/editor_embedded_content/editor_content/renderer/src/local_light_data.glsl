// Packed by LocalLightGrid. Addresses are uint32 word offsets.
layout(std430, set = 0, binding = 12) readonly buffer LocalLightData {
    uint words[];
} localLights;

vec4 localVec4(uint i) {
    return uintBitsToFloat(uvec4(localLights.words[i], localLights.words[i+1u],
        localLights.words[i+2u], localLights.words[i+3u]));
}

mat4 localProjection(uint i) {
    return mat4(localVec4(i), localVec4(i+4u), localVec4(i+8u), localVec4(i+12u));
}
