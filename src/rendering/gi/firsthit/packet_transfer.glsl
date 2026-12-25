// Copyright (c) 2015-present Brent Farris. MIT License.

// Expand the positive 5:6 mass directly into IEEE binary32. Exponent
// 31 means 2^0. Exponent zero uses the subnormal step 2^-36.
float packetMass(uint word) {
    uint e = word>>27, m = (word>>21)&63u;
    return e == 0u ? float(m)*(1./68719476736.) :
        uintBitsToFloat(((e+96u)<<23) | (m<<17));
}

#ifdef COMPRESSED_TRANSFER
#include "compressed_transfer.glsl"
#else
vec3 gatherPackets(uint row, uint scratch) {
    uint stride = field(10), base = field(7)+row*stride;
    vec3 value = vec3(0.);
    for (uint j=0u; j<stride; ++j) {
        uint word = words[base+j];
        if (word==0u) continue;
        uint mask = (word>>13)&255u;
        // The direct pass leaves slot zero black. Group IDs start at zero.
        uint start = scratch+4u*(1u+8u*(word&8191u));
        vec3 sum = vec3(0.);
        for (uint bits=mask; bits!=0u; bits &= bits-1u) {
            sum += load3(start+4u*uint(findLSB(bits)));
        }
        value += sum*(packetMass(word)/float(bitCount(mask)));
    }
    return value;
}
#endif
