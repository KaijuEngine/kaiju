# P1 · Texture ownership and publication

Codex renderer review of dd381ee5d and local fixes, Windows amd64, Go 1.27.0.

On reload the cache retired the Vulkan ID while the old CPU color tile and alpha mask remained available. A copied ID in a runtime cleanup could outlive explicit release. Failed uploads could publish CPU pixels before the GPU resource was usable. Shutdown could also discard pending releases.

Reload and eviction now withdraw both CPU inputs, cancel the old cleanup and transfer the handle to the release queue. Existing snapshots keep their immutable pixels. Each upload stages a private ID and CPU inputs until transfer succeeds. A superseded completion releases its own resources and leaves newer work intact. Cache shutdown drains retired and current handles. Texture, shader and mesh cleanups share a synchronized queue. The render thread detaches a batch before invoking callbacks.

## Checks from src

```powershell
go test -race -run '^Test(PainterCleanup|TextureLifetime|TextureCache|SurfaceGI)' -count=3 ./rendering
go test -count=1 ./rendering
```

Both passed. Tests count releases across three generations, repeated eviction and shutdown. They also check malformed input, failed transfer, replacement during upload, 800 concurrent submissions, callback scheduling during drain and shutdown rejection.

For a negative control, a local Go overlay restored unsynchronized append and in-place drain followed by slice reset in the two queue helpers. Running the painter tests under the race detector reported concurrent producer and drain access, a lost job and a dropped nested callback. The local log is `.cache/gi-pre-cleanup.log`.

The filtered and point diagnostic scripts applied their texture edits to fadc0d798, dd381ee5d and current sources. Generated Go passed syntax checks.

These host checks use counted handles and simulated completion failures. Native fault handling, peak staging memory and device parity need separate evidence. The [unstable idle pixels](parity.md) have no demonstrated link to reload or cleanup. Recheck ordinary materials on the Surface Duo 2 before accepting timings.

## Raw Vulkan image writes after R4

The public [image copy APIs](../../../../src/rendering/gpu_device_image.go) receive a handle without its owning texture. A region update or full copy could leave a previous upload's verified color eligible for the [uniform-map shader](uniform-verification.md). No caller in the checked engine or Gallery sources used either API. This gap does not explain the timing misses.

In `uniformmaps` builds each verified upload captures the [current write count](../../../../src/rendering/texture_uniform_epoch.go). Nonempty raw copy attempts advance it before submission. Draws reject all older proofs, including those published after the write. This costs one atomic read per verified texture check and may restore sampling on unrelated textures across devices even if the copy fails. A fresh verified upload qualifies again. Ordinary uploads and texture writes use their own internal paths. The untagged build uses an empty field and compiles out the constant-map epoch checks.

Both commands passed from `src` on Windows with the existing Go cache.

```powershell
go test -tags uniformmaps -count=3 -run '^TestTexture(ConstantMap|Lifetime|Cache)' ./rendering
go test -count=3 -run '^TestTexture(ConstantMap|Lifetime|Cache)' ./rendering
```

The [tagged regression](../../../../src/rendering/texture_uniform_test.go) exercises the public empty-region call, simulates a write between verification and publication, rejects both published and pending colors, and reuses the same handle for a new upload. It does not submit a native copy. Direct Vulkan calls outside the engine APIs bypass this tracking.

## Surface GI donor invalidation

Both raw image APIs call Vulkan directly. In all builds a nonempty attempt or render-target blit invalidates the affected image's CPU lighting tile even if a later copy fails. The [per-device index](../../../../src/rendering/surface_gi_images.go) retains one shared flag per live donor-capable image, including the white placeholder decoded on late opt-in. Freeing the Vulkan image removes the entry before handle reuse. Old snapshots and partial texture edits retain the flag. A complete replacement upload restores eligibility.

Before reusing a solution the renderer checks the write revision. After a relevant write it checks base, ORM and emissive inputs on revision or scene changes. A stale donor releases the old solution and reports fallback. This assumes raw operations are serialized with rendering. It does not change D3D12 texture writes, hardware ray effects or the handling of direct driver calls.

Run the [host regressions](../../../../src/rendering/surface_gi_images_test.go) from `src` with `go test -count=1 -run '^TestSurfaceGIRawWrite' ./rendering` and repeat with `-tags uniformmaps`. They simulate the pre-submit notification, cached and returning scenes, partial updates, late opt-in and handle reuse without a GPU.
