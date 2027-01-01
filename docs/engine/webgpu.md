# Export a WebGPU game

1. Open a project with a saved entry Stage. For an older managed SDK, use
   **File → Project engine** to update to a runtime with WebGPU support.
2. Choose **File → Build…**, select **Web** and click **Build** or **Build & Open**.
   Web uses Release. The editor saves pending changes,
   resolves components for Go's `js/wasm` target, cooks the selected
   Material Studio programs and exports the game to `build/web`. To export
   directly to another folder, click **Build To...** and use that folder
   in place of `build/web` in the server command below.
3. From the project root, start a local static server and visit
   [localhost](http://localhost:8080) in a WebGPU-enabled browser.

```sh
python -m http.server 8080 --bind 127.0.0.1 --directory build/web
```

To build the saved project from the command line, close the project in the
editor and run `kaiju build --project DIR --target web`. In a live editor,
use the `editor.buildWeb` action with save and build grants. Poll
`actions.status` with the returned job ID. A web build always packages
release assets and leaves desktop Play and the native executable untouched.

## Browser launcher

Web builds use `src/main_js.go` alongside `src/main.go`. The browser launcher
keeps game flags, UI registration and component bindings while leaving out the
native test runner, code generation commands and profiling tools. The desktop
crash monitor and its HTTP client are excluded from browser builds. Project
crash settings still apply to desktop releases.

An explicit SDK update migrates the original stock `src/main.std.go` when
`src/main_js.go` is absent. Commit both launcher files with the SDK pin.
If you customized startup, keep your changes and check the SDK's
`main_js.go` for the browser entry points. Use `//go:build !js` on the native
launcher so only one implementation is compiled for each target.

## Baked diffuse lighting

Bake [GI probes](baked_gi.md) on the desktop before exporting. Use
**Lighting → Bake** to publish a Stage-wide field or select **WebGPU**
for a separate budget and quality setting. Save Lighting and rebuild for
Web. Release validation checks the actual field against the saved Stage.
Sky visibility is a separate bake and can be enabled alongside diffuse GI.

In MCP, open the saved Stage and use `execute` with the following Lua.
The example creates an 8 MiB Web override. Saving needs the save grant.

```lua
local r = kaiju.render
r.configure{stage=true, platform="js", bakedGI={
    enabled=true, quality="medium", sampling="auto", memoryMiB=8}}
local result = r.gi_bake{platform="js"}
assert(result.available and not result.preview)
r.save{}
```

Use `render.gi_inspect{platform="js",layout=true}` to check coverage,
memory and freshness. In attached Lighting, use a separate call to
`kaiju.viewport.gi_probes{platform="js",enabled=true,section="review"}`.
Use `editor.buildWeb` with the usual build grants for the export.

The browser samples the packed field in stock lit meshes and cooked PBR
materials. Automatic sampling uses the vertex path. Select `pixel` to
evaluate against the final normal at each fragment. Both support GI-only
and coverage views, strength, receiver exclusions and adaptive grids.
Keep moving lights Real-time. Mixed lights keep direct lighting and shadows
live, and Baked fixtures leave the live list while the field is active.
This uses raster rendering and requires no ray tracing in the browser.

## Hosting

Publish the contents of `build/web` together on HTTPS. The editor copies
`wasm_exec.js` from the game's Go toolchain and writes `game.wasm.gz` and
one or more compressed content files. Small archives use `game.dat.gz`.
Larger archives use `game.dat.000.gz`, `game.dat.001.gz` and so on.
**Settings → Project → General → Web archive chunk size** limits each
content file to 64 MB by default (1 MB = 1,000,000 bytes). The exporter
reserves space for gzip overhead before compressing each part independently.

A static server can serve these files as ordinary binary
downloads. The loader uses the browser's gzip decompressor and streams the
module into WebAssembly. If the server supplies `Content-Encoding: gzip`,
the browser already decodes the response. Avoid compressing these files
a second time.

The page streams the WASM module alongside up to four archive parts at a
time. The progress bar counts decoded bytes across all downloads. At 100%
the page shows **Starting…** until the first game frame is ready.
The loader writes each part directly into its range in a single byte array.
Smaller parts reduce individual file sizes but the full archive still
needs to fit in browser memory.
Release packaging [follows project and stock dependencies](../editor/settings.md#release-content).
WebGPU uses stock shader metadata and WGSL, so native-only SPIR-V files
are excluded unless referenced separately.
Go reads the index and copies
individual assets into WASM memory as needed. Allow enough memory for the
decompressed archive, decoded resources and GPU uploads. Test
startup with an empty cache. Opening `index.html` directly from disk
doesn't provide the required server environment.

## Lossless geometry compression

The editor and command-line web exporter automatically compare ordinary
gzip with a geometry-optimized download. The exporter includes the extra
launcher code and metadata in the size comparison. The build log reports
the savings when the smaller version uses geometry compression. No external
encoder or project configuration is required.

For supported GLB meshes the exporter stores differences between successive
16-bit or 32-bit indices. Virtualized geometry pages can also refer to
byte-identical vertices in the original GLB. The browser restores the exact
archive in memory after downloading all parts and before starting Go. This
reduces transfer size while keeping the same decoded memory requirements,
mesh detail and streaming behavior. Exporting can take longer because the
editor measures both versions.

Keyed archives keep the standard gzip path. Unsupported streams and
unmatched vertices retain their original bytes. Native packaging is
unchanged. Deploy the generated HTML, JavaScript and data parts together.
Custom launchers must retain the geometry metadata and restoration step
from the generated files when present.

## Lossless texture compression

If FFmpeg with libwebp is on PATH or configured via `KAIJU_FFMPEG`, the
editor tries lossless WebP for 8-bit RGB and RGBA textures, font atlases
and grayscale glyph masks. The editor checks every decoded channel against
the source, including RGB at zero alpha. It keeps the original when the
candidate differs, is larger or fails to encode. All font sizes and layout
metrics remain available. This adds export time and requires no additional
server software. Without FFmpeg the build still uses gzip and retains PNGs.
The project files and desktop builds keep their original formats.

Read textures through the engine texture API or Go's `image.Decode`. A
packaged asset retains its key even when its encoding changes.

## Runtime

- The canvas receives keyboard, mouse, touch, stylus and gamepad input.
  Click in the game to resume browser audio. The animation loop follows
  the browser frame clock and resets elapsed time when a hidden tab resumes.
- Keep gameplay code and bindings in the game project. Native file dialogs,
  external programs and platform-specific libraries need browser alternatives.
  Use build constraints such as `//go:build !js` and `_js.go` for those paths.
- Author surfaces in Material Studio. The web cook retains editable source
  graphs in the project, uses the existing instance property layout and
  links WGSL with the web mesh and lighting code. Materials can use up to
  eight texture/sampler pairs. The browser backend supports ordinary and
  virtualized meshes, raster lighting, cascaded directional shadows and
  CPU particle simulation.
  Point and spot lights use the same per-view light lists and cached shadow
  maps as desktop. Turn on **Casts Shadows** on a lamp to let geometry block
  its light. **Range** and **Shadow priority** default to automatic.
  Transparent surfaces blend in draw order, so overlapping layers can differ
  from desktop rendering.
- The built-in camera filters run in order. Custom graphics stages and
  custom camera shaders need separate WebGPU support. Geometry and
  tessellation stages, hardware ray tracing and temporal upscaling are
  outside this target.
- For standalone compute shaders, put Tint on PATH or set `KAIJU_TINT`
  to its executable. The editor translates SPIR-V to WGSL at export.
  Use a single writable storage buffer at group 0, binding 0 with no push
  constants. Read back results after the queued frame completes.

## Virtualized Geometry

Web builds use the same [mesh eligibility rules and detail budgets](virtualized_geometry.md)
as desktop. If a project still uses an older WebGPU runtime, update it in
**File → Project engine** and rebuild for Web.

The browser reconstructs the full archive at startup, including the original
mesh and independently readable geometry pages. The renderer keeps coarse
geometry on the GPU and streams detail from browser memory. Go/WASM selects
pages per placement for each camera and directional shadow cascade. WebGPU
draws matching placements together with indexed instancing. Cached point
and spot shadows use the coarse mesh. Transparent meshes use the original
geometry.

## Browser checks

From the engine checkout, with Python Playwright and a browser installed,
run the smoke test against the exported folder. It serves only on loopback,
captures the first frame and reports runtime and WebGPU errors. For
headless software rendering use `--software` with Playwright Chromium.

```sh
python tools/web_smoke.py DIR/build/web --output .cache/web --channel msedge --resize
```

Use `--key w`, `--click X Y` or `--hold X Y` for a project's controls.
After a gesture, `--audio` also checks the WebAudio mixer.

Run the renderer checks independently of a game to verify texture updates,
offscreen rendering, pixel readback, bind group reuse and compute dispatch.
The geometry test checks coarse and refined coverage, instance colors,
directional shadow depth, cache resets and the original mesh view.
The lighting test makes only the last of 512 lamps reach a sample point.
It checks spot and point shadows, a point-light face boundary, cached depth
after a brightness change and the result of removing a blocker. With a
one-face update budget it also checks that a pending face stays dark and
that direct light returns when the face is ready.

```sh
python tools/web_renderer_test.py --channel msedge
python tools/web_renderer_test.py --software
```

To require physical BC7 sampling, run the following from the checkout
root. The browser must report a non-fallback adapter with
`texture-compression-bc`. The test uploads three KTX2 fixtures, reads
every texel in all four mips with a compute shader and compares the
RGBA bytes with the same [references](../../src/rendering/loaders/gltfcodec/basis/README.md#test-fixtures)
as [Direct3D 12](direct3d12.md#verify-both-backends). The command fails
if the hardware check cannot run.

```sh
python tools/web_renderer_test.py --hardware --channel msedge
```

To check a project's surface and shadow shaders offline, put Tint on PATH,
set `KAIJU_WEB_MATERIALS` to the absolute path of the project's `Content`
directory and run `go test -count=1 -run '^TestWebProjectMaterials$' ./rendering`
from `src`.
