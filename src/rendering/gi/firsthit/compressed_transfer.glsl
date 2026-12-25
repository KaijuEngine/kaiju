// Copyright (c) 2015-present Brent Farris. MIT License.

uint packetHalf(uint base, uint index) {
    return (words[base+(index>>1)]>>(16u*(index&1u))) & 65535u;
}

// The two bitmaps allow random access by prefix popcount. Here a single
// lane owns the complete row, so advance through the same runs in order.
// Reuse the donor sum for repeats but preserve each original addition.
vec3 gatherPackets(uint row, uint scratch) {
    uint table = field(7), desc = words[table+row];
    uint payload = table+field(1)+(desc&0xffffffu);
    uint code = desc>>24;
    bool repeated = code>128u;
    uint n = repeated ? code-128u : code;
    uint changes = payload+(repeated ? 4u : 0u);
    uint data = changes+((n+31u)>>5);
    uint starts = 0u, flags = 0u, tag = 0u, next = n, j = 0u;
    vec3 value = vec3(0.), sum = vec3(0.);
    float weight = 0.;
    for (uint i=0u; i<min(code,128u); ++i) {
        if (repeated && (i&31u)==0u) starts = words[payload+(i>>5)];
        if (!repeated || ((starts>>(i&31u))&1u)!=0u) {
            if ((j&31u)==0u) flags = words[changes+(j>>5)];
            if (((flags>>(j&31u))&1u)!=0u) tag = packetHalf(data,next++);
            uint v = packetHalf(data,j++);
            uint id = (v&255u) | ((tag&31u)<<8);
            uint mask = v>>8;
            uint first = scratch+4u*(1u+8u*id);
            sum = vec3(0.);
            for (uint bits=mask; bits!=0u; bits &= bits-1u) {
                sum += load3(first+4u*uint(findLSB(bits)));
            }
            // In repeated mode the end padding can itself be a run.
            weight = packetMass(tag<<16)/float(max(1,bitCount(mask)));
        }
        value += sum*weight;
    }
    return value;
}
