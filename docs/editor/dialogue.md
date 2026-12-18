# Dialogue

Enable **Dialogue** in **Settings → Plugins** for the current project. The **Visual Novel** workspace preset includes the Dialogue tab when the plugin is enabled. Turning the plugin off leaves the scripts on disk. Save or revert any open draft before disabling it.

## Write a branch

Choose **New** to start a graph at `src/gameplay/dialogue/Main.dialogue`, or enter another file in that folder and choose **Open**. The path field selects the destination for New and the source for Open. Save always updates the open document shown above the graph.

1. Enter the opening line in the center. **Apply** records the current fields as one undo step. Moving to another node or saving also applies those fields.
2. Enter an optional ID above the node list and choose **+ Next line**. This creates a line and connects it to the current node. Use **+ Line** on the left for a separate destination. **Start** goes to the entry point. **Set start** moves it.
3. Return to the opening line and choose **+ Choice** twice. Enter each response and the destination ID under **Go to**. The **Previous** and **Next** buttons above the response select which choice to edit. A blank destination ends the dialogue.
4. Enter `hasKey` under **Show if** to offer a choice when that flag is true, or `!hasKey` when it is false. If no choices are available, the line follows its **Next** link.
5. To branch without speaking, create a **+ Condition** node. Enter a flag and set **Then** and **Else** to the two destination IDs. Conditions on spoken lines skip to **Else** when false.

The central graph focuses on one node. Follow an incoming link to see its source or a branch to see its destination. **Back** retraces navigation. Comments and groups organize nodes without changing playback. Search includes the line text. Copy and paste duplicate the selected node with a new ID. External links are cleared. To delete a node, first remove incoming links and make sure another node is the start.

## Attach presentation cues

- In **Cast**, add a character ID, set the display name, pick a portrait, then choose **Set speaker**. On a line, leave the portrait blank to inherit the character's portrait. Use **Image** for a texture or **Sprite** for a sprite document. Append `#regionID` to a sprite content ID to select a specific region.
- Use **Sound** or **Music** to pick a voice asset. **Play voice** auditions the current line during preview. Leaving the preview or changing lines stops that audition.
- The **Sequence** field stores the ID of an entity with a Sequence component on the active Stage. Use **Next** beside the field to cycle available entities. The preview displays this cue. The project decides when to run it.

## Translate and preview

In **Language**, enter a language tag such as `es` and choose **Edit table**. Select a key in the current node's list, edit its translation, then choose **Set text**. Asterisks mark missing translations. **Clear** removes the selected text. The default key is the node ID for a line, `nodeID/choiceID` for a response and `@characterID` for a name. A custom text key can intentionally share a translation across lines.

Choose **Preview**, enter a language and comma-separated true flags, then **Restart**. For example, with `es-MX` selected the interpreter tries `es-MX`, then `es`, then the default language and finally the authored text. Follow the choices. The preview path on the right shows the latest 64 visible lines. Choose a visited line to edit it. Preview flags are temporary. Project components own controls, relationships, inventory, progression and save data.

## Review and exchange scripts

**Validate** checks links, speakers, portraits, audio and Stage sequences. Choose a diagnostic with a node ID to locate the problem. Errors block saving. Unreachable nodes and missing translations produce warnings. A conflicting on-disk edit prevents an overwrite. **Revert** reloads the saved document or discards an unsaved new one.

**Script** opens an exchange panel. Export writes a UTF-8, tab-separated script under `Dialogue/`, by default `Dialogue/Main.txt`. Export replaces the file at that path. Each record occupies one line. Backslashes, tabs and line breaks in text are escaped. Keep record names, IDs and tab separators when editing. **Import as edit** loads the exchanged script into the open document as an undoable change. Validate and review the result before saving.
