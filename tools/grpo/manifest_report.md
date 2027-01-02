# Kaiju GRPO task manifest

**136 verified tasks** across 104 training and 32 evaluation records. Every starter or historical base failed its targeted check. All solutions built and passed the regression and preservation runs. The 13 race-enabled tasks ran three repetitions per test command.

## Coverage

| Task kind | Train | Eval | Total | Easy | Medium | Hard | Race |
|---|---:|---:|---:|---:|---:|---:|---:|
| `general_go` | 16 | 5 | 21 | 4 | 14 | 3 | 10 |
| `git_commit` | 74 | 23 | 97 | 19 | 39 | 39 | 3 |
| `kaiju_authoring` | 14 | 4 | 18 | 4 | 11 | 3 | 0 |
| **Total** | 104 | 32 | 136 | 27 | 64 | 45 | 13 |

| Base failure | Train | Eval | Total | Easy | Medium | Hard | Race |
|---|---:|---:|---:|---:|---:|---:|---:|
| `missing_api` | 27 | 7 | 34 | 7 | 11 | 16 | 1 |
| `race_detected` | 1 | 1 | 2 | 0 | 2 | 0 | 2 |
| `test_fail` | 76 | 24 | 100 | 20 | 51 | 29 | 10 |
| **Total** | 104 | 32 | 136 | 27 | 64 | 45 | 13 |

| Response format | Train | Eval | Total | Easy | Medium | Hard | Race |
|---|---:|---:|---:|---:|---:|---:|---:|
| `full_file` | 47 | 12 | 59 | 8 | 28 | 23 | 10 |
| `json_edits` | 57 | 20 | 77 | 19 | 36 | 22 | 3 |
| **Total** | 104 | 32 | 136 | 27 | 64 | 45 | 13 |

The 97 historical tasks cover 33 Go packages. The UI tasks use in-memory layout, input and retained drawing state. Rendering-related packages exercise CPU data structures, parsing and configuration. No task needs a display, graphics device, live service or integration test runner.

### Historical package distribution

| Go package from src | Train | Eval | Total | Easy | Medium | Hard | Race |
|---|---:|---:|---:|---:|---:|---:|---:|
| `./automation/mcp` | 1 | 0 | 1 | 1 | 0 | 0 | 0 |
| `./automation/renderdiag` | 1 | 0 | 1 | 0 | 0 | 1 | 0 |
| `./box3d` | 1 | 0 | 1 | 0 | 0 | 1 | 0 |
| `./engine` | 1 | 1 | 2 | 1 | 1 | 0 | 1 |
| `./engine/cameras` | 3 | 1 | 4 | 0 | 1 | 3 | 0 |
| `./engine/collision` | 1 | 0 | 1 | 0 | 0 | 1 | 0 |
| `./engine/effects` | 1 | 0 | 1 | 0 | 1 | 0 | 0 |
| `./engine/encoding/pod` | 4 | 0 | 4 | 1 | 0 | 3 | 0 |
| `./engine/geometry` | 0 | 1 | 1 | 0 | 1 | 0 | 0 |
| `./engine/graviton` | 9 | 0 | 9 | 1 | 1 | 7 | 0 |
| `./engine/motion` | 2 | 1 | 3 | 1 | 0 | 2 | 0 |
| `./engine/stages` | 3 | 0 | 3 | 1 | 1 | 1 | 0 |
| `./engine/systems/navigation` | 1 | 0 | 1 | 0 | 1 | 0 | 0 |
| `./engine/systems/navigation/agents` | 1 | 0 | 1 | 0 | 0 | 1 | 0 |
| `./engine/ui` | 14 | 10 | 24 | 5 | 15 | 4 | 1 |
| `./engine/ui/kui` | 2 | 0 | 2 | 0 | 1 | 1 | 0 |
| `./engine/ui/markup/css/properties` | 1 | 0 | 1 | 0 | 1 | 0 | 0 |
| `./engine/ui/markup/css/style` | 1 | 0 | 1 | 0 | 1 | 0 | 0 |
| `./engine/ui/markup/document` | 2 | 1 | 3 | 1 | 2 | 0 | 0 |
| `./engine/visibility` | 1 | 0 | 1 | 0 | 0 | 1 | 0 |
| `./klib` | 2 | 0 | 2 | 2 | 0 | 0 | 0 |
| `./localization` | 0 | 1 | 1 | 0 | 1 | 0 | 0 |
| `./matrix` | 10 | 1 | 11 | 2 | 4 | 5 | 0 |
| `./platform/concurrent` | 0 | 1 | 1 | 0 | 1 | 0 | 1 |
| `./platform/hid` | 0 | 2 | 2 | 0 | 0 | 2 | 0 |
| `./rendering/lighting` | 3 | 1 | 4 | 1 | 2 | 1 | 0 |
| `./rendering/loaders` | 3 | 0 | 3 | 0 | 0 | 3 | 0 |
| `./rendering/loaders/kaiju_mesh` | 1 | 0 | 1 | 0 | 1 | 0 | 0 |
| `./rendering/scene_visibility` | 3 | 0 | 3 | 0 | 1 | 2 | 0 |
| `./rendering/textures` | 0 | 1 | 1 | 1 | 0 | 0 | 0 |
| `./rendering/virtual_texture` | 1 | 0 | 1 | 0 | 1 | 0 | 0 |
| `./tinybvh` | 0 | 1 | 1 | 0 | 1 | 0 | 0 |
| `./vfx` | 1 | 0 | 1 | 1 | 0 | 0 | 0 |
| **Total** | 74 | 23 | 97 | 19 | 39 | 39 | 3 |

## Split and provenance

Git history was mined from `766d9d570a11e790dfe848743cb4c650005107ca` with `git log --no-merges --numstat --no-renames -- 'src/*.go'`. All selected solution commits have exactly one parent and that parent is the recorded base. Some commits supplied independent regressions in different files or packages. Each such group stays together.

Train contains the older 66 distinct solution commits through 2026-12-27 20:07:51 UTC. Eval contains the newest 22 of 88 commits (25%), beginning 2026-12-28 09:14:04 UTC. The split uses Git committer timestamps. The overall eval share is 23.5%.

Checked that no base or solution SHA appears on both sides. Grouping used first-parent integration history, pull-request numbers in merge and squash subjects, and the commits introduced by each numbered merge relative to its first parent. No identified PR crosses the boundary. These checks use local Git history. A PR relationship absent from that history cannot be inferred reliably.

Standalone train harnesses use `766d9d570a11e790dfe848743cb4c650005107ca` and eval harnesses use `5f214c54c55dbe9d5dfb967b58465a15e4dcdfba` as independent repository snapshots. Their programs live in this dataset and have null solution commits. Earlier historical snapshots can still use the original module path `kaiju`. Run commands inside the recorded work directory to honor each revision’s own go.mod.

## Using a record

1. Check out the recorded base in a clean detached worktree. For standalone tasks, copy the named harness directory into the same relative location in that worktree. A Kaiju harness uses a local module replacement pointing to the checked-out src directory. General Go modules use only the standard library.
2. Provide the prompt and only the listed context and documentation at that revision. Load harness sources from the suite. Hold back tests, verification metadata, solution revisions and this report. Keep the repository prefixes in edit paths. For a full-file task with several target files, return one complete file per listed path.
3. For a Git task, overlay the listed test files from the solution revision, with no production changes. The filter selects the targeted regression cases. The files also carry their existing package tests, imports and fixtures. For standalone tasks the tests are already in the harness. Only expected_files may change. Apply idiom checks to the candidate changes so inherited legacy code is left alone.
4. Run the targeted tests before applying edits and expect the recorded failure kind. After edits, build, vet as configured and run both filters. A dot selects the entire package. Narrower expressions cover an affected family. Every retained suite includes at least one passing test outside the targeted set. Normal platform or build-tag skips in other package tests do not count as evidence for the regression.

## Verification environment

Verification used Go 1.27.0 on Windows amd64 and twelve reusable detached sparse worktrees outside the checkout. The runs used GOPROXY=off, GOWORK=off, GOTOOLCHAIN=local and cached dependencies. KAIJU_TEST_VULKAN was unset. Normal runs used CGO_ENABLED=0. The Windows race detector requires CGO_ENABLED=1 and the installed C compiler. Race runs used GORACE=atexit_sleep_ms=0. The engine source and bindings were unchanged. GOMAXPROCS was 4 or 5 per worker.

For every retained Git task the base received only the listed test overlay. The complete solution revision passed build, targeted tests and the package or family suite. A second replay on the base with just the overlay and expected production files also passed the regression, build, applicable vet and preservation checks. This catches dependencies hidden in larger commits. The two test commands use a 90-second Go test timeout and explicit counts to bypass result caching.

