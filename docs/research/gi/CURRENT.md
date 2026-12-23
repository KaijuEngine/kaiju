# GI handoff · Production implementation

## Owner-requested checkpoint · 2026-12-23

Paused at the owner's request to conserve the remaining plan allowance. No trial is still running. The [evidence ledger](p1/qualification.md) identifies the measured executables. The one-bounce Surface Duo 2 trial completed both 30-minute arms. Its 28.23 live updates/s and 10.67 ms paired P95 miss. The short 16-order phone trial completed but common GPU times shifted substantially. The additional 16-order endurance attempts on both devices stopped during off. Discard those partial intervals. The previously installed Afterlight APK was restored and verified, then the app was stopped.

The checkpoint passed the incident, lighting, rendering, materials, materialbuild, engine, engine lighting and renderdiag Go suites. Focused editor automation, Lighting workspace and project tests passed with editor tags. All 33 Android session, parity and comparison Python tests passed. Post-measurement source changes have not been requalified on hardware.

Resume with a fresh SDK export and recook of the editable Gallery. Recheck off, shared, indirect and door image parity against the [verified package](p1/door-verification.md#final-build) after the post-measurement fixes below. Rebuild mobile variants separately. Use new directories for sustain.py and session.py long. Preserve all prior controls. The partial .cache/gi-final-long and .cache/gi-decay16-long folders are not resumable evidence. The owner-approved scope continues through P6. The pause supersedes automatic continuation for this session.

**Mobile target updated by Brent on 2026-12-23.** Use the physical Microsoft Surface Duo 2 for all development and qualification through P6. The original 2020 midrange requirement is superseded. No second phone is required. All cost, visual, motion, memory and 30-minute trial requirements still apply. Previous short runs on this phone establish development evidence only.

**Owner authorization.** Brent approved the complete [P1–P6 roadmap](ROADMAP.md) with automatic continuation between independently verified, runnable outcomes. Work through them in order. On failure, immediately run the [recovery loop](RESEARCH_PROTOCOL.md#recover-from-a-failed-check) until the dependency passes. Keep the [architecture](ARCHITECTURE.md), [budget](BUDGET.md) and [acceptance contract](ACCEPTANCE.md) in view. Changes to scope or targets, glossy target review and authoring exceptions remain owner decisions. Experiment 32 remains superseded.

## Current outcome

The [qualification ledger](p1/qualification.md) records results through P6 from 853204c7b plus the local changes. P1 has a working game with unresolved acceptance checks. The later experiments have runnable controls and failed or unsupported cases. **No production tier or external advantage is established.** Preserve [earlier trials and predeclared limits](TRIALS.md). Keep the unrelated tools/content_tools work separate.

The [playable Gallery](../../../tools/gi-production/PLAY.md) runs the regular Vulkan renderer. Use the 16-order adaptive tour and the editable partition. Keep the [ordinary saved profile](p1/transport.md) as a separate control. The phone test uses a separate, hash-checked set of material specializations. Neither run establishes general authoring or device parity for the other.

## Results and recovery

- **P1 and P2.** [First-hit integration](p1/transport.md) recovered the bright opening and the hidden second-order path. [Directional, spot and emissive tests](p1/sources.md) cover the supported PBR subset. Face support tests caught two stale-light failures. The moving tour meets short desktop motion targets with temporal reuse. The idle mean is 0.1031 ms against 0.1000 ms. Keep separate phone and desktop measurements in [the ledger](p1/qualification.md). Preserve the [point-shadow cost](p1/point.md).
- **P3.** [Retaining original corners on dark faces](p1/door-verification.md) resolved the measured coverage error. All 71 sealed frames match off and the 80 reopened frames show a positive response. Parallel construction reduced the mean first-open penalty from 558.5 to 203.4 ms. A hot return is not a first visit. The [CPU edit control](p1/dynamic-verification.md) cannot deliver continuous deformation in budget.
- **P4.** [Isolated CPU regions](p1/residency.md) passed identity, retention, replacement and eviction checks. Refill P95 was 10.975 ms on the desktop. Isolated regions cannot establish correct transfer through connected openings. Cold construction remains synchronous.
- **P5 and P6.** [Artist profile](../../engine/lighting.md) and [editable scene](p1/door-authoring.json) demonstrated. The [glossy guide](p1/glossy.md) recovered the fixed reflector but missed every positive moving trial. Require useful moving results before asking the owner for glossy targets. The [scorer](../../../tools/gi-production/verify/comparison/README.md) can verify aligned data. Neither comparator had matching games, captures or device profiles.

## Review answers

1. **Closer to the mission?** Yes. A moving camera and lamp, persistent later bounces and two door poses work in the ordinary renderer. The supported geometry and material sets remain narrow.
2. **Better game today?** The lamp changes the indirect light, a closed room stays dark in the indirect view and the original color returns on reopening. The first opening still stalls.
3. **Equal cost or equal quality?** Parallel construction preserved the measured rows and light values at lower cold cost. The aperture comparison improved at fixed ray count. Neither establishes equal-time whole-picture superiority.
4. **Right bottleneck?** The stationary frozen arm cost 0.1055 ms on the desktop. Solving less light alone cannot eliminate this cost. New geometry is orders of magnitude more expensive than a camera turn. Include common rendering and presentation on Android.
5. **Clean-sheet choice?** Keep persistent illumination and material integration. Choose a structure with local visibility dependencies and unchanged raster coverage for general motion.
6. **What survives?** The editable Gallery, ordinary profile, reference integrals, exact controls, ordered construction, contraction test and matched runner. Keep the special phone cook and CPU shadows as controls only.
7. **Further change?** Yes. Require locally bounded novel edits, accurate source visibility and a renderer lookup that retains original triangles within the stationary allowance. A representative full pass on both platforms would overturn the current rejection.

## Ownership

Codex owns transport, renderer integration, matched trials and independent verification. The owner retains major roadmap changes, thresholds, glossy acceptance and authoring exceptions. Use the [recovery protocol](RESEARCH_PROTOCOL.md#recover-from-a-failed-check), [risks](ENGINEERING_DEBT.md), [decisions](DECISIONS.md) and [rejections](REJECTED.md). The historical [E31 evaluation](REPLAY.md) and earlier Fold 4 measurements remain controls. Do not use the Fold 4 as the target. Only use a serial authorized for the physical Surface Duo 2.
