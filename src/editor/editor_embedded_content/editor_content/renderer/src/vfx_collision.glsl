// See rendering/vfx_collision_vulkan.go. Match vfx.Collision.sweep's
// entry-only intersections, including fast sweeps and initial overlaps.
#ifdef VFX_DEPTH
#include "vfx_depth.glsl"
#else
bool sweepContact(vec3 from, vec3 to, out vec3 hit, out vec3 normal, out float t) {
    float shape = layer.curve[1].size.z;
    vec3 center = vec3(layer.curve[3].size.zw, layer.curve[4].size.z);
    vec3 extent = vec3(layer.curve[5].size.zw, layer.curve[6].size.z);
    vec3 v = to-from;
    if (shape == 1.) {
        float a = dot(from-center, extent);
        float b = dot(to-center, extent);
        if (b > 0. || b >= a) return false;
        float tolerance = 4. * 1.1920928955078125e-7 * dot(abs(from)+abs(center),abs(extent));
        if (a < -tolerance) return false;
        a = max(a,0.);
        t = a/(a-b);
        normal = normalize(extent);
        hit = from + t*v;
        hit -= normal * dot(hit-center,normal);
        return true;
    }
    if (shape == 2.) {
        float radius = layer.curve[4].size.w;
        vec3 origin = from-center;
        float d = -dot(origin,v);
        if (d <= 0. || dot(origin,origin) < radius*radius) return false;
        float speed2 = dot(v,v);
        float closest = d/speed2;
        vec3 perp = origin + closest*v;
        float chord2 = radius*radius-dot(perp,perp);
        if (chord2 <= 0.) return false;
        float delta = sqrt(chord2/speed2);
        t = max(0.,closest-delta);
        if (t > 1.) return false;
        normal = normalize(perp-delta*v);
        hit = center + normal*radius;
        return true;
    }
    vec3 lo = center-extent, hi = center+extent;
    float exitTime = 1.;
    t = 0.;
    int face = -1;
    for (int i=0; i<3; i++) {
        if (v[i] == 0.) {
            if (from[i]<lo[i] || from[i]>hi[i]) return false;
            continue;
        }
        float a = (lo[i]-from[i])/v[i], b = (hi[i]-from[i])/v[i];
        if (min(a,b) >= t) {
            t = min(a,b);
            face = i;
        }
        exitTime = min(exitTime,max(a,b));
        if (exitTime < t) return false;
    }
    if (face < 0) return false;
    normal = vec3(0.);
    normal[face] = -sign(v[face]);
    hit = from+t*v;
    hit[face] = center[face] + normal[face]*extent[face];
    return true;
}
#endif

void collide(inout Particle p, vec3 from) {
    vec3 hit, normal;
    float t;
    if (from == p.position || !sweepContact(from,p.position,hit,normal,t)) return;
    p.position = hit;
    float speed = min(0.,dot(p.velocity,normal));
    vec2 material = layer.curve[2].size.zw;
    p.velocity = (p.velocity - speed*normal)*material.y;
    if (layer.curve[1].size.w != 0.) {
        p.velocity -= normal*(speed*material.x);
    } else {
        p.position += p.velocity*((1.-t)*dt);
#ifndef VFX_DEPTH
        // Reproject the remaining tangent step too. A fast slide along an
        // incline can otherwise end a few ulps behind the contact plane
        // after the GPU's reciprocal square root and fused subtraction.
        if (layer.curve[1].size.z == 1.) {
            vec3 center = vec3(layer.curve[3].size.zw, layer.curve[4].size.z);
            p.position -= normal*dot(p.position-center,normal);
        }
#endif
    }
}
