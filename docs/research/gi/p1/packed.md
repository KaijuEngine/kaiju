# Packing the Gallery's 16-order donor links

**The two fields use 1,622,682 fewer bytes.** The corrected constructor allocated about 1.8–1.9 MB less per call and preserved the tested light values. It was still slower in seven of eight paired cold comparisons. Keep the correction as a memory improvement. The first opening still stalls and the [32 MB mobile peak](../BUDGET.md) remains unverified.

## What was checked

Codex recomputed these results from the coordinator's saved logs in `.cache/gi-before-packed/20261223-150327` and `20261223-150737`. The reviewer also implemented the column layout. This is a separate check of the arithmetic and recorded evidence. A fresh independent hardware replay is still needed. Both sets of four input SHA-256s matched files on disk. Both binaries in each trial passed the two Gallery checks. All 32 benchmark logs contained both expected rows, iteration counts and a passing exit record.

The control was the [indexed R2 builder](visibility-resume.md). Trial 150327 split each 16-byte link into a float32 RGB column and a uint16 donor index column. The [builder](../../../../src/rendering/gi/incident/donor.go) allocates exactly the completed trace window's link count, slices it by site and consumes hits in the original order. Trial 150737 kept those columns. It changed only the builder's cell lookup. A face ID up to 65,535 and three signed cell coordinates in [−32,768, 32,767] occupy four non-overlapping 16-bit lanes. Other cells keep the full original key in a separate map. The lookup disappears after construction.

## CPU results

Windows amd64, AMD Ryzen 9 7900X, Go 1.27.0, four logical processors. The [cold fixture](cold.md) has 276 faces, 6,228 sites, 168 directions and 35 cm cells. A is the control and B the candidate for that trial. Each ABBA BAAB sequence used four independent blocks per arm and pose. A cold block timed four fresh constructions. An Advance block timed 240 updates of a warmed field, moving the lamp 6 cm per step along a repeating 28-step path. Input decoding, adaptive site choice, game logic, graphics, presentation and cache returns are outside these timers.

| Trial | Pose | Cold A / B ms | B − A ms | Constructor A / B bytes per call | Advance A / B µs |
| --- | --- | ---: | ---: | ---: | ---: |
| 150327 columns | Sealed | 101.595 / 105.058 | +3.463 | 11,687,034.5 / 10,855,246 | 722.969 / 713.484 |
| 150327 columns | Open | 105.168 / 109.571 | +4.403 | 12,221,365.5 / 11,310,851.5 | 752.953 / 729.749 |
| 150737 corrected | Sealed | 95.295 / 96.307 | +1.012 | 11,693,408 / 9,889,151.5 | 654.681 / 653.144 |
| 150737 corrected | Open | 97.904 / 98.538 | +0.634 | 12,221,546.5 / 10,333,364.5 | 671.694 / 674.832 |

Columns alone triggered the one correction. The corrected mean cold penalties fit the previous control's observed max–min spans of 3.337 ms sealed and 8.189 ms open. Adjacent control–candidate pairs gave signed B − A deltas of +0.110, +2.108, +1.088 and +0.740 ms sealed, then −0.504, +1.393, +0.600 and +1.048 ms open. The four blocks cannot exclude a small regression. The identical control binary ran faster in the second trial, so compare only within trials. The corrected Advance means changed by −1.537 and +3.138 µs.

## Retained and temporary costs

On 64-bit targets the second slice header costs 24 bytes per site. The net saving per field is twice its link count minus 149,472 bytes. The [cache ceiling](../../../../src/rendering/surface_gi_vulkan.go) is still 20,000,000 CPU bytes, checked after constructing a candidate. It limits retaining a previous solution. It cannot bound the construction peak.

| Pose | Donors | Links | Control field B | Both candidates B | Saved B |
| --- | ---: | ---: | ---: | ---: | ---: |
| Sealed | 10,048 | 465,521 | 8,461,892 | 7,680,322 | 781,570 |
| Open | 10,616 | 495,292 | 8,960,580 | 8,119,468 | 841,112 |

