# GI handoff

Start with [CURRENT](CURRENT.md). Check whether implementation is authorized,
whether work is paused and whether the [stop rule](RESEARCH_PROTOCOL.md#recover-from-a-failed-check)
has been reached. A new session, a new agent or a context reset does not
reset the attempt count or release a pause.

Read the [roadmap](ROADMAP.md) and [acceptance checks](ACCEPTANCE.md).
After authorization, work in milestone order. Preserve the last verified build
and identify the next unverified behavior. Never resume from a historical
prompt in an experiment log.

## Record at handoff

Keep [CURRENT](CURRENT.md) short enough to read in one pass. Replace
its live summary as work progresses. Keep the two existing heading
anchors for incoming links. Append detailed evidence to the relevant
investigation log before replacing a summary. Preserve previous records,
including the [handoff archive](CURRENT_ARCHIVE_2026-12-27.md).

Use this format for the live summary.

1. **Status and authority.** Give the milestone, UTC time, owner direction,
   any pause, and the next decision or authorized check.
2. **Control.** Name the runnable build, scene, devices, actual ray path,
   preset and resolution. Link repeatable commands and matched captures.
3. **Evidence.** Give the measured change and limitations. Link timings,
   memory, authoring checks and independent review. Separate phones and
   desktops. Record any running sessions and who owns them.
4. **Attempts.** Carry forward cumulative counts and attempts on the open
   problem, failed hypotheses, last concrete progress and UTC time.
   Keep the full ledger linked. State the next stop condition.
5. **Open checks.** List pending verification, safeguards and any recovery
   steps. When blocked, explain the alternatives and wait for direction.

At a thread change, check the outgoing thread has released the hardware
and working files before launching work. Resolve a discrepancy between
the live summary and the latest evidence before proceeding. Keep retired
research separate from the seven-milestone program.
