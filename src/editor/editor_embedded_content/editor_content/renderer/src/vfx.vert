#version 460
#define VERTEX_SHADER
#define LAYOUT_FRAG_COLOR 0
#define LAYOUT_FRAG_TEX_COORDS 1
#include "kaiju.glsl"

flat layout(location = 2) out vec4 effect;
flat layout(location = 3) out vec4 sheet;

void main() {
    // Four vec4 lanes of vfx.Sprite. The mode is an exactly representable
    // integer, packed once per layer by Appearance.renderMode.
    uint mode = uint(model[2].w);
    uint shape = mode & 15u;
    uint fade = (mode >> 5u) & 511u;
    float age = model[2].z;
    float invFade = fade == 0u ? 0.0 : exp2((280.0 - float(fade)) / 20.0);
    effect = vec4(float(shape), age, model[0].w, invFade);
    sheet = vec4(0.0);
    if ((mode & 16u) != 0u) {
        uvec2 grid = uvec2((mode >> 14u) & 31u, mode >> 19u) + 1u;
        uint count = grid.x * grid.y;
        uint frame = min(uint(age * float(count)), count - 1u);
        sheet.xy = 1.0 / vec2(grid);
        sheet.zw = vec2(frame % grid.x, frame / grid.x) * sheet.xy;
    }

    vec2 offset = Position.xy * model[2].xy;
    vec4 center = view * vec4(model[0].xyz, 1.0);
    fragColor = model[1];
    if (shape == 4u || shape == 9u) {
        // Spin a floor seal around the world Y axis once per lifetime.
        float theta = age * 2.0 * PI;
        vec2 axis = vec2(cos(theta), sin(theta));
        vec2 q = mat2(axis, -axis.y, axis.x) * offset;
        center += view * vec4(q.x, 0.0, -q.y, 0.0);
    } else if (shape == 7u) {
        // A world-space bolt connects a seeded point on a ring to its
        // raised center. Expand a narrow ribbon perpendicular to the bolt.
        float a = model[0].w * (2.0*PI) + age*.38;
        vec3 base = vec3(.33 * model[2].x * cos(a), -model[2].y*.5, .33 * model[2].x * sin(a));
        vec3 tip = vec3(0.,model[2].y*.5,0.);
        // Wide arcs converge upward. Tall arcs fan out from the base.
        if (model[2].y > model[2].x) {
            tip.xz = base.xz;
            base.xz = vec2(0.);
        }
        vec2 axis = (mat3(view)*(tip-base)).xy;
        vec2 across = vec2(axis.y,-axis.x) * inversesqrt(max(dot(axis,axis),1e-8));
        center.xyz += mat3(view) * mix(base,tip,Position.y+.5);
        // A sphere of radius half the quad diagonal bounds all facings.
        center.xy += across * offset.x * .33;
    } else if (shape == 8u) {
        float yaw = (model[0].w + age * model[3].w) * 2.*PI;
        float tilt = model[3].w * (.48 + age*.75);
        mat2 turn = mat2(cos(yaw),-sin(yaw),sin(yaw),cos(yaw));
        mat2 spin = mat2(cos(tilt),-sin(tilt),sin(tilt),cos(tilt));
        vec3 q = Position * model[2].xyx;
        vec3 n = normalize(Normal/max(model[2].xyx,vec3(.0001)));
        q.xz = turn * q.xz;
        n.xz = turn * n.xz;
        q.xy = spin * q.xy;
        n.xy = spin * n.xy;
        center.xyz += mat3(view)*q;
        float light = max(dot(n,normalize(vec3(-.55,.8,.28))),0.);
        fragColor.rgb *= .025 + .68*light*light + .45*pow(1.-abs((mat3(view)*n).z),3.);
    } else {
        vec2 up = vec2(0.0, 1.0);
        if (shape == 1u || shape == 3u) {
            vec2 v = (mat3(view) * model[3].xyz).xy;
            if (dot(v, v) > 0.0001) up = normalize(v);
        } else if (shape == 2u) {
            float theta = model[3].w * (age + 1.0);
            up = vec2(sin(theta), cos(theta));
        }
        center.xy += mat2(up.y,-up.x,up.x,up.y) * offset;
    }
    gl_Position = projection * center;
    fragTexCoords = UV0;
}
