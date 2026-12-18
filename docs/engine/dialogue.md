# Dialogue

Enable **Dialogue** in **Settings → Plugins** for the current project. The setting lives in `database/dialogue.json`. Disabling it removes the workspace and blocks dialogue automation. Saved files and project code remain in place.

## Write and test a branch

1. Open **Dialogue** and use **New** or **Open**. The default file is `src/gameplay/dialogue/Main.dialogue`.
2. Select a line, enter the text and choose **Apply**. Use **Cast** to define a character, assign a portrait and set the speaker. A portrait on a line overrides the character's portrait.
3. Use **+ Choice** for a response. Set **Show if** to a project flag such as `ticket`, or leave it empty for an unconditional response. Set **Go to** to the destination. Use **+ Condition** for a silent branch and **Set start** to choose where playback begins.
4. Follow **Branches** and **Incoming** to review links. **Back** returns to the preceding selection. Search includes translations, choices, comments and groups.
5. In **Language**, enter a locale, select a text key, edit its translation and use **Set text**. In **Preview**, set the language and the comma-separated list of true flags. Use **Restart** after changes. Check the visited lines, portrait, voice and sequence cues. **Play voice** auditions the sound.
6. Use **Validate**, select a diagnostic to jump to its node, then **Save**. A stale file revision prevents overwriting another editor's changes. Reopen the saved document before applying edits to the new revision.

A portrait accepts a Texture or Sprite Content ID. Append `#regionID` to a Sprite ID to choose a region. A voice accepts a Sound or Music ID. A sequence is the stable ID of a Stage entity with a sequence. The workspace checks references against Content and the active Stage. Project validation also checks saved documents against saved Stages.

**Packaging** — The dialogue file is project source. Embed it in project code as shown below. A reference in a dialogue alone does not add a texture, sprite or audio asset to a Content archive. Bind those assets on the packaged Stage as well.

## Example document

This version 1 file offers a second choice when `ticket` is true. A French Canadian preview uses the French translations.

```json
{
  "version": 1,
  "start": "gate",
  "locale": "en",
  "characters": [{"id": "porter", "name": "Porter"}],
  "nodes": [
    {
      "id": "gate",
      "character": "porter",
      "text": "Ready?",
      "choices": [
        {"id": "wait", "text": "Wait"},
        {"id": "board", "text": "Board", "condition": "ticket", "next": "aboard"}
      ]
    },
    {"id": "aboard", "text": "Welcome aboard!"}
  ],
  "locales": {
    "fr": {
      "@porter": "Agent",
      "gate": "Prêt ?",
      "gate/wait": "Attendre",
      "gate/board": "Monter",
      "aboard": "Bienvenue à bord !"
    }
  }
}
```

Node IDs are unique within a document. Choice IDs are unique within their line. Use nonempty, trimmed IDs without control characters, `/`, `@` or `!`. Changing wording leaves links intact.

| Field | Evaluation |
| --- | --- |
| `condition` | A flag name or its negation, such as `!ticket`. Absent flags are false. Empty conditions always pass. |
| `next`, `else` | A silent condition follows `next` on success or `else` on failure. A failed condition on a visible line skips to `else`. |
| `choices` | Only responses whose conditions pass are shown. When none are available, Continue follows the line's `next`. An empty destination ends the conversation. |
| `key` | Overrides the default localization key of a line (`nodeID`) or response (`nodeID/choiceID`). A character's name uses `@characterID`. |
| `locale`, `locales` | Look up the exact language tag, its parents, the document's default locale and finally authored text. Empty translation cells count as missing. |

Missing destinations, malformed nodes, duplicate IDs and unresolved references block saving. Warnings include unreachable nodes, fallback links hidden by always-available choices and missing translations. Reachability checks follow possible links without evaluating project rules. A loop through displayed lines is valid. Playback reports an error on an automatic loop before returning a line.

## Exchange scripts

