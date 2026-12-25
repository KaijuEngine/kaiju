# GI handoff · P1 remains open

**Paused by Brent for a fresh thread.** The [approved plan](https://chatgpt.com/space/page_7ec8639be98481919d5c53bade9ed403) still runs through [P6](ROADMAP.md). Code and regression checkpoint `8936f983e`. No timing job in flight. Use the [resumption prompt](CONTINUATION.md#prompt-for-a-fresh-thread) when ready.

## Active integration

**Where should the game resolve bounced light?** Reassess the [architecture](ARCHITECTURE.md) with an independent challenger before investing in another shader variant. The [six receiver designs](DECISIONS.md#six-mobile-receiver-trials) all failed on the physical Surface Duo 2 before live lighting. No replacement has been selected.

| Nocturne 720p on Duo 2, incremental ms over off | Moving mean | Paired P95 | Idle | Moving budget left |
|---|---:|---:|---:|---:|
| 6e, mapped zero with requests | 3.534 | 4.500 | 3.654 | −0.534 |
| 6q, mapped zero without request rendering | 2.762 | 3.766 | 2.840 | +0.238 |

The mobile moving budget is 3 ms above off. The [short diagnostic](p1/surface-cache.md#cache6q) leaves only 0.238 ms for both demand and lighting. Idle alone is over nine times the 0.3 ms allowance. Startup already requires at least 32,117,980 bytes. These are isolated builds. [Implementation status](IMPLEMENTATION_STATUS.md) separates them from the checkout and the [live second1 control](p1/secondary.md) ([video](p1/secondary.mp4)). No production tier qualifies.

## Standing instruction after every context reset

**On resumption, deliver live first bounce in the production game.** Read the [protocol](RESEARCH_PROTOCOL.md) and its six required records. Codex owns implementation. Record the changed mechanism, whole-frame cost and peak memory estimate, controls, commands and rejection criteria here. Test one integrated candidate against an independent challenge. Limit each speculative approach to one engineering day or two matched rounds, whichever comes first. On failure [recover immediately](RESEARCH_PROTOCOL.md#recover-from-a-failed-check). Return to play as soon as a blocked dependency clears.

1. Show colored bounce from a hidden reflector. Turn away, move the lamp and return without resetting the world. Verify blackout and restoration on the first changed frame. Seal the partition for zero transfer and reopen it for positive light on the same receiver.
2. Connect current donor lighting, guarded first hits and GPU publication through one renderer with ordinary stock and Material Studio PBR, shadows, post and native presentation. Preserve coverage, instances, texture and highlights. No baked answers, per-pose tables, scene-specific shaders or synchronous readback in play.
3. Compare the original, matched off, mapped zero, frozen and live game in continuous motion, cuts and idle. Use Gallery, the smooth textured pair and all 14 Nocturne placements on RTX 4080 SUPER and Duo 2. Follow [Play](../../../tools/gi-production/PLAY.md), [benchmarks](BENCHMARKS.md) and [acceptance](ACCEPTANCE.md). Charge displaced work. Keep authoring, held-out, lifetime, visual, reference and sustained checks open until independently verified.

Proceed automatically after each independently verified runnable exit through P6. Experiments 1–31 are historical and Experiment 32 is superseded. Scope, milestone or target changes, glossy scoring and authoring exceptions require Brent's approval.

## Machine and device

- Use only `org.kaiju.afterlight.research` with `$env:AFTERLIGHT_SIDE_BY_SIDE='1'`. Brent cleared the earlier Play Protect review. Recheck focus, installed hash and any new review before installs or launches. Never bypass a prompt. The original app is untouched. Last installed was [6q](p1/surface-cache.md#cache6q). The [R8 control](p1/surface-cache.md#cache6q) has not been restored. Exclude the interrupted earlier timing block. Avoid the prior 32-direction live Nocturne phone workload while device loss remains unresolved. One timing job per device.
- Keep Go at `R:\Temp\gocache`. Use `go clean -cache` only when full. Bistro stays local on Windows, outside Git. Use the editable streamed district on Duo 2. Keep Unreal 5.9 on Windows due to the stock Adreno 660 profile restriction. No Unreal Android install or override. Compare Unity and Kaiju on Duo 2.

See the [qualification ledger](p1/qualification.md), [debt](ENGINEERING_DEBT.md), [budget](BUDGET.md) and [earlier trials and commands](P1_TRIAL_HISTORY.md).
