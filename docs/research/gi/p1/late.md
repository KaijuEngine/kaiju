# Evaluating environment light after local lights

The [first live atlas](published.md) kept the diffuse coefficient live across the full local-light loop. The [alternative](../../../../tools/gi-production/dedicated.py) computes the environment term immediately after the loop in the enabled shader. The direct loop only adds to ambient. The change can still affect rounding. It leaves the ordinary shader byte-identical to the pre-P1 cook. The [independent replay](late-frames.txt) shows no differences for the 363 off frames, no differences in the 36 blackout frames and two pixels changing by two codes against the padded live tour.

## Surface Duo 2 at 1280 × 720

The [36 accepted blocks and two rejected logs](late-duo.zip) cover three mirrored trials per route. Each arm supplied 720 submissions per route. [Host intervals](late-duo.json) and [GPU pass totals](late-passes.json) include all accepted trials.

| Route | Off mean | Frozen mean | Live mean | Paired live mean Δ | Paired live P95 Δ |
|---|---:|---:|---:|---:|---:|
| Motion | 26.424 | 27.289 | 27.318 | +0.895 | +1.621 |
| Idle | 27.860 | 27.056 | 27.933 | +0.073 | +14.433 |

Motion passes the short development screen. Opaque increased 0.906 ms with live updates and 0.923 ms frozen. The first idle blocks vary substantially in both opaque and combine. The apparent +0.073 ms idle result cannot establish a pass. Across the final mirrored idle trial combine stayed between 13.994 and 14.108 ms while opaque took 10.990 and 11.015 ms off against 11.792 and 11.798 ms live. About 0.79 ms exceeds the entire idle allocation. Preserve the variation and test the cost of the bounded diffuse term separately. This build still uses the original staging path.

## Desktop staging trial

The [modified builder](../../../../tools/gi-production/publish.py) combines the late shader with the [scalar gather](compact-cpu.md) and borrowed input for one atlas. The data stays valid through staging before the next update. Other queued writes still own a copy. The per-slot address buffer is filled once. Changed frames now upload 147,456 bytes. Staging starts at 64 KiB and doubles to fit this single write. The reported GPU total on a moving tour was 1,171,168 bytes including three 256 KiB rings. CPU retained 8,160,520 bytes. Startup peaks and allocator overhead remain open.

The RTX 4070 [summary](stream-desktop.json) and [raw blocks](stream-desktop.zip) show +0.969 ms moving mean, +1.893 ms moving P95 and +0.004 ms idle. Frozen moving mean was +0.098 ms and P95 +1.188 ms. Reject a claim that staging solved the tail. This comparison changed three mechanisms and cannot assign individual time savings. The earlier desktop capture uses the same shader cook with the original staging and gather. The measured desktop executable predates a correction permitting fused multiply-add on ARM64 and a guard for empty donor sets. Both cases have independent checks in the incident package.

## Reproduction

Follow the [compact workflow](compact.md#reproduction) replacing `--dedicated` with `--late` and `gi-dedicated` with `gi-late`. Pass `--project .cache/gi-late-game` to the shader verifier. Use fresh output paths. The ordinary authoring checks found 25 entities, four components and five editable materials out of five.

```powershell
python -B tools/gi-production/publish.py --late .cache/gi-pub-late
python -B tools/gi-production/android/build.py session --published --verify-pixels --reuse-archive --project .cache/gi-pub-late --output-dir .cache/gi-pub-late-apks
python -B tools/gi-production/publish.py --stream --late .cache/gi-stream-game
python -B tools/gi-production/receivers.py .cache/gi-stream-game/build/game.exe .cache/gi-stream-desktop --published
```

Run the [Android short comparison](../../../../tools/gi-production/android/README.md#published-surface-illumination) with `--routes idle tour --modes off lookup shared`.

| Measured artifact | SHA-256 |
|---|---|
| game.dat | `4a1ecb7718bc0dcc756b305e81c03dd86b629c77662b49562d177bb6228c5b2d` |
| Android session | `1a1a2eb7dfbca0a33bf286374a4bd97e74764e5d535ac1fa2417ef06fb242ec8` |
| Desktop replay | `d7954e893253f6c22ff9aaf588ee2a93851cfb0453ddc7e7b9305b5c5af65d25` |
| Desktop staging trial | `a62f80f99abeed5564cfc357e688580acc6707fb3b973c3b9718974b6d75a7e5` |
