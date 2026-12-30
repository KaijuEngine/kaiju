// Trilinear value noise without a volume texture. Lattice values depend
// only on particle-local coordinates, so pausing and seeking stay exact.
float volumeNoise(vec3 p) {
    vec3 f = fract(p);
    f = f*f*(3.-2.*f);
    ivec3 i = ivec3(floor(p));
    const uint stride = 19349663u;
    uvec4 corners = latticePlane(i.xy) + uint(i.z)*stride;
    vec4 t = mix(latticeHash(corners),latticeHash(corners+stride),f.z);
    return mix(mix(t.x,t.y,f.x),mix(t.z,t.w,f.x),f.y);
}

vec3 unprojectVolume(vec2 ndc, float z) {
    vec4 axis = projection * vec4(0.,0.,z,1.);
    vec2 xy = (ndc * axis.w - axis.xy) / vec2(projection[0][0],projection[1][1]);
    return vec3(xy,z);
}

vec3 volumeLight(vec3 local, vec3 eye) {
    if (pc.optics.x == 0.) return vec3(1.);
    ScatteringSample s;
    s.position = vfxCenter.xyz + local * radii();
    s.toEye = eye;
    s.normal = vec3(0.,1.,0.);
    s.positive = s.negative = vec3(1.);
    s.opacity = 1.;
    return illumination(s);
}

// A flipbook frame can itself contain a square grid of slices. Filter XY
// within each tile's texel centers at mip zero and interpolate adjacent Z
// slices explicitly. The grid is row-major from -Z to +Z, with +Y at top.
float voxelDensity(vec3 local, vec2 flow, vec2 texel, int side) {
    vec2 size = sheet.xy / float(side);
    vec2 coords = local.xy * vec2(.5,-.5) + .5;
    coords = mix(coords, fract(coords+flow), notEqual(flow,vec2(0.)));
    vec2 uv = sheet.zw + mix(.5*texel, size-.5*texel, clamp(coords,0.,1.));
    int last = side*side-1;
    float z = clamp(local.z*.5+.5,0.,1.) * float(last);
    int a = int(z), b = min(a+1,last);
    vec2 uvA = uv + size * vec2(a%side,a/side);
    vec2 uvB = uv + size * vec2(b%side,b/side);
    return mix(textureLod(textures[0],uvA,0.).r, textureLod(textures[0],uvB,0.).r, fract(z));
}

void shadeVolume(inout vec3 rgb, inout float alpha) {
    if (min(vfxCenter.w,vfxAxes.z) <= 0.) discard;
    // Proxy interpolates NDC. Start on the near plane, including when
    // the camera is inside. The ray parameter is distance in world units.
    vec3 nearPoint = unprojectVolume(fragTexCoords, -eyeDepth(cameraReversedZ() ? 1. : 0.));
    vec3 axis = cameraPosition.w == 0. ? normalize(nearPoint) : vec3(0.,0.,-1.);
    vec3 ray = transpose(mat3(view)) * axis;
    vec3 center = (view * vec4(vfxCenter.xyz,1.)).xyz;
    vec3 o = (transpose(mat3(view)) * (nearPoint-center)) / radii();
    vec3 d = ray / radii();
    float a = dot(d,d);
    float middle = -dot(d,o) / a;
    vec3 closest = o + middle*d;
    float disc = 1. - dot(closest,closest);
    if (disc <= 0.) discard;
    float halfPath = sqrt(disc/a);
    float first = max(0.,middle-halfPath), last = middle+halfPath;
    float z = vfxReadDepth();
    if (cameraHasDepth(z)) last = min(last,(-eyeDepth(z)-nearPoint.z)/axis.z);
    if (last <= first) discard;

    // Evaluate the incident light along the clipped ray less often than
    // density. Keep the midpoint so an embedded local light is visible.
    vec3 start = o + first*d;
    vec3 span = (last-first)*d;
    vec3 mid = volumeLight(start + span*.5,-ray);
    vec3 front = mid, back = mid;
    // Keep the same density, extinction and depth samples at every tier.
    // Only reduce the incident light sampling along the clipped chord.
    if (lightingTier() < 2) {
        front = volumeLight(start + span*.1,-ray);
        back = volumeLight(start + span*.9,-ray);
    }
    // Short chords near the silhouette need fewer samples. There is no
    // frame-varying jitter, so no temporal resolve is required.
    int steps = clamp(int(ceil(length(span)*10.)),4,20);
    int side = int(-pc.controls.z);
    vec2 resolution = vec2(textureSize(textures[0],0));
    vec2 texel = 1./resolution;
    if (side > 0) {
        vec3 dimensions = vec3(sheet.xy * resolution / float(side), float(side*side));
        vec3 voxels = abs(.5*span)*dimensions;
        steps = clamp(int(ceil(max(max(voxels.x,voxels.y),voxels.z))),4,256);
    }
    float dt = 1./float(steps);
    float extinction = (last-first)*dt*pc.optics.z*alpha;
    vec2 flow = pc.controls.xy * vfxAxes.w;
    vec3 drift = vec3(flow.x,-.48*vfxAxes.w,flow.y) + effect.z*6.;
    vec3 sum = vec3(0.);
    float transmittance = 1.;
    for (int i=0; i<steps; i++) {
        float u = (float(i)+.5)*dt;
        vec3 local = start + u*span;
        float r2 = dot(local,local);
        float field, density;
        if (side > 0) {
            field = voxelDensity(local,flow,texel,side);
            density = field;
        } else {
            vec3 q = 3.*local + drift;
            field = .68*volumeNoise(q) + .32*volumeNoise(q*2.43);
            density = (1.-smoothstep(.04,1.,r2))*smoothstep(.17,.77,field);
            if (sheet.x > 0.) {
                vec2 uv = fract(local.xz*.5 + .5 + flow);
                density *= textureLod(textures[0],sheet.zw+mix(.5*texel,sheet.xy-.5*texel,uv),0.).r;
            }
        }
        float edge;
        density *= erodeMask(field,edge);
        float absorbed = 1.-exp(-extinction*density);
        vec3 light = mix(mid, u < .5 ? front : back, min(1.,abs(u-.5)*2.5));
        float rim = r2*r2*r2;
        sum += transmittance * absorbed * (light + edge + pc.surface.w*rim);
        transmittance *= 1.-absorbed;
        if (transmittance < .005) break;
    }
    alpha = 1.-transmittance;
    if (alpha <= .00001) discard;
    // Both the weighted and additive outputs premultiply later.
    rgb *= sum / alpha;
}
