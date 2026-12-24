# Surface Duo 2 replay of the display-only joints

**Reject the mobile cost.** Over 720 moving samples per arm the display-only build averaged 38.886 ms with GI and 22.948 ms without it. The paired mean rose by 15.938 ms and P95 by 16.964 ms. The [Duo 2 targets](../ACCEPTANCE.md) are 3 and 5 ms. At 25.72 host updates per second the shared run missed 30, and every measured shared interval exceeded 33⅓ ms. Frozen lookup reproduced the loss. The excess GPU time was concentrated in the opaque pass.

## Build and scope

I compared the [saved phone evidence](resume-display-duo.zip) with [the R8 control](triangle-duo.md) on Surface Duo 2, Android 12, Adreno 660. The application window and scene raster were 1280 × 720 throughout. All arms used the same research package and temporal16 session with six subdivisions, 168 directions and 16 orders where enabled. The phone's application name and version were checked in the local APK's Android manifest. All nine APK entries passed CRC. The embedded game.dat matched the on-disk desktop display-only Gallery package. The APK itself is outside the evidence archive.

| Artifact | SHA-256 |
|---|---|
| Display-only phone ZIP | `f2aadda864a1a732d3acf68347a88bab3b90c34f6274516b6cb94f2d8f82b35e` |
| Diagnostic APK | `324ab7199d7a22558b0a539d974b7e6d5ec6296078887d22f50623f880934ba7` |
| Embedded game.dat | `7e36054029fa74903177088cc02cff898a5895ebe656137abf4321bfd411ac62` |
| libkaiju_android.so | `0b998bb0a6a6bf48eac4d35f35877ea1a205f8748556ddb405a6b6da2944edeb` |

The version marker `session-temporal16-d19f9c6a15c64187ab9b75884785f0a7` matched the APK and timed and moving logs. Paired idle readbacks used the same version and data according to the saved collector summary. The idle collector rejected one shared and one lookup attempt for missing launch identity. Both rejection lines are retained. Its output contains the accepted launches' frame deltas and digests but omits their raw startup logs. I could verify the four distinct sample tokens and their summary, but could not independently reconstruct the PID or foreground checks of those idle attempts.

## Pixel evidence

I rebuilt the four tour log end digests and checked ordered ticks 10–372, session IDs, launch markers, state counters, camera and lamp positions, projection and pose recurrence. All 1,452 frames were accounted for. Each arm reproduced its hashes across independent launches and on returning to ticks 10–12. All 360 view poses matched R8, as did every one of the 363 off hashes. No skip or fallback appeared. Shared returned exactly to off through all 36 blackout ticks. Both arms at the first relight tick 361 reproduced their corresponding idle renderer hashes.

All 327 lit ticks increased the RGB sum from off. The smallest increase was 37,684,068 codes at tick 240. Every lit shared hash differed from R8 and every sum was higher, by 339,009 codes at minimum (230) and 1,889,541 at maximum (170). The donor count changed from 10,048 to 9,290. The moving result reported 8,007,926 CPU and 750,916 GPU bytes versus 7,967,990 and 472,016 on R8. These counters cannot establish the memory peak.

All 48 accepted idle renderer samples and 12 application-window samples were stable. Shared matched lookup and both off captures matched R8. The display comparison counted 895,793 changed pixels versus off, 895,698 by more than one code, with a maximum channel change of 98. These are **GI on versus off** counts. Hashes and sums cannot locate changes or prove continuity at a specific joint. The [Windows calibration](local-linear.md) and [motion audit](local-edges.md) address separate spatial evidence.


## Short timing replay

I reconstructed each of the 36 launches from the recorded session header, two state snapshots, renderer rows, pass and scene totals and completion token. Each launch had 120 selection-free frames, host ticks 34–153 and corresponding GPU sequences 33–152. All 4,320 rows matched the CSV files. There were no missing or rejected timed launches, explicit dropped samples or nonzero pacing fields. Each GPU interval covered opaque, combine and blit. The per-pass sums agreed with the logs. The same checks passed for the 36 R8 launches. The Android session reader, idle pixel checker and tour verifier independently accepted the new records.

Each route has three trials. The first and last ran off, lookup, shared, shared, lookup, off. The middle trial reversed each half. I paired each enabled sample with off by trial, half and tick, then recomputed the summary and nearest-rank percentiles on the paired differences. Lookup freezes the first lit solve. Shared updates the moving field and reuses the stationary solution.

