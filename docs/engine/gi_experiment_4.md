# GI research note · Experiment 4

**Decision — retire per-patch directional guiding.** It made more rays
find light. The improvement in reconstructed lighting was small, and
maintaining the guide cost more CPU time at the four-ray mobile target.
Experiment 3 at `c29dfe263` remains the control. The prototype was removed.

## What we tried

Each patch divided its cosine-weighted hemisphere into eight equal
azimuth sectors. After at least 16 observations, 55% of the angular
distribution followed the mean unweighted indirect luminance in each
sector. The remaining 45% explored uniformly. Escapes counted as zero.
After 16 visits per sector its average used a 1/16 update weight.
The radial strata stayed unchanged. The estimator multiplied every
indirect return by 0.125 divided by the sector probability. We froze
probabilities until the next batch and reset them on lamp changes.
The guide added 72 bytes per slot, or 576 KiB for 8,192 slots.

An alternative using RMS brightness and 35% exploration helped at
larger budgets but hurt one- and two-ray accuracy and increased lamp
recovery to 99% from 46 to 59 updates. We retained the mean for the
comparison. This pilot changed both the statistic and the mixture.

## Evidence

We ran the [lab suite](gi_laboratory.md) on a Ryzen 9 5950X under Windows.
Each mode ran 5,400 updates with matching seeds, poses and probe grids.
Convergence totals cover seven scenes × 96 updates at four rays per
patch maximum. Final error averages the seven final linear indirect RGB
mean absolute errors against 256 paths per probe.

| Metric | Fixed | Adaptive | Guided |
| --- | ---: | ---: | ---: |
| Hemisphere rays | 10,515,964 | 6,228,029 | 5,930,753 |
| Rays returning light | 78.24% | 75.96% | 81.87% |
| Final error | 0.004618 | 0.004684 | 0.004663 |
| Mean error across updates | 0.005501 | 0.005580 | 0.005579 |
| Mean cache time, ms | 1.98 | 1.28 | 1.32 |
| Lamp off, updates to 90% | 140 | 1 | 1 |
| Lamp on, updates to 90% | 136 | 6 | 6 |
| Replay mean error | 0.009581 | 0.009547 | 0.009388 |
| Scaling mean error | 0.004516 | 0.004604 | 0.004549 |
| Scaling skipped requests | 22,598 | 8,133 | 8,690 |

Reversing the order of the two adaptive runs reproduced every
non-timing field in convergence. The four-ray CPU means were 1.25 ms
adaptive and 1.33 ms guided. At eight rays the apparent time saving
reversed on the repeat. At 32 rays the guide saved 9.2% of rays with
nearly identical CPU time. At one ray there was no saving.

The 0.46% relative reduction in final error at four rays is small
compared with the uncertainty from one seed sequence and finite
reference sampling. The guide favored productive directions, but
the cache still sampled every resident patch. The next test should
vary where we spend work across surfaces and verify results at new
probe locations with a stronger reference. These CPU fixtures do
not establish performance on a phone or against a shipping engine.
