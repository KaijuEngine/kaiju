# Third-party licenses: the WASM modules' runtime

The WASM modules in this package (`basisu_py/wasm/*_st.wasm`) are built with the WASI SDK, which links parts of its runtime
libraries into each module. Those parts are redistributed here in binary form under the licenses below.

Built with WASI SDK 29.0 (`clang_21.1.4-wasi-sdk`):

| Component | Source (at the commit the SDK was built from) | License | Files |
|---|---|---|---|
| libc++ (C++ standard library) | llvm/llvm-project `222fc11f2b8f25f6a0f4976272ef1bb7bf49521d`, `libcxx/` | Apache-2.0 WITH LLVM-exception (older code also NCSA / MIT) | `llvm-libcxx-LICENSE.TXT` |
| libc++abi | same, `libcxxabi/` | same | `llvm-libcxxabi-LICENSE.TXT` |
| compiler-rt (builtins) | same, `compiler-rt/` | same | `llvm-compiler-rt-LICENSE.TXT` |
| wasi-libc (C library) | WebAssembly/wasi-libc `ac020b86fd44` | Apache-2.0 WITH LLVM-exception OR Apache-2.0 OR MIT | `wasi-libc-LICENSE`, `wasi-libc-LICENSE-MIT` |
| wasi-libc: musl-derived code | same, `libc-top-half/musl/` | MIT | `wasi-libc-musl-COPYRIGHT` |
| wasi-libc: cloudlibc-derived code | same, `libc-bottom-half/cloudlibc/` | BSD-2-Clause | `wasi-libc-cloudlibc-LICENSE` |
| wasi-libc: musl-fts | same, `fts/musl-fts/` | BSD-3-Clause | `wasi-libc-musl-fts-COPYING` |

wasi-libc's malloc (dlmalloc) is CC0 (public domain) and needs no notice. The Apache-2.0 license text is in `../LICENSES/Apache-2.0.txt`
(also inside each LLVM license file above).

The files are unmodified copies from those repositories. When the WASM modules are rebuilt with a different WASI SDK version,
refresh them from that SDK's commits (its `VERSION` file lists them) and update this table and `test_installed_wheel.py`'s
`WASM_PRODUCER` (the test fails while they disagree): see `../WHEELS.md`.
