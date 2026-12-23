# Compact visibility holdout

The [frozen inputs](../../../../tools/gi-production/verify/truth/main.go) test the Gaussian candidate on additional Gallery receivers and lamp positions. They were selected before running this comparison. They cover nearby floor tiles, the inner and lower east pier, the opposite pier, a second point on the plinth, the bench top and a second control point behind the partition. The control repeats after the partition rises 10 m.

Use the [same independent reference](../../../../tools/gi-production/verify/truth/README.md) and [acceptance contract](../ACCEPTANCE.md). For this diagnostic, flag each lit point outside 95–105% of reference luminance, report the normalized absolute luminance error over all lit samples against 15%, and require exact zero in the sealed control. Test exact and shared lighting with both interpolations. Reject unresolved reference estimates and any mismatch between compact and dense shared site values. Report the adjacent-frame change separately. A few point samples cannot establish whole-image quality.

The visibility check rejected the first west pier point at X = −1.8 m before any sample comparison. The probe moved to X = −2.8 m at the same height, depth and frame.

Run from the repository root with a fresh output path.

```powershell
python -B tools/gi-production/verify/truth/truth.py --holdout > .cache/gi-compact-holdout.txt
if ($LASTEXITCODE) { throw "Incomplete holdout" }
```

## Independent result

**The frozen candidate misses the step edge even with exact donor lighting.** The [sample report](compact-holdout.txt) pins the inputs and the Gaussian implementation by hash. All fine references resolved. The table gives signed percentage error in linear incident luminance. Exact evaluates light at the sampled hit. Shared reuses donor lighting. The adaptive desktop game uses triangular interpolation. Bilinear is a separate diagnostic.

| Point and frame | Reference Y | Exact triangle | Shared triangle | Exact bilinear | Shared bilinear |
|---|---:|---:|---:|---:|---:|
| Tile-near 64 | 0.07343724 | **+8.06** | **+7.49** | +3.58 | +2.89 |
| Tile-step 110 | 0.09760635 | **−9.25** | **−12.08** | **−7.92** | **−10.87** |
| Pier-inner 39 | 0.10195147 | −3.42 | −3.13 | −3.72 | −3.38 |
| Pier-inner 40 | 0.10188334 | −3.45 | −3.16 | −3.75 | −3.41 |
| Pier-lower 92 | 0.08201244 | −2.94 | −2.29 | −3.00 | −2.37 |
| Pier-west 16 | 0.17111658 | −0.03 | +2.96 | −0.03 | +2.96 |
| Pedestal 60 | 0.21270012 | −0.33 | −0.23 | −0.30 | −0.24 |
| Seat 80 | 0.09421602 | −3.20 | −2.00 | −2.63 | −1.40 |
| Vault-dark 91 | 0 | zero | zero | zero | zero |
| Vault-open 91 | 0.03627153 | **−5.14** | −4.02 | **−5.01** | −3.94 |
| Normalized absolute error | | 3.09 | 3.55 | 2.62 | 3.08 |

Each aggregate divides the sum of absolute errors by the sum of lit reference values, counting both pier frames. The averages pass 15% while individual misses remain. The exact bilinear Vault-open miss is smaller than its reference uncertainty at two standard errors. Treat that case as marginal. Pier-inner dims by 0.00006814 ± 0.00000147 (one paired standard error). Shared triangle dims by 0.00009763 and shared bilinear by 0.00009517. The sign agrees but the predicted change is too large.

Compact and dense shared calculations agree on all 62,280 RGB vectors across the ten probes. The authored and opened compact fields retain 7,961,684 and 8,426,392 bytes respectively. This checks storage equivalence at 6,228 sites. It does not measure peak residency or establish lighting accuracy.

## Why the floor fails

After scoring, the independent reference integrated the floor taps separately. The Tile-step cell straddles the step at Z = −2.1 m. At X = ±0.30769 m and Z = −2.69231 m two sites sit inside solid geometry. They receive 10% of the total interpolation weight under both methods. Excluding them and renormalizing the two exposed taps gives ideal errors of +0.365% triangular and +1.936% bilinear. This diagnostic leaves the scored values above unchanged. Any production correction needs to distinguish a buried sample from a valid black sample and handle cells with no exposed taps.

Tile-near has four exposed taps. Interpolation alone gives +2.638% triangular and −0.671% bilinear with independently integrated light. Sampling the donors at exact hits increases these errors by 5.42 and 4.25 percentage points respectively. A receiver fix for buried taps cannot address that separate sampling error. Keep these points as regressions once the results are known.