Each standalone reference replaced only task.go in a detached worktree. The starter and reference were both executed. A separate starter run also passed TestContract. Verification-only references were omitted. Each harness records the starter and reference SHA-256 digests, command lines and exit codes in verification.json. Regression tests check component declarations and behavior headlessly. No live editor or game project was changed.

### Approved vet exception

Default vet passed for 99 tasks. For 37 historical tasks, default vet reported only the same pre-existing lock-copy diagnostics on both revisions. The comparison ignored changes in line and column numbers. With user approval these records set both verify.vet and verified.vet_ok to false. Every other vet analyzer passed via `go vet -copylocks=false`, including the replay of the allowed edits. No other vet failure was accepted.

| Affected package | Tasks | Existing diagnostics |
|---|---:|---|
| engine/ui | 24 | Copying a transform in UI duplication and entity literals in layout fixtures |
| matrix | 11 | Transform.Copy takes a lock-bearing transform by value |
| engine | 2 | Entity duplication passes a transform by value |

## Screening and exclusions

Initial screening excluded merges, non-Go changes, bulk imports, license churn, benchmarks without a regression, renderer integration, platform-specific displays and timing-sensitive cases. The groups below cover executed candidates that did not produce a retained task. The unit is a commit and package pair. A SHA may also contribute a valid task in another package. Superseded trials for the same retained pair are omitted.

<details><summary>Incompatible helpers, private implementation coupling or ambiguous compilation failure (26)</summary>

- `0005c3907262` · `platform/concurrent`
- `0a160c4578f6` · `engine/graviton`
- `2ed7d6ca5d7d` · `engine/ui`
- `3682e5864d21` · `matrix`
- `4e211ba6b641` · `engine`
- `4e4c750886ae` · `engine/graviton`
- `742b91f80d31` · `engine/graviton`
- `7f363f5437a2` · `engine/graviton`
- `852439de3194` · `engine`
- `8aaed05be9b6` · `engine/ui`
- `8b4e3dfe6800` · `engine/host_container`
- `8d9f8a23de33` · `engine/graviton`
- `9249bb2b7e82` · `engine`
- `957bdc0c6cee` · `engine`
- `9e2a3d69d96c` · `engine/ui`
- `a986f4d832b1` · `engine/ui`
- `c3bc5943df47` · `engine/ui`
- `c81f1e095def` · `platform/concurrent`
- `d442b9c382bd` · `engine/ui`
- `d909f781a7f2` · `localization`
- `e004eb0498e1` · `engine`
- `eed623e02e3f` · `platform/concurrent`
- `ef634978f665` · `engine/graviton`
- `f74dc87ca03c` · `engine/ui/markup/document`
- `fc7ae82533e8` · `engine/ui`
- `fc9d3c1bbedb` · `engine`

</details>

<details><summary>No independent passing case in the package suite (3)</summary>

- `957c5d436a78` · `engine/cameras`
- `a7bc68ed3f3d` · `rendering/coordinates`
- `c84984e3c8f6` · `engine/assets/content_archive`

</details>

<details><summary>Passed initial checks but omitted for scope, duplication, weak isolation or a skipped case (15)</summary>

- `03e5c6415a2f` · `engine/graviton`
- `53fcf0b1bc87` · `rendering/textures`
- `60a75263ebc3` · `rendering/lighting`
- `82cd1ce35293` · `vfx`
- `852439de3194` · `engine/systems/tweening`
- `8ff2a7756402` · `engine/ui`
- `9f3024f820a4` · `engine/display`
- `a4a5e617761b` · `platform/hid`
- `c2623b5e9711` · `rendering/lighting`
- `cb026fa71fbf` · `rendering/scene_visibility`
- `dcd2c0db4f81` · `lua`
- `dcdac8924323` · `engine/graviton`
- `e004eb0498e1` · `lua`
- `e3aac5505062` · `rendering/lighting`
- `f65e6f0b3494` · `rendering/lighting`

</details>

<details><summary>Base passed or had no effective regression (13)</summary>

- `02480af2b91c` · `engine/encoding/pod`
- `0738eb8b8f49` · `engine/stages`
- `1ba3995802a8` · `engine/geometry`
- `20c19edf0e2b` · `engine/ui`
- `25e49d399906` · `rendering/scene_visibility`
- `6cebee1cdf6e` · `rendering/terrainvt`
- `6f18ecc462c8` · `matrix`
- `98faecf109cb` · `engine/aidriver`
- `af143c744c15` · `engine/ui`
- `c2449fe5b654` · `matrix`
- `c3480b7fd1b2` · `rendering/loaders/kaiju_mesh`
- `dcd2c0db4f81` · `automation/scripting`
- `e7d3e9d8dc7c` · `engine`

</details>

<details><summary>Base did not demonstrate a supported failure, including unavailable dependencies and incompatible historical builds (38)</summary>

- `056a37cb5ab2` · `engine/terrain`
- `0af031cb7df3` · `engine`
- `1764605e0a6e` · `engine/ui/markup/document`
- `217996ad1205` · `engine/terrain`
- `2e115ce2cfd3` · `engine/ui`
- `3097eb1d5e19` · `engine/stages`
- `4aa5b2831755` · `engine/ui/markup/css/pseudos`
- `577076a953fe` · `engine/ui`
- `5b162cf817bb` · `engine/ui/markup/css/properties`
- `5e38f30eac32` · `network`
- `5fcd7d721f80` · `engine`
- `6da2db27b468` · `engine/ui/markup/css/pseudos`
- `76872cb3a607` · `engine/ui/markup/css/properties`
- `7d0b017ab14e` · `engine/ui/markup`
- `8548d3c8c630` · `engine/ui/markup/document`
- `8982651e33c4` · `engine/assets`
- `9bd737d9f602` · `engine/stages`
- `9c6d5523bdb7` · `engine`
- `9cad0c02c9f6` · `engine/ui`
- `a24966b44d1d` · `engine/ui`
- `a24966b44d1d` · `engine/ui/markup/document`
- `a406792b4ac1` · `engine/ui`
- `a50e3c48bbd8` · `engine`
- `aa7c9aa3c5d8` · `engine/ui/markup/css/rules`
- `b5d4788e30a9` · `engine/terrain`
- `c2449fe5b654` · `engine/ui`
- `c32b6fdd316f` · `engine/ui`
- `c4feca46270f` · `engine/ui`
- `c80f3800a3f6` · `engine`
- `c82092b471dd` · `engine/terrain`
- `cbba1887028e` · `klib/bitmap`
- `cd23e5cfe74a` · `engine/ui/markup/css`
- `da333be2dba4` · `engine/stages`
- `dad8df7988d3` · `klib`
- `e6b80c1c305f` · `engine`
- `e763c068b55a` · `engine`
- `f37bb135c8ae` · `engine/ui`
- `f9995d02f079` · `engine/ui`

</details>

<details><summary>The isolated production files failed to build or pass the focused check (53)</summary>

- `0005c3907262` · `engine`
- `03cdae03450e` · `framework`
- `1527e7779c4e` · `engine/ui`
- `176523e53987` · `tinybvh`
- `191f64117436` · `engine/effects`
- `2301b5bb85be` · `engine/effects`
- `29e520c9f856` · `engine/graviton`
- `3dd5e11946e9` · `engine/ui/markup/css/rules`
- `3ed429a03238` · `engine/collision`
- `44c414d4c987` · `engine`
- `45a7c70b1db8` · `materials`
- `470293a811de` · `engine/ui/markup/css/helpers`
- `47951b20b658` · `engine/effects`
- `49c3bfc8a549` · `engine/lighting`
- `5a34516dbdb3` · `engine/ui`
- `5ad2695c9cd6` · `tinybvh`
- `622e9e4dcc4e` · `matrix`
- `6730ea6b84eb` · `engine/ui`
- `679b6ab885e7` · `engine/ui/markup/css/helpers`
- `6da2db27b468` · `engine/ui/markup/css/rules`
- `74d90db63b15` · `engine`
- `801792c0acf9` · `engine`
- `82cd1ce35293` · `engine/effects`
- `86160c489225` · `engine/effects`
- `86160c489225` · `vfx`
- `8f4beaf4ee58` · `engine/stages`
- `918fe0f774d7` · `engine/ui/markup/css/rules`
- `928095755fe8` · `materials`
- `93f8fbbf4f5c` · `engine/ui/markup/css/helpers`
- `957bdc0c6cee` · `engine/component_schema/go_binding`
- `967da0ff9c99` · `engine/ui/markup/css/rules`
- `97b1fe46540a` · `engine/ui/paint`
- `97b1fe46540a` · `rendering/textures`
- `9821562021fb` · `engine/ui/markup/css/helpers`
- `9858eeb1ed3f` · `engine/aidriver`
- `a4a5e617761b` · `engine/aidriver`
- `a55cf7c87dcd` · `engine/aidriver`
- `a7bc68ed3f3d` · `engine/cameras`
- `a986f4d832b1` · `engine/ui/markup/css/properties`
- `b3daacef4c14` · `engine/ui/markup/css`
- `b3daacef4c14` · `engine/ui/markup/css/properties`
- `b3daacef4c14` · `matrix`
- `bca40f699d10` · `engine/ui/markup/css/rules`
- `c49355192353` · `engine/aidriver`
- `cba96365178e` · `engine/ui/markup/css/rules`
- `cc6f74bbede3` · `engine/ui`
- `d02fe06384fd` · `engine/ui`
- `d05099c3a52c` · `engine/systems/navigation/agents`
- `d5455bbd98d0` · `engine/effects`
- `da2f3f59e425` · `engine/systems/navigation/agents/simlod`
- `df7f4fd7eb92` · `engine/stages`
- `e233e80fd3cc` · `engine/ui`
- `e3aac5505062` · `engine/aidriver`

