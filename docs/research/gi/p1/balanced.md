# Balancing the four CPU workers

The [acquisition overlap trial](relaxed.md) missed moving P95 by 0.0193 ms. Contiguous groups of neighboring triangles gave one worker 149,568 weighted links to gather and another 95,566. The [compact update](../../../../src/rendering/gi/incident/donor.go) now distributes consecutive blocks of 32 across four lanes, retaining the original order within each sum. The standard dense control stays contiguous. The largest gather fell to 126,379 links. Across the 324 lit updates, the largest per-tick ratio of shadow queries to the four-worker mean fell from 1.251 to 1.038.

## Measured desktop build

The RTX 4070 at 1280 × 720 ran [36 blocks](balanced-desktop.zip) with [three paired trials per route](balanced-desktop.json). These are incremental submission times over the same disabled game. The [independent review](balanced-verification.md) examines the per-frame captures and trial statistics.

| Route | Mean Δ | P95 Δ | GPU mean Δ |
|---|---:|---:|---:|
| Tour | +0.217 ms | +0.741 ms | +0.026 ms |
| Idle | +0.060 ms | +0.642 ms | +0.107 ms |

All three short host statistics meet the desktop screen. Idle GPU time alone is slightly over 0.1 ms. The active route showed 59 early solutions, 59 published changes and zero repeated solves at tick 60. Host and GPU work overlap. The runs span different submission conditions and do not isolate the speedup attributable to lane assignment. No sustained verdict follows.

The [tour](balanced-motion.mp4) shows off on the left and live on the right. All blackouts matched. Nine off images differed from the old control at a total of 88 pixel observations by one channel code. The current implementation retains one view, static opaque geometry and a diagnostic shader permutation. The [target phone](../ACCEPTANCE.md) still needs separate qualification.

## Reproduction

Create the [relaxed cook](relaxed.md#reproduction), then from the checkout root run the following in fresh directories.

```powershell
python -B tools/gi-production/publish.py --stream --relaxed --overlap .cache/gi-balanced
python -B tools/gi-production/receivers.py .cache/gi-balanced/build/game.exe .cache/gi-balanced-desktop --published
```

The measured executable SHA-256 is `1ba2eb3473810a0237dabee6d1f43be99071d49003a6601feaa1acdaf3cbf9e0`. Its archive matches the relaxed build. Extract the local `.cache/Afterlight-Balanced-Windows.zip` and run `shared.cmd`, `off.cmd` or `lookup.cmd`. The lookup freezes its first lit field for comparison.
