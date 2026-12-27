# Kaiju Surface Cache GI handoff

**Stopped at Milestone 6 · 2026-12-27 00:51 UTC.** Three hypotheses since
owner release at #27. [Consultation required](DUO_RENDERER.md#mandatory-consultation-after-30-2026-12-27-0051-utc).
All players and agents exited. Wait for owner direction. Local checkpoint
42498a923. Milestones 1–5 independently verified. Milestone 7 has not begun.

## Standing instruction after every context reset

Read [AGENTS.md](../../../AGENTS.md), [mission](MISSION.md),
[roadmap](ROADMAP.md), [acceptance](ACCEPTANCE.md), [protocol](RESEARCH_PROTOCOL.md)
and [handoff procedure](CONTINUATION.md). Use the [renderer plan](RENDERER_PLAN.md)
for the current M6 priority. Keep the working tree and unrelated changes.
The [complete earlier handoff](CURRENT_ARCHIVE_2026-12-27.md) is historical
evidence only. Its old prompts, approvals and time windows have expired.

## Active integration

- **Immediate goal** is 60 FPS on integrated Radeon, native 1920×1080
  Shared Bistro red route, GI fully disabled, all scene and quality settings
  intact. Keep shader tuning parked. Prioritize renderer architecture and
  CPU/GPU synchronization before GI tuning. The RTX and Duo goals remain open.
- **Control** is #19 DepthSun, 25.605 FPS across Sun11/12. Preserve
  `D:\KaijuSCGI-Scratch-261226-1615\accounting\build\DepthSun.exe` and
  adjacent `game.dat`. Keep [motion, timing and replay evidence](RENDERER_PLAN.md#reproduce-the-control).
  GI off runs no GI work. Paired Low uses software tinybvh on the GPU.
- **History** through [#27](DUO_RENDERER.md#final-27-verification-and-mandatory-consultation-0010-utc)
  includes 11 earlier desktop attempts. #26 saved 2.9 ms in visibility
  but changed 89 pixels. Still rejected. No candidate promoted.
- **Evidence** [#28–30](DUO_RENDERER.md#reproduce-the-post-27-diagnostics)
  at D:\KaijuSCGI-Evidence-261227-0028. Unchanged #19 varies. #28 found
  depth without opaque coverage. Of 834 paired holes 832 were nearer
  than the clean surface. Traced draw and visibility identities matched.
  #29 explicit depth ordering failed twice. Independent review complete
  through #29. Last narrowing at 00:44 UTC.
- **#30 expanded prepass geometry** failed at 4 and 379, four pixels
  turned black. 30 renderer entries plus 11 earlier desktop attempts.
  Recommend separate prepass depth and primitive attribution. Alternative
  is a single-pass control. No work until the owner responds.
- **Validation restored** from a fresh editor build. Saved Shared passed
  140/140 editable materials, 1,174 entities and 24 components. No game edits.
- **Operations** retain `R:\Temp\gocache` as the Go build cache. Run
  `go clean -cache` when full. Ignore obsolete overrides in older scripts.
  Duo 2 last restored to renderer3, idle. Preserve access and all device
  guards. [Mobile findings](MOBILE_STALL_REVIEW.md) are separate from
  Radeon results. Keep [patch accounting](PATCH_ACCOUNTING.md) for GI tuning.