</details>

<details><summary>Solution suite failed, including unrelated race-suite failures or unavailable fixture files (6)</summary>

- `027718e63863` · `materials`
- `0890efc41c43` · `engine/ui`
- `5097d219d9f7` · `engine/ui`
- `8168d411a725` · `engine/ui`
- `af2823c2bcf1` · `engine/ui`
- `af90b22259c3` · `materials`

</details>

<details><summary>Vet failure outside the accepted checks, or an unaudited warning (3)</summary>

- `2366074d0717` · `matrix`
- `3fea98ecbc93` · `matrix`
- `d95cc9b41bdf` · `matrix`

</details>

A standalone shared-map prototype was dropped because the race detector also encountered a fatal concurrent map write. A channel test was corrected to synchronize its cleanup and then verified again. Only the final passing harness is included.

## Reproducibility and command ledger

The commands below are the executed Go argument lists, grouped by task. The filter strings are quoted for PowerShell. Each group starts in verify.workdir. Exit status is in the comment. The base command is expected to fail. The reference or solution commands must pass, subject to the lock-copy exception above. The replay uses the same commands on the restricted file set. The targeted filter on the solution is identical to the base filter.

The worktree commands used these forms, with $w pointing outside the repository. All checkout and removal operations applied only to disposable verification worktrees. New harness files were copied into the standalone worktrees before testing.

```powershell
git worktree add --quiet --no-checkout --detach $w HEAD
git -C $w sparse-checkout set --cone src docs/engine
git -C $w checkout -q -f --detach $base
git -C $w checkout $solution -- $test_overlay_files
# Replay only the allowed production paths on the test overlay
git -C $w checkout $solution -- $expected_files
# Independent solution revision
git -C $w checkout -q -f --detach $solution
git worktree remove --force $w
git worktree list --porcelain
git status --short -uall -- . ":!tools/grpo"
```

All 136 task JSON records and 39 harness metadata files parsed successfully. Checks covered the exact task keys and nested keys, unique IDs, path resolution at the pinned revisions, allowed response formats, test separation, race flags, counts, and commit and PR separation. The original worktree inventory and status outside tools/grpo matched after cleanup. The existing untracked .worktrees/ and src/libs/ entries were present before verification. The main checkout’s src/ was untouched.

<details><summary>eval · camera_frustum_depth · test_fail</summary>

[Task](tasks/eval/camera_frustum_depth.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestPerspectiveFrustumDepthRange|TestTurntableSnapshotFarPlane)$' ./engine/cameras  # base with regression, exit 1
go build ./engine/cameras  # solution, exit 0
go vet ./engine/cameras  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestPerspectiveFrustumDepthRange|TestTurntableSnapshotFarPlane)$' ./engine/cameras  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/cameras  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · document_stale_reflows · test_fail</summary>

[Task](tasks/eval/document_stale_reflows.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestQueuedReflowAfterHostChange)$' ./engine/ui/markup/document  # base with regression, exit 1
go build ./engine/ui/markup/document  # solution, exit 0
go vet ./engine/ui/markup/document  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestQueuedReflowAfterHostChange)$' ./engine/ui/markup/document  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui/markup/document  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · geometry_near_clip · test_fail</summary>

[Task](tasks/eval/geometry_near_clip.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestAABBIntersectsFrustumNearPlane)$' ./engine/geometry  # base with regression, exit 1
go build ./engine/geometry  # solution, exit 0
go vet ./engine/geometry  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestAABBIntersectsFrustumNearPlane)$' ./engine/geometry  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/geometry  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · go_drain_batch · race_detected</summary>

[Task](tasks/eval/go_drain_batch.json) · Work directory `tools/grpo/harnesses/go_drain_batch`

```powershell
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build -race .  # solution, exit 0
go vet -race .  # solution, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>eval · go_frame_reader · test_fail</summary>

[Task](tasks/eval/go_frame_reader.json) · Work directory `tools/grpo/harnesses/go_frame_reader`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>eval · go_interval_merge · test_fail</summary>

[Task](tasks/eval/go_interval_merge.json) · Work directory `tools/grpo/harnesses/go_interval_merge`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>eval · go_parallel_index · test_fail</summary>

[Task](tasks/eval/go_parallel_index.json) · Work directory `tools/grpo/harnesses/go_parallel_index`

```powershell
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build -race .  # solution, exit 0
go vet -race .  # solution, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>eval · go_parse_field · test_fail</summary>

[Task](tasks/eval/go_parse_field.json) · Work directory `tools/grpo/harnesses/go_parse_field`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>eval · hid_committed_text · missing_api</summary>

[Task](tasks/eval/hid_committed_text.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestCommittedText)$' ./platform/hid  # base with regression, exit 1
go build ./platform/hid  # solution, exit 0
go vet ./platform/hid  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestCommittedText)$' ./platform/hid  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./platform/hid  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · hid_same_frame_edges · test_fail</summary>

[Task](tasks/eval/hid_same_frame_edges.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestKeyTapPolling|TestResetCancelsPendingTaps|TestMouseTapPolling)$' ./platform/hid  # base with regression, exit 1
go build ./platform/hid  # solution, exit 0
go vet ./platform/hid  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestKeyTapPolling|TestResetCancelsPendingTaps|TestMouseTapPolling)$' ./platform/hid  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./platform/hid  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · host_after_update · missing_api</summary>

[Task](tasks/eval/host_after_update.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestRunAfterUpdate)$' ./engine  # base with regression, exit 1
go vet ./engine  # unmodified base vet, exit 1
go build ./engine  # solution, exit 0
go vet ./engine  # solution, exit 1
go vet -copylocks=false ./engine  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestRunAfterUpdate)$' ./engine  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · kaiju_camera_bars · test_fail</summary>

[Task](tasks/eval/kaiju_camera_bars.json) · Work directory `tools/grpo/harnesses/kaiju_camera_bars`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>eval · kaiju_lift_cue · test_fail</summary>

[Task](tasks/eval/kaiju_lift_cue.json) · Work directory `tools/grpo/harnesses/kaiju_lift_cue`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>eval · kaiju_path_budget · test_fail</summary>

[Task](tasks/eval/kaiju_path_budget.json) · Work directory `tools/grpo/harnesses/kaiju_path_budget`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>eval · kaiju_safe_relink · test_fail</summary>

[Task](tasks/eval/kaiju_safe_relink.json) · Work directory `tools/grpo/harnesses/kaiju_safe_relink`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>eval · lighting_probe_sampling · missing_api</summary>

[Task](tasks/eval/lighting_probe_sampling.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestGIProfileScope)$' ./rendering/lighting  # base with regression, exit 1
go build ./rendering/lighting  # solution, exit 0
go vet ./rendering/lighting  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestGIProfileScope)$' ./rendering/lighting  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./rendering/lighting  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · localization_labels_diagnostics · missing_api</summary>

[Task](tasks/eval/localization_labels_diagnostics.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestFormatLabel|TestDiagnosticPreservesCauseAndArguments)$' ./localization  # base with regression, exit 1
go build ./localization  # solution, exit 0
go vet ./localization  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestFormatLabel|TestDiagnosticPreservesCauseAndArguments)$' ./localization  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./localization  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · matrix_perspective_depth · test_fail</summary>

