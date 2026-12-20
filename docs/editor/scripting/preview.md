---
title: Preview and Review Changes | Kaiju Engine Editor
description: Compare proposed Stage edits in Scripting, inspect their source and accept or discard a variation.
---

# Preview and review changes

**Preview** runs your Lua against a copy of the current stage. The editor
keeps the proposed edits as a *variation* and shows a text summary in
**Output**. You can compare several variations while the live stage stays
unchanged.

In this example, **Variation 2 / 2** shows which proposal is selected.
**Added 1** tells you it would create one cube.

![Scripting with Lua above Output and the API reference on the right. Output lists the added cube's ID and the source that created it.](../../img/scripting-workspace.png)

## Compare two layouts

In [Scripting](index.md), replace the contents of **Lua** with this script.

```lua
local stage = kaiju.stage.current()
local count = 3
for i = 1, count do
    stage:create("cube", {
        name = "Post " .. i,
        position = vec3((i - 1) * 2, 1, 0),
        scale = vec3(0.5, 2, 0.5)
    })
end
```

1. Choose **Preview**. Look for **Added 3**, **Modified 0** and **Removed 0**.
2. Change `count` to `5` and choose **Preview** again. Both variations start
   from the original stage, so the second should show **Added 5**.
3. Use **Prev** and **Next** beside **Output** to compare the proposals.
   The code in the Lua pane stays as you left it.

## Read the review

Choose **Review** to refresh the list, including proposals from clients
attached to this editor. Check the variation name, stage name and resulting
entity count. The summary lists up to 40 IDs per change type and reports
how many more there are.

Scroll down to **Source** to check the script that made the proposal.
The workspace adds a `kaiju.history.preview(...)` line with a unique draft
name. Leave that line out of scripts you run with **Preview**. Keep save
commands, editor actions and undo operations in separate runs.

## Keep one layout

1. Select the variation with **Added 3** and choose **Accept**. Kaiju merges
   the stored changes as one undo step. It does not run the source again.
2. Choose **Review** again, select the five-post proposal and choose
   **Discard**. Discarding removes only that proposal.
3. Switch to **Stage** and look for `Post 1` through `Post 3` in the
   hierarchy. Save the stage to keep them, or undo the edit to remove them.

**Accept** takes the entire selected variation. For a subset of entities,
see [Compare variations](../../engine/automation.md#compare-variations).

## Resolve a review problem

| What happened | What to do |
| --- | --- |
| The variation changed or disappeared | Choose **Review** and check the latest source and changes before deciding again. |
| An edit conflicts with the current stage or a dependency is missing | Inspect the affected objects in Stage. Discard the outdated proposal and preview your revised script against the current stage. Unrelated edits can merge. |
| The session has eight variations | Review and discard an unused variation to make room. |
| **No variations** appears after a restart | Variations live in memory. Restarting the automation session, including changing MCP connection settings, clears them. Preview the script again. |
