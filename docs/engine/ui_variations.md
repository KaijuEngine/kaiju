# UI Studio proposals and protections

Start with [UI automation](automation_ui.md). Use a persistent MCP session for the examples below. Each block is a separate `execute` script in that session. Check `ui.variations` in the session capabilities. Live review also needs `ui.live`.

## Protect the design

In UI Studio, save the screen and open **Review**. Protect the selected layer, or enter a local CSS selector. Supply an optional CSS property to narrow the protection.

| Target | What stays fixed |
| --- | --- |
| Layer key | Its parent, exact subtree source, and directly attached class declarations, including their pseudo states |
| Layer key with a property | That authored inline property and the corresponding declarations on directly attached classes |
| Selector | Declarations of that exact selector in the screen, including its occurrences inside conditional rules |
| Selector with a property | That declaration on the matching rules. For a token, use the selector `:root` and a name such as `--accent` |

Protect individual property names, including any relevant shorthands. Use scenario checks to enforce the rendered appearance. For example, changing an ancestor's inherited font, adding a more specific selector or editing a linked stylesheet can change the result without changing a protected declaration.

Protections belong to the screen's scenario suite. The artist can release them in Review. Automation checks the final authored document, including replacements, undo and redo. A changed suite invalidates a pending proposal. Reopen the saved screen or refresh `ui.current()` before editing it again.

## Make a private proposal

Open the arrival card from [UI Studio](../editor/ui.md) and keep it active. This script takes a private copy of the current source, validates the modified screen with the artist's sample data, and publishes a named proposal only if the script succeeds.

```lua
local u = kaiju.ui
local d = u.current()
local next = u.patch{revision=d.revision, edits={
    {op="rule", key="panel", name="border-radius", value="20px"},
    {op="rule", key="panel", name="padding", value="28px"}
}}
return u.variation{name="Soft corners", revision=next.revision}
```

For headless work, start with `u.open{path="Content/UI/Arrival.kui"}`. Pass `data` to `u.variation` if the document needs sample properties. The proposal base is the original source at open, create or current, or the last successful private save. A resumed private preview keeps that same base.

Up to eight uniquely named proposals stay in one session. They leave the active private preview, editor source and project files untouched. Use `ui.variations()` to list them. Closing the session drops these copies.

## Review a version

```lua
return kaiju.ui.compare{name="Soft corners", source=true}
```

The result includes the base revision, candidate revision, opaque proposal version, suite revision and ordered `changes`. Read `before` and `after` for the exact source pair when `source=true`. The change list summarizes authored elements, child order, leaf text, attributes, styles, props and actions. Use `against="Another name"` to review two proposals from the same base.

Use MCP capture with `{"target":"ui","variation":"Soft corners","width":960,"height":540}` or add `scenario` instead of sizing the view yourself. Run `ui.check{variation="Soft corners",revision=...}` to exercise pinned scenarios. Check the measured results before accepting. An authored diff alone cannot establish visual correctness.

## Share or accept

Pass the reviewed `version` in MCP `params` for subsequent scripts. The version identifies one immutable proposal even if someone later reuses the same name.

```lua
local p = kaiju.params()
return kaiju.ui.share{name="Soft corners",version=p.version}
```

Sharing sends a copy to the active editor's Review panel. It requires a proposal based on `ui.current()` with the same sample data. The artist can preview the changes, accept them in one undo step or dismiss the proposal. A shared copy remains independent of the session's private copy.

To accept directly into a private draft, start a fresh script. Choose `ui.preview` to keep a private result, `ui.apply` for authorized live edits, or `ui.save` for a disk-based proposal with save permission.

```lua
local u = kaiju.ui
local d = u.accept{name="Soft corners",version=kaiju.params().version}
return u.preview{revision=d.revision}
```

To select individual edits, pass `changes={1,3}` using one-based numbers from the comparison to the original base. Include any generated class attribute required by a new local rule. A subsequent partial accept in the same script may combine disjoint edits from another proposal on the same base. Each selection is rechecked against the actual resulting differences. Structural changes, ambiguous rules or unrepresentable source edits require full acceptance or a new proposal.

Use `ui.discard{name="Soft corners",version=kaiju.params().version}` to free a private slot. Discarding does not undo changes already applied.
