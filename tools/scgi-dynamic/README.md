# Dynamic doorway

The Milestone 2 game reuses a separate copy of the Milestone 1 Stage, two
Studio PBR graphs, camera route and measurement harness. `author.py` adds
a third Studio graph for a wedge mesh, nine Stage references and the
Light and geometry replay controller. The door pivots on a parent at
(-1.55, 0, 0.16), entirely behind the camera at z = -0.17. Select the
hinge to change its sweep. The blue point lamp's Power, sun's Turn,
camera travel and sequence timing are component fields. The alternate
block and fragments sit four units below the room in the editor to avoid
obscuring the starting view. Their Lift components position them at Play
start and the controller switches their actual entity activation.

## Reproduce

Use an unused sibling of the saved DoorwaySplit project and a matching
rawsrc editor at the repository root. Run from the root.

```powershell
$env:CGO_ENABLED='0'
$p="$PWD\.cache\scgi\NewDynamic"
python -B tools/scgi-dynamic/author.py .\kaiju-scgi-m1.exe .cache/scgi/DoorwaySplit $p
Push-Location src
go run -tags="editor,debug,rawsrc,filedrop" ..\tools\gi-production\android\archive.go $p scgi
Pop-Location
$env:SCGI_MODE='off'
$env:SCGI_VARIANT='red'
$env:SCGI_ACTION='capture'
$env:SCGI_OUTPUT="$PWD\.cache\scgi\new-dynamic-off"
Push-Location $p
.\build\game.exe
Pop-Location
```

Use a fresh process and output path for each arm. The same [M1 game
options](../scgi-doorway/README.md) apply, including Android configuration.
Compare `off` with `on`. Use `capture` for PNGs, `still` for each phase's
final pose or `measure` for timing without transfers. Only `measure`
collects GPU timestamps here. The variant remains `red` throughout.

## Sequence

The camera repeats one lateral cycle every 24 frames. After a 48-frame
warmup, each row runs for one cycle followed by an identical baseline
cycle. The sun and door take six frames to move in each direction.
The baseline has ten 12-triangle cubes including the off-camera door.
The first replacement swaps the wall cube for an 8-triangle wedge.
The final replacement uses two instances of that wedge.

| Change | Last index | Restored | Active meshes | Triangles |
| --- | ---: | ---: | ---: | ---: |
| Baseline | 23 | | 10 | 120 |
| Sun pitch 38° to 29° | 47 | 71 | 10 | 120 |
| Blue lamp on | 95 | 119 | 10 | 120 |
| Door shut | 143 | 167 | 10 | 120 |
| Block inserted | 191 | 215 | 11 | 132 |
| Wall removed | 239 | 263 | 9 | 108 |
| Wall replaced by one wedge | 287 | 311 | 10 | 116 |
| Wall replaced by two wedges | 335 | 359 | 11 | 124 |

Each sample in `report.json` records the actual host frame ID, captured camera
position, controller pose for that frame and the renderer's published
`Stats`. Compare the measured instance and face counts against the table.
Check phase, step and camera positions for equality between arms, including
the transition frames. Check GI-off controls for lit faces, cast shadows and
direct light changes before judging indirect response. The shaded back
wall and the red floor should both darken as the off-camera door closes.

For a longer replay, change Hold on Light and geometry replay to 96 in a
separate Stage copy. Leave Sweep Frames at 6 and the camera period at 24.
Each phase then spans four camera cycles. With `still`, the last indices
are 95, 191, 287 and so on through 1439. Save, validate and rebuild before
launching this version.