| Route and mode | Host mean ms | Paired mean ms | Paired P95 ms | Mean GPU Δ ms | Mean opaque Δ ms | Mean combine Δ ms |
|---|---:|---:|---:|---:|---:|---:|
| Tour off | 22.948 | — | — | — | — | — |
| Tour lookup | 38.898 | +15.951 | +17.020 | +15.946 | +15.977 | −0.031 |
| Tour shared | 38.886 | +15.938 | +16.964 | +15.933 | +15.955 | −0.022 |
| Idle off | 21.537 | — | — | — | — | — |
| Idle lookup | 37.130 | +15.594 | +16.473 | +15.596 | +15.646 | −0.051 |
| Idle shared | 37.140 | +15.603 | +16.414 | +15.606 | +15.648 | −0.043 |

Every enabled interval exceeded 33⅓ ms and every paired increment exceeded 5 ms. All off intervals stayed below 33⅓ ms. Shared moving increments averaged +15.941, +15.942 and +15.932 ms by trial. Idle shared averaged +15.612, +15.574 and +15.624 ms against the 0.3 ms stationary target. Idle and frozen lookup both retain the expensive per-pixel read. Moving shared opaque averaged 30.798 ms versus 14.843 ms off. This isolates the largest measured increase to the opaque pass. The captures lack the instruction, bandwidth and clock counters needed to apportion it among search, memory access and other shader work.

The earlier R8 tour means were 29.642, 29.761 and 28.018 ms for off, lookup and shared respectively. Shared opaque averaged 18.707 ms against 19.159 ms off. The apparent R8 mean advantage is unstable. Its three paired shared means were +5.061, −3.179 and −6.757 ms, with a pooled P95 of +9.356 ms. R8 idle means were 26.981, 29.291 and 26.416 ms with shared P95 +5.457 ms. These runs were collected separately and even the off times differ substantially. The strongest evidence here is the consistent within-build loss with and without solve updates. The timing window covers a lit segment only. Blackout is a separate pixel test. This run provides no 30-minute, thermal or display-presentation qualification.

## Offline replay

From the repository root in PowerShell, use Python 3.11 or newer with assertions enabled. The 119-entry archive includes the launch records, selected collector output, identity and digest ledger, the independent reader and all timing inputs. It omits the device serial, local paths, APK and raw image planes.

```powershell
$out = Join-Path $env:TEMP ('display-duo-' + [guid]::NewGuid().ToString('N'))
Expand-Archive docs/research/gi/p1/resume-display-duo.zip $out
python -B "$out/replay.py" docs/research/gi/p1/resume-triangle-duo.zip
python -B tools/gi-production/android/tour_pixels.py --replay "$out/gi-display-android-tour.json"
```

I checked every archive entry by CRC and replayed an extracted copy. The independent reader verified 72 accepted blocks across the two builds. The standard tour reader confirmed 36 exact dark ticks and 327 positive lit ticks in each repeat.

## Predicting the triangle on the Duo 2

**Reject Hints on mobile.** All 1,452 native tour records matched Display, including 36 blackout and 327 positive ticks in each pair. The idle renderer and display comparisons also passed. The [archive](resume-hints-duo.zip) has 123 entries and SHA-256 `3e65947848e09812b53d121207f644103e76489c4d83a61b209e4b59d843946a`. Run `python -B tools/gi-production/verify/duo_receiver.py hints --source docs/research/gi/p1/resume-hints-duo.zip`. It verifies the four moving and four idle sequences and all 36 accepted short launches against the phone controls. Three paired attempts lacked startup identity. Nine short idle attempts ended with no accepted PID-bound session before the foreground check failed. The archive retains their empty logs and the rejection messages. All measurements below come from complete replacements.

| Route | Off mean | Lookup Δ mean / P95 | Shared mean | Shared Δ mean / P95 | Shared GPU Δ |
|---|---:|---:|---:|---:|---:|
| Tour | 30.030 | +9.674 / +17.364 | 37.642 | +7.612 / +17.967 | +7.619 |
| Idle | 27.430 | +4.131 / +11.485 | 33.878 | +6.448 / +21.253 | +6.419 |

Times are milliseconds. Moving shared trial means increased by 5.052, 16.312 and 1.474 ms. On the tour 473/720 shared intervals exceeded 33⅓ ms, compared with 161/720 off. The opaque pass averaged 19.738 ms off and 27.979 shared. The battery was at 49% and 43 °C at installation, 45% and 45 °C just after collection, Android thermal status zero at the last check. The Display and Hints off costs differ by over 7 ms. Their difference cannot establish a portable saving. Even the frozen lookup missed the measured budget.
