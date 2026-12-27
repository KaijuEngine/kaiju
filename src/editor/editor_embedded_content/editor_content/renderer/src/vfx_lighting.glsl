#include "pbr_lighting.glsl"

struct ScatteringSample {
    vec3 position;
    vec3 toEye;
    vec3 normal;
    vec3 positive;
    vec3 negative;
    float opacity;
};

// Six-way data is linear RGB response to illumination from the particle's
// local +X,+Y,+Z and -X,-Y,-Z directions. +Y is up, +Z faces the camera.
mat3 billboardAxes() {
    vec2 x = vfxAxes.xy;
    return transpose(mat3(view)) * mat3(vec3(x,0.), vec3(-x.y,x.x,0.), vec3(0.,0.,1.));
}

mat3 meshAxes(vec2 uv) {
    vec3 n = pbrSafeNormalize(vfxNormal, vec3(0.,1.,0.));
    vec2 dx = dFdx(uv), dy = dFdy(uv);
    vec3 px = dFdx(fragPos), py = dFdy(fragPos);
    float signUV = dx.x*dy.y < dx.y*dy.x ? -1. : 1.;
    vec3 tangent = (px*dy.y - py*dx.y)*signUV;
    vec3 bitangent = (py*dx.x - px*dy.x)*signUV;
    vec3 fallback = normalize(cross(abs(n.z) < .99 ? vec3(0.,0.,1.) : vec3(0.,1.,0.), n));
    tangent = pbrSafeNormalize(tangent - n*dot(tangent,n), fallback);
    vec3 b = cross(n,tangent);
    return mat3(tangent, dot(b,bitangent) < 0. ? -b : b, n);
}

vec3 radii() {
    return max(.5 * vec3(vfxCenter.w, vfxAxes.z, vfxCenter.w), vec3(.00001));
}

float incomingLight(ScatteringSample s, vec3 toLight) {
    float response = 1.;
    float path;
    if (isVolume()) {
        // Approximate self-shadow with the remaining optical depth from
        // this point to the sun-facing boundary of the ellipsoid.
        vec3 invRadius = 1. / radii();
        vec3 o = (s.position - vfxCenter.xyz) * invRadius;
        vec3 d = toLight * invRadius;
        float a = dot(d,d), b = dot(o,d);
        float t = max(0., sqrt(max(b*b - a*(dot(o,o)-1.),0.)) - b) / a;
        path = .45 * t * pc.optics.z;
    } else {
        float nDotL = dot(s.normal, toLight);
        path = s.opacity * (1.-nDotL) * 2.;
        if (sixWay()) {
            vec3 local = toLight * billboardAxes();
            response = dot(local*local, mix(s.negative, s.positive, greaterThan(local,vec3(0.))));
        } else {
            response = int(effect.x) == 12 ? max(0., nDotL) : .2 + .8 * max(0., .75*nDotL+.25);
        }
    }
    // Unit response at isotropic scattering. Forward scattering peaks
    // when the camera is looking towards the light.
    float g = pc.optics.w;
    float mu = clamp(-dot(toLight, s.toEye), -1., 1.);
    float inv = inversesqrt(max(1.+g*g-2.*g*mu, .0025));
    return response * (1.-g*g) * inv*inv*inv * exp(-pc.surface.x * path);
}

vec3 illumination(ScatteringSample s) {
    vec3 radiance = vec3(.04);
    if (sceneSky.w > 0.) {
        radiance += pbrSkyIrradianceOverPi(isVolume() ? 0. : s.normal.y);
    }
    // A volume can span many depth slices. At full quality each sample
    // looks up its own cell, independent of the proxy's surface position.
    uint limit = uint(vfxLighting.w);
    uvec2 cell = uvec2(0u,limit);
    if (limit == 0u) {
        cell = localCell(s.position);
    } else {
        // Approximate the diffuse response to unselected local lights using
        // the angular mean. Six-way sprites retain their baked occlusion.
        float mean = isVolume() ? 1. : .5;
        if (sixWay()) mean = dot(s.positive+s.negative,vec3(1./6.));
        radiance += vfxLighting.rgb * (mean * exp(-pc.surface.x*s.opacity));
    }
    bool directional = false;
    uint mask = localLights.words[8];
    while (mask != 0u) {
        int i = findLSB(mask);
        mask &= mask-1u;
        LightInfo light = lightInfos[i];
        if (light.intensity <= 0.) continue;
        directional = true;
        vec3 l = pbrSafeNormalize(-light.direction, s.toEye);
        radiance += max(light.diffuse,vec3(0.)) * (light.intensity * incomingLight(s,l) / PI);
    }
    for (uint i=0u; i<cell.y; i++) {
        uint record = limit == 0u ? localRecord(cell.x,i) : vfxLightRecords[i];
        if (record == 0u) continue;
        LightInfo light = readLocalLight(record);
        if (light.intensity <= 0.) continue;
        vec3 delta = light.position - s.position;
        float d = length(delta);
        if (light.clusterRange > 0. && d >= light.clusterRange) continue;
        vec3 l = pbrSafeNormalize(delta, s.toEye);
        float attenuation = pbrDistanceAttenuation(light, d);
        if (light.clusterRange > 0.)
            attenuation *= 1.-smoothstep(.9*light.clusterRange, light.clusterRange, d);
        if (light.type == 2) {
            float theta = dot(pbrSafeNormalize(light.direction,-l), -l);
            attenuation *= clamp((theta-light.outerCutoff)/max(light.cutoff-light.outerCutoff,.0001),0.,1.);
        }
        radiance += max(light.diffuse,vec3(0.)) * (attenuation * incomingLight(s,l) / PI);
    }
    // A physical sky can provide a sun without a matching scene light.
    if (!directional && sceneSky.w > 0. && dot(sceneSun.xyz,sceneSun.xyz) > .0001)
        radiance += sceneSunRadiance.rgb * (incomingLight(s,normalize(sceneSun.xyz)) / PI);
    return radiance;
}

void shadeSurface(inout vec3 rgb, inout float alpha, vec2 uv) {
    float edge = 0.;
    if (pc.surface.y > 0.) alpha *= erodeSurface(uv, edge);
    if (pc.optics.x == 0. && pc.surface.w == 0.) {
        rgb *= 1.+edge;
        return;
    }
    bool mesh = int(effect.x) == 12;
    mat3 basis = billboardAxes();
    if (mesh) basis = meshAxes(uv);
    ScatteringSample s;
    s.position = fragPos;
    s.toEye = cameraPosition.w == 0. ? pbrSafeNormalize(cameraPosition.xyz-fragPos,basis[2]) : transpose(mat3(view))[2];
    s.opacity = alpha;
    vec2 xy = uv*vec2(2.,-2.) + vec2(-1.,1.);
    vec3 n = vec3(xy, sqrt(max(0.,1.-dot(xy,xy))));
    if (mesh) n = vec3(0.,0.,1.);
    if (pc.controls.z > 0.) n = materialSample(textures[1], uv).rgb*2.-1.;
    s.normal = pbrSafeNormalize(basis*n, basis[2]);
    s.positive = s.negative = vec3(1.);
    if (sixWay()) {
        s.positive = materialSample(textures[2], uv).rgb;
        s.negative = materialSample(textures[3], uv).rgb;
    }
    float rim = 1.-clamp(abs(dot(s.toEye, s.normal)),0.,1.);
    vec3 light = pc.optics.x == 0. ? vec3(1.) : illumination(s);
    rgb *= light + edge + pc.surface.w * rim*rim*rim;
}