[Task](tasks/eval/matrix_perspective_depth.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestMat4Perspective)$' ./matrix  # base with regression, exit 1
go vet ./matrix  # unmodified base vet, exit 1
go build ./matrix  # solution, exit 0
go vet ./matrix  # solution, exit 1
go vet -copylocks=false ./matrix  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestMat4Perspective)$' ./matrix  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./matrix  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · motion_image_alpha · test_fail</summary>

[Task](tasks/eval/motion_image_alpha.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestImageAndGlyphShareAsset)$' ./engine/motion  # base with regression, exit 1
go build ./engine/motion  # solution, exit 0
go vet ./engine/motion  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestImageAndGlyphShareAsset)$' ./engine/motion  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/motion  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · texture_slice_scale · missing_api</summary>

[Task](tasks/eval/texture_slice_scale.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestNineSliceDisplayScale)$' ./rendering/textures  # base with regression, exit 1
go build ./rendering/textures  # solution, exit 0
go vet ./rendering/textures  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestNineSliceDisplayScale)$' ./rendering/textures  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./rendering/textures  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · tinybvh_instance_scratch · test_fail</summary>

[Task](tasks/eval/tinybvh_instance_scratch.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestInstancing)$' ./tinybvh  # base with regression, exit 1
go build ./tinybvh  # solution, exit 0
go vet ./tinybvh  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestInstancing)$' ./tinybvh  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./tinybvh  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · ui_absolute_scrolling · missing_api</summary>

[Task](tasks/eval/ui_absolute_scrolling.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestAbsoluteScrollChildren|TestAbsoluteScrollMixedRows)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestAbsoluteScrollChildren|TestAbsoluteScrollMixedRows)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · ui_drag_thumb_position · test_fail</summary>

[Task](tasks/eval/ui_drag_thumb_position.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestScrollBarDragTracksContent)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestScrollBarDragTracksContent)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · ui_initial_scrollbar_visibility · test_fail</summary>

[Task](tasks/eval/ui_initial_scrollbar_visibility.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestLayoutDoesNotRevealScrollBars)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestLayoutDoesNotRevealScrollBars)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · ui_input_line_boundaries · test_fail</summary>

[Task](tasks/eval/ui_input_line_boundaries.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestInputLineBoundaries)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestInputLineBoundaries)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · ui_multiply_alpha · test_fail</summary>

[Task](tasks/eval/ui_multiply_alpha.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestBackgroundMultiplyAndIndependentBorder)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestBackgroundMultiplyAndIndependentBorder)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · ui_nested_drop_hover · test_fail</summary>

[Task](tasks/eval/ui_nested_drop_hover.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestParentTakesDropHoverBack)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestParentTakesDropHoverBack)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · ui_retained_visibility · test_fail</summary>

[Task](tasks/eval/ui_retained_visibility.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestRetainedPaintVisibilityBeforeCapture|TestRetainedPaintDetachedPreview)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestRetainedPaintVisibilityBeforeCapture|TestRetainedPaintDetachedPreview)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · ui_scroll_local_insets · test_fail</summary>

[Task](tasks/eval/ui_scroll_local_insets.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestAbsoluteScrollChildren|TestAbsoluteScrollMixedRows)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestAbsoluteScrollChildren|TestAbsoluteScrollMixedRows)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · ui_scrollbar_paint_layout · test_fail</summary>

[Task](tasks/eval/ui_scrollbar_paint_layout.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^TestScrollBarPaintKeepsListLayout$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^TestScrollBarPaintKeepsListLayout$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · ui_window_listener_owner · test_fail</summary>

[Task](tasks/eval/ui_window_listener_owner.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestManagerShutdownAfterWindowReplacement)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestManagerShutdownAfterWindowReplacement)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>eval · workgroup_paired_phases · missing_api</summary>

[Task](tasks/eval/workgroup_paired_phases.json) · Work directory `src`

```powershell
go test -race -v -count=3 -timeout=90s -run '^(TestWorkGroupTaskPairKeepsPhasesSeparate)$' ./platform/concurrent  # base with regression, exit 1
go build -race ./platform/concurrent  # solution, exit 0
go vet -race ./platform/concurrent  # solution, exit 0
go test -race -v -count=3 -timeout=90s -run '^(TestWorkGroupTaskPairKeepsPhasesSeparate)$' ./platform/concurrent  # solution regression, exit 0
go test -race -v -count=3 -timeout=90s -run '.' ./platform/concurrent  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · box3d_compound_scratch · test_fail</summary>

[Task](tasks/train/box3d_compound_scratch.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestRayCastScratchCompound)$' ./box3d  # base with regression, exit 1
go build ./box3d  # solution, exit 0
go vet ./box3d  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestRayCastScratchCompound)$' ./box3d  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./box3d  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · camera_cascade_cache · test_fail</summary>

[Task](tasks/train/camera_cascade_cache.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestSingleFrustumCaptureReusesProjection|TestCascadeCaptureUsesUpdatedIndependentProjectionCache)$' ./engine/cameras  # base with regression, exit 1
go build ./engine/cameras  # solution, exit 0
go vet ./engine/cameras  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestSingleFrustumCaptureReusesProjection|TestCascadeCaptureUsesUpdatedIndependentProjectionCache)$' ./engine/cameras  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/cameras  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · camera_graph_preview · missing_api</summary>

[Task](tasks/train/camera_graph_preview.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestCameraPreviewIsolation)$' ./rendering/lighting  # base with regression, exit 1
go build ./rendering/lighting  # solution, exit 0
go vet ./rendering/lighting  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestCameraPreviewIsolation)$' ./rendering/lighting  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./rendering/lighting  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · camera_pixel_layout · missing_api</summary>

[Task](tasks/train/camera_pixel_layout.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestFitPixels|TestPixelCameraRaysAndMovement)$' ./engine/cameras  # base with regression, exit 1
go build ./engine/cameras  # solution, exit 0
go vet ./engine/cameras  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestFitPixels|TestPixelCameraRaysAndMovement)$' ./engine/cameras  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/cameras  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · camera_shadow_distance · missing_api</summary>

[Task](tasks/train/camera_shadow_distance.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestShadowDistanceLimitsOnlyShadowProjections)$' ./engine/cameras  # base with regression, exit 1
go build ./engine/cameras  # solution, exit 0
go vet ./engine/cameras  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestShadowDistanceLimitsOnlyShadowProjections)$' ./engine/cameras  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/cameras  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · collision_subtree_proxy · missing_api</summary>

[Task](tasks/train/collision_subtree_proxy.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestAddSubBVHInsertsProxyLeaf|TestProxyLeafRefitUpdatesWorldBounds|TestRemoveBVHNodeRemovesProxyLeaf)$' ./engine/collision  # base with regression, exit 1
go build ./engine/collision  # solution, exit 0
go vet ./engine/collision  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestAddSubBVHInsertsProxyLeaf|TestProxyLeafRefitUpdatesWorldBounds|TestRemoveBVHNodeRemovesProxyLeaf)$' ./engine/collision  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/collision  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · css_grid_autofill · missing_api</summary>

[Task](tasks/train/css_grid_autofill.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestGridTracksAutoFill)$' ./engine/ui/markup/css/style  # base with regression, exit 1
go build ./engine/ui/markup/css/style  # solution, exit 0
go vet ./engine/ui/markup/css/style  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestGridTracksAutoFill)$' ./engine/ui/markup/css/style  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui/markup/css/style  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · css_project_border_image · test_fail</summary>

[Task](tasks/train/css_project_border_image.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestProjectBorderFrame)$' ./engine/ui/markup/css/properties  # base with regression, exit 1
go build ./engine/ui/markup/css/properties  # solution, exit 0
go vet ./engine/ui/markup/css/properties  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestProjectBorderFrame)$' ./engine/ui/markup/css/properties  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui/markup/css/properties  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · document_body_index · test_fail</summary>

[Task](tasks/train/document_body_index.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestBodyIndexedLikeOtherElements)$' ./engine/ui/markup/document  # base with regression, exit 1
go build ./engine/ui/markup/document  # solution, exit 0
go vet ./engine/ui/markup/document  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestBodyIndexedLikeOtherElements)$' ./engine/ui/markup/document  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui/markup/document  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · document_collapsed_text · test_fail</summary>

[Task](tasks/train/document_collapsed_text.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestCollapseHTMLWhitespace)$' ./engine/ui/markup/document  # base with regression, exit 1
go build ./engine/ui/markup/document  # solution, exit 0
go vet ./engine/ui/markup/document  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestCollapseHTMLWhitespace)$' ./engine/ui/markup/document  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui/markup/document  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · effects_layer_controls · missing_api</summary>

[Task](tasks/train/effects_layer_controls.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestPlaybackLayerControls)$' ./engine/effects  # base with regression, exit 1
go build ./engine/effects  # solution, exit 0
go vet ./engine/effects  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestPlaybackLayerControls)$' ./engine/effects  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/effects  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · gltf_animation_validation · test_fail</summary>

[Task](tasks/train/gltf_animation_validation.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestGLTFAnimationAccessorValidation)$' ./rendering/loaders  # base with regression, exit 1
go build ./rendering/loaders  # solution, exit 0
go vet ./rendering/loaders  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestGLTFAnimationAccessorValidation)$' ./rendering/loaders  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./rendering/loaders  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · gltf_optional_attributes · test_fail</summary>

[Task](tasks/train/gltf_optional_attributes.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestGLTFMissingNormalsGetFlatNormals|TestGLTFMissingIndicesDrawInOrder|TestGLTFMissingNormalsAndIndices)$' ./rendering/loaders  # base with regression, exit 1
go build ./rendering/loaders  # solution, exit 0
go vet ./rendering/loaders  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestGLTFMissingNormalsGetFlatNormals|TestGLTFMissingIndicesDrawInOrder|TestGLTFMissingNormalsAndIndices)$' ./rendering/loaders  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./rendering/loaders  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · gltf_triangle_validation · test_fail</summary>

[Task](tasks/train/gltf_triangle_validation.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestGLTFNonIndexedFlatNormals|TestGLTFInvalidTriangleLists)$' ./rendering/loaders  # base with regression, exit 1
go build ./rendering/loaders  # solution, exit 0
go vet ./rendering/loaders  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestGLTFNonIndexedFlatNormals|TestGLTFInvalidTriangleLists)$' ./rendering/loaders  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./rendering/loaders  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · go_append_decimal · test_fail</summary>

[Task](tasks/train/go_append_decimal.json) · Work directory `tools/grpo/harnesses/go_append_decimal`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · go_broadcast_stop · test_fail</summary>

[Task](tasks/train/go_broadcast_stop.json) · Work directory `tools/grpo/harnesses/go_broadcast_stop`

```powershell
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build -race .  # solution, exit 0
go vet -race .  # solution, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · go_callback_snapshot · test_fail</summary>

