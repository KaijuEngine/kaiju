# Surface Cache GI engineering protocol

Use the [approved roadmap](ROADMAP.md) and [acceptance checks](ACCEPTANCE.md).
Keep game behavior in the benchmark project and rendering capabilities in
the engine. Follow the [repository authoring requirements](../../../AGENTS.md#mandatory-authoring-requirements).

## Run a milestone

1. Record the intended visible change, scene, control build and test before
   starting. Keep a runnable version that reproduces the starting point.
2. Change one mechanism at a time. Replay the same motion and scene changes
   with GI enabled and fully disabled. Record timings even when performance
   is outside the goal. During milestones 1–5, focus on correctness and
   compatibility. Begin dedicated tuning in milestone 6.
3. Save a runnable build, evidence, commands and known gaps. Have an
   independent subagent repeat the check and challenge the conclusion.
   Record what was verified and what remains unverified.
4. Update [CURRENT](CURRENT.md) following the [handoff procedure](CONTINUATION.md).
   Advance within the authorized scope only when the milestone's required
   behavior has been independently verified.

## Recover from a failed check

**Stop all GI work and consult the owner at the first of these limits.**

- Three distinct attempts on the same unresolved problem.
- One hour without progress on that problem.

Log the problem, start time, last progress, each hypothesis, expected
outcome, test, result and evidence. Each attempt must test a different
hypothesis. Progress means narrowing the cause with evidence or showing
a repeatable improvement. Merely changing parameters, restarting a session
or delegating the problem does not count. A narrower cause can restart
the time interval. It does not reset the attempt count for that problem.

Before either limit, use the evidence to choose the next distinct test.
At either limit, retain the last working build and keep the check open.
Report the blocker, evidence, failed approaches, alternatives and recommended
next step. **Wait for the owner's reply.** Do not try another approach,
advance to unrelated work, change targets or declare success while paused.

## Historical reference

The archive at `db5510ed2` remains available for reproduction.
