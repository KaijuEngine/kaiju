// Reconstruct one event per source serial, independent of view, state,
// and whether its producer still has a retained history or a draw.
void inheritEvent(inout Particle p, Tick data) {
    Motion source = layer.motion[0];
    uvec3 a = uvec3(data.acceleration);
    uint low = a.x | (a.y<<22u);
    uint high = (a.y>>10u) | (a.z<<12u);
    uint index = (p.tag.x - data.first) / source.seed.y;
    uint key = hash((low+index) ^ source.seed.x) + high + uint(low+index < low);
    vec3 v = vec3(random01(key,5u),random01(key,6u),random01(key,7u));
    v = source.axis + layer.motion[1].axis*(2.*v-1.);
    float t = source.speed*dt;
    vec3 dv = layer.motion[2].axis*t;
    p.position += spawnOffset(key,source.gain,source.kind) + (v+.5*dv)*t;
    p.velocity += (v+dv)*source.frequency;
}