[Task](tasks/train/go_callback_snapshot.json) · Work directory `tools/grpo/harnesses/go_callback_snapshot`

```powershell
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build -race .  # solution, exit 0
go vet -race .  # solution, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · go_cancel_forward · test_fail</summary>

[Task](tasks/train/go_cancel_forward.json) · Work directory `tools/grpo/harnesses/go_cancel_forward`

```powershell
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build -race .  # solution, exit 0
go vet -race .  # solution, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · go_chunk_capacity · test_fail</summary>

[Task](tasks/train/go_chunk_capacity.json) · Work directory `tools/grpo/harnesses/go_chunk_capacity`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · go_cleanup_errors · test_fail</summary>

[Task](tasks/train/go_cleanup_errors.json) · Work directory `tools/grpo/harnesses/go_cleanup_errors`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · go_config_publish · test_fail</summary>

[Task](tasks/train/go_config_publish.json) · Work directory `tools/grpo/harnesses/go_config_publish`

```powershell
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build -race .  # solution, exit 0
go vet -race .  # solution, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · go_copy_index · test_fail</summary>

[Task](tasks/train/go_copy_index.json) · Work directory `tools/grpo/harnesses/go_copy_index`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · go_crlf_records · test_fail</summary>

[Task](tasks/train/go_crlf_records.json) · Work directory `tools/grpo/harnesses/go_crlf_records`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · go_first_result · test_fail</summary>

[Task](tasks/train/go_first_result.json) · Work directory `tools/grpo/harnesses/go_first_result`

```powershell
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build -race .  # solution, exit 0
go vet -race .  # solution, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · go_generic_filter · test_fail</summary>

[Task](tasks/train/go_generic_filter.json) · Work directory `tools/grpo/harnesses/go_generic_filter`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · go_lazy_result · race_detected</summary>

[Task](tasks/train/go_lazy_result.json) · Work directory `tools/grpo/harnesses/go_lazy_result`

```powershell
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build -race .  # solution, exit 0
go vet -race .  # solution, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · go_quota · test_fail</summary>

[Task](tasks/train/go_quota.json) · Work directory `tools/grpo/harnesses/go_quota`

```powershell
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build -race .  # solution, exit 0
go vet -race .  # solution, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · go_quoted_pair · test_fail</summary>

[Task](tasks/train/go_quoted_pair.json) · Work directory `tools/grpo/harnesses/go_quoted_pair`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · go_stream_take · test_fail</summary>

[Task](tasks/train/go_stream_take.json) · Work directory `tools/grpo/harnesses/go_stream_take`

