# Compact Gallery CPU update

The [compact gather](../../../../src/rendering/gi/incident/donor.go) now reads the three color channels directly into separate running sums. It preserves the link order, product precision, four-worker limit, shadow queries, material samples and storage. Go 1.27.5 on Windows AMD64 kept the sums in registers. The previous loop copied the vectors and spilled each sum to the stack. A 3,600-update Go CPU profile of that loop attributed 52.5% of samples to gathering and 30.1% to donor lighting, including field construction in the denominator.

**Verification.** The real authored Gallery inputs matched the geometry and material hashes in the [reference harness](../../../../tools/gi-production/verify/truth/candidate.go). All 2,242,080 vectors over 360 poses matched dense sharing exactly. The compact field retained 7,961,772 bytes and 10,026 donors with either gather. The incident package tests passed. These CPU checks exclude GPU publication, frame scheduling, display and peak memory.

## Two comparisons

On the Ryzen 9 5950X, separate 1,440-update runs in original, scalar, scalar, original order gave means of 1.356, 1.234, 1.525 and 1.490 ms. P95 was 2.026, 2.520, 3.020 and 2.513 ms. The results varied with desktop load. Neither implementation changed its allocation count of 16 per update.

For the second comparison, pair both implementations at the same pose in one process. Alternate the order every tick and reverse the order each tour. Warm up for one tour, then record twelve. Check whole-field equality after every pair. The lamp follows the tour stroke, with zero radiance during its final 36 ticks. Time each call to Field.Update including workers, seams and padding. Use nearest-rank P95. Both arms keep independent mutable state.

| CPU sample | Calls per arm | Original mean | Scalar mean | Original P95 | Scalar P95 |
|---|---:|---:|---:|---:|---:|
| Full tours | 4,320 | 1.746 ms | 1.494 ms | 3.091 ms | 3.008 ms |
| Lit ticks | 3,888 | 1.795 ms | 1.550 ms | 3.496 ms | 3.020 ms |

All twelve tour means improved. The full-tour P95 difference was small relative to the observed timing variation. Keep the change for the consistent mean reduction and verify the integrated P95 separately. These measurements cannot establish the desktop frame budget.

## Replay

The [archive](compact-cpu.zip) contains the original donor source, test-only paired Go overlay, standalone benchmark, runner and raw results. Run from the repository root with the Gallery generator dependencies installed. The runner checks the current checkout against dense sharing, then times the archived pair with the same scene input. The overlay exposes the old gather only in the paired process.

```powershell
Expand-Archive docs/research/gi/p1/compact-cpu.zip .cache/compact-cpu -Force
python -B .cache/compact-cpu/replay.py
Set-Location src
go test -count=1 ./rendering/gi/incident
```