All three desktop shared door logs in each of `.cache/gi-r2-time/door` and `.cache/gi-r3-time/door` agreed on the sampled counters. Single-pose CPU storage fell from 8,600,888 to 7,819,318 bytes. After both poses it fell from 17,605,748 to 15,983,066. Full GPU slots reported 997,248 bytes in both. This leaves **15,019,686 bytes** of the decimal mobile allocation before uncounted costs, using desktop counters. The R3 game SDK used columns alone. Its donor.go SHA-256 starts with `194a66013b5b`, while the corrected source starts with `04bda9cf320c`.

On the Surface Duo 2 R3 tour, the updating arm reported 7,819,318 CPU and **1,146,752 GPU bytes** at ticks 10 and 60. The frozen arm skips the solution cache and reported 7,775,102 CPU bytes with the same GPU charge. See `.cache/gi-r3-short/tour-0-2-shared.log` and `tour-0-1-lookup.log` (verified APK SHA-256 prefix `f0d1987bb597`). The GPU charge matches the [earlier phone trial](uniform-verification.md). That leaves 23,033,930 bytes in the one-pose updating counters. Substituting the phone GPU charge for desktop and retaining two poses would leave 14,870,182 bytes before transients.

For a stress calculation reserve two phone GPU generations for retirement. Use the largest observed open **block mean** in each version as a proxy for one new constructor call. On the first opening, the open field is already in the two-pose total, so add only the gross bytes above that field. For a third miss with no collection of either old pose, add the full call. These are scenarios. They mix desktop allocations and a phone GPU counter, and individual calls can exceed the block mean.

| Version | Gross open B | Above field B | First opening margin B | Third miss margin B |
| --- | ---: | ---: | ---: | ---: |
| R2 control | 12,223,010 | 3,262,430 | 8,838,318 | −122,262 |
| Columns | 11,311,238 | 3,191,770 | 10,531,660 | 2,412,192 |
| Corrected | 10,334,376 | 2,214,908 | 11,508,522 | 3,389,054 |

The measured CPU bytes are a logical ledger. At this setting the temporary hit and sample windows use 225,792 bytes and three proposal arrays use 66,240 bytes. Counts and origins add 87,192 bytes. These are already in constructor allocations. Gross B/op also includes map growth, obsolete backing arrays and allocator rounding. It gives no simultaneous live peak. Texture tiles, scene capture, worker stacks, shader variants, driver resources and other views still need attribution. If all 1,046,304 rays link, the columns and row headers alone reach 14,947,200 bytes per field. Measure a third distinct pose, repeated eviction and in-flight retirement on the phone before claiming a fit.

## Correctness and raw evidence

[Compact regressions](../../../../src/rendering/gi/incident/compact_test.go) check exact column capacities and accounting, scratch reuse, empty rows, donor reuse, dense-vs-compact identities and weights, and narrow and wide cell boundaries. [Worker checks](../../../../src/rendering/gi/incident/cold_test.go) compare serial and parallel caches and failure paths. The coordinator's script gates benchmarks on incident, GI and rendering tests, incident race tests and targeted renderer race tests. The two trial directories preserve the Gallery and benchmark logs only.

The [canonical reader](../../../../tools/gi-production/verify/truth/packed_test.go) compares ordered representatives, row lengths, every donor index and RGB weight, feedback data, surfaces, seams, padding and emission. It hashes the float32 bit patterns of the solved RGB values and feedback age through 15 lamp positions and a blackout using both Update and Advance. All four logs contained these same six records, covering 398,592 RGB vectors per binary. The separate [cold test](../../../../tools/gi-production/verify/truth/cold_test.go) compares one and four processors. These checks establish equivalence for stored links and tested lighting. They do not establish accuracy against a higher-quality reference or compare discarded raw rays.

<details>
<summary>Canonical records and artifact SHA-256s</summary>

