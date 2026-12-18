# Present a UI screen from a sequence

Use [UI Studio](ui.md) for the screen and **Animation** to time its appearance alongside world movement, audio and camera tracks. A screen can present a conversation, an objective, a tutorial or any other localized text. Story choices and progression stay in the game project.

## Author a screen

Save a document such as `Content/Line.kui`. The sequence addresses the **HTML id** of a rendered element. UI Studio uses **key** to identify an authored node during edits. Give each animated element a unique id, including elements expanded from components or lists.

```html
<kui version="1">
  <prop name="message" type="string" default="The ferry is here."/>
  <style>
    body { margin:0; color:white; }
    .panel {
      position:absolute; left:5%; bottom:5%; width:90%;
      padding:16px; box-sizing:border-box; background-color:#132945;
    }
    .speaker { color:#78ebca; font-weight:bold; }
    @media (max-width:480px) { .panel { padding:8px; } }
  </style>
  <body key="root">
    <div key="panel" id="dialogue" class="panel">
      <div key="line" id="line">
        <span key="name" class="speaker">Echo</span>
        <span key="message">{message}</span>
      </div>
    </div>
  </body>
</kui>
```

1. In Stage, add a **UI Document** component to an entity. Choose the saved KUI asset in **Document**. Use **Data** for optional JSON properties such as `{"message":"Le ferry est arrivé."}`. An empty field uses the document defaults.
2. Check **Start Hidden** to wait for the first sequence sample or an explicit `Show()`. This is useful when the sequence does not autoplay. Deactivating the entity suspends its screen and input.
3. In Animation, target that entity. Select `ui.dialogue.opacity` and add a key at 0 seconds with value 0 and another at 0.25 seconds with value 1. Then key `ui.line.reveal` from 0 at 0.25 seconds to 1 at 2 seconds.
4. Scrub the sequence. The preview uses a separate screen inside the Animation viewport, with project callbacks disabled. Stop or leave the workspace to remove it. Use Play for final window dimensions, focus, actions and sound.

The property list follows the expanded document and its current data. If a conditional node is absent, give it data that makes it visible or target a persistent parent. Validation checks the document, property values and track targets.

## Choose a property

| Track suffix | Behavior for a value from 0 to 1 |
| --- | --- |
| `.reveal` | Exposes the text in reading order across styled descendants. The full line determines wrapping and alignment. |
| `.opacity` | Fades a group, multiplying the current CSS opacity. Use opposing curves on two panels for a crossfade. |
| `.portrait` | Selects a direct child frame. All frames receive equal portions of the interval. The value 1 selects the last frame. |

For a portrait, make a container with an id such as `face` and stack two or more images or layered panels at the same position. Set the container to `position:relative` with a defined size. Give its child frames `position:absolute; inset:0; width:100%; height:100%`. With three frames, key `ui.face.portrait` at 0, 0.5 and 1 to display the first, middle and last. Use step interpolation to hold a pose until its key changes. Keep interactive controls outside the frame stack. Frame selection and opacity affect paint and preserve layout, including the controls' focus order.

Text reveal advances by extended grapheme clusters of the shaped text. Combining marks, flags and joined emoji stay together, even across styled text runs. A ligature already drawn as a single glyph appears as a unit. Font coverage still determines which characters can be displayed. Pass translated text as a KUI property so markup, colors and timing remain separate. The same reveal duration works for lines of different lengths.

## Connect project input

**Tab** and **Shift+Tab** move focus, **Enter** activates a button and **Escape** closes a modal. Define gamepad bindings under **Settings → Input actions**, then put their action names in **Next Action**, **Previous Action**, **Confirm Action** and **Cancel Action**. Leave unused names blank. Verify the focus order in Play at the narrowest supported viewport.

Project components can obtain the loaded screen with `engine_entity_data_ui.Current(entity)`. Subscribe to its `OnAction` event to handle declared KUI actions. Call `screen.Complete("line")` to reveal the whole line immediately. The override lasts through subsequent forward samples and releases on a backward seek. `screen.Hide()` suspends the screen until `Show()` or another presentation sample.

For an existing project-owned UI manager, pass the document returned by `kui.Load` to `kui.NewPresentation` and bind it with `engine_entity_data_sequence.BindPresentation(entity, presentation)`. Call the returned cancellation function before destroying the document. This removes the binding and releases its visual overrides. For individual native labels, `ui.NewTextReveal(labels...)` exposes `Len`, `Show(count)` and `Complete`.

## Verify the workflow

The `ui-presentation` integration test uses `src/integration_testing/html/presentation.kui`. It checks the visible glyphs before, during and after reveal, swaps portrait frames, fades a group and exercises keyboard and gamepad focus. It also resizes the window from landscape to portrait and checks the rendered compact layout. The Scene2D sequence fixture in `src/integration_testing/testdata/scene2d/` shows the Stage and UI Studio automation commands.
