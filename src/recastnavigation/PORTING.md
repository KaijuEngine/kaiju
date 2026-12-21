# Kaiju Recast Navigation port

This copy comes from Adventure revision `c200ab7`. All five library packages,
19 test files, the native fixture generator, three fixtures and the license
are included. Kaiju uses its own module path. The valid polygon lookup test
now enables polygon flags. The pinned reference skips the proposed
no-spans behavior for degenerate triangles. A separate test exercises the
current point and line footprints.

## Integration map

* Adventure's engine navigation code lives in
  [engine/systems/navigation](../engine/systems/navigation/README.md).
  The original grid API remains available. Detour data keeps its float32
  layout even when engine transforms use F64.
* The movement, binding, sector and checkpoint code from Adventure's world
  lives in [agents](../engine/systems/navigation/agents). Its simulation
  cadence comes from Adventure's simlod package. The motor takes collision
  and water queries from the caller and includes a Box3D implementation.
  Runtime tests use independent geometry fixtures in place of game maps.
* The route tracing, travel times and sector coverage from the routine
  baker are in [itinerary.go](../engine/systems/navigation/itinerary.go).
  Schedules and choices of activities belong to the game.
* Editor and headless sessions expose the runtime through `kaiju.navigation`.
  The editor checkout contains the Lua example at
  `docs/examples/automation/navigation.lua`. The game SDK has no editor
  dependency.

The reference implementation is Recast Navigation commit [9f4ce64458dfae86e1239c525ddc219c4e9e06f1](https://github.com/recastnavigation/recastnavigation/tree/9f4ce64458dfae86e1239c525ddc219c4e9e06f1). These are altered, engine-maintained Go sources. They incorporate the [actfuns Go translation at 9d1a09ada038de17331aa2933bda24f77d08c999](https://github.com/actfuns/recastnavigation/tree/9d1a09ada038de17331aa2933bda24f77d08c999), distributed under the upstream Zlib license. See License.txt.

## Libraries and verification

The five packages correspond to Recast, Detour, DetourCrowd, DetourTileCache, and DebugUtils. Engine clients use kaijuengine.com/engine/systems/navigation. Run the Go suites with `go test ./recastnavigation/...` from the Go module root. The upstream CMake Tests target provides the independent C++ reference. At this revision the native runner passes 5,000 assertions across 32 test cases and skips its documented degenerate-triangle case. The upstream allocation tests exercise C++ constructors, destructors and custom allocators. Go uses slices and garbage collection for temporary vectors. The Go ownership tests exercise copied polygon buffers and retained pooled spans.

The fixture generator in `testdata/reference.cpp` links the pinned native Recast, Detour and DebugUtils libraries. Its three output paths are `incline.chf`, `incline.cset` and `pair.detour`, in that order. Run it from `testdata` after building the reference with `RECASTNAVIGATION_DEMO=OFF`. Run `go test ./recastnavigation/debug_utils ./recastnavigation/detour` from `src` to compare compact heightfields, watershed contours and serialized Detour tiles byte for byte with those fixtures. The tests also load the native bytes and traverse the two-polygon corridor.

Kaiju extends Detour with budgeted path-prefix access, directed area costs, optional tile filtering and independently editable topology copies. Changes to rasterization, serialization and reference handling should be checked against the committed native fixtures. The engine build uses only Go sources.