```text
canonical open=false count=10048 links=465521 donors=bed80b84141749f69bee0cd4ae016bbc35ac00e765a389c4091786a3a9e1c585 rows=bbc8294d0cc3c18498d09cb204af71365bf5ee80193c3c109e8d031fa7cd91ce state=acf7978b8b0dbc633bf7ea6f7a3bef3ab45df1ac1a8365ae11840f5722d97c17
canonical open=false temporal=false radiance=514330f83b6bd511585c49a931c7bc0030a5ca8e5b6c3eb985a7fd2a62e719f7
canonical open=false temporal=true radiance=33ae5fec6d2eddce091ae1c9d548c9f5cadbf11c149509582561745bc88a55da
canonical open=true count=10616 links=495292 donors=e41eaf0462d31798359b2152b6c540e9ba3d10aef1014cfaf6d3576cf2f208bf rows=c501964c34f1bd4154e476fc7348f37e0fdf2d00e2da73456952609bdd4d5d0b state=214a7820cf10a7bf8e101a47e30a35b0aa6e7f1250246b9bb7f091e3d944283d
canonical open=true temporal=false radiance=0f01672cbea98dc156b6bc6d644f257ff8bdfe2cef620a5a05e41efe82aae6a1
canonical open=true temporal=true radiance=67b4fe4d4a45b8bc491b19f42554916e799b304e2f2aa37282d4270d31e05df9

bcbb7b1167b604ade6fa5370c1d4d39600644ccc07693b6cf4f40e05d2ae0aa6  control.exe (both)
bc3b12628eda9ffc730cf1582370f53fdf7405ebfb1301b5b4751f8c531b952b  150327/packed.exe
74ead0afad0bfdab4e5b5e5e96c225c9eeb136973bb2a66361f7888f35a37bf4  150737/packed.exe
a1cf6b17e918519931f2003f84b0ea827174c620852646c038361b11c4730c8f  gallery.json
a8a4de12626c60cb0b62e159bf5511c49e8b61edc5dcc5a8bfe81e146a133198  packed_test.go
```

</details>

<details>
<summary>All 64 benchmark rows grouped by block</summary>

Each triplet is ns/op, B/op and allocations/op. S is sealed and O is open.

```csv
trial,block,arm,coldS_ns,coldS_B,coldS_allocs,coldO_ns,coldO_B,coldO_allocs,advanceS_ns,advanceS_B,advanceS_allocs,advanceO_ns,advanceO_B,advanceO_allocs
150327,1,A,100184700,11686790,4802,103290450,12223010,5119,778252,1480,36,778958,1176,36
150327,2,B,106551500,10867342,1518,113269925,11311150,1597,709556,1439,36,731072,1176,36
150327,3,B,106604025,10818530,1519,108218200,11310682,1595,713056,1498,36,699274,1176,36
150327,4,A,102137150,11686678,4802,102666425,12221010,5114,663346,1324,36,731704,1301,36
150327,5,B,104329225,10867358,1519,107622500,11311238,1598,707445,1486,36,764999,1176,36
150327,6,A,100535825,11663616,4805,110855250,12220620,5116,733122,1438,36,768828,1222,36
150327,7,A,103521675,11711054,4803,103861800,12220822,5115,717154,1484,36,732323,1176,36
150327,8,B,102747825,10867754,1518,109174800,11310336,1597,723878,1508,36,723650,1176,36
150737,1,A,95943475,11687306,4803,98691325,12222146,5117,652555,1446,36,668517,1176,36
150737,2,B,96053825,9881242,1517,98187175,10333132,1596,658340,1408,36,696462,1176,36
150737,3,B,97424150,9892038,1522,98613000,10333630,1595,653943,1400,36,665258,1178,36
150737,4,A,95316475,11712010,4805,97219675,12221702,5116,645749,1458,36,662846,1176,36
150737,5,B,95940075,9892328,1519,98587900,10334376,1599,648885,1440,36,670220,1176,36
150737,6,A,94852175,11662878,4802,97987825,12221614,5116,655800,1396,36,671925,1176,36
150737,7,A,95067775,11711438,4803,97717500,12220724,5115,664618,1412,36,683488,1176,36
150737,8,B,95808050,9890998,1519,98765525,10332320,1593,651407,1454,36,667386,1176,36
```

