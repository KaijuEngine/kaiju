// The head follows the emitter, leaving a world-space sample behind each
// tick. Evaluate the two endpoints independently, even after a render gap.
vec3 trailPoint(vec3 offset, vec3 velocity, uint ticks, uint behindHead) {
    float t = float(ticks-behindHead)*dt;
    Tick sampleTick = tickAt(lease.historyLength-1u-behindHead);
    return sampleTick.origin + offset + (velocity + .5*sampleTick.acceleration*t)*t;
}

bool ribbonSegment(uint id, uint j, uint stride, out Sprite result) {
    uint ticks = lease.historyLength-1u-birthIndex(id);
    uint segments = min(ticks,stride);
    if (j >= segments) return false;
    uint low = lease.firstSerial.x + id;
    uint key = hash(low ^ lease.seed) + lease.firstSerial.y + uint(low < id);
    float age = float(ticks)/lease.lifetime;
    Style style = layer.curve[uint(age*255.)];
    if (style.color.a <= 0. || style.size.x <= 0.) return false;
    Particle p = spawnParticle(uvec4(0),key,0u,Tick(vec3(0),0u,vec3(0),0u));
    vec3 a = trailPoint(p.position,p.velocity,ticks,j);
    vec3 b = trailPoint(p.position,p.velocity,ticks,j+1u);
    float len = length(b-a);
    if (len <= 0. || isnan(len) || isinf(len)) return false;
    vec2 size = vec2(style.size.x,len+min(style.size.x,.25*len));
    vec3 mid = (a+b)*.5;
    for (uint i=0u; i<layer.planeCount; ++i) {
        if (dot(layer.planes[i],vec4(mid,1.)) < -.5*length(size)) return false;
    }
    result.positionPhase = vec4(mid,float(j)/float(segments));
    result.velocitySpin = vec4(b-a,float(j+1u)/float(segments));
    result.sizeAgeShape = vec4(size,age,layer.shape);
    result.color = style.color;
    return true;
}
