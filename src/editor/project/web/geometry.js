// Invert the exporter's byte filters after all parts have arrived. A page
// and its source attributes may be in different parts, in either order.
function unpackGeometry(bytes, geometry) {
    const data = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
    let scratch = new Uint8Array(0);
    function stage(offset, length) {
        if (offset + length > bytes.length) throw new Error("Invalid geometry range.");
        if (scratch.length < length) scratch = new Uint8Array(length);
        scratch.set(bytes.subarray(offset, offset + length));
    }
    function word(i, n) {
        return (scratch[i] | (scratch[n+i] << 8) |
            (scratch[2*n+i] << 16) | (scratch[3*n+i] << 24)) >>> 0;
    }

    // Restore index ranges before consulting any vertex streams. The source
    // mesh can legally share storage between accessors.
    for (const [base, count, width] of geometry.Indices || []) {
        stage(base, count * width);
        let index = 0;
        for (let i = 0; i < count; i++) {
            if (width === 2) {
                index = (index + (scratch[i] | (scratch[count+i] << 8))) & 0xffff;
                data.setUint16(base + i*2, index, true);
            } else {
                index = (index + word(i, count)) >>> 0;
                data.setUint32(base + i*4, index, true);
            }
        }
    }

    // Archive entries are not necessarily word aligned. Use integer copies
    // to preserve the exact bit patterns of all 16 components.
    function copy(dst, src, vertex, width) {
        if (!src) return;
        const start = src + vertex * width;
        for (let i = 0; i < width; i += 4) {
            data.setUint32(dst+i, data.getUint32(start+i, true), true);
        }
    }
    for (const {Streams, Count, Pages} of geometry.Sections || []) {
        const [position, normal, tangent, uv, color] = Streams;
        for (const [base, n] of Pages) {
            stage(base, n*64);
            bytes.fill(0, base, base+n*64);
            let literal = n*4;
            for (let i = 0; i < n; i++) {
                const dst = base + i*64;
                const ref = word(i, n);
                if (ref === 0) {
                    if (literal + 64 > n*64) throw new Error("Invalid geometry literal.");
                    bytes.set(scratch.subarray(literal, literal+64), dst);
                    literal += 64;
                    continue;
                }
                if (ref > Count) throw new Error("Invalid geometry reference.");
                const v = ref - 1;
                copy(dst, position, v, 12);
                copy(dst+12, normal, v, 12);
                copy(dst+24, tangent, v, 16);
                copy(dst+40, uv, v, 8);
                copy(dst+48, color, v, 16);
            }
        }
    }
}