```powershell
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build -race .  # solution, exit 0
go vet -race .  # solution, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -race -v -count=3 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · go_utf8_budget · test_fail</summary>

[Task](tasks/train/go_utf8_budget.json) · Work directory `tools/grpo/harnesses/go_utf8_budget`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · kaiju_action_rebind · test_fail</summary>

[Task](tasks/train/kaiju_action_rebind.json) · Work directory `tools/grpo/harnesses/kaiju_action_rebind`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · kaiju_activation_watch · test_fail</summary>

[Task](tasks/train/kaiju_activation_watch.json) · Work directory `tools/grpo/harnesses/kaiju_activation_watch`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · kaiju_axis_limit · test_fail</summary>

[Task](tasks/train/kaiju_axis_limit.json) · Work directory `tools/grpo/harnesses/kaiju_axis_limit`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · kaiju_boot_assets · test_fail</summary>

[Task](tasks/train/kaiju_boot_assets.json) · Work directory `tools/grpo/harnesses/kaiju_boot_assets`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · kaiju_ground_slide · test_fail</summary>

[Task](tasks/train/kaiju_ground_slide.json) · Work directory `tools/grpo/harnesses/kaiju_ground_slide`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · kaiju_instance_labels · test_fail</summary>

[Task](tasks/train/kaiju_instance_labels.json) · Work directory `tools/grpo/harnesses/kaiju_instance_labels`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · kaiju_nested_waves · test_fail</summary>

[Task](tasks/train/kaiju_nested_waves.json) · Work directory `tools/grpo/harnesses/kaiju_nested_waves`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · kaiju_patrol_records · test_fail</summary>

[Task](tasks/train/kaiju_patrol_records.json) · Work directory `tools/grpo/harnesses/kaiju_patrol_records`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · kaiju_rest_pose · test_fail</summary>

[Task](tasks/train/kaiju_rest_pose.json) · Work directory `tools/grpo/harnesses/kaiju_rest_pose`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · kaiju_scoped_tick · test_fail</summary>

[Task](tasks/train/kaiju_scoped_tick.json) · Work directory `tools/grpo/harnesses/kaiju_scoped_tick`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · kaiju_socket_parent · test_fail</summary>

[Task](tasks/train/kaiju_socket_parent.json) · Work directory `tools/grpo/harnesses/kaiju_socket_parent`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · kaiju_squad_slots · test_fail</summary>

[Task](tasks/train/kaiju_squad_slots.json) · Work directory `tools/grpo/harnesses/kaiju_squad_slots`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · kaiju_stage_bounds · test_fail</summary>

[Task](tasks/train/kaiju_stage_bounds.json) · Work directory `tools/grpo/harnesses/kaiju_stage_bounds`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · kaiju_window_policy · test_fail</summary>

[Task](tasks/train/kaiju_window_policy.json) · Work directory `tools/grpo/harnesses/kaiju_window_policy`

```powershell
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # base with regression, exit 1
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # starter contract, exit 0
go build .  # solution, exit 0
go vet .  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^TestRegression$' .  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestContract$' .  # solution preservation, exit 0
```

</details>

<details><summary>train · klib_negative_zero · test_fail</summary>

[Task](tasks/train/klib_negative_zero.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestFormatFloatToNDecimalsDoesNotDisplayNegativeZero)$' ./klib  # base with regression, exit 1
go build ./klib  # solution, exit 0
go vet ./klib  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestFormatFloatToNDecimalsDoesNotDisplayNegativeZero)$' ./klib  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./klib  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · klib_numeric_string_sort · missing_api</summary>

[Task](tasks/train/klib_numeric_string_sort.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestStringValueCompare)$' ./klib  # base with regression, exit 1
go build ./klib  # solution, exit 0
go vet ./klib  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestStringValueCompare)$' ./klib  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./klib  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · kui_enum_values · missing_api</summary>

[Task](tasks/train/kui_enum_values.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestEnumOptions)$' ./engine/ui/kui  # base with regression, exit 1
go build ./engine/ui/kui  # solution, exit 0
go vet ./engine/ui/kui  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestEnumOptions)$' ./engine/ui/kui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui/kui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · kui_required_samples · missing_api</summary>

[Task](tasks/train/kui_required_samples.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestSampleDataRequiredOnly|TestSampleDataNestedBindings)$' ./engine/ui/kui  # base with regression, exit 1
go build ./engine/ui/kui  # solution, exit 0
go vet ./engine/ui/kui  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestSampleDataRequiredOnly|TestSampleDataNestedBindings)$' ./engine/ui/kui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui/kui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · lighting_automatic_migration · test_fail</summary>

[Task](tasks/train/lighting_automatic_migration.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestAutomaticLightingMigration)$' ./rendering/lighting  # base with regression, exit 1
go build ./rendering/lighting  # solution, exit 0
go vet ./rendering/lighting  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestAutomaticLightingMigration)$' ./rendering/lighting  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./rendering/lighting  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · lighting_sprite_profile · test_fail</summary>

[Task](tasks/train/lighting_sprite_profile.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestSpriteProfile)$' ./rendering/lighting  # base with regression, exit 1
go build ./rendering/lighting  # solution, exit 0
go vet ./rendering/lighting  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestSpriteProfile)$' ./rendering/lighting  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./rendering/lighting  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · matrix_finite_vector_angles · test_fail</summary>

[Task](tasks/train/matrix_finite_vector_angles.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestVectorAnglesAtHalfTurn)$' ./matrix  # base with regression, exit 1
go vet ./matrix  # unmodified base vet, exit 1
go build ./matrix  # solution, exit 0
go vet ./matrix  # solution, exit 1
go vet -copylocks=false ./matrix  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestVectorAnglesAtHalfTurn)$' ./matrix  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestVec' ./matrix  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · matrix_inverse_nonsymmetric · test_fail</summary>

[Task](tasks/train/matrix_inverse_nonsymmetric.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestInverseRoundTrip)$' ./matrix  # base with regression, exit 1
go vet ./matrix  # unmodified base vet, exit 1
go build ./matrix  # solution, exit 0
go vet ./matrix  # solution, exit 1
go vet -copylocks=false ./matrix  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestInverseRoundTrip)$' ./matrix  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^Test.*(Mat3|InverseRoundTrip)' ./matrix  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · matrix_magnitude_precision · test_fail</summary>

[Task](tasks/train/matrix_magnitude_precision.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestVec3LongestAxisMagnitude|TestIntegerVectorAbs)$' ./matrix  # base with regression, exit 1
go vet ./matrix  # unmodified base vet, exit 1
go build ./matrix  # solution, exit 0
go vet ./matrix  # solution, exit 1
go vet -copylocks=false ./matrix  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestVec3LongestAxisMagnitude|TestIntegerVectorAbs)$' ./matrix  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^Test(Vec3|Integer)' ./matrix  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · matrix_mirrored_parent_scale · test_fail</summary>

[Task](tasks/train/matrix_mirrored_parent_scale.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestTransformParentMirroredScale)$' ./matrix  # base with regression, exit 1
go vet ./matrix  # unmodified base vet, exit 1
go build ./matrix  # solution, exit 0
go vet ./matrix  # solution, exit 1
go vet -copylocks=false ./matrix  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestTransformParentMirroredScale)$' ./matrix  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./matrix  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · matrix_negative_orthogonal · test_fail</summary>

[Task](tasks/train/matrix_negative_orthogonal.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestQuatAngleBetweenOpposite)$' ./matrix  # base with regression, exit 1
go vet ./matrix  # unmodified base vet, exit 1
go build ./matrix  # solution, exit 0
go vet ./matrix  # solution, exit 1
go vet -copylocks=false ./matrix  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestQuatAngleBetweenOpposite)$' ./matrix  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./matrix  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · matrix_screen_roundtrip · test_fail</summary>

[Task](tasks/train/matrix_screen_roundtrip.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestMat4InvertedTranslation|TestMat4Project|TestMat4OrthographicAsymmetric)$' ./matrix  # base with regression, exit 1
go vet ./matrix  # unmodified base vet, exit 1
go build ./matrix  # solution, exit 0
go vet ./matrix  # solution, exit 1
go vet -copylocks=false ./matrix  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestMat4InvertedTranslation|TestMat4Project|TestMat4OrthographicAsymmetric)$' ./matrix  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestMat4' ./matrix  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · matrix_signed_rotation_basis · test_fail</summary>

[Task](tasks/train/matrix_signed_rotation_basis.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestMat4AxisRotations|TestMat4ScaleRotatedBasis|TestMat4MirroredRotationRoundTrip)$' ./matrix  # base with regression, exit 1
go vet ./matrix  # unmodified base vet, exit 1
go build ./matrix  # solution, exit 0
go vet ./matrix  # solution, exit 1
go vet -copylocks=false ./matrix  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestMat4AxisRotations|TestMat4ScaleRotatedBasis|TestMat4MirroredRotationRoundTrip)$' ./matrix  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestMat4' ./matrix  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · matrix_vertical_look_scale · test_fail</summary>

[Task](tasks/train/matrix_vertical_look_scale.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestTransformLookAtDirections|TestTransformSetWorldScaleRotatedChild)$' ./matrix  # base with regression, exit 1
go vet ./matrix  # unmodified base vet, exit 1
go build ./matrix  # solution, exit 0
go vet ./matrix  # solution, exit 1
go vet -copylocks=false ./matrix  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestTransformLookAtDirections|TestTransformSetWorldScaleRotatedChild)$' ./matrix  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestTransform' ./matrix  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · mcp_studio_capture_states · test_fail</summary>

[Task](tasks/train/mcp_studio_capture_states.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestStudioResponseCaptureOptions)$' ./automation/mcp  # base with regression, exit 1
go build ./automation/mcp  # solution, exit 0
go vet ./automation/mcp  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestStudioResponseCaptureOptions)$' ./automation/mcp  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./automation/mcp  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · mesh_key_collisions · test_fail</summary>

[Task](tasks/train/mesh_key_collisions.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestStableMeshKeyReservesSuffixes)$' ./rendering/loaders/kaiju_mesh  # base with regression, exit 1
go build ./rendering/loaders/kaiju_mesh  # solution, exit 0
go vet ./rendering/loaders/kaiju_mesh  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestStableMeshKeyReservesSuffixes)$' ./rendering/loaders/kaiju_mesh  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./rendering/loaders/kaiju_mesh  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · motion_channel_sampling · missing_api</summary>

[Task](tasks/train/motion_channel_sampling.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestHoldAndSampleChannel)$' ./engine/motion  # base with regression, exit 1
go build ./engine/motion  # solution, exit 0
go vet ./engine/motion  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestHoldAndSampleChannel)$' ./engine/motion  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/motion  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · motion_hide_reuse · missing_api</summary>

[Task](tasks/train/motion_hide_reuse.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestHideRetainsCanvas)$' ./engine/motion  # base with regression, exit 1
go build ./engine/motion  # solution, exit 0
go vet ./engine/motion  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestHideRetainsCanvas)$' ./engine/motion  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/motion  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · navigation_midlink_replan · test_fail</summary>

[Task](tasks/train/navigation_midlink_replan.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestAgentReplansWhileCrossingLink)$' ./engine/systems/navigation/agents  # base with regression, exit 1
go build ./engine/systems/navigation/agents  # solution, exit 0
go vet ./engine/systems/navigation/agents  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestAgentReplansWhileCrossingLink)$' ./engine/systems/navigation/agents  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/systems/navigation/agents  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · navigation_resident_walkway · test_fail</summary>

[Task](tasks/train/navigation_resident_walkway.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestStreamWalkwayConnectsResidentSectors)$' ./engine/systems/navigation  # base with regression, exit 1
go build ./engine/systems/navigation  # solution, exit 0
go vet ./engine/systems/navigation  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestStreamWalkwayConnectsResidentSectors)$' ./engine/systems/navigation  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/systems/navigation  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · physics_force_impulse · missing_api</summary>

[Task](tasks/train/physics_force_impulse.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestRigidBodyApplyForceChangesLinearVelocityOnStep|TestRigidBodyApplyForceAtPointChangesAngularVelocityOnStep|TestRigidBodyApplyImpulseChangesLinearVelocityImmediately|TestRigidBodyApplyImpulseAtPointChangesAngularVelocityImmediately)$' ./engine/graviton  # base with regression, exit 1
go build ./engine/graviton  # solution, exit 0
go vet ./engine/graviton  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestRigidBodyApplyForceChangesLinearVelocityOnStep|TestRigidBodyApplyForceAtPointChangesAngularVelocityOnStep|TestRigidBodyApplyImpulseChangesLinearVelocityImmediately|TestRigidBodyApplyImpulseAtPointChangesAngularVelocityImmediately)$' ./engine/graviton  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/graviton  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · physics_local_inertia · missing_api</summary>

[Task](tasks/train/physics_local_inertia.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestCalculateLocalInertiaReturnsZeroForStaticMass|TestCalculateLocalInertiaDynamicShapesAreNonZero|TestCalculateLocalInertiaSphereFormula|TestCalculateLocalInertiaBoxFormula|TestCalculateLocalInertiaCylinderFormula)$' ./engine/graviton  # base with regression, exit 1
go build ./engine/graviton  # solution, exit 0
go vet ./engine/graviton  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestCalculateLocalInertiaReturnsZeroForStaticMass|TestCalculateLocalInertiaDynamicShapesAreNonZero|TestCalculateLocalInertiaSphereFormula|TestCalculateLocalInertiaBoxFormula|TestCalculateLocalInertiaCylinderFormula)$' ./engine/graviton  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/graviton  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · physics_segment_raycast · missing_api</summary>

[Task](tasks/train/physics_segment_raycast.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestSystemRaycastReturnsClosestHit|TestSystemRaycastNoHit)$' ./engine/graviton  # base with regression, exit 1
go build ./engine/graviton  # solution, exit 0
go vet ./engine/graviton  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestSystemRaycastReturnsClosestHit|TestSystemRaycastNoHit)$' ./engine/graviton  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/graviton  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · physics_shape_builders · missing_api</summary>

[Task](tasks/train/physics_shape_builders.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestNewBoxShapeCreatesOOBB|TestNewSphereShapeSetup|TestNewCapsuleShapeSetup)$' ./engine/graviton  # base with regression, exit 1
go build ./engine/graviton  # solution, exit 0
go vet ./engine/graviton  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestNewBoxShapeCreatesOOBB|TestNewSphereShapeSetup|TestNewCapsuleShapeSetup)$' ./engine/graviton  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/graviton  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · physics_sleep_wake · missing_api</summary>

[Task](tasks/train/physics_sleep_wake.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestRigidBodyApplyImpulseWakesSleepingBody|TestSystemDynamicBodySleepsAtRest|TestSystemDoesNotAutoSleepStaticOrKinematicBodies|TestSystemTransformChangeWakesSleepingBody|TestSystemContactWithAwakeBodyWakesSleepingBody)$' ./engine/graviton  # base with regression, exit 1
go build ./engine/graviton  # solution, exit 0
go vet ./engine/graviton  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestRigidBodyApplyImpulseWakesSleepingBody|TestSystemDynamicBodySleepsAtRest|TestSystemDoesNotAutoSleepStaticOrKinematicBodies|TestSystemTransformChangeWakesSleepingBody|TestSystemContactWithAwakeBodyWakesSleepingBody)$' ./engine/graviton  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/graviton  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · physics_sphere_sweep · missing_api</summary>

[Task](tasks/train/physics_sphere_sweep.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestSystemSphereSweepNoHit|TestSystemSphereSweepReturnsClosestHit|TestSystemSphereSweepStartOverlap)$' ./engine/graviton  # base with regression, exit 1
go build ./engine/graviton  # solution, exit 0
go vet ./engine/graviton  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestSystemSphereSweepNoHit|TestSystemSphereSweepReturnsClosestHit|TestSystemSphereSweepStartOverlap)$' ./engine/graviton  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/graviton  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · pod_dynamic_fields · test_fail</summary>

[Task](tasks/train/pod_dynamic_fields.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestDynamicFieldPreservesConcreteType)$' ./engine/encoding/pod  # base with regression, exit 1
go build ./engine/encoding/pod  # solution, exit 0
go vet ./engine/encoding/pod  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestDynamicFieldPreservesConcreteType)$' ./engine/encoding/pod  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/encoding/pod  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · pod_map_roundtrip · test_fail</summary>

[Task](tasks/train/pod_map_roundtrip.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestMapTypes|TestMapOfStructs|TestEmptyMap)$' ./engine/encoding/pod  # base with regression, exit 1
go build ./engine/encoding/pod  # solution, exit 0
go vet ./engine/encoding/pod  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestMapTypes|TestMapOfStructs|TestEmptyMap)$' ./engine/encoding/pod  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/encoding/pod  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · pod_named_integer · test_fail</summary>

[Task](tasks/train/pod_named_integer.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestNamedIntType)$' ./engine/encoding/pod  # base with regression, exit 1
go build ./engine/encoding/pod  # solution, exit 0
go vet ./engine/encoding/pod  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestNamedIntType)$' ./engine/encoding/pod  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/encoding/pod  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · pod_registered_interface · test_fail</summary>

[Task](tasks/train/pod_registered_interface.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestInterfaceDecoding|TestEncodeAnyDecodeConcrete)$' ./engine/encoding/pod  # base with regression, exit 1
go build ./engine/encoding/pod  # solution, exit 0
go vet ./engine/encoding/pod  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestInterfaceDecoding|TestEncodeAnyDecodeConcrete)$' ./engine/encoding/pod  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/encoding/pod  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · quaternion_half_turns · test_fail</summary>

[Task](tasks/train/quaternion_half_turns.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestQuaternionMultiplyAssignRotation|TestQuaternionLerpOppositeSigns|TestQuatAngleBetweenObliqueOpposites)$' ./matrix  # base with regression, exit 1
go vet ./matrix  # unmodified base vet, exit 1
go build ./matrix  # solution, exit 0
go vet ./matrix  # solution, exit 1
go vet -copylocks=false ./matrix  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestQuaternionMultiplyAssignRotation|TestQuaternionLerpOppositeSigns|TestQuatAngleBetweenObliqueOpposites)$' ./matrix  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestQuat' ./matrix  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · renderdiag_regression · missing_api</summary>

[Task](tasks/train/renderdiag_regression.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestRegressionUsesMeasuredFramesAndStricterCap|TestRegressionRejectsMissingEvidence)$' ./automation/renderdiag  # base with regression, exit 1
go build ./automation/renderdiag  # solution, exit 0
go vet ./automation/renderdiag  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestRegressionUsesMeasuredFramesAndStricterCap|TestRegressionRejectsMissingEvidence)$' ./automation/renderdiag  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./automation/renderdiag  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · stage_binding_precision · test_fail</summary>

[Task](tasks/train/stage_binding_precision.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestMissingBindingPreservesLargeNumbers)$' ./engine/stages  # base with regression, exit 1
go build ./engine/stages  # solution, exit 0
go vet ./engine/stages  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestMissingBindingPreservesLargeNumbers)$' ./engine/stages  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/stages  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · stage_pointer_binding · test_fail</summary>

[Task](tasks/train/stage_pointer_binding.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestPointerReceiverStageBinding)$' ./engine/stages  # base with regression, exit 1
go build ./engine/stages  # solution, exit 0
go vet ./engine/stages  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestPointerReceiverStageBinding)$' ./engine/stages  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/stages  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · stage_texture_inheritance · missing_api</summary>

[Task](tasks/train/stage_texture_inheritance.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestResolveTexturesInheritsTrailingMaps)$' ./engine/stages  # base with regression, exit 1
go build ./engine/stages  # solution, exit 0
go vet ./engine/stages  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestResolveTexturesInheritsTrailingMaps)$' ./engine/stages  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/stages  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · terrain_body_bounds · missing_api</summary>

[Task](tasks/train/terrain_body_bounds.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestNewTerrainShapeSetup|TestStaticTerrainBodyGeneratesBroadPhaseAABB)$' ./engine/graviton  # base with regression, exit 1
go build ./engine/graviton  # solution, exit 0
go vet ./engine/graviton  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestNewTerrainShapeSetup|TestStaticTerrainBodyGeneratesBroadPhaseAABB)$' ./engine/graviton  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/graviton  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · terrain_narrow_phase · test_fail</summary>

[Task](tasks/train/terrain_narrow_phase.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestNarrowPhaseSphereStaticTerrainFloorContact|TestNarrowPhaseCapsuleStaticTerrainFloorContact|TestNarrowPhaseOOBBStaticTerrainFloorContact|TestNarrowPhaseSphereStaticTerrainTransformedContact|TestNarrowPhaseSphereStaticTerrainUsesCurrentHeights)$' ./engine/graviton  # base with regression, exit 1
go build ./engine/graviton  # solution, exit 0
go vet ./engine/graviton  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestNarrowPhaseSphereStaticTerrainFloorContact|TestNarrowPhaseCapsuleStaticTerrainFloorContact|TestNarrowPhaseOOBBStaticTerrainFloorContact|TestNarrowPhaseSphereStaticTerrainTransformedContact|TestNarrowPhaseSphereStaticTerrainUsesCurrentHeights)$' ./engine/graviton  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/graviton  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · terrain_raycast · missing_api</summary>

[Task](tasks/train/terrain_raycast.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestTerrainCollisionRaycastHitsHeightField|TestTerrainCollisionRaycastRespectsLength|TestSystemRaycastHitsStaticTerrain)$' ./engine/graviton  # base with regression, exit 1
go build ./engine/graviton  # solution, exit 0
go vet ./engine/graviton  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestTerrainCollisionRaycastHitsHeightField|TestTerrainCollisionRaycastRespectsLength|TestSystemRaycastHitsStaticTerrain)$' ./engine/graviton  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/graviton  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · transform_mirrored_bounds · test_fail</summary>

[Task](tasks/train/transform_mirrored_bounds.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestTransformMirroredBounds)$' ./matrix  # base with regression, exit 1
go vet ./matrix  # unmodified base vet, exit 1
go build ./matrix  # solution, exit 0
go vet ./matrix  # solution, exit 1
go vet -copylocks=false ./matrix  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestTransformMirroredBounds)$' ./matrix  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestTransform' ./matrix  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · ui_ellipsis_copy · test_fail</summary>

[Task](tasks/train/ui_ellipsis_copy.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestLabelSelectionEllipsis)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestLabelSelectionEllipsis)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · ui_flex_auto_margins · test_fail</summary>

[Task](tasks/train/ui_flex_auto_margins.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestCSSFlexAutoMargins)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestCSSFlexAutoMargins)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestCSSFlex' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · ui_global_input_focus · missing_api</summary>

[Task](tasks/train/ui_global_input_focus.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestAnyInputFocusedTracksGroupFocus)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestAnyInputFocusedTracksGroupFocus)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · ui_hidden_worker_batches · test_fail</summary>

[Task](tasks/train/ui_hidden_worker_batches.json) · Work directory `src`

```powershell
go test -race -v -count=3 -timeout=90s -run '^(TestHiddenManagerSkipsInputWorkers)$' ./engine/ui  # base with regression, exit 1
go vet -race ./engine/ui  # unmodified base vet, exit 1
go build -race ./engine/ui  # solution, exit 0
go vet -race ./engine/ui  # solution, exit 1
go vet -race -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -race -v -count=3 -timeout=90s -run '^(TestHiddenManagerSkipsInputWorkers)$' ./engine/ui  # solution regression, exit 0
go test -race -v -count=3 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · ui_label_end_range · test_fail</summary>

