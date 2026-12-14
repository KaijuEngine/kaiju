#version 460
#define VERTEX_SHADER
#define LAYOUT_FRAG_COLOR 0
#define LAYOUT_FRAG_TEX_COORDS 1
#include "kaiju.glsl"

layout(location=2) out vec3 effect;

void main() {
    // vfx.Sprite uses the four standard instance attribute lanes as data.
    vec4 center = view * vec4(model[0].xyz, 1.0);
    vec2 size = model[2].xy;
    float age = model[2].z;
    float shape = model[2].w;
    vec2 velocity = (mat3(view) * model[3].xyz).xy;
    vec2 up = vec2(0,1);
    if (shape > 2.5 || (shape > 0.5 && shape < 1.5)) {
        if (dot(velocity,velocity) > 0.0001) up = normalize(velocity);
    } else {
        float theta = model[3].w * (age + 1.0);
        up = vec2(sin(theta),cos(theta));
    }
    center.xy += mat2(up.y,-up.x,up.x,up.y) * (Position.xy * size);
    gl_Position = projection * center;
    fragColor = model[1];
    fragTexCoords = UV0;
    effect = vec3(shape,age,model[0].w);
}
