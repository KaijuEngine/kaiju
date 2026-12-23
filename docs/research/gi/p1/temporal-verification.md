# Independent review of one-step diffuse propagation

**The second correction clears both moving-shadow controls.** With the lamp still on, a 15 cm change in height blocked every direct path to both reflectors. The initial estimate retained 40.2% of the old light. A separate issue appears in the initial timing trial. The pooled desktop P95 meets the target by 0.028 ms, but one of three trials misses, and full updates cause regular spikes.

## First desktop trial

I verified all 36 CSVs and 36 logs in the [archive](temporal16-desktop.zip) against the working files. The 4,320 records have consecutive ticks 34–153 and sequences 33–152, no dropped measurements, positive timing queries and matching elapsed sums. All 450 [summary statistics](temporal16-desktop.json) reproduce independently using the [pairing and rank rules](compact-verification.md#timing). These blocks precede blackout. The RTX 4070 rendered 1280 × 720.

| Mode | Host mean ms | Paired mean Δ ms | Paired P95 Δ ms | Paired P99 Δ ms |
|---|---:|---:|---:|---:|
| Idle off | 0.931812 | — | — | — |
| Idle lookup | 0.979753 | +0.047942 | +0.6647 | +0.8985 |
| Idle shared | 0.977044 | +0.045233 | +0.6526 | +0.8291 |
| Tour off | 1.000721 | — | — | — |
| Tour lookup | 1.044894 | +0.044173 | +0.5877 | +0.7829 |
| Tour shared | 1.815613 | +0.814892 | +1.4720 | +6.1418 |

The three moving shared increments average +0.761308, +0.803463 and +0.879904 ms with paired P95 values +1.4396, +1.413599 and **+1.5210 ms**. Of 720 moving pairs, 35 exceed +1.5 ms and eight exceed +6 ms. The largest increment is +7.003401 ms. Ticks 68 and 133 contain all twelve recurring spikes between +4.361 and +7.003 ms, 65 updates apart. This matches the cadence of 64 incremental steps followed by one full solve. Absolute shared P99 is 6.9045 ms.

The moving shared logs show 9 and 59 early solves and updates at ticks 10 and 60, no skips, recomputations or fallback, 6,228 sites, 10,048 donors, 8,733,024 reported CPU bytes, 2,219,744 reported GPU bytes and 294,912 uploaded bytes. Idle shared reports one solve and one update with 1,171,168 GPU bytes and zero upload at the same ticks. These are sampled counters. The trial measures the initial code only.

| Initial artifact | SHA-256 |
|---|---|
| game.exe | `eebc70730f96695534ae8e8ff6a00868a8f25b6c216182b1b4d79c4bf3097aa1` |
| game.dat | `8c2a45c4137682507d57269ce26bc166b07b3adc535c703e7e42f23dfab944aa` |
| propagation.go | `510a2df390c8a2c38499e7588949c35e4b7aed00a722a2aa883fa8505b8dfe37` |
| Summary | `827afaf91de8358f87d46c81eb5f88f1fecdca018e9ca9ea296f102e18e85c38` |

## Motion on the Gallery

The [motion script](../../../../tools/gi-production/verify/multibounce/motion.py) compares rolling updates to full 16-order solutions on the same guided field. The [independent path controls](../../../../tools/gi-production/verify/multibounce/README.md) evaluate spatial error separately. Both motion arms share the same visibility links and material approximation. Summing all sites gives equal weight to every chart sample, including buried and hidden sites. These figures measure temporal lag in the solver. They cannot establish visible pixel error.

I rebuilt the 276-face fixture with verified material and geometry hashes and replaced the reference script's FP64 lamp computation with the [game's FP32 phase and sine](../../../../tools/gi-production/gameplay/tour.go). Of 363 coordinates, 250 differed. This barely affects the initial worst aggregate error, from 0.613863% to 0.613864%. The separate first correction below replaces the previous first order and restarts the full solve when incoming energy vanishes or changes by more than 10% of current energy.

| Measure over 363 ticks | Initial | First correction |
|---|---:|---:|
| Worst sum of absolute Y differences divided by sum of full Y | 0.613864% | 0.340669% |
| Worst aggregate tick | 175 | 175 |
| Brightness ratio range | 0.996962–1.004507 | 0.998512–1.002854 |
| Peak linear channel difference | 0.028410 | 0.013636 |
| Largest absolute Y difference | 0.012692 | 0.005871 |
| Largest relative Y difference at positive sites | 45.63% | 21.94% |
| Above 15% relative error out of 766,815 positive samples | 864 | 863 |
| Nonzero at exact-black sites | 0 | 0 |

