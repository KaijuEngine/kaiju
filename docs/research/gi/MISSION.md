# Dynamic light in playable Kaiju games

A player should see light spill from a sunlit room onto the hall floor, change color as a character passes and disappear when the door closes. Turning away must not erase the room. Returning through a streamed world should reveal stable, detailed light. The test is a beautiful game running smoothly on an affordable phone.

Compete with the best comparable Unity and Unreal real-time lighting. Seek higher quality at equal cost and lower cost at equal quality. Demonstrate either claim on matching content and hardware. Judge the final picture as well as the isolated contribution. Fix relevant shadow, exposure, material and antialiasing faults and price them separately.

## Owner decisions for the production generation

- **2020 midrange phones carry the mobile objectives.** The owner switched the development device from the Galaxy Z Fold 4 to the Surface Duo 2. Use the Duo 2 for iteration. Qualify on real target hardware. Scale down for less capable phones and up to modern desktop GPUs. Hardware rays are optional.
- **Deliver diffuse first and design for glossy.** Charge every required shared cost to diffuse. Determine an additional glossy budget from evidence and report combined cost. Keep existing reflections working.
- **Match independent multi-bounce references in appearance and energy.** Use explicit depth sweeps as diagnostics. The production test is the resulting light through time.
- **Support arbitrary geometry and dynamic worlds.** Cover indoor and outdoor transitions, procedural and imported assets, moving and deforming objects, off-screen occlusion and emitters, deletion, large edits and continuous streaming. Bound memory and frame work. Optional geometry preparation must have a runtime path. Account for preparation, invalidation and storage. Dynamic lighting must work without a bake.
- **Make it a renderer feature artists can use.** Keep existing projects stable when disabled. Integrate with Stage, Material Studio, lighting, materials, shadows, camera processing and native presentation. Keep demos and gameplay in their projects.

The [targets](ACCEPTANCE.md) remain aspirations until measured. Only the owner can accept changed targets. Prior work is [evidence](HISTORICAL_AUDIT.md). Preserve reproducibility and the best runnable path. See [current authority](CURRENT.md) before acting.
