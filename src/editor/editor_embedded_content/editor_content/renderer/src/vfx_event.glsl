// See vfx/gpu_events.go. The table follows this layer's ordinary tick
// directory. Three records per node describe its launch, followed by one
// record per incoming edge. Birth histories use chronological 32-byte ticks.
// Each lane walks exactly one ancestry path, even at a many-to-one join.
void inheritEvent(inout Particle p, Tick birth) {
    uint table = layer.historyLength;
    uint node = table;
    uint lag = layer.now - p.born;
    if (layer.analytical == 0u) {
        // Stateful leaves use all ordinary tick lanes for integration.
        Tick history = tickAt(table+1u);
        birth = tickAt(table+history.first+history.count-1u-lag);
    }
    uint rank = p.tag.x - birth.first;
    float travel = 0., inherit = 1.;
    // The compiler rejects cycles and admits at most 64 streams per graph.
    for (uint depth=0u; depth<64u; ++depth) {
        uint direct = uint(birth.acceleration.x);
        if (rank < direct) {
            p.position += birth.origin;
            return;
        }
        rank -= direct;
        Tick dst = tickAt(node);
        p.position += dst.origin;
        bool skip = false;
        for (uint j=0u; j<dst.count; ++j) {
            Tick edge = tickAt(node+3u+j);
            uint start = uint(edge.acceleration.x);
            // Rules from the same cohort run in authored order per parent.
            if (start != 0u && skip) continue;
            uint source = table+edge.first;
            Tick launch = tickAt(source+1u);
            uint age = lag+uint(edge.origin.x);
            if (age >= launch.count) continue;
            Tick cohort = tickAt(table+launch.first+launch.count-1u-age);
            uint index = rank / edge.count;
            skip = index >= cohort.count;
            if (skip) {
                // The product fits because it cannot exceed rank here.
                rank -= cohort.count*edge.count;
                continue;
            }
            if (rank%edge.count-start >= uint(edge.acceleration.y)) continue;

            Tick parent = tickAt(source);
            Tick shape = tickAt(source+2u);
            uint low = cohort.first+index;
            uint high = uint(cohort.acceleration.y) | (uint(cohort.acceleration.z)<<16u);
            uint key = hash(low ^ parent.first) + high + uint(low < cohort.first);
            vec3 v = vec3(random01(key,5u),random01(key,6u),random01(key,7u));
            v = parent.acceleration + launch.origin*(2.*v-1.);
            float t = edge.origin.y*dt;
            vec3 dv = launch.acceleration*t;
            p.position += spawnOffset(key,shape.origin.x,uint(shape.origin.y));
            // Carry the coefficient of the still-unknown ancestor velocity.
            // This evaluates the chain backwards without a per-lane stack.
            travel = travel*edge.origin.z + t;
            inherit *= edge.origin.z;
            p.position += (v+dv)*travel - .5*dv*t;
            p.velocity += (v+dv)*inherit;
            rank = index;
            node = source;
            lag = age;
            birth = cohort;
            break;
        }
    }
}
