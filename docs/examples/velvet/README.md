# Velvet / The Jade Job

Steal two gold keys, slip into the vault and return to the carpeted entrance with the Jade Opal. Collect the three rubies for bonus points. Move with WASD or arrows. Space buys 1.25 seconds of invisibility with a five-second cooldown. P pauses, R retries and M mutes.

## Create a project

Build the editor from this checkout. Run these commands from the repository root in PowerShell. Choose a new, empty project location. The editor installs the matching managed SDK, generates the Go workspace and supplies the stock assets. Keep the hidden `.kaiju.json` files when copying assets.

```powershell
$k = "$PWD\kaijuengine.com.exe"
$p = "$HOME\Games\Velvet"
$zip = "$env:TEMP\Velvet-template.zip"
Compress-Archive -Path .\docs\examples\velvet\* -DestinationPath $zip -Force
& $k "-newproject=$p" "-projecttemplate=$zip" -projectname=Velvet
& $k build --project $p --ai-driver
& $k "-openproject=$p"
```

## What to edit

The editable game components live in this project under `src/velvet`. Build through Kaiju to generate their Go bindings.

* Open **Content → Looks → Nocturne** in Material Studio. Change the cel shadow color or edge, preview on the Velvet mesh, validate and save. Watch has an `alert` response per guard. Nocturne uses `vanish` on the player. Treasure controls highlights, Marble and Night style the room, and Sight styles the clipped vision meshes. The small plane below the room named **SightStyle** selects the material for both cones. The Go code sends instance events and builds moving geometry.
* Select **MainCamera** in Stage. Change its pose or the minimum orthographic extents. Pin either main camera aspect from the view menu while moving props. The preview shows authored objects before gameplay. The HUD, character motion and live vision cones appear in Play.
* Select **Sentry1** or **Sentry2**. Drag their child stops, change Order or Wait, and adjust the patrol speed or sight angle. Negative waits inherit the guard setting. Paths are sampled on load. The two named guards and their shadow meshes are paired in Go.
* Move a case or palm to change collision, detection and the edge of the visible cone. Walls and the two vault wings are separate cover shapes. The vault door removes its own cover as it opens. Duplicate keys and rubies freely. The HUD and vault requirement count the Stage pickups. Retain one opal and one exit.
* Select **Score** or a **Cue** in Stage. Audition, stop, change the clip or adjust gain. Keep the cue trigger names to retain gameplay events. To regenerate the clips with FFmpeg installed, run `go run ../Art/score.go` from the installed project's `src` folder. The Blender kit generator in `Art/museum.py` expects an empty Blender scene. The imported GLB is included.

## Verify changes

Use [the heist replay](../automation/velvet.lua) and the [checkpoint workflow](../../engine/automation.md) on the unchanged game. Close the editor before using headless save and build commands. For a separate disposable project, run the edits below once. They move the camera, a case and a waypoint, duplicate a ruby and lower the score volume. An optional `music` parameter accepts an imported music ID in both calls.

```powershell
$edit = ".\docs\examples\automation\velvet_edit.lua"
& $k run $edit --project $p --allow-save
& $k run $edit --project $p --params '{"mode":"check"}'
$env:AI_DRIVER_PAUSED = "1"
& $k test .\docs\examples\automation\velvet_edited_game.lua --project $p --launch
& $k build --project $p --release
```

The edited replay checks the extra ruby, retry, patrol direction, camera and collision. To compare a saved camera with a gameplay checkpoint, use `render --project DIR --target production --camera MainCamera --width 1280 --height 720 --out frame.png` and compare the camera view and projection matrices. The Windows release needs both `game.exe` and `game.dat`.
