// Include after kaiju.glsl in a motion vertex shader. shaderMotionFrame.pack
// shares the last submitted GPULightInfo array across the view's motion draws.
// The second header word's y offset is zero while lighting is unchanged.
#ifndef KAIJU_MOTION_LIGHT
#define KAIJU_MOTION_LIGHT
LightInfo motionLight(uint recordBase, uint index) {
    uint header = 5u + 2u * uint(gl_InstanceIndex);
    uint base = skinData[header + 1u].y;
    if (base == 0u || recordBase == skinData[header].x) return lightInfos[index];
    uint at = base + 7u * index;
    LightInfo l;
    l.position = uintBitsToFloat(skinData[at].xyz);
    l.intensity = uintBitsToFloat(skinData[at].w);
    l.direction = uintBitsToFloat(skinData[at + 1u].xyz);
    l.cutoff = uintBitsToFloat(skinData[at + 1u].w);
    l.ambient = uintBitsToFloat(skinData[at + 2u].xyz);
    l.outerCutoff = uintBitsToFloat(skinData[at + 2u].w);
    l.diffuse = uintBitsToFloat(skinData[at + 3u].xyz);
    l.constant = uintBitsToFloat(skinData[at + 3u].w);
    l.specular = uintBitsToFloat(skinData[at + 4u].xyz);
    l.linear = uintBitsToFloat(skinData[at + 4u].w);
    l.quadratic = uintBitsToFloat(skinData[at + 5u].x);
    l.nearPlane = uintBitsToFloat(skinData[at + 5u].y);
    l.farPlane = uintBitsToFloat(skinData[at + 5u].z);
    l.type = int(skinData[at + 5u].w);
    l.shadowIndex = int(skinData[at + 6u].x);
    l.clusterRange = uintBitsToFloat(skinData[at + 6u].y);
    return l;
}
#endif
