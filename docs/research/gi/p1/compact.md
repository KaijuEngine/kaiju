# Afterlight compact visibility trial

## Retained controls and limits

Codex started from 853204c7b. Keep the [area controls](recovery.md), Gallery, 168 directions, 1,048,576 visibility rays and independent finite source. A 16-byte weighted donor record caps the row payload at 16,777,216 bytes versus 31,457,280 bytes for dense shared samples. Charge scratch, donors, geometry and publication separately. Apply the [acceptance contract](../ACCEPTANCE.md), including 32 MB total mobile, 0.3 ms mobile idle and 1.5 ms desktop moving P95. Two matched rounds or one engineering day per approach, whichever comes first.

## First comparison

Compact storage reproduced all 62,280 site values of the corresponding dense shared candidate exactly. The field retained 8,414,308 bytes against 31,836,060. The RTX 4070 game reported 8,505,488 CPU and 993,936 GPU bytes at tick 60 with 9,722 donors. This excludes build and retirement peaks. Initial 720p smoke replay used the adaptive control mesh.

The first projected allocation with equal-area cells reduced shared bilinear floor bias at ticks 1, 46 and 101 to +1.86%, +2.85% and +1.16%. Sealed remained black but the lit partition and reopened control failed at +9.23% and +8.97%. Most excess came from large distant donors. For the second comparison, use local cells on a rectangle only when the perpendicular footprint disk with radius half the donor plane distance fits. This covers 20% of the parallel cosine distribution. Keep the original rank sampling on oblique and distant patches.

The second comparison improved both partition probes under sharing but EastPier reached +6.52% shared and the reopened exact control reached +5.07%. Both projected allocation comparisons closed. [Rejected outputs and source changes](compact-rejected.zip) retain those results.

## Integrating geometric weights

The next comparison held the original allocation fixed. Fully facing rectangular patches covering the local disk use four Gauss points per cell for the smooth weighting term. One ray to the center still decides visibility and material. The [finite tests](compact-incident.txt) and [Gallery probes](compact-probes.txt) passed the original screens, including both sealed tests and the reopened partition. Floor errors were +0.26%, −1.50% and +0.59% with bilinear sharing. Every one of 62,280 site vectors matched dense sharing exactly. The authored field retained 7,961,684 bytes and construction allocated 10,828,848 Go bytes. Total allocation over that interval is not a measurement of peak residency.

The [adaptive replay](compact-motion.mp4) pairs off and live at 30 simulation steps per second. [Independent verification](compact-verification.md) checked all 363 frames and the [timing data](compact-desktop.zip) against the [summary](compact-desktop.json). This build predates guarded padding. The executable hash starts with 0235a91c and the unchanged archive with e39c5409. [Additional probes](compact-holdout.md) then failed at a tile beside a step. The first [original triangle publication](published-motion.mp4) isolates the coverage effect. See [review](published-verification.md).

## Dedicated shader comparison

One material cook contains separate ordinary, remapped and texture programs. All five ordinary shaders match pre-P1 SPIR-V. The lookup uses binding 13 and leaves both shadow arrays intact. [Authoring evidence](dedicated-authoring.json) covers a disposable copy. The original APK c65f3b92 crashed when an early draw preceded camera initialization. Setting up the receiver before Stage load corrected this. On APK 46564a57, [fixed-tick renderer and display hashes](dedicated-pixels.json) varied even when disabled. The two off launches differed by 277 displayed pixels above one code. This failure is upstream of or concurrent with display composition. It prevents a mobile parity claim.

## Reproduction

Use fresh output directories and the [area build workflow](recovery.md#reproduction). Use the current incident package with the reference harness. For the adaptive game, select `AFTERLIGHT_SAMPLER=compact` with `AFTERLIGHT_RECEIVER=adaptive` and `--compact` for receivers.py. The updated source includes subsequent recovery changes.

```powershell
python -B tools/gi-production/verify/truth/truth.py --compact
python -B tools/gi-production/verify/truth/truth.py --holdout
python -B tools/gi-production/verify/truth/truth.py --atlas .cache/gi-filtered-atlas.rgba
python -B tools/gi-production/filtered.py engine --dedicated
python -B tools/gi-production/author.py .cache/gi-dedicated-display/probe.exe .cache/gi-dedicated-game
python -B tools/gi-production/filtered.py gameplay --dedicated
python -B tools/gi-production/desktop.py live --engine .cache/gi-dedicated-display --project .cache/gi-dedicated-game --build-only
python -B tools/gi-production/verify/dedicated.py
python -B tools/gi-production/publish.py .cache/gi-published-game
python -B tools/gi-production/receivers.py .cache/gi-published-game/build/game.exe .cache/gi-published-desktop --published
```

The fixed texture is exclusive to the separate frozen comparison. The publication build removes its embed and starts with zeroed pixels. Follow the [Android runner](../../../../tools/gi-production/android/README.md) with the explicit authorized serial. Use the same archive across desktop and phone.
