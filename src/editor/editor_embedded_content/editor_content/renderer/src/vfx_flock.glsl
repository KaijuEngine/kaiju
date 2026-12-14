// See rendering/vfx_flock.go. Zero selects the regular draw dispatch.
// Otherwise bits 0..7 hold the replay lag, bit 8 selects snapshot, and
// bits 9..31 hold the number of surviving particles plus one.
layout(push_constant) uniform Dispatch { uint control; } dispatch;
uint behind() { return dispatch.control & 255u; }
uint survivors() { return (dispatch.control >> 9u) - 1u; }

uint flockSlot(Tick stepData, uint id) {
    // The oldest survivor on an intermediate tick may precede today's
    // oldest particle. The distance is at most one full slot ring.
    uint lag = layer.firstSerial.x - (stepData.first-survivors());
    return (layer.firstSlot + layer.capacity - lag + id) % layer.capacity;
}

// Snapshot one rotating stratified sample into the tail of the same
// state buffer. The host inserts a compute barrier before any updates.
void snapshotFlock(uint j) {
    uint n = survivors(), k = min(n, 32u);
    if (j >= k) return;
    Tick stepData = layer.history[layer.historyLength-1u-behind()];
    uint id = (j*n/k + (layer.now-behind())%n)%n;
    particles[layer.capacity+j] = particles[flockSlot(stepData, id)];
}

void steer(inout Particle p, Motion op) {
    float radius = op.inward;
    vec3 force = vec3(0.);
    float count = 0.;
    uint k = min(survivors(), 32u);
    for (uint i=0u; i<k; ++i) {
        Particle other = particles[layer.capacity+i];
        vec3 d = other.position-p.position;
        float r2 = dot(d,d);
        if (r2 == 0. || r2 >= radius*radius) continue;
        float r = sqrt(r2);
        force += (d/r)*min(1., 4.*r/radius-1.);
        force += (other.velocity-p.velocity)*.5;
        count += 1.;
    }
    if (count > 0.) p.velocity += force*(op.gain/max(count,length(force)));
}
