// Tick.count is the inclusive sum of survivors through that tick. The
// first strictly greater count identifies a unique birth record even
// with empty or completely expired ticks anywhere in the directory.
uint variableBirth(uint id, out uvec2 serial, out float lifetime) {
    uint lo = 0u, hi = lease.historyLength-1u;
    while (lo < hi) {
        uint mid = (lo+hi)/2u;
        if (tickAt(mid).count <= id) lo = mid+1u;
        else hi = mid;
    }
    uint rank = id;
    if (lo != 0u) rank -= tickAt(lo-1u).count;
    uint first = tickAt(lo).first;
    uint end = lease.firstSerial.x;
    if (lo+1u < lease.historyLength) end = tickAt(lo+1u).first;
    uint low = first + rank;
    // firstSerial holds the next unused serial on this path. In any
    // half-lifetime window at least half the births (rounded down per
    // tick) survive, bounding retained serials well below 2^32.
    serial = uvec2(low, lease.firstSerial.y - uint(low > lease.firstSerial.x));

    // Match vfx/gpu_lifetime.go. The host is authoritative for retirement.
    // Guard the final live sample against device division rounding so that
    // spline and morph never integrate a zero-length remaining interval.
    float phase = float(hash(first ^ lease.seed ^ 0xd1b54a35u) >> 8) * (1./16777216.);
    precise float f = (float(rank)+phase)/float(end-first);
    precise float duration = layer.lifetime - (layer.lifetime-layer.curve[0].size.z)*f;
    float age = float(lease.historyLength-1u-lo);
    lifetime = duration > age ? max(1., duration) : age+1.;
    return lo;
}
