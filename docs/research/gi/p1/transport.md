# Runtime diffuse transport through sixteen orders

Afterlight now runs a persistent multi-bounce field in the regular renderer. [Watch the disabled and enabled desktop tour](current16-motion.mp4). The saved [Lighting profile](profile16.json) also activates the field in an ordinary game build. A separate [independent review](current16-verification.md) finds exact returning poses and residual silhouette errors. Mobile, dynamic and competitive acceptance remain open.

## Artist path

Use **Lighting → Materials** in a matching editor. Start with the [profile guide](../../../engine/lighting.md#experimental-surface-gi). Choose one or sixteen orders. On the higher setting enable temporal reuse for a moving lamp. Guide openings applies to opaque, parallel rectangular obstructions. The indirect-only view isolates diffuse light. Save and relaunch so that meshes and textures are captured before the Stage loads. Existing profiles omit the setting and stay disabled.

The configuration lives on the view. The renderer retains source UVs and texture tiles at startup when any applicable profile requires the feature. The vertex lattice needs unique, rigid meshes, no prepass and flat face normals. The initial tour uses one point light. The current branch also evaluates [directional and spot sources](sources.md) in the selected view and integrates stock PBR emission when building the compact profile. The [profile report](profile16-headless.json) records actual versus requested settings and fallback. Unsupported geometry does not gain a guessed material.

The fresh [project validation](profile16-validation.json) passed with one Stage, 25 entities, four components and five editable materials of five. In the isolated saved project, four headless edits selected 16, 1, 0, then 16 orders. Each ran in its own editor process and a separate process reopened the profile. The first and last retained guidance and temporal reuse. One retained guidance and cleared temporal reuse. Off returned the zero setting. The untagged game screenshot and the explicit shared game both produced SHA-256 `bcbc1971dcc2a53dce2bc95b08fe7fe38820962df62143c811689e76f6132fd3` at idle frame 12. The disabled control produced `64c0cb8242e341734a3b374eecbd06bf496033819503548c8d600bda3631c2d6`. These are the [saved profile](profile16-idle.png) and [disabled](profile16-off.png) images. The [headless renderer](profile16-headless.json) reported 6,228 sites, 10,048 donors, one light and 16 orders with no skips or fallback.

## What the reference establishes

The [finite solver](../../../../src/rendering/gi/incident/propagation.go) reuses the first-hit rows. Each donor gathers unpadded incident light from up to three visible chart sites. Each additional order uses a nonnegative row with channel sum at most one. Display padding and seam blending happen after propagation. The [rectangular sampler](../../../../src/rendering/gi/incident/opening.go) clips strips fully covered by the projection of an opaque parallel face. It retains first-hit tests and the existing cosine complement. Unsupported donors keep the original estimator.

The [independent integration](../../../../tools/gi-production/verify/multibounce/README.md) reduced the open aperture error from +16.87% to +1.02% at unchanged ray count. Sealed paths and hidden first-order light were zero. The hidden second-order path responded. The closed 80% cavity was 40.42% low at four orders and 2.84% low at sixteen against depth 64. Held-out point luminance was within 4.19%, with a 5.50% red deficit on the higher-sample repeat of Beyond. These points do not establish whole-view equivalence.

## Measured variants on the RTX 4070

All measurements are paired host deltas in ms over an otherwise matching disabled rendering at 1280 × 720. Idle is a separate stationary mean. Each row includes three mirrored trials and 720 aligned samples per route. The build and sampler differ between rows.

| Implementation | Motion mean | Motion P95 | Motion P99 | Idle mean | Raw trials |
|---|---:|---:|---:|---:|---|
| [Full finite solve](half16-desktop.json) | 8.461 | 11.409 | 12.813 | 0.138 | [36 blocks](half16-desktop.zip) |
| [Initial feedback](temporal16-desktop.json) | 0.815 | 1.472 | 6.142 | 0.045 | [36 blocks](temporal16-desktop.zip) |
| [Original triangles with corrected support](guard16-desktop.json) | 0.963 | 1.514 | 6.217 | 0.042 | [36 blocks](guard16-desktop.zip) |
| [Ordinary renderer with corrected support](current16-desktop.json) | 0.666 | 1.194 | 5.722 | 0.113 | [36 blocks](current16-desktop.zip) |
| [Corrected support with a direct point shadow](shadow16-desktop.json) | 1.901 | 3.007 | 7.527 | 0.006 | [36 blocks](shadow16-desktop.zip) |

The separate [one-order direct shadow test](point2-desktop.json) added 2.667 ms moving to render direct shadows and 1.201 ms to add diffuse light on top. See the [matched blocks](point2-desktop.zip) and [projection failures](point.md). The sixteen-order trial added 2.607 ms direct, 4.508 ms combined. The CPU depth image is an expensive control. Ordinary point lighting still lacks that shadow. In the first attempted sixteen-order diagnostic, the RGBA8 light image rejected out-of-range values and the draw failed with a missing mapping. The floating-point variant uses one RGBA16F mip at 256 × 256 with 294,912 bytes per changed upload. The ordinary renderer uses its existing floating-point view buffer.

## Feedback failures and repair

The [first replay](temporal16-motion.mp4) looked stable in the Gallery. A [moving screen test](temporal-verification.md) exposed 40.2% stale light. A global energy test missed a separate newly dark room. The current solver checks support per face and color, replaces the prior direct term before propagating, and solves all orders on support changes, after large moves or at rest. The independent tests passed both previously failing blackouts. Even then 863 of 766,815 positive site samples exceeded 15% relative error. Partial changes within a face remain a risk.

[Original feedback](gi-motion16.txt), [global correction](gi-motion-corrected.txt) and [per-face support](gi-motion-guard.txt) use the Gallery light trajectory. The first uses double-precision phase positions before conversion. Later comparisons use the game formula. In the corrected run the worst aggregate absolute luminance difference was 0.341% per tick against full-depth updates. Brightness was 99.851–100.285%. These are site sums, not camera-weighted image scores.

The early variants forced a full solve after 64 incremental frames. That caused the repeated P99 spikes. A [new replay](gi-motion-decay.txt) measures whether repeated application of the positive transport operator to a unit field falls below 0.9 in all channels within eight steps at construction. Such fields may continue incremental updates without periodic rebasing. Other fields retain the cap. Only two lit full solves remained on this tour, at the initial pose and reappearance. The maximum aggregate error did not increase. The extra construction work is a cold cost.

## Reproduce

Build a current raw-source editor from `src` as in [the engine guide](../../../../AGENTS.md). From the repository root, use a fresh destination for each cook. The ordinary integration uses the usual Studio assets. The special variants start with the archived [stable cook](stable.md), the [verified white treatment](parity.md) or the [shadow cook](point.md). The current source includes the contraction test. Earlier measured runs are retained as evidence and should not be attributed to the latest solver.

```powershell
$d = "tools/gi-production"
python -B "$d/author.py" .\kaijuengine.com.exe .cache/gi-current16
python -B "$d/desktop.py" shared --project .cache/gi-current16 --receiver adaptive --sampler temporal16 --build-only
python -B "$d/receivers.py" .cache/gi-current16/build/game.exe .cache/gi-current16-desktop --temporal16
python -B "$d/verify/multibounce/run.py" --guided
python -B "$d/verify/multibounce/motion.py"
python -B "$d/controlled.py" .cache/gi-stable .cache/gi-half16 --orders 16
python -B "$d/controlled.py" .cache/gi-white .cache/gi-guard16 --orders 16 --temporal
python -B "$d/controlled.py" .cache/gi-point2 .cache/gi-shadow16 --orders 16 --temporal
python -B "$d/receivers.py" .cache/gi-guard16/build/game.exe .cache/gi-guard16-desktop --published
python -B "$d/point_measure.py" .cache/gi-shadow16/build/game.exe .cache/gi-shadow16-desktop
```

For the artist workflow enable the profile in a separately authored copy, then build with `desktop.py original --engine . --project DIR --build-only`. Here the original option omits the benchmark-specific Go build tag. The engine itself is current. Extract the local `.cache/Afterlight-Profile16-Windows.zip` for an ordinary packaged game, or `.cache/Afterlight-Current16-Windows.zip` for separate diagnostic launchers. No code changes to gameplay are needed to enable a saved lighting profile in an unrelated supported project.
