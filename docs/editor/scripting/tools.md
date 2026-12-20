---
title: Use and Create Lua Tools | Kaiju Engine Editor
description: Open a Lua tool from the command palette, adjust its parameters and register a reusable command in Scripting.
---

# Use and create tools

A Lua tool lets you run a script with different values each time. The
editor builds a form from the parameters the tool declares. Try a
[saved recording](recording.md), an [installed extension](../plugins.md)
or the example below.

## Open a tool

Enable [Scripting](index.md) and finish any active recording or script.
Tap **Space** outside a text field and search for the tool by name.
Choose the entry prefixed with **Lua /** to open the form with the tool's
defaults. Selecting the command leaves the stage unchanged.

![Generate Blocks form with count, enabled, label, material and spacing fields. Edit Lua and Close appear above the fields.](../../img/scripting-tool.png)

| Field type | What to enter |
| --- | --- |
| `int` | A whole number within the displayed limits |
| `float` | A number such as `1.5` within any displayed limits |
| `bool` | Check the box for true or clear it for false |
| `string` | Plain text without Lua quotation marks |
| `material` | A material asset ID from the project |

Choose [Preview](preview.md) to review Stage edits or **Run** to apply
them directly. Tools with no parameters offer the same choices. If you
see **Check parameters**, read the field name in Output and correct the
value. If a tool changes while open, check the refreshed defaults before
trying again.

## Create a tool for this session

Choose **Close** if a form is open. Paste this definition into **Lua**
and choose **Run** once to register **Generate Blocks**. Keep the
definition in a script of its own. The editor calls `execute` only when
you use the tool.

```lua
return kaiju.editor.tool{
    name = "Generate Blocks",
    parameters = {
        count = {type = "int", default = 2, min = 1, max = 4},
        enabled = {type = "bool", default = true},
        label = {type = "string", default = "Stone"},
        material = {type = "material"},
        spacing = {type = "float", default = 1.5}
    },
    execute = function(p)
        if not p.enabled then return 0 end
        local stage = kaiju.stage.current()
        for i = 1, p.count do
            local block = {
                name = p.label .. " " .. i,
                position = vec3((i - 1) * p.spacing, 0.5, 0)
            }
            if p.material ~= "" then block.material = p.material end
            stage:create("cube", block)
        end
        return p.count
    end
}
```

Open **Lua / Generate Blocks** from the palette. Set `count` to `3`,
leave `material` empty for the default material and choose **Preview**.
Check for **Added 3**. Choose **Accept** to place three blocks named
`Stone 1` through `Stone 3`, or **Discard** to leave the stage alone.

## Reuse the settings

- **Close** returns to the Lua draft you had before opening the form.
- **Copy** beside Lua copies a call with the current field values.
- **Edit Lua** puts that call in the Lua pane. Use **Previous** to recover
  the earlier script. Editing the call changes the arguments for this run
  and leaves the tool definition intact.

For example, after registering the tool, try this call with **Preview**
to double the default spacing. Omitted fields use their defaults.

```lua
return kaiju.editor.run_tool("Generate Blocks", {count = 3, spacing = 3})
```

Search **API reference** for `tools.` to find calls for available tools.
Use the full name shown there for an installed extension. A session tool
lives in memory. To keep it across restarts, put its definition in a
[Lua extension](../plugins.md#write-your-own). Registered tools can query
the editor and make reversible Stage edits. They cannot save the stage,
launch programs or dispatch editor commands.
