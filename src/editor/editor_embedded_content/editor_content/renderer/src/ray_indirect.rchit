#version 460
#extension GL_EXT_ray_tracing : require
#extension GL_EXT_buffer_reference_uvec2 : require
#include "ray_material.glsl"
#include "ray_indirect_payload.glsl"
layout(location=0) rayPayloadInEXT IndirectHit payload;
hitAttributeEXT vec2 bary;
void main() {
    payload.surface = rayMaterial(uint(gl_InstanceID), uint(gl_PrimitiveID), bary,
                                  gl_WorldToObjectEXT, gl_WorldRayDirectionEXT);
    payload.distanceToHit = gl_HitTEXT;
}