</details>

## Reproduction

On the original checkout, run `& .\.cache\gi-before-packed\compare.ps1` from the root to compare the captured pre-edit sources with the working tree. Use a separate CPU measurement window. The following PowerShell sequence reconstructs the three variants without that local folder. Prepare the Gallery JSON as in the [cold test](cold.md#verification) and set KAIJU_GALLERY_INPUT to its absolute path. Check its digest above. Use the same revision as this report. The text substitutions below reproduced the saved pre-edit and columns-only sources after newline normalization.

<details>
<summary>Build, compare and measure the three variants</summary>

```powershell
@'
import pathlib, subprocess
root = pathlib.Path("src/rendering/gi/incident")
def old(name):
    return subprocess.check_output(["git","show","dd381ee5d:"+(root/name).as_posix()]).decode().replace("\r\n","\n")
def current(name):
    return (root/name).read_text()
a = {f:old(f) for f in ("donor.go","propagation.go")}
a["field.go"] = current("field.go").replace("[]donorRow, size","[][]weightedDonor, size").replace("storeRows(site, site+1,","storeRow(site,")
cold, before = current("cold.go"), old("cold.go")
a["cold.go"] = cold[:cold.index("if !b.storeRows(")] + before[before.index("for site := block * rows;"):]
d, before = current("donor.go"), a["donor.go"]
b = {"donor.go": d[:d.index("type donorKey")] + before[before.index("type donorKey"):before.index("func (b *donorBuilder) storeRow")] + d[d.index("// The completed trace window"):]}
import json, shutil
work = pathlib.Path(".cache/gi-packed-replay").resolve()
work.mkdir(parents=True)
for variant, files in [("control",a), ("columns",b), ("corrected",{})]:
    mapping = {}
    for name, content in files.items():
        target = work/(variant+"-"+name)
        target.write_bytes(content.encode())
        mapping[str((root/name).resolve())] = str(target)
    (work/(variant+".json")).write_text(json.dumps({"Replace":mapping}))
truth = work/"truth"
truth.mkdir()
for file in pathlib.Path("tools/gi-production/verify/truth").glob("*.go"):
    shutil.copyfile(file, truth/file.name)

'@ | python -B -
$base = (Resolve-Path .cache/gi-packed-replay).Path
$files = (Get-ChildItem "$base\truth\*.go").FullName
Push-Location src
foreach ($name in 'control','columns','corrected') {
    go test -c "-overlay=$base\$name.json" -o "$base\$name.exe" $files
    & "$base\$name.exe" '-test.cpu=4' '-test.v' '-test.run=^TestGallery(ColdConstruction|PackedDigest)$'
}
go test -count=1 ./rendering/gi/incident ./rendering/gi ./rendering
go test -race -count=1 ./rendering/gi/incident
go test -race -count=1 -run '^Test(SelectionClear|TextureConstantMap|TextureLifetime|PainterCleanup|SurfaceGI)' ./rendering
Pop-Location
```

Verify all six records for each executable before timing. The following block runs both comparisons.

```powershell
foreach ($b in 'columns','corrected') {
    foreach ($name in 'control',$b,$b,'control',$b,'control','control',$b) {
        & "$base\$name.exe" '-test.cpu=4' '-test.run=^$' '-test.bench=^BenchmarkGalleryColdConstruction$' '-test.benchtime=4x' '-test.benchmem'
        & "$base\$name.exe" '-test.cpu=4' '-test.run=^$' '-test.bench=^BenchmarkGalleryPackedAdvance$' '-test.benchtime=240x' '-test.benchmem'
    }
}
```

</details>