Both largest absolute errors were on Vermilion site 5828, at tick 20 initially and 251 after correction. The worst original relative error is North site 2869 at tick 107, Y = 0.022598 versus 0.015518. The corrected maximum is Recess site 5882 at tick 109, Y = 0.002013 versus 0.001650. The larger relative errors include very dark sites. All 36 blackout ticks gave zero. The next stationary call after motion matched full depth.

I also ran a third independent rolling field, overwriting its nine display padding destinations after each lit update except the last. All 2,934 deliberate writes left subsequent values bit-identical to the unmodified rolling field. This agrees with the ordering in [propagation.go](../../../../src/rendering/gi/incident/propagation.go), which saves the unpadded sum before [chart resolution](../../../../src/rendering/gi/incident/padding.go).

## Moving-screen regression

The [regression test](../../../../src/rendering/gi/incident/dynamic_test.go) uses two 80% diffuse triangles facing one another at z = 0 and 1.5. A stationary black screen at x = 1.25 extends from z = 0.75 to 1.2. The lamp moves from (1.27,0,1.25) to (1.27,0.01,1.10), then advances by 0.01 m in Y per tick. All direct paths now cross the screen. No energy can persist. The initial center Y sequence was 0.0205419045, 0.00825196784, 0.000588815776, 0.000236628955, 0.0000168753322, 0.00000678217611, 0.000000483678377 and 0.00000019438977. The full solution was zero on ticks 1–7. On reopening at tick 8 the initial solver returned 0.0121814227 versus 0.0204019584.

The first correction, propagation.go SHA-256 `459ed7b38eae31c83d7a467df0902671c5fdd75f6a51ad00744a6f0ebe07dc81`, clears that residual. **A second illuminated region can mask a local loss of light.** Extending the screen down to z = −4 and adding a separate region produced 0.0005882892 on the first dark tick versus an exact zero. That is 2.87% of the previous 0.02053016. Subsequent estimates were 0.00023890007, 0.0000168448 and 0.000006841053. The global change test never triggered on those ticks.

The second correction, propagation.go SHA-256 `805e05be242d3c21935edf4c6c3caf2ea3a3e870a976597e45340bf75ab2ebe1`, checks transitions to and from zero separately by face and color channel. Both regression cases now give exact zero over the blocked receiver and reflector on all seven dark updates. The unrelated receiver stays lit. Reopening exactly matches the full center values 0.0204019584 and 0.0203929357. The 363-tick FP32 Gallery replay reproduced all first-correction statistics, including all 2,934 writes to padding. Full solves occurred on lit ticks 0, 65, 130, 195, 260 and 360. A partial loss within a still-lit face need not trip this check. The local error and periodic timing concerns remain open.

## Replay

From the repository root, outside hardware measurements, run the motion check and the screen regression against the implementation under test.

```powershell
$env:GOMAXPROCS = '2'
python -B tools/gi-production/verify/multibounce/motion.py
Set-Location src
go test -count=1 -v -run '^TestAdvanceLampBehindScreen$' ./rendering/gi/incident
```

For the independent motion check, use [motion.go](../../../../tools/gi-production/verify/multibounce/motion.go) in a disposable copy. Compute `phase := matrix.Float(tick%360)/360` and `z := matrix.Float(2.10) + matrix.Float(1.25)*matrix.Sin(4*matrix.Deg2Rad(180)*phase)`. Use no lamps at phase ≥ 0.90. Record the per-site difference before any stationary correction. For each positive full Y, divide its absolute error by that Y and count values over 0.15. Count every nonzero result where full Y is zero separately.

For the padding challenge, compile a test-only package helper through a Go overlay in the disposable copy. After comparing a third rolling field against the second at all sites, call the helper on the third field only at ticks 0–323 and 360–361.

```go
func (f *Field) PoisonPadding() {
    for _, p := range f.padding {
        f.values[p.dst] = matrix.Vec3{1000, 3000, 5000}
    }
}
```

For the separate lit region, add an 80% diffuse rectangle at z = −2.5, x = 1.5–3, y = −2–2, normal +Z. Add a black receiver at z = 0, x = 2–3, y = −1–1, normal −Z. Split each rectangle from its low to high XY corner, use subdivision 3 on the diffuse rectangle and 12 on the black one. Surrounding illumination then dominates the global sum while the original receiver stays in shadow.