**Script → Export** writes a UTF-8 tab-separated file under `Dialogue/`, for example `Dialogue/Main.txt`. **Import as edit** replaces the draft. Review the changes, undo if needed and save the dialogue separately. This script produces the same branch as the JSON above.

```text
dialogue	1	gate	en
character	porter	Porter
line	gate	Ready?	porter
choice	wait	Wait
choice	board	Board	aboard	ticket
line	aboard	Welcome aboard!
locale	fr
text	@porter	Agent
text	gate	Prêt ?
text	gate/wait	Attendre
text	gate/board	Monter
text	aboard	Bienvenue à bord !
```

Use literal tabs between cells. Keep empty intermediate cells and omit optional trailing cells if desired. Within a cell, encode tab as `\t`, newline as `\n`, carriage return as `\r` and backslash as `\\`. Blank lines and lines starting with `#` are ignored. Store lasting notes in the comment columns.

| Record | Cells after the record name, in order |
| --- | --- |
| `dialogue` | Version, start ID, default locale |
| `character` | ID, name, portrait |
| `line` | ID, text, character, next, condition, else, portrait, voice, sequence, key, X, Y, comment |
| `choice` | ID, text, next, condition, key. Place after its line. |
| `group` | ID, label, comment, one or more node IDs |
| `locale` | Language tag |
| `text` | Key, translation. Place after its locale. |

## Use the same interpreter in Play

In `src/gameplay/story.go`, import `_ "embed"` and `"kaijuengine.com/engine/systems/dialogue"`. Rebuild after changing an embedded file.

```go
//go:embed dialogue/Main.dialogue
var script []byte

func loadStory() (*dialogue.Program, error) {
    doc, err := dialogue.Decode(script)
    if err != nil {
        return nil, err
    }
    return doc.Prepare()
}
```

Prepare once for an immutable, indexed snapshot. Ask for `program.Line("", locale, flags)` to start. Present the returned `Line.Text`, `Name` and `Choices`. For a response call `program.Advance(line.ID, choice.ID, locale, flags)`. Pass an empty choice ID for Continue. Handle errors from both methods. A final visible line can have `End == true`. Present it before ending. An empty ID with `End == true` means there is no further line.

Project components decide how to display portraits, play voice, trigger sequences and handle input. They supply `map[string]bool` flags and own relationships, routes, inventory, progression and saves. The interpreter returns cue IDs and leaves these decisions to the caller.

## Automation

With the plugin enabled, this read-only check exercises the example and tests a script round trip.

```lua
local file = kaiju.dialogue.open{}
local script = kaiju.dialogue.export_script{document=file.document}
local doc = kaiju.dialogue.import_script{script=script}
assert(kaiju.dialogue.validate{document=doc}.valid)
local line = kaiju.dialogue.preview{
    document=doc, node="gate", choice="board",
    locale="fr-CA", flags={ticket=true}
}
assert(line.id == "aboard" and line.text == "Bienvenue à bord !")
```

Omit `node` to start. Omit `choice` to inspect the current line, or set `choice=""` for Continue. To publish an edit, use `kaiju.dialogue.save{path=file.path,revision=file.revision,document=doc}` in a separate save request with save permission. Omit the revision only for a new path. See [Lua automation](automation.md).

## Reusing the graph editor model

`engine/systems/graph` provides typed ports, connection checks, groups, comments, neighbor traversal, reachability, search, selection copy/paste, JSON and snapshot history. A domain adapter supplies node payloads. `dialogue.Document.Graph()` projects links onto `flow` ports named `next`, `else` and `choice/ID`, with a shared `in` port for converging branches. Copy keeps internal links and complete groups. Paste remaps IDs, positions and implicit translation keys. Conflicting character definitions or translations reject the paste as a whole.

Material Studio's graph handles shader functions and compiler pins. VFX has event scheduling and curve controls. Content and camera graphs track package dependencies and render passes. These existing graphs retain their own models and editors. The shared graph package has no dependency on any narrative types.
