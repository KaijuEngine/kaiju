#version 460
#extension GL_EXT_nonuniform_qualifier : require

layout(set = 2, binding = 5) uniform texture2DArray layers[3];
layout(set = 2, binding = 0) uniform sampler nearestSampler;
layout(set = 0, binding = 5, rgba32f) uniform writeonly image2D dst;
layout(set = 1, binding = 2) uniform samplerBuffer values;
layout(set = 1, binding = 3, r32ui) uniform readonly uimageBuffer table;
layout(set = 1, binding = 4) uniform sampler2DMS samples;
layout(set = 3, binding = 0) uniform samplerCube sky[];
layout(location = 0, component = 2) flat in uint slot;
layout(location = 1) noperspective centroid in vec2 uv;
layout(location = 0, index = 1) out vec4 result;

void main() {
    vec4 color = texture(sampler2DArray(layers[0], nearestSampler), vec3(uv, 1));
    color += texelFetch(values, int(imageLoad(table, 1).x));
    color += texelFetch(samples, ivec2(gl_FragCoord.xy), 0);
    result = color * texture(sky[nonuniformEXT(slot)], vec3(uv, 0.5));
    imageStore(dst, ivec2(gl_FragCoord.xy), color);
}
