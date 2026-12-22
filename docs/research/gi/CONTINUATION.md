# Continuation

A fresh conversation may begin with this prompt.

> Continue the Kaiju GI research program. Follow AGENTS.md and docs/research/gi/RESEARCH_PROTOCOL.md. Read the full research record and inspect the working tree. Commit completed previous milestone changes after review, preserving unrelated work. Resume unfinished work or execute the next outstanding major milestone. Use subagents to pursue competing architectures and independent verification. Run desktop and Android measurements autonomously. You may replace research implementations, use SIMD or GPU execution and discard failed candidates. Maintain durable checkpoints. Continue to qualification or compelling evidence for an architectural change. Report the decision, measurements, limitations and next major milestone.

For an interruption use this shorter prompt.

> Resume the current GI milestone from docs/research/gi/CURRENT.md. Follow the research protocol, use subagents and complete outstanding investigation and qualification.

## Startup and recovery

Check git status, latest commits, outstanding diffs, running jobs, device availability and actual artifacts against CURRENT. Read all protocol references and relevant reports. Check whether the last decision passed, failed or was interrupted. Recreate missing controls from commands. Do not assume a clean working tree, a live subagent, an attached phone or a completed run. If a direction failed, take the documented discriminating test before advancing dependent work.

## Checkpoint and handoff

Record milestone and question, accepted constraints, hypotheses, code and owners, build identifiers, results including failures, commands and data paths, pending jobs, blockers and exact next action. At completion update decisions, rejected ideas, architecture, report and CURRENT. Preserve archived controls and identify anything outside scope. Leave an explicit promotion or hold decision and proposed next assignment.
