# Basis Universal texture transcoder

Kaiju embeds the unmodified single-threaded WASI build from
[BinomialLLC/basis_universal](https://github.com/BinomialLLC/basis_universal/tree/c9815979dbbd04eb9d40a734b4cb01e83916f844).
The upstream file is
[`python/basisu_py/wasm/basisu_transcoder_module_st.wasm`](https://raw.githubusercontent.com/BinomialLLC/basis_universal/c9815979dbbd04eb9d40a734b4cb01e83916f844/python/basisu_py/wasm/basisu_transcoder_module_st.wasm).
Its SHA-256 is `7152ec8431e20b46a0b0c7f2aea17b7719d6386bea4ed7151ca201d12383198d`.
The Go wrapper calls the [C API](https://raw.githubusercontent.com/BinomialLLC/basis_universal/c9815979dbbd04eb9d40a734b4cb01e83916f844/encoder/basisu_wasm_transcoder_api.h)
using [these constants](https://raw.githubusercontent.com/BinomialLLC/basis_universal/c9815979dbbd04eb9d40a734b4cb01e83916f844/encoder/basisu_wasm_api_common.h).
No Python or JavaScript installation is needed.

Redistributions should retain [NOTICE](NOTICE), [the license texts](LICENSES)
and the [WASI runtime notices](LICENSES_THIRD_PARTY). They come from the
same revision's `python` directory.

## Test fixtures

The three `../testdata/basis_*.ktx2` textures were generated using the
same revision's `python/basisu_py/wasm/basisu_module_st.wasm` encoder.
The 8×8 RGBA input has four columns of (230, 25, 15, 255) and four of
(12, 50, 207, 64). The encoder used quality 90, effort 3, KTX2 output,
sRGB, clamped mip generation and no RDO. The fixtures cover ETC1S,
UASTC 4×4 with Zstandard, and raw UASTC 4×4. The BC7 and ASTC reference
hashes in `basis_test.go` come from running the upstream transcoder
directly under Node WASI with BT_DECODE_FLAGS_BC7_EXACT_OPAQUE_ALPHA
for BC7 and default flags for ASTC.

The hardware tests compare GPU samples to the four `../testdata/basis_*.rgba`
files. Each contains 340 bytes of straight RGBA8 in row-major order, with
8×8, 4×4, 2×2 and 1×1 levels concatenated without padding. Both UASTC
containers produce identical blocks and share the same references.

To reproduce the references, verify the compressed chains against the
hashes in `basis_test.go`. Split each chain into 64, 16, 16 and 16 bytes.
Decode each level with `texture2ddecoder` 1.0.6 using `decode_bc7` or
`decode_astc` with 4×4 blocks and the logical mip dimensions. Swap the
red and blue channels of the returned BGRA bytes before concatenating.
The BC7 samples were also checked against Pillow 13.0.0 using the
`bcn` decoder with arguments `(7, "BC7")`. These decoders are only
needed when regenerating references.
