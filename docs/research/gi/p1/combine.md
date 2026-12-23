# Gallery combine pass with no selection

The [Duo 2 pass counters](stable-passes.json) put the ordinary combine pass at 16.120 ms of 29.484 ms GPU mean in the off tour and 15.184 ms in off idle. The shared tour and idle means for combine were 16.275 and 15.809 ms. These are short screens. The entire pass includes camera and post work. The counters alone cannot assign cost to a shader loop.

The [ordinary combine fragment](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/combine.frag) uses [selectionCoverage](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/selection_outline.glsl) when there is no accumulated selection mask. It visits a 5 by 5 neighborhood, skipping the center. Even if no object is selected, the shader checks the position flags of all 24 neighbors. At 1280 by 720 that is 22,118,400 neighbor lookups per full-screen quad taking this branch before caching or compiler effects. The number is a source-level count, not measured external bandwidth.

## Controlled change

The [diagnostic builder](../../../../tools/gi-production/verify/parity/noselection.py) accepts the exact [white Gallery control](white-pixels.json). It copies the project into a fresh directory. It verifies the gameplay and renderer Go sources, archive, five graphs and both prior specializations. Off and both active arms use the same new combine program. No game, editor, project settings, graphics settings or source cook are modified in place.

The position attachment is RGBA32F, cleared to zero. Every verified opaque fragment writes a constant 2.0 in position.w. Its bit pattern 0x40000000 sets occupancy and leaves selection bit zero. Both textured Limestone and the four white base materials have this property for Surface and ProbeLookup. All keys in the neighborhood therefore compare equal. The original loop leaves nearest at 1e9 and innerCoverage at zero. Skipping the loop yields the same zero coverage. An unexpected opaque draw name fails the diagnostic. The guard adds a CPU name check on each opaque draw group. Include it when reporting whole-game costs.

The builder redirects exactly one operand of the selection loop's outer branch to a pre-existing false constant. It checks the entire disassembly difference, runs spirv-val and tests the generated Go loader on the original shader, a modified input and the untouched distortion shader. The temporal mask branch, camera, post, alpha composition, GI, texture sampling and final blend remain intact. The loader changes only the matching fragment at Vulkan module creation. A local GLSL recompilation of the original produced different bytes, so this test uses the original archived module directly.

| SHA-256 | Value |
|---|---|
| game.dat | `8c2a45c4137682507d57269ce26bc166b07b3adc535c703e7e42f23dfab944aa` |
| Ordinary combine | `5bd4771c2da33845bf08c68e5d9fff99b41a56e14ac8fd58fa13802e14e50ca0` |
| No-selection combine | `00da2607d5b1b0319304faf98c25bfb93220c2e7bdadedfd4054c43007086e9f` |
| Desktop executable | `bd027df8bf02a9bac2d13d5ef5f57d1aa3f69d3010752c04436a82c1f1ac695d` |
| Pixel diagnostic APK | `c99f4e2d6a6590b125d98f6d8807c25c9acf584e2b3010417bc74a6f62c0f2cc` |

The host checks passed. The desktop executable and ARM64 library both contain the expected module digests and unknown-writer guard. The signed APK passed signature and ZIP integrity checks. Its embedded archive matched the digest above. These checks establish build provenance only.

## Reproduce from the retained control

Use the Windows checkout with the matching exported white project, Go, Python, Vulkan SDK, Java, Android SDK and cached NDK. Choose an unused output directory for each invocation.

```powershell
python -B tools/gi-production/verify/parity/noselection.py .cache/gi-white .cache/gi-noselection
python -B tools/gi-production/android/build.py session --published --verify-pixels --reuse-archive --project .cache/gi-noselection --output-dir .cache/gi-noselection/apks
```

The first command produces build/game.exe in the new project. The second signs a diagnostic APK with a unique session identifier. Neither command launches the game. Preserve the white control and the ordinary published game. Compare each arm's idle renderer digests at ticks 60, 90 and 120 to the corresponding white control. Also check moving frames, alpha and UI before generalizing. Reject drift or new unstable pixels. For timing omit --verify-pixels, keep a separate output directory and remeasure all arms on the same route. Report baseline savings separately from incremental GI cost.

This isolated test does not authorize removing selection in the renderer. Editor views, arbitrary materials, selection outlines and overlay writers can invalidate its proof. A reusable implementation would need a conservative per-view proof or the ordinary combine program.