[Task](tasks/train/ui_label_end_range.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestLabelColorRangeAtEnd)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestLabelColorRangeAtEnd)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '^TestLabel' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · ui_label_pixel_grid · test_fail</summary>

[Task](tasks/train/ui_label_pixel_grid.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestLabelGridFollowsPaintTransform)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestLabelGridFollowsPaintTransform)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · ui_positioned_fit_content · test_fail</summary>

[Task](tasks/train/ui_positioned_fit_content.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestCSSPositionedFitContentCanExceedAnchor)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestCSSPositionedFitContentCanExceedAnchor)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · ui_pressed_drag_source · test_fail</summary>

[Task](tasks/train/ui_pressed_drag_source.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestDragStartsFromPressedElement)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestDragStartsFromPressedElement)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · ui_removed_scroll_space · test_fail</summary>

[Task](tasks/train/ui_removed_scroll_space.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestRemovedScrollNodeLeavesNoHitSpace)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestRemovedScrollNodeLeavesNoHitSpace)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · ui_scrollbar_stacking · test_fail</summary>

[Task](tasks/train/ui_scrollbar_stacking.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestScrollBarPaintsAboveDescendants|TestRetainedPaintScrollBarAboveRelativeRows)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestScrollBarPaintsAboveDescendants|TestRetainedPaintScrollBarAboveRelativeRows)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · ui_tab_destroyed_field · test_fail</summary>

