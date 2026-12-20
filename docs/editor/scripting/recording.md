---
title: Record Stage Actions | Kaiju Engine Editor
description: Capture Stage spawns as Lua, check the generated script and save it as an editor extension.
---

# Record Stage actions

Use **Record** to turn objects you place in Stage into a Lua script. For
example, you can arrange a pair of gate posts by eye and reuse that layout
on another stage.

## Record a pair of posts

1. Open [Scripting](index.md) and choose **Record**. The button changes to
   **Stop**. If a tool form is open, choose **Close** first.
2. Switch to [Stage](../stage.md). Tap **Space** outside a text field and
   choose **Spawn Cube** from the command palette.
3. Name the cube `Left post`, set its position to `(-2, 1, 0)` and scale it
   to `(0.5, 2, 0.5)`.
4. Use **Spawn Cube** again for `Right post`. Give it the same scale and
   set its position to `(2, 1, 0)`.
5. Keep the same stage open. Return to **Scripting** and choose **Stop**.
   Look for **Recording ready** and two `stage:create` calls in **Lua**.

**The original posts are already in Stage.** Choosing **Run** now creates
another pair at the same positions. To check the script without adding
duplicates, choose [Preview](preview.md), verify **Added 2**, then choose
**Discard**. The original posts remain.

## What the recorder keeps

The recorder listens for successful **Spawn** actions that create a single
entity. It supports cubes, spheres, planes, cones, cylinders, arrows,
capsules, empty entities, lights and cameras.

When you stop, Kaiju reads each surviving object's final name, world
position, rotation and scale. It includes the material ID if the object
uses a non-default material. You can adjust a post several times during
recording and still get one creation call for that post.

Parent links, component settings and changes to pre-existing objects stay
out of the script. For example, a recorded light gets its transform but
you need to add any custom light settings yourself. The recorder also
ignores Lua and MCP actions, saves, builds and launches.

If you see **No spawns recorded**, check that you used a supported Spawn
command, kept at least one new object and stopped on the original stage.

## Save the recording as a command

1. Review or edit the generated Lua while the recording is still in the
   Lua pane. **Save as Extension** is available for a recording. If you
   browsed back in script history, use **Next** to return to the draft.
2. Choose **Save as Extension**, enter a unique name such as `Gate Posts`
   and choose **Save**. Output shows the installed path.
3. Tap **Space** outside a text field and choose **Lua / Gate Posts**.
   [Preview the tool](tools.md) on the destination stage before accepting.

The editor installs the extension in your global plugins folder, so it is
available across projects. Referenced materials must also exist in the
destination project. Open **Settings → Plugins → Global folder** to edit
the tool. To distribute it with a project, see
[Share a project extension](../plugins.md#share-a-project-extension).
