#version 460
#define VERTEX_SHADER
#define LAYOUT_FRAG_COLOR 0
#define LAYOUT_FRAG_TEX_COORDS 1
#include "kaiju.glsl"
#include "vfx_coverage.glsl"

flat layout(location = 2) out vec4 effect;
flat layout(location = 3) out vec4 sheet;
#ifdef VFX_ORDERED
flat layout(location = 4) out vec4 spriteRect;
layout(location = 5) out vec3 spritePosition;
#endif
#ifdef VFX_CINEMATIC
#include "vfx_cinematic.glsl"
#ifndef VFX_MOTION
#include "vfx_light_selection.glsl"
#endif
#endif

// Bound the decal or fog volume in view space. Project both Z extrema
// of a conservative box so even a camera inside the volume sees one quad.
// Keep projection jitter, clip at the near plane, and pass NDC to the receiver.
void projectDecal(vec3 center, vec2 dimensions) {
    float radius = .5 * length(dimensions);
    vec2 corner = center.xy + Position.xy * (2. * radius);
    vec2 depths = center.z + vec2(radius, -radius);
#if defined(VFX_CINEMATIC) && !defined(VFX_MOTION)
    if (isVolume()) {
        // An ellipsoid's extent along u is length(radii * u). Project its
        // tight view-aligned box to limit shading on narrow light shafts.
        mat3 axes = transpose(mat3(view));
        vec3 radii = .5 * dimensions.xyx;
        vec3 extent = vec3(length(axes[0]*radii), length(axes[1]*radii), length(axes[2]*radii));
        corner = center.xy + Position.xy * (2. * extent.xy);
        depths = center.z + vec2(extent.z, -extent.z);
    }
#endif
    if (projection[2].w != 0.) depths = min(depths, vec2(-.00001));
    vec4 front = projection * vec4(corner, depths.x, 1.);
    vec4 back = projection * vec4(corner, depths.y, 1.);
    vec2 a = front.xy / front.w;
    vec2 b = back.xy / back.w;
    vec2 side = Position.xy * vec2(projection[0][0], projection[1][1]);
    vec2 ndc = mix(min(a,b), max(a,b), greaterThan(side,vec2(0.)));
    fragTexCoords = clamp(ndc, vec2(-1.), vec2(1.));
    gl_Position = vec4(fragTexCoords, max(0.,front.z/front.w), 1.);
}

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
    vec4 center = view * vec4(model[0].xyz, 1.0);
    fragColor = model[1];
    fragTexCoords = UV0;
    if ((mode & 16u) != 0u) {
        uvec2 grid = uvec2((mode >> 14u) & 31u, mode >> 19u) + 1u;
        uint count = grid.x * grid.y;
        uint frame = min(uint(age * float(count)), count - 1u);
        // Strips and decals reuse lanes for their segment/projector data.
        if (shape == 10u || shape == 11u || shape == 13u) {
            sheet.w = float(1u + (mode >> 14u) + (frame << 10u));
        } else {
            sheet.xy = 1.0 / vec2(grid);
            sheet.zw = vec2(frame % grid.x, frame / grid.x) * sheet.xy;
        }
    }

#ifdef VFX_CINEMATIC
    vfxCenter = vec4(model[0].xyz, model[2].x);
    vfxAxes = vec4(1., 0., model[2].y, age);
    vfxNormal = transpose(mat3(view))[2];
    fragPos = model[0].xyz;
#ifdef VFX_MOTION
    // Previous minus current UV. Project both centers with the respective
    // jittered camera. Reject invalid projections across the eye plane.
    vec4 prior = pc.previousVP * vec4(model[0].xyz - model[3].xyz * pc.motionInfo.x, 1.);
    vec4 current = projection * center;
    vfxMotion = vec2(0.);
    if (min(prior.w,current.w) > .00001)
        vfxMotion = clamp(.5*(prior.xy/prior.w-current.xy/current.w),vec2(-2.),vec2(2.));
#else
    vfxLighting = selectParticleLights(vfxCenter.xyz, model[2].xy, projection[2].w == 0. ? 1. : center.z);
    if (isVolume()) {
        projectDecal(center.xyz, model[2].xy);
        return;
    }
#endif
#endif
    vec2 offset = Position.xy * model[2].xy;
    if (shape == 13u) {
        sheet.xyz = center.xyz;
        effect.yz = model[2].xy;
        projectDecal(center.xyz, model[2].xy);
        return;
    } else if (shape == 10u || shape == 11u) {
        // Expand perpendicular to both the segment and the line of sight,
        // including perspective views where the projected line is off-axis.
        vec3 axis = mat3(view) * model[3].xyz;
        vec3 eye = mix(-center.xyz, vec3(0.,0.,1.), cameraPosition.w);
        vec3 across = cross(axis,eye);
        float stretch = model[2].y / length(axis);
        float local = Position.y * stretch;
        float along = clamp(mix(model[0].w, model[3].w, local + .5), 0., 1.);
        float taper = shape == 11u ? 1.-along : 1.;
        center.xyz += axis * local;
        center.xyz += across * inversesqrt(max(dot(across,across),1e-20)) * offset.x * taper;
        fragTexCoords.y = local;
        sheet.xyz = vec3(model[0].w, model[3].w, max(stretch - 1., .00001));
    } else if (shape == 4u || shape == 9u) {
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
    } else if (shape == 8u || shape == 12u) {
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
        vec3 sun = shape == 12u && sceneSky.w > 0. ? sceneSun.xyz : normalize(vec3(-.55,.8,.28));
        float light = max(dot(n,sun),0.);
        float rim = pow(max(0.,1.-abs((mat3(view)*n).z)),3.);
#ifdef VFX_CINEMATIC
        vfxNormal = n;
        // Keep the original key only for unlit meshes.
        if (pc.optics.x == 0.)
#endif
        {
            if (shape == 12u) {
                fragColor.rgb *= .23 + .77*light + .5*rim;
            } else {
                fragColor.rgb *= .025 + .68*light*light + .45*rim;
            }
        }
    } else {
        // Untextured OIT masks only. Crop the interpolated UVs together
        // with the proxy so the original size, noise and soft depth remain.
        if ((mode & 16u) == 0u && (mode & (1u << 14u)) != 0u && shape <= 3u) {
            float radius = vfxMaskRadius(shape, fragColor.a);
            offset *= radius;
            fragTexCoords = .5 + radius * (UV0 - .5);
        }
        vec2 up = vec2(0.0, 1.0);
        if (shape == 1u || shape == 3u) {
            vec2 v = (mat3(view) * model[3].xyz).xy;
            if (dot(v, v) > 0.0001) up = normalize(v);
        } else if (shape == 2u) {
            float theta = model[3].w * (age + 1.0);
            up = vec2(sin(theta), cos(theta));
        }
#ifdef VFX_CINEMATIC
        vfxAxes.xy = vec2(up.y, -up.x);
#endif
        center.xy += mat2(up.y,-up.x,up.x,up.y) * offset;
    }
#ifdef VFX_CINEMATIC
    fragPos += transpose(mat3(view)) * (center.xyz - (view * vec4(model[0].xyz,1.)).xyz);
#endif
#ifdef VFX_ORDERED
    spriteRect = Color;
    spritePosition = model[0].xyz + transpose(mat3(view)) * (center.xyz - (view * vec4(model[0].xyz,1.)).xyz);
#endif
    gl_Position = projection * center;
}
