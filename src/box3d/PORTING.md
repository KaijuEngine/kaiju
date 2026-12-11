# Kaiju Box3D Pure-Go Port

Reference implementation: [erincatto/box3d](https://github.com/erincatto/box3d) commit `042be585b58d7eebcafecb287053d2448c116b06` (MIT License).

Imported from Adventure revision `b6d61cf`. Phase history below describes the donor port.

## Package & Build
- Package home: `src/box3d` (import path `kaijuengine.com/box3d`)
- Pure Go (zero cgo), builds on `windows/amd64`, `linux/amd64`, `darwin/amd64`, `linux/arm64`, `darwin/arm64`, `js/wasm`
- Precision & SIMD mode: single-precision float32 with hardware Go Plan 9 assembly on `amd64` (SSE2 4-wide + AVX2 8-wide via `golang.org/x/sys/cpu` runtime detection and `WorldEnableSSE2Fallback`) and `arm64` (NEON 4-wide), plus pure-Go scalar fallback on other architectures (`!amd64 && !arm64`) and non-AVX2 CPUs. Strictly non-FMA (`MUL` + `ADD`) preserves bit-exact (`W4 == W8 == Scalar`) determinism across widths, platforms, and worker counts.

## Conventions
- Public API (from `include/box3d/*.h`): exported Go types/functions/constants with `b3` / `b3_` prefix stripped and PascalCase (`CreateWorld`, `WorldStep`, `BodyGetPosition`, `Vec3`, `Quat`, `StaticBody`, `DynamicBody`, etc.).
- Internal structs, helpers, and solver routines (from `src/*.h`, `src/*.c`): unexported Go identifiers prefixed with `b3` to preserve 1:1 diffability with upstream C17 sources.
- `void*` user data / context maps to `any`; C strings map to `string`; pointer+count parameters map to Go slices.
- All 30 upstream C unit test suites (`test/test_*.c`) are ported as `*_test.go` in `package box3d`.

## Phase Status
- [x] Phase 1: Base, IDs, types, math, scalar SIMD, rapidhash, containers, bitset, id_pool, hash set, name cache, allocators, scheduler
- [x] Phase 2: Collision geometry (aabb, distance/GJK/TOI, dynamic_tree, sphere, capsule, hull, mesh, height_field, compound, manifold, convex_manifold, triangle_manifold, mesh_contact, mover)
- [x] Phase 3: Physics world, bodies, shapes, sensors, broad_phase, contacts, islands, constraint_graph, solver_set, contact_solver, solver, parallel_for
- [x] Phase 4: All joints (joint, distance, motion_lock, motor, mover, parallel, pogo, prismatic, revolute, spherical, tire, weld, wheel), recording, replay, world_snapshot, full 30-suite test parity (all 30 suites passing with bit-exact C17 determinism hashes)
- [x] Phase 5: Replace Adventure temporary physics (`src/games/adventure/physics`) with `kaijuengine.com/box3d`
- [x] Phase 6: Hardware Plan 9 SIMD assembly kernels across all Box3D SIMD paths (`simd_geom_*`, `simd_sat_*`, `simd_solver_*` for `amd64` SSE2/AVX2 and `arm64` NEON) with 8-wide AVX2 solver/SAT plumbing and pure-Go scalar fallbacks
