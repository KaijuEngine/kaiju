layout(set=0,binding=3) uniform sampler2D opaqueDepth;

// The sign of the packed width carries the camera convention.
bool reversedDepth() { return layer.curve[15].size.z < 0.; }
bool emptyDepth(float d) { return reversedDepth() ? d <= 0. : d >= 1.; }

float depthAt(ivec2 p, ivec2 extent) {
    if (any(lessThan(p,ivec2(0))) || any(greaterThanEqual(p,extent))) return reversedDepth() ? 0. : 1.;
    return texelFetch(opaqueDepth,p,0).r;
}

// Select the smoother one-sided slope, so a foreground edge does not
// normally connect to background geometry. A missing neighbor on both
// sides leaves a camera-facing patch on that axis.
float slopeAt(ivec2 p, ivec2 axis, ivec2 extent, float d) {
    float a = depthAt(p-axis,extent), b = depthAt(p+axis,extent);
    if (emptyDepth(a)) return emptyDepth(b) ? 0. : b-d;
    if (emptyDepth(b)) return d-a;
    return abs(d-a) < abs(b-d) ? d-a : b-d;
}

// Intersect the world-space segment with visible surface patches in the
// current opaque image. The same view's latest depth drives missed ticks.
// Limit the cost of fast particles, which can skip thin silhouettes.
bool sweepContact(vec3 from, vec3 to, out vec3 hit, out vec3 normal, out float t) {
    mat4 vp = mat4(vec4(layer.curve[7].size.zw,layer.curve[8].size.zw),
                   vec4(layer.curve[9].size.zw,layer.curve[10].size.zw),
                   vec4(layer.curve[11].size.zw,layer.curve[12].size.zw),
                   vec4(layer.curve[13].size.zw,layer.curve[14].size.zw));
    vec4 a = vp*vec4(from,1.), b = vp*vec4(to,1.);
    if (min(a.w,b.w) <= 0.) return false;
    // Temporal upscaling rasterizes into the top-left of the shared image.
    ivec2 extent = ivec2(abs(layer.curve[15].size.zw));
    vec2 scale = vec2(extent)*.5;
    vec2 pa = (a.xy/a.w+1.)*scale;
    vec2 pb = (b.xy/b.w+1.)*scale;
    vec2 span = abs(pb-pa);
    int steps = int(clamp(ceil(max(span.x,span.y)),1.,8.));
    // Carry the accepted plane out of the search. Normalizing inside the
    // divergent loop produces NaNs on D3D12 WARP. A hit has Z of +/-1.
    vec4 contactPlane = vec4(0.);
    for (int i=0; i<=steps; i++) {
        vec2 screen = mix(pa,pb,float(i)/float(steps));
        if (any(lessThan(screen,vec2(0.))) || any(greaterThanEqual(screen,vec2(extent)))) continue;
        ivec2 p = ivec2(screen);
        float d = depthAt(p,extent);
        if (emptyDepth(d)) continue;
        vec2 slope = vec2(slopeAt(p,ivec2(1,0),extent,d),slopeAt(p,ivec2(0,1),extent,d));
        // The clip-space plane is positive on the camera side. Work in
        // homogeneous coordinates to recover the original segment fraction.
        vec4 plane = vec4(slope*scale,-1.,d+dot(slope,scale-(vec2(p)+.5)));
        if (reversedDepth()) plane = -plane;
        float start = dot(a,plane), end = dot(b,plane);
        if (start < -1.e-6*a.w || end > 0. || end >= start) continue;
        t = clamp(start/(start-end),0.,1.);
        vec4 contact = mix(a,b,t);
        vec2 at = (contact.xy/contact.w+1.)*scale;
        if (any(greaterThan(abs(at-(vec2(p)+.5)),vec2(1.25)))) continue;
        contactPlane = plane;
        break;
    }
    if (contactPlane.z == 0.) return false;
    normal = normalize((contactPlane*vp).xyz);
    hit = mix(from,to,t);
    return true;
}
