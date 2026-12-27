# Kaiju Surface Cache GI handoff

**Blocked at Milestone 6 · 2026-12-27 00:10 UTC.** Three renderer
interventions failed motion verification. All players and reviews exited.
Wait for owner direction before resuming. Planning edits do not release
the stop. Milestones 1–5 independently verified. Milestone 7 has not begun.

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
- **History** includes 27 renderer interventions and 11 earlier desktop
  attempts. [#25–27](DUO_RENDERER.md#owner-redirect-2026-12-26-2333-utc-m6-renderer-architecture)
  failed repeated captures with unchanged shaders. #26 saved 2.9 ms in
  visibility but changed 89 pixels. Last progress and independent review
  at 00:10 UTC. No candidate promoted. [Full decision](DUO_RENDERER.md#final-27-verification-and-mandatory-consultation-0010-utc).
- **Next decision** is whether to trace synchronization, resource lifetime
  and visibility against stored attachments on #19 and #26. Alternative
  is to keep the artifact investigation parked and measure attachment
  traffic and composition on #19. Apply the [global stop rule](RESEARCH_PROTOCOL.md#recover-from-a-failed-check)
  across agents. No session reset grants another attempt.
- **Open checks** include saved-project validation. The pre-check passed
  140/140 editable materials, 1,174 entities and 24 components. Final
  validation timed out after the dedicated validator became unavailable.
  No content edits. Restore validation before further game work.
- **Operations** retain `R:\Temp\gocache` as the Go build cache. Run
  `go clean -cache` when full. Ignore obsolete overrides in older scripts.
  Duo 2 last restored to renderer3, idle. Preserve access and all device
  guards. [Mobile findings](MOBILE_STALL_REVIEW.md) are separate from
  Radeon results. Keep [patch accounting](PATCH_ACCOUNTING.md) for GI tuning.