[Task](tasks/train/ui_tab_destroyed_field.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestTabWithDestroyedField)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestTabWithDestroyedField)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · ui_textarea_padding · test_fail</summary>

[Task](tasks/train/ui_textarea_padding.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestTextAreaScrollClipStaysInsidePadding)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestTextAreaScrollClipStaysInsidePadding)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · ui_undersized_box · test_fail</summary>

[Task](tasks/train/ui_undersized_box.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestLayoutRemovesInsetsFromUndersizedBoxes)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestLayoutRemovesInsetsFromUndersizedBoxes)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · ui_unfocused_carets · test_fail</summary>

[Task](tasks/train/ui_unfocused_carets.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestShowingFormKeepsUnfocusedCaretsHidden)$' ./engine/ui  # base with regression, exit 1
go vet ./engine/ui  # unmodified base vet, exit 1
go build ./engine/ui  # solution, exit 0
go vet ./engine/ui  # solution, exit 1
go vet -copylocks=false ./engine/ui  # solution with approved exception, exit 0
go test -v -count=1 -timeout=90s -run '^(TestShowingFormKeepsUnfocusedCaretsHidden)$' ./engine/ui  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/ui  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · updater_single_inline · test_fail</summary>

[Task](tasks/train/updater_single_inline.json) · Work directory `src`

```powershell
go test -race -v -count=3 -timeout=90s -run '^(TestUpdaterSingleCallbackStaysInline)$' ./engine  # base with regression, exit 1
go vet -race ./engine  # unmodified base vet, exit 1
go build -race ./engine  # solution, exit 0
go vet -race ./engine  # solution, exit 1
go vet -race -copylocks=false ./engine  # solution with approved exception, exit 0
go test -race -v -count=3 -timeout=90s -run '^(TestUpdaterSingleCallbackStaysInline)$' ./engine  # solution regression, exit 0
go test -race -v -count=3 -timeout=90s -run '.' ./engine  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · vfx_binding_ownership · missing_api</summary>

[Task](tasks/train/vfx_binding_ownership.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestLayerBindings)$' ./vfx  # base with regression, exit 1
go build ./vfx  # solution, exit 0
go vet ./vfx  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestLayerBindings)$' ./vfx  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./vfx  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · virtual_texture_settings · missing_api</summary>

[Task](tasks/train/virtual_texture_settings.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestRVTWriterSettings)$' ./rendering/virtual_texture  # base with regression, exit 1
go build ./rendering/virtual_texture  # solution, exit 0
go vet ./rendering/virtual_texture  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestRVTWriterSettings)$' ./rendering/virtual_texture  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./rendering/virtual_texture  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · visibility_caster_budget · missing_api</summary>

[Task](tasks/train/visibility_caster_budget.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestVisitCasterBounds|TestVisitCasterBoundsCoverage)$' ./rendering/scene_visibility  # base with regression, exit 1
go build ./rendering/scene_visibility  # solution, exit 0
go vet ./rendering/scene_visibility  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestVisitCasterBounds|TestVisitCasterBoundsCoverage)$' ./rendering/scene_visibility  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./rendering/scene_visibility  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · visibility_distant_segment · test_fail</summary>

[Task](tasks/train/visibility_distant_segment.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestPlanar2DShortDistantEdge)$' ./engine/visibility  # base with regression, exit 1
go build ./engine/visibility  # solution, exit 0
go vet ./engine/visibility  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestPlanar2DShortDistantEdge)$' ./engine/visibility  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./engine/visibility  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · visibility_nearby_ids · missing_api</summary>

[Task](tasks/train/visibility_nearby_ids.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestNearbyOriginalIDs|TestNearbyExclusiveBand)$' ./rendering/scene_visibility  # base with regression, exit 1
go build ./rendering/scene_visibility  # solution, exit 0
go vet ./rendering/scene_visibility  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestNearbyOriginalIDs|TestNearbyExclusiveBand)$' ./rendering/scene_visibility  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./rendering/scene_visibility  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>

<details><summary>train · visibility_ordered_build · missing_api</summary>

[Task](tasks/train/visibility_ordered_build.json) · Work directory `src`

```powershell
go test -v -count=1 -timeout=90s -run '^(TestBuildSpatiallyOrdered)$' ./rendering/scene_visibility  # base with regression, exit 1
go build ./rendering/scene_visibility  # solution, exit 0
go vet ./rendering/scene_visibility  # solution, exit 0
go test -v -count=1 -timeout=90s -run '^(TestBuildSpatiallyOrdered)$' ./rendering/scene_visibility  # solution regression, exit 0
go test -v -count=1 -timeout=90s -run '.' ./rendering/scene_visibility  # solution preservation, exit 0
# Restricted replay passed build, applicable vet, regression and preservation.
```

</details>
