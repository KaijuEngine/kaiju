---
title: Scripting Workspace | Kaiju Engine Editor
description: Run Lua in the Kaiju editor, inspect the open stage and find commands in the API reference.
---

# Scripting workspace

Use **Scripting** to inspect the open stage, try a layout or turn a series
of edits into a reusable tool. Lua runs inside the editor and sees unsaved
changes. You can leave the MCP listener off.

## Inspect the open stage

Open a project and let the [Stage workspace](../stage.md) finish loading.
Choose **Scripting** in the workspace bar. If the tab is hidden, enable it
in [Settings → Workspaces](../settings.md#workspaces).

The **Lua** pane starts with this read-only query. Choose **Run**.

```lua
local stage = kaiju.stage.current()
return stage:summary()
```

Check **Output** for the stage name and ID. The `count` includes children,
`roots` counts only top-level entities and `kinds` groups entities by type.
If you expected a different stage, switch back to Stage and open it before
making edits.

## Find a command and read its result

Search **API reference** for `stage.summary` to find the call you just ran.
The search matches operation names and example text, ignoring case and
word order. Try
`stage.create` to see what you can add. Clear the search to browse all
operations available in this editor session.

Replace the query with the following script and choose **Run** again.

```lua
local summary = kaiju.stage.current():summary()
print("Entities", summary.count)
return summary.kinds
```

**Output** shows the printed count followed by the returned table as JSON.
For a Stage edit without a return value, look here for added, modified and
removed entity IDs. Each run starts with fresh Lua variables and clears
the previous output. Use **Copy** beside Output to keep a result or error.

## Choose how to edit

| Goal | Start here |
| --- | --- |
| Check a proposed change before applying it | [Preview and review changes](preview.md) |
| Generate Lua by placing objects in Stage | [Record Stage actions](recording.md) |
| Run a command with editable fields or create your own | [Use and create tools](tools.md) |

**Run** applies successful Stage edits as one undo step. Switch to
**Stage** and save to keep them on disk. Scripts that explicitly save, build or
launch need the corresponding [automation permissions](../settings.md#mcp),
even with the listener off.

## Recover a script or stop a run

Use **Previous** and **Next** beside **Lua** to browse up to 32 history
entries. Go forward past the newest entry to get back to the draft you
left. Browsing leaves the stage alone. Use **Copy** on this toolbar to
keep a copy while you work. When you [close the editor](../stage.md#closing-the-editor),
**Save All and Close** asks where to save an edited draft or recording as a
`.lua` file. To install a recording as a command across projects, choose
[Save as Extension](recording.md#save-the-recording-as-a-command) instead.

Choose **Cancel** to request a stop during execution. If the status reads
**Stopped**, check Output for the error. A Lua error discards pending Stage
edits. If the stage changed during execution, inspect it again before
retrying. Use Undo for an edit that already completed.

For the same API in a terminal or an attached client, see
[Lua automation](../../engine/automation.md). For behavior that runs in
the game, see [Gameplay components](../../engine/gameplay_components.md).
