# Preview a running game in Stage

In Stage, open the viewport mode menu (normally **Shaded**, or press **Shift+V**). Choose **Live game and HUD → Run with live preview** to save, build and run the current stage in debug mode. The editor starts the local game driver using a separate credential for the launch. The Stage inset shows the rendered game window, including code-created cameras, HUD and post-processing. Play in the game window. The inset accepts no gameplay input.

Choose **Attach to running game** to use the most recent successful instrumented launch in this editor session. A regular debug or release launch has no game driver. [Saved playtests](automation_mcp.md#run-a-saved-playtest) own a private game process and close it automatically, so they are excluded from live preview and audio monitoring. If the game has exited, start another instrumented run. Closing the preview or leaving Stage stops sampling and leaves the game running. Check the editor log for connection failures.

**Safe area** marks the inner 90% of the displayed image. The overlay affects only the inset. The label shows the original framebuffer dimensions. To keep editing responsive the editor requests up to four PNGs per second, with one capture in flight, and scales the image to fit a 1024 pixel texture. For pixel inspection capture the game window directly.

**Copy camera to Stage** creates a selected, non-main camera from the last displayed frame. This is an undoable stage edit. Inspect the result before making it the main camera. The snapshot stores position, direction, projection type, width, height, near and far planes and the perspective vertical FOV. It follows Stage's world-up convention. It cannot reconstruct roll, custom projection matrices, scripted motion, adaptive framing logic or UI. A game that replaces its camera in Go will still do so. Older game drivers that omit camera metadata can display frames but cannot export the camera.

## Automate a preview

In the attached editor, inspect session first. Open Stage and follow [Build and play](automation_mcp.md#build-and-play-from-the-attached-editor) to launch with `aiDriver=true` and obtain the successful job ID. For an existing launch skip the build. Run these as separate scripts so each action commits before the next check.

```lua
return actions.run("stage.liveGamePreview", {jobId=kaiju.params().jobId})
```

```lua
return actions.run("stage.gamePreviewStatus")
```

Read `action.data` for the state, jobId, width, height, frame, camera, guides and error. Wait for `live`. Other states include `off`, `building`, `connecting` and `disconnected`. A camera is optional. Use capture target `editor` to see the inset. Call `stage.gamePreviewGuides` to toggle the safe area. When authorized to edit Stage, run `stage.copyGameCamera` and check the affected ID. Save separately. Finish with `stage.stopGamePreview`. These are editor actions, each dispatched with `actions.run`.

In the game session use `capture` with target `game` for the full PNG and the camera sampled with it. Fixed-step simulation stays paused. Use `kaiju.game.resize{width=960,height=720}` to check another aspect ratio, then confirm the actual dimensions. Resizing changes the running window. Restore its previous dimensions after the test.
