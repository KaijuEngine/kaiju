# Production GI architecture

## After the dense live game and shadow routing

1. [Fresh Nocturne](p1/transfer.md#fresh-world-queries) lights 36,308 faces without a world visibility table. It still takes over two seconds to set up. The [corrected angular field](p1/transfer.md#corrected-angular-lookup) improves a real pedestal discontinuity, but covers none of the measured Nocturne positions.
2. At the pedestal the combined step falls from 20 to four with improved linear accuracy. On Nocturne the carpet loses the false red lobe at 512 directions. The ear retains a moving highlight absent in 17. Dense taps cannot show whether the highlight belongs at this pixel.
3. At identical output the swept silhouette player loses 1.614 ms host vs full traversal. The fresh player trades some large local errors for more widespread noise. No equal-quality win. The timed driver state varies across launches.
4. We can afford real exact intersections on RTX for a subset of the necessary samples. A 16-direction estimator gives the same aggregate displayed gain as the 512-direction diagnostic within 0.001%, yet deviates by 26% of that gain on individual channels and loses over 23 million lit pixel instances.
5. From scratch, separate local direction changes from broad lighting and budget variance reduction before engineering ray scheduling. A high-quality parent can be a control variate only where paths actually covary. A clear surface path alone cannot guarantee support.
6. Keep original raster, editable materials, optional ray query path, stable world sampling, triangle identity, off-camera geometry and submission tickets. Preserve the compressed player for comparison. Discard one-center swept boxes, scalar moving wedges, independent 16-ray shading and the tested lamp guide as production choices.
7. Test signed spatial differences with free parent lighting and paired geometry. Reject on light through a blocked region, negative corrections outside tolerance, visible losses or excessive residual variance. If a rare lit lobe is absent in both estimates, change how the joint paths are represented.

## After separate tests of spatial support and incident direction

1. [Projected contacts and angular coverage](p1/transfer.md#projected-receivers) improve actual wall light and retain the first-frame return. The full quality test remains open.
2. One pedestal pair loses a 22-level step in the combined game. Another gains a 20-level step because a metal edge blocks different directions from neighboring points.
3. Projection adds 0.054 ms host and 0.042 ms GPU relative to flexible. It offers no uniform improvement at equal cost.
4. The near and far components have different problems. A 9 mm face can dominate at one point and occupy almost no solid angle 36 mm away. A black blocker changes which part of the far light reaches the same receiver. Granting its true projected area still leaves up to 54% excess light.
5. From a clean start choose a representation in which projected angular support varies at the fragment. Retain the identity of nearby hits, even if dark. Preserve visibility on the far portion independently. A scalar at a spatial point is not an invariant of this neighborhood.
6. Keep stable samples, real material evaluation, the guarded point selector, ordinary disabled controls and independent moving pixel checks. The fixed world atlas and its per-triangle minimum have no scalability argument on the phone. Sixteen directional bands still lose portions of the far light even with dense reference and exact near hits.
7. Test a polar field for real protruding corners and separately measure the amount of geometry this can reach. Reject extrapolation beyond actual finite support. Return to unrestricted geometry if that rule misses the public opening or diagonal edge.

## After the fixed surface ceiling

[Actual RTX motion](p1/transfer.md#shared-visibility-pool) regained over 13 ms with identical output by paying for masks according to visible support. Keep range ownership, stable query identity and complete fallback. Retire fixed payload slices. Pooling cannot address the number of pairs on a change, the 40,000-site textured failure, or Nocturne's failure even with perfect tap lighting. Visibility work has to follow where a path can go and what detail it must preserve. A fresh CPU shadow segment per demanded tap already exceeds the 1.2 ms mobile estimate before shading. The existing phone display adds 5.85 ms on unpowered sustained poses, with clock drift unresolved.

From a clean start, separate slowly changing broad illumination from local occlusion of the world around each point. A large variation in local escape directions can extinguish a small nearby patch of light with no material boundary. Check that mechanism against the exact incident field. Keep directions toward nearby surfaces in the integral, including lit surfaces behind the viewer. Reject a scalar aperture correction if the actual light beyond the opening varies or the correction loses energy. A light tree alone would still publish 20 times too much at the sampled opening through the old interpolation. No current solution justifies carrying a minimum number of sample points per triangle.

## After the runtime hit comparison

[The same production player](p1/transfer.md#runtime-first-hits) makes the trade clear. Replacing links by sparse first hits speeds up opening and relighting. It creates stationary stains and loses hidden red. A dense angular solution would allocate most of the work where there is little power. Conversely sampling the lamp ignores surfaces that subtend little solid angle there and a large angle nearby. Test simultaneous proposals on the same surface measure. Each must account for the other's density. Preserve direct material and visibility on every path and bound combined gain. The full visibility mask is a Gallery control only. It does not scale to 36,308 original faces. The [independent disjoint cut](p1/transfer.md#adaptive-light-cuts) cannot price negligible paths solely by their global share. A single near contact can dominate that objective.

## After measuring the exit windows

Nocturne is simultaneously a collection of large planes and a large number of small self-shadowing details. The [finite opening test](p1/transfer.md#geometry-windows) finds all positive lamp paths in one deep crevice and misses needed light on curved geometry elsewhere. A geometry-specific fast path would strand over a fifth of all lit hits sampled through the moving camera. Retain both segments and original stable identities, even for the large planes.

From a clean start I would separate how the current lamp reaches any point from which points a receiver integrates. A directional depth atlas with a few blocker IDs per cell would work only with bounded overlap and clearing cost. The earlier 202² cube already requires 3.843 million triangle-cell candidates and leaves 60.98% of segments unresolved. Even four ideal 3 GHz workers have fewer than 16 cycles per candidate in 5 ms, before resolving any queries. A fixed table stores empty cells while near geometry can consume arbitrary lists. Reject that dense raster for CPU. Instead measure ordering only the requested points, including both lit and blocked endpoints. The chance of sharing must be measured before designing another traversal. Grouping by a receiver's screen position alone cannot explain mixed visibility at a lamp or a hidden surface.

The direct filtering controls also show why smoothing cannot be decided by global error. [The geometric limit](p1/transfer.md#geometric-light-limit) resolves a particular grazing error by creating a persistent visible facet across the same object. Preserve the unchanged default and guard the actual silhouette and contacts when reconsidering smooth shading.

## After the raster witness

[Actual fragment classification](p1/transfer.md#fragment-ownership) explains missing bounce at shared edges where an independent camera ray can hit a different triangle. Keep the original raster. Reconstruct support from the portion of a pixel actually visible on its owner. Retain hard guards between surfaces and independent visibility along both segments. Prefer conditional work over enlarging every receiver. The [importance test](p1/transfer.md#conditional-donor-experiment) also rules out sampling before lamp occlusion at tiny jointly visible patches. Price continuous overlap separately. Only the fixed geometry controls can afford a global operator. Reject it as a dynamic geometry builder.

## After isolating the reflected term

Separate geometric ownership, incident sampling and display interpolation. An extension of a finite obstacle can be useful for indexing. Its two sides on a smooth receiver need the same trace of incident light where no physical barrier exists. Share a physical quadrature conditionally across the entire support, including both displaced paths. Reject adjacency alone as proof. Keep an independent direct and diagnostic replay. Neither this change nor [depth election](p1/transfer.md#depth-election) makes dense global link rebuilding appropriate for dynamic geometry.

## After dense Nocturne and Gallery checks

[Splitting by projected area](p1/transfer.md#relative-projected-area) left entire positive paths without a representative. Explicit finite shapes recovered coverage in the control, but [evaluating them per receiver](p1/transfer.md#finite-beams) is too costly. The measured obstruction is a combination of high variation and repeated work. Reuse must preserve **where** a shared contribution reaches a surface. Treat per-plane scalar averages and one shadow per patch as unsupported. For display, avoid doing work at concealed sample positions. The paired player prices the additional geometry pass and exact depth and stencil election.

## Reassessment after the two sustained trials

Keep world-space ownership, exact first-hit comparisons, calibrated material transfer and separate CPU and graphics backends for evidence. A table of every possible pair costs tens of seconds when one object moves. Recomputing only exposed receivers at current light saved host work without moving the short phone GPU floor. Changing six contacts moved 95 pixels across a full tour. Neither removes the limiting work. [Trials and comparisons](p1/transfer.md#live-receiver-demand).

From a clean start, prioritize the small portion of exchange that actually carries current flux. It must include tiny lit patches that occupy a large part of the receiver hemisphere. A lamp-only distribution even with exact visibility failed. Measure the share that must be integrated from receiver space separately. Keep current geometry checks on both segments. Reject the split if even free local integration leaves a noisy far field, lost positives or an impractical number of local candidates. Preserve all historical controls.

## P1 review after the stock and Studio tour

1. [The production textured game](p1/transfer.md#wider-device-rows) now keeps all 363 original off frames, including smooth stock and graph surfaces. 24 preserved the 1,190 earlier phone images.
2. The two ceramic finishes respond to illumination and retain their stripes. Dark triangles move with perspective on the floor. A missing address at 11 adjacent positive pixels explains one. Fix the direct shadow artifacts separately.
3. At identical mobile output +11.440 → +2.617 ms paired P95 for one short block. Motion costs fit the initial screens. Repeated mobile pairs show baseline drift. Do not infer an intrinsic 0.29 ms cost.
4. Two limits dominate. Equal weighting loses 7.11 brightness points within an otherwise accurate geometric result. Full visibility construction costs 44 s for just the textured scene.
5. Starting now, separate exact contact ownership, compact positive transport, and direct material reconstruction. Allocate angular detail by projected flux variation. Use the whole visibility matrix only to establish the quality of an approximation on small scenes.
6. Retain the hardware-specific display paths and guarded first-hit controls. Reject the 16-cut greedy path through busy contacts and uniform 64-member averaging. Increasing row width alone cannot fix either.
7. The [old disjoint hierarchy](p1/finite-light.md#grouping-both-endpoints) already missed even assuming free visibility classes. An independent review counts 20,932 of 26,453 nonempty Gallery rows touching the partition and 624,042 incident words. The partition is also a receiver. Replacing it with a binary occluder loses light. The 256 largest exact planes in Nocturne cover 92.28% of raw area but only 60.86% of active addresses. Reconsider a compressed geometry operator only with explicit mixed visibility, mover response and measured repair. Require first-frame playback and priced memory before committing to it.

## P1 review after the two hardware paths

1. [23 and 22M](p1/transfer.md#graphics-queue-intervals) deliver the same underlying offscreen bounce in Gallery, including all three door transitions. First-frame appearance after a long stall is insufficient.
2. Independent decoded images put 23 within one display code of 21. Mirrored 22 matches every one of 21’s phone images. There is no comparable visual result on the more detailed input yet.
3. Phone motion 29.814 → 20.315 ms live, including about 4.70 ms improvement in the off arm. Desktop moves the gather and relight to the graphics queue, reducing the matched cost to +0.311 ms.
4. The display budget looks credible. The phone P95 +11.440 is a host problem. The offline visibility work still prevents responsive world changes. The 33.32 MB cold phone reservation already fails before scratch.
5. Choose a hardware-specific execution schedule, one guarded geometry representation, and keep local contact decisions away from the full mobile PBR shader. Resolve the current lighting on actual surfaces. Require predictable costs on changing geometry before building larger operators.
6. Keep GPU full-range sums on desktop, CPU as a numerical control, mobile color input and verified constant texels. Retain whole-world assembly as the reference for small inputs only.
7. Change the host schedule, allocation and geometry lifetime. Abandon the reader if complex content reintroduces over-budget motion or incorrect coverage.

## P1 review after the live mobile intervals

1. [Gallery 21](p1/transfer.md#visible-intervals) has usable hidden bounce and exact power switches on the real game path on both machines. Linear numbers are from desktop geometry.
2. The desktop footage shows smoother reflected light around the bench and plinth than 11, and the live phone passes all 327 powered frames. Still visible shadow aliasing.
3. No equal-quality timing win. The projected geometry file shrank 56.23 → 11.84 MB. Mobile live +7.673 ms moving, desktop +2.684 ms.
4. The same mechanism preserves the small hidden contribution and misses both bottlenecks. On phone opaque material work accounts for 7.634 ms. Desktop recording accounts for 2.656 ms. Geometry work is orders of magnitude too expensive for an edit.
5. Starting today, never put repeated dependent decisions on the mobile path through PBR. Compute support once, design display and transport separately, and account for the complete lifetime of each.
6. Keep 16, 17 and 21 as distinct correctness controls. Keep tested interval averaging where the full runs fit, proven first hits, matched stationary reuse and the one-read affine cost. Reject 20 and full recompilation on any edit.
7. Yes. A successful replacement must preserve the lighting tests in the game and cost significantly less in motion. Gains in compressed bytes alone cannot reverse the decision.

## P1 review after dense first hits

1. The [phone off image](p1/transfer.md#private-lookup-on-duo-2) repeats and the CPU support comparison recovers real missed positives. The better support has no live cost yet.
2. The 17 player remains the detailed desktop tour. Its quality has not changed.
3. No comparable improvement at equal frame cost. Constant material lookup still puts phone zero above cost and memory.
4. Finite geometry and both lift heights address the immediate contact failure. A fixed cap on the number of directional links loses light even after filtering misses.
5. Choose direct desktop first hits as a reference, preserving missed energy, and separate the two devices' storage from the lighting model. Keep source visibility at the resolution it needs.
6. Keep matched off, depth and stationary reuse. The tall dependent tree in the phone fragment shader has no remaining cost justification.
7. Try direct address selection with certified regions. Reject if it leaves insufficient room for actual lighting. The independent alternative of [projected spans](p1/transfer.md#finite-contact-and-first-hit-check) avoids tree lookup but needs a screen winner attachment and exact endpoint handling.

## P1 review after full Nocturne

1. [Real desktop motion](p1/transfer.md#full-nocturne) now includes convincing local changes on detailed surfaces within a short time budget. It loses two positive probes.
2. The carpet and figures respond to the moving lamp. The off and on footage both retain hard shadow edges. Mobile has no comparable live result.
3. Fixed-world desktop runtime improves versus the CPU measurement, but quality fails the wider sparse test. No competitive claim.
4. We can afford the compressed information on desktop. Gathering it cannot recover light never sampled. Phone display alone costs over twice the full budget.
5. Prefer actual first-hit shading with an explicit spatial error test. Retain the original material raster. Avoid per-fragment hierarchical searches on mobile.
6. Keep the RTX dispatch schedule, the independent visibility checks, and the measured unmodified motion controls. Reject whole-row sharing and all-pairs rebuilds.
7. Pivot on the mobile lookup and the actual illumination of hit points. Require broader reference checks, exact sealed support and early full-game pricing before expanding either solver.

## P1 review after projected Gallery

1. The [actual hidden reflector](p1/transfer.md#projected-gallery) now produces measurable red on every sampled receiver pixel.
2. The player loses the severe diagonal flicker under movement. Opening the door still halts play.
3. Higher quality costs more. The short wall increment fits on RTX. GPU work alone adds 1.029 ms.
4. Four receiving strata and angular area address quality. All-pairs visibility creates unacceptable regeneration and consumes most of the budget before further bounces.
5. Starting fresh, keep receiver support separate from current flux and use only demonstrably reachable shared paths. Avoid all-pairs construction during play.
6. Keep the measured depth pass, private filtered display and full blockers as controls. Rule out the long rebuild as a dynamic design.
7. Test full lossless residency as a cost and quality ceiling. Reject it for deployment if throughput or lifetime fails. Measure the simpler reader on Duo 2 before budgeting its transport.

## P1 review after guarded preparation

1. The hidden reflector still needs more accurate light. The independent footprint reference now clears the development screen.
2. The same Nocturne game fits a short RTX block with the optional unlit geometry load. Moving a wall can still cause a 460 ms stall.
3. The improvement is at equal pictures, with startup time and storage charged separately. Quality at mobile cost remains open.
4. The bottleneck is representing current flux through many fine visibility intervals. Geometric endpoints failed even when given a positive sample per object.
5. From scratch, keep all original blockers and relight the hidden world. Treat visibility and current flux as separate inputs. The CPU can generate optional unlit acceleration, but it must stay versioned and disposable.
6. Retain the same GPU relighting, measured depth control and static atlas for quantitative comparisons. Retire per-object moment fitting. Even 28 unquantized samples are insufficient on detailed scenes.
7. Revisit the bandwidth spent per incoming direction and the cost of discovering changing support. Reject if the combined update cannot fund the required samples, storage and quality.

## P1 review after projected exchange

1. Visibility in the game improved materially. The [footage](p1/transfer.md#contact-rectangles) exposes a remaining discontinuity.
2. The RTX player lights nearly 98,000 Nocturne pixels by more than four levels at tick 12.
3. The earlier weak signal cost less and neither real game achieves matched light and cost.
4. Exact direct and receiver visibility alone cannot remove reconstruction bias. More than five thousand visible emitters per Nocturne probe tap make an independent list per tap impractical.
5. Starting fresh, integrate the transfer *over* the pixel support in world coordinates. Factor sets of mutually visible paths. A single clear line to a group centroid cannot prove all its lights are visible.
6. Retain original blockers, paired reuse and real graphics queue direct light. Preserve the filtered lookup for comparison. Drop the warped interpolation and fixed 32 directions.
7. Reject on unchanged probe losses, hidden material error, positive leaks or unaffordable shared terms. Revisit the point estimate if an independently tested field preserves both geometry and footprint energy.

## P1 review after full Nocturne cost

1. The [depth prepass](p1/transfer.md#depth-first) makes short mobile trials in the actual game viable.
2. Motion on Duo 2 rose from about 16 to 42 FPS with the same light.
3. The gain is in ordinary rendering. The weak contribution is unchanged.
4. RTX spends its budget on the CPU testing single lamp segments. Address that critical path directly. Mobile overlaps this work.
5. Starting today we would use the same surface operator with hardware-specific scheduling and keep the solver separate from its display.
6. Keep the controls, current first-hit visibility and matched depth proof. Retire the exposed basis after the six-seed check. No tested distribution of endpoints solves coverage and energy.
7. Check GPU direct and gather against CPU before increasing the lighting workload. Reject if visibility, response or timing fails. In parallel challenge the need to solve the full surface at every change.

## P1 review after the shared player

1. The [playable comparison](p1/transfer.md#shared-surface-response) ties a rebuilt hidden material change to actual color in the player and positive linear samples. It narrows the gap to a credible first bounce.
2. The phone presents this Gallery at 26.747 ms per moving frame in the short trial. Contact bands remain visible.
3. There is no matched quality and cost win across the games. Desktop missed even stationary time.
4. We isolated the severe loss on complex geometry. Convex pieces carry accurate light at the sampled locations. Restricting first hits to reachable regular samples then removes 19 points of brightness in Nocturne.
5. Starting today we would put both endpoints on the exposed boundary and keep all original geometry for visibility. Repricing 404,206 independent queries with smaller records cannot fund the lighting.
6. Retain the Gallery shared player, material-independent selection, paired reuse, direct segment test and exact piece probes on merit. Reject uniform placement on each raw triangle and a permanently resident filter per clipped polygon.
7. Test whether exposed support leaves a viable sample count and maintains energy. An inability to place accessible samples or carry common visibility at low cost would rule out this direction. Earlier [exterior clipping](p1/general.md) alone still took 80,162 polygons.

## P1 review after integrated sparse transfer

The [live comparison](p1/transfer.md) resolves the old idle question in Gallery. Reusing identical opaque output in both arms cut mobile stationary cost to +0.00056 ms and left all tested RGB frames unchanged. A single filtered atlas works for some interiors at +2.048 ms moving. Blacking unsafe taps loses most of the light in Nocturne. A full directory of clipped regions restores much of it but exceeds the address budget and misses the development error screen even with reference light.

Physical paths must survive changes of material. Sparse rows with a small shared set of donor samples left entire triangles without any representation. Fully explicit surface pairs consume too much space even allowing reciprocal visibility and masks. Storing real first hits recovers light at exact receiver locations but makes direct visibility expensive. The controlled material change also uncovered a large difference between a frozen selection and a rebuilt player. Keep the first-hit oracle, motion harness, matched reuse, original triangle identity, material controls and fenced publication. Do not adopt any of the tested storage schemes as the production architecture. See [current trial](CURRENT.md).

## P1 decision after the mobile trials

**Keep the world available when the camera turns. Reopen how light reaches the visible material.** The player needs stable, current lighting from hidden surfaces. That requirement leaves a choice about where to identify a receiver, test support across contacts, compute incident light and present it. The [six designs](DECISIONS.md#six-mobile-receiver-trials) repeatedly paid for surface addressing and reconstruction in native fragments. Faster demand generation alone cannot rescue the last measured design.

On the physical Duo 2, [removing request rendering](p1/surface-cache.md#cache6q) left Nocturne at +2.762 ms moving and +2.840 ms stationary with **zero light**. All new demand, donor visibility, shading, first hits, publication and maintenance would have to share 0.238 ms moving. Idle would have to shed at least 2.540 ms before adding anything. Peak already reaches at least 32,117,980 bytes during startup. These short comparisons reject this implementation. They leave open the costs of a different publication scheme and the cause of individual GPU stalls.

### Earlier question after cache6q

Where can the game resolve exact surface support **once for multiple samples or frames**, so ordinary stock and Studio PBR do bounded work even at rest? Challenge the need for a dependent tree walk in every native fragment, the separate visibility pass and the assumption that transport and presentation need identical storage.

- One option to examine is resolving support while preparing or updating resident geometry, publishing directly addressable values for proven regions. Price duplicated vertices, additional draws, exceptional boundaries, material semantics and changes to geometry. Previous simple whole-bin support covered only 46.81% of Nocturne pixels. A cheap common case still needs a viable worst case.
- An independent challenger should question that placement of work. For example, could existing visibility or shading work share a bounded resolve while the donor solution stays independent of camera history? Include any new attachments, traffic, fallback and off-screen updates. The [full-resolution assignment](p1/secondary.md) and [adaptive patches](p1/secondary.md#adaptive-patches) already failed on cost or memory. Reusing either needs a concrete change to the failed mechanism.

These are questions for the P1 pivot. No candidate has been selected. Compare the mechanisms against the same constraints before coding. Use the smallest in-game comparison that can disprove the chosen design, then connect live light immediately if it survives. Isolate a pass only to answer a named blocker in that player.

### What the complete game must pay for

| Decision | Evidence to put beside the prediction |
|---|---|
| Discover demand and keep hidden donors current | Count supported native samples with no request, newly exposed surfaces and changes while looking away. The 320×180 grid missed 5.83% of supported samples in Nocturne. A priority hint cannot certify validity. |
| Resolve support and shade | Preserve original coverage, provoking inputs, generation, placement, side and contact isolation. Retain the lifted 5 µm case, segment oracle, sealed zero and reopened positive. Verify exact zero parity, frozen markers and live linear energy. |
| Refresh and present | Budget current light, shadows, first hits, publication, material reads, synchronization and displaced base passes together. Price steady idle separately and test the first moved or switched frame. Compare whole games in continuous motion, cuts and idle. |
| Bound memory and lifetime | Count overlapping host and GPU inputs, preparation, staging, temporary and retired allocations, including any work moved into the base mesh. Test overflow, edits, teardown and fallback. |

Use [acceptance](ACCEPTANCE.md) for mobile and desktop limits. Keep [second1](p1/secondary.md) runnable. Record the mechanism, estimate, control and rejection conditions in [CURRENT](CURRENT.md#active-integration). Follow the [recovery loop](RESEARCH_PROTOCOL.md#recover-from-a-failed-check) within P1 if a bound fails.

### Review against the mission

1. **Progress.** The live control demonstrates hidden bounce and first-frame changes. We can now rule out six expensive ways to deliver it on mobile. P1 is still open.
2. **Player benefit.** The [Gallery sequence](p1/secondary.mp4) preserves the working door response. The zero and marker trials add no demonstrated improvement to live play.
3. **Fair comparison.** No equal-quality cost win or equal-cost quality win has been established.
4. **Bottleneck.** Demand attribution narrowed the problem. Reconstruction, update cost, idle and peak remain unresolved.
5. **Fresh choice.** We would keep view-independent lighting and challenge the cost of reconstructing ownership per fragment before committing to this design again.
6. **Keep on merit.** Retain the player, material integration, original geometry, independent guard and timing tests. Retire the particular lookup layouts as defaults.
7. **Pivot.** Yes, within P1. A complete measured path with room for live work, correct contact detail and bounded peaks could overturn this decision. A narrower load or a faster isolated pass alone cannot.

## Earlier surface model and controls

The remaining sections preserve the design rationale and earlier experiments. The P1 review above governs selection of the receiver. Later transport and streaming remain proposals until demonstrated.

**Current implementation.** The [first live GPU player](p1/visible-game.md) demonstrated off-screen bounce and first-frame lamp and partition response. Its full-resolution receiver pass and dense tracing failed the integrated measurements. [Current work](CURRENT.md#active-integration) retains the ordinary shaders and world geometry. [Whole-cell scheduling](p1/visible.md#demand-after-live-integration) also exceeded capacity. Treat the model below as a proposal subject to these results.

**Historical control.** The [CPU prototype](p1/transport.md) traces and integrates on the CPU. It stores first-hit relationships, applies up to sixteen diffuse orders and publishes to the Vulkan receiver. [Rigid returns](p1/door-verification.md) can reuse one prior complete CPU solution when identity, transforms, materials and settings match. Only black triangles can use their original three corners in a partially lit mesh without discarding spatial detail. The [separate phone experiment](p1/qualification.md) retains original triangles throughout. The GPU solver, general material evaluation, regional repairs and connected streaming described below remain design work.

**Keep illumination on surfaces in the world. Shade the actual game through Kaiju's rasterizer.** Each resident object gets a small map of incoming bounced light. Think of a lightmap that the GPU updates as the world changes, including patches behind the player. A camera turn looks up a different part of the map. A door changes which parts can exchange light.

**P1 evidence.** [Adaptive receiver costs](p1/adaptive.md) and the [static texture test](p1/filtered.md) fail the mobile idle screen. [Accurate illumination at the taps](p1/truth.md) largely restores the tested floor point. The evidence separates the cost of material integration from errors in the 32-direction estimator. Neither tested display implementation is approved as the basis for later transport.

The [first playable implementation](p1/README.md) covers a fixed scene with CPU first-bounce updates and Vulkan surface lookup. [Implementation status](IMPLEMENTATION_STATUS.md) distinguishes that evidence from the remaining design. The risk is whether a small surface map can capture the right paths through a changing world. Test that before building an elaborate scheduler.

```mermaid
flowchart TD
    A[World changes and streaming] --> B[Resident surface pages and geometry]
    B --> C[Repair blocked and opened paths]
    S[Ordinary light and shadow updates] --> D[Refresh light at donor surfaces]
    B --> D
    C --> E[Gather first bounce and update later bounces]
    D --> E
    E --> F[Publish valid indirect light in surface atlas]
    F --> G[Forward material shading]
    S --> G
    R[Camera and rasterized meshes] --> G
    G --> H[Existing temporal resolve and native present]
    H -. optional demand and confidence .-> B
```

The dashed feedback requests future detail. Off-screen supply and correctness must survive with it disconnected. [Renderer evidence](RENDERER_AUDIT.md) identifies the exact source hooks. [Execution and memory](BUDGET.md) puts limits on every stage.

## Why change the unit of work?

| Event | E31 Full and Fast | Recommended behavior |
|---|---|---|
| New view | Recompute primary rays, direct shadows and paths. Restart camera history. | Rasterize as usual. Reuse valid light on resident surfaces. Demand missing detail without invalidating the world. |
| Lamp moves | Restart sampling at every pixel. | Update affected source shading and light visibility. Keep surface connections where geometry is unchanged. |
| Object crosses an opening | Rebuild trace data and restart. | Repair the changed geometry, rays crossing its swept volume, shadows and dependent light. Include newly opened paths. |
| Still view | Accumulate up to a cap, then reuse an image. | Skip converged world updates. Pay for the ordinary material lookup, bounded maintenance and any real edits. |
| Presentation | Wait and copy to host, then upload or submit a bitmap. | Publish GPU resources to the existing opaque pass, temporal resolve and native swapchain. |

The [replay](REPLAY.md) verifies why accumulating camera samples fails. [Earlier studies](HISTORICAL_AUDIT.md) also rule out assuming that a complete surface grid, more graph iterations or smoother interpolation is sufficient.

## Ownership and inputs

1. **World.** A renderer-owned scene per world receives immutable change records at frame capture. Use stable IDs and generations for placements, geometry, pose, topology, material parameters and texture contents, emitters, lights and streamed regions. Record old and new bounds plus swept bounds for motion. Keep a spatial influence index independent of draw culling and the camera's 20-light selection. Reconcile the list with actual receiver lighting. Log influence omitted by either path. Separate preview worlds and UI. Multiple cameras share one update per world tick.
2. **Geometry.** Generate small, nonoverlapping surface charts with a second coordinate per vertex or equivalent primitive mapping, independent of overlapping material UVs. Split sides, discontinuities and incompatible normals. Share mesh topology across instances and assign separate lighting addresses. Use chart-local coordinates, gutters and stable parent addresses. The current vertex layout already uses locations 0–7 and has only UV0. Budget a versioned stream or indexed side table and include the change versus the unmodified game. Test mesh splits, skin weights, draw counts and seams. Import can cache charts, compact triangle blocks and a mesh hierarchy. A procedural mesh gets the same runtime builder, starting coarse. Measure both. Never require precomputed light.
3. **Residency.** Allocate pages from fixed pools. Start with coarse coverage for relevant receivers, shadow casters, hidden lit donors, portals where known and the region around the player. Add detail from projected footprint, local contrast, geometry and uncertainty. Walk beyond the visible set using source influence and actual path hits. Reserve space for hidden, new and long-unvisited surfaces. Pin outstanding dependencies only within a hard quota. Evict by age and contribution with hysteresis. Farther levels use larger footprints. Test cross-region light and keep a coarse boundary representation where needed. A missing region is unknown, never automatically open sky.
4. **Material.** Resolve linear diffuse reflectance, emissive radiance, geometric normal, shading frame, opacity and face orientation at the surface. Keep sampled texture footprint and material generation. Start with stock and graph-authored opaque PBR. Support alpha coverage, two-sided leaves, skinned and deformed geometry explicitly. Recompute moved frames and bounds, rebuild topology changes and invalidate displaced surfaces. For a graph that cannot supply a faithful off-screen evaluation, report the limitation and expose an editable approximation with the owner's authoring rules. Never silently replace artist materials with flat colors.
5. **Lifetime.** A page handle includes its generation. Every cached hit also validates mesh, instance and triangle identity before using local coordinates. Invalidate consumers before recycling, handle generation wrap, retire after the last GPU reader and account for retired bytes. On surface loss discard view history and rebuild any lost resources. On disable, failure or unsupported devices use the original renderer and expose the reason.

## Transport update

A **site** stores incoming diffuse light at a chart location. A **link** caches the first surface reached by one direction from a site, or a classified miss. These are bounded samples of visibility, independent of current lamp intensity. The proposed split keeps fine first-hit lighting distinct from the smoother contribution of subsequent bounces.

**Visibility.** Start with a compact two-level hierarchy over active mesh clusters and instances. Use conservative bounds, exact triangle tests at ambiguous and thin hits, material-aware opacity, refit for motion and rebuild on topology or degraded traversal. Profile a CPU-built top level and GPU traversal against CPU SIMD repair batches. Use existing mesh data only where retained and accessible on baseline Vulkan. Count all extra geometry and CPU copies. No per-pixel primary traversal. Missing occluders, query limits and failed guards return unknown with a retry, never unobstructed. Cache blocked, escaped and failed paths too.

**Source shading.** Reuse current shadow pages only with valid owner, revision, projection and coverage. Otherwise issue a bounded source-to-hit visibility test including hidden lights. Evaluate direct energy and emission at first hits. Cache a donor estimate where a validated footprint has similar direct illumination, material and visibility. Split or evaluate the exact hit at shadow, albedo and emission edges. Price that fraction. Never use a final camera color as the source. Moving a light can change visibility without changing a single surface link.

**Estimator.** Let `D(y)` be outgoing emitted plus directly reflected diffuse radiance at hit y, including direct sky. Let `ρ(y)` be the diffuse share and `B(x)` be indirect incident irradiance divided by π at receiver x. For a Lambertian control with normalized cosine sampling:

```text
first(x)  = mean over directions of D(hit)
next B(x) = first(x) + mean over directions of ρ(hit) × previous B(hit)
out(x)    = direct and emission at x + ρ(x) × B(x) + separate specular
```

Direct sky escaping from x already belongs to the base renderer. It contributes zero to this added term. Count an emissive path once if also explicitly sampled. Keep the full denominator including zero contributions. Resolve the incident field at the hit before applying its own reflectance once. Track missing probability mass, clamp no error away and validate energy against independent walks. Use consistent units for artist light conversions. A uniform sky and white furnace, black reflector, sealed rooms and exposure sweep catch unit mistakes.

**Sampling.** Compare stratified cosine links against a mixture with directions toward small bright regions and emissive area. For a mixture use the full directional density including the area-to-solid-angle conversion and multiply by cosine divided by π and that density. Maintain full support. Freeze proposal weights with the draw or rebuild on distribution change. Do not normalize over just the bright surviving hits. Use independent validation directions and bounded rotation of low-confidence links. Stop rotating converged sites except for a measured audit quota. Eight independent cosine samples miss an opening with 1% of cosine probability mass about 92% of the time. Persistent bad links freeze bias. More propagation cannot recover a missing connection.

**Later bounces.** Use equal-weight cosine links with convex interpolation for the recursive term. Limit importance sampling to the first term initially and charge extra proposals separately. A fixed row of importance weights can have gain above one even when each sample is unbiased in expectation. Check the actual row norms after packing and bound or solve lossless cycles explicitly. Read a previous valid incident buffer and write the next revision. Gather only dirty receiver batches, preserving identical clean values. Start with one batched pass and measure extra local passes versus the reference. Propagate signed change or recompute dependent rows, including decreases. Treat residual magnitude, variance, missing support and age separately. Check finite nonnegative light, bounded gain, total flux and convergence. Four iterations with a uniform gain of 0.8 retain 41% of the initial error. A four-frame target cannot be inferred from iteration count.

## Invalidation under a hard work cap

Invalidate rows originating at a moved or deformed receiver. Treat opacity and mask edits as changes to visibility even at fixed geometry. Record spatial clusters of links with conservative swept segment bounds, including rays to sources, escapes to the residency boundary and failed guards. Intersect dirty regions against these batches and refine candidate segments. Compare with a flat bounded scan when overlap is broad. Maintain page-level reverse dependencies for radiance. Avoid an unbounded per-cell list. Check every rejection against exhaustive replay, including rays that used to miss. Track source influence and the old and new light volumes independently of geometry.

- **Turn or cut.** Preserve world state. Reject only incompatible view samples. Queue missing pages from the new view and nearby hidden sources. Keep a separate cold-start measurement.
- **Door closes behind the player.** Invalidate crossing segments and donor shadow tests before shading. Mark affected downstream values unsafe even if their endpoints did not move. Recompute direct supply, then the first bounce, then residuals. Reopening must revisit blocked paths. Test a divider across one continuous receiving face.
- **Lamp switches off.** Remove its direct supply immediately. Dirty the full dependent region including later bounces. Where dependency precision is lost, reject the affected coarse region and recompute. A known all-source blackout can zero the entire indirect term directly. Test one lamp off while another stays on to expose shortcuts.
- **Overflow.** Prioritize removal and invalidation, then newly exposed and high-energy changes, then uncertain detail. Reserve work for the oldest hidden queue each update. Bound nodes, links, page admissions, queue entries and dispatches. On dependency overflow use a conservative region epoch and escalate to broad repair when physically necessary. Display a validated coarser estimate or flag absent support. A dark hole counts as error. Never silently leave stale light, increase memory or reset all history on ordinary motion. Report oldest debt, dropped work, confidence and visible area affected.

## Reconstruction and presentation

Publish an atlas of incident RGB with a validity or confidence channel. Aim for a known chart transform and one coherent filtered lookup per ordinary opaque fragment. Precompute filter-safe interiors and gutters. At boundaries reject disconnected taps using side, overlap and actual segment guards. Rebuild the safe footprint when a wall moves. Never infer connection from matching normals or object IDs alone. Reject unsafe parent fallback, quantify exceptional taps and check thin-feature coverage at final resolution. Interpolate levels only while both revisions are valid.

Use Kaiju's shared forward PBR hook before tone mapping. Apply the local material response once. An RGB chart at the geometric normal cannot encode arbitrary normal maps. Test that loss with high-sample chart values and compare a small directional correction only where needed. Keep direct light, sky, emission and glossy terms separate. Turn off competing diffuse bounce in both matched arms. Assign authored probe fill explicitly as a replacement or fallback for overlapping paths, keep reflection response, and report changes against the untouched game. Check AO, ambient shares and contact shadows for double attenuation.

Fast motion must work with camera history disabled. The current resolve has no dedicated GI confidence input. Price any packed signal or new attachment. Feed local change confidence, depth, normals, disocclusion and available object motion into the existing temporal path. Reject stale samples even at zero velocity, bound history by neighborhood and variance, and test jitter, cuts, animated edges and upscaling. Prefer local corrections before adding a separate screen pass. Retain hit identity, direction, roughness and material access for glossy queries. Glossy needs directional radiance and independent rejection. It cannot be reconstructed from diffuse RGB.

## What would change this recommendation?

1. Populate the proposed charts with independent high-sample truth for diagnosis only. Run the real shader and test seams, blockers, normal detail, 720p stationary cost and residency. If that fails, change lookup or representation first. Reference data must never enter the scored runtime.
2. Compare sampled links with exact first-hit shading, cached sources and reused tails in turn. Check narrow openings, moving shadows, returns and unseen geometry. Reject link persistence if it freezes visible bias or if maintenance costs more than freshly sampling active sites at matched error.
3. The first challenger keeps the renderer and receiver comparison fixed but uses fresh first hits on active receivers and a coarser directional world field for later bounces. This relieves link memory and repair at the cost of variance, probe leakage and refresh. If receiver charts themselves fail, compare sparse world bricks with screen probes under the same hidden-source and cut tests. These are bounded alternatives inside [the roadmap](ROADMAP.md), not extra milestones.
4. A screen-only solution cannot recover a never-visible lamp. Dense uniform probes pay for empty space and interpolate across partitions. A full camera tracer repeats visibility and loses history. Retain these as controls where useful. See [prior art](PRIOR_ART.md) and [failure evidence](REJECTED.md).

---

# Historical architecture notes through E31

The rest of this file records the old implementations and hypotheses. Any holds, next steps or roadmap instructions below are historical.

## 31 hardware profiles

[31](experiments/31-hardware.md) retains the world-space BVH and per-camera-pixel history from 30. The optional [Vulkan session](../../../src/rendering/offscreen/resident.go) allocates device-local storage and coherent staging, preferring host-cached staging. Initial contents transfer once. The next commands upload just the changed prefix, run the passes, download just the image and wait. A two-entry cache of prefix lengths bounds upload command reuse. A memory failure can fall back to coherent mapping before user code starts. A submission error invalidates further draws. Allocation flags and sizes are reported. GPU history is resident for the session. The compute queue is still separate from presentation.

[Profiles](../../../src/integration_testing/gi31/run.go) retain Base and Staged as two-pass controls. Full and Fast use three passes. [Primary](../../../src/rendering/gi/trace/primary.comp) records hit depth, primitive, edge guards, shadowed light and emission on reset. [Diffuse](../../../src/rendering/gi/trace/diffuse.comp) evaluates sky and up to three indirect orders. Full visits all pixels. Fast launches compact workgroups over one offset in each 2×2 block, changing offset each update and advancing the random sequence once per four updates. A change resets all four phases. [Reconstruction](../../../src/rendering/gi/trace/filtered.comp) stages a 16×16 neighborhood per 8×8 workgroup and ignores missing samples. The radius is four in Fast and drops to two in Full after eight updates. No estimator may cross the 30 geometric guards. Hard shadows remain unfiltered. Unsupported neighbors can leave thin primitives underlit until an actual sample arrives.

The [CPU trial](../../../src/integration_testing/gi31/cpu_test.go) uses four workers with TinyBVH Wide8, native AVX2 or NEON and a scalar comparison. It isolates direct illumination with CPU or Vulkan shading. This is a benchmark-only competitor without a full path integrator.

## 30 implementation

[Trace](../../../src/rendering/gi/trace/trace.go) is a separate Vulkan compute renderer. It keeps a triangle snapshot, a preorder bounding volume hierarchy and progressive pixel history. It stores no transport graph per triangle. On a changed mesh it partitions the resident triangles by centroid and replaces the hierarchy. Each node contains a forward skip index to bypass a missed subtree. Unchanged geometry survives camera and light edits. The image history resets for camera, material, geometry, illumination, render setting and mode changes. Only serial use inside the mapped callback is supported. The renderer validates extent, capacity, input values and camera before replacing a valid state. Zero-area faces are inactive.

[Path evaluation](../../../src/rendering/gi/trace/path.comp) casts a camera ray per pixel, tests visibility to the sun and individual point sources at the exact hit, and walks up to three indirect diffuse orders. A final escape test estimates sky at the last receiver. Shadow rays hit either side. The room and gallery use reflective fronts. The city uses double-sided sheets with camera-visible sky and local point lights fading from 4 to 6 m. Keep the same attenuation floor as 29. Emission is added before multiplying by receiver albedo. Throughput per channel is nonnegative and cannot increase along a diffuse path. This bounds reflected gain, without a global flux conservation claim.

[Resolve](../../../src/rendering/gi/trace/resolve.comp) leaves point, sun and emission terms unsmoothed. Sky and bounced radiance accumulate in linear space, then share a spatial weighted average over the same triangle along visibility-checked edges. Rays from the lifted receiver to its two forward neighbors on the surface plane establish those edges. Keep the edge bits until a reset. The radius falls from four to two pixels after eight samples. The interactive path pauses after 32 updates. At the 64-update cap identical requests reuse the last output.

[City](../../../src/integration_testing/gi30/city.go) materializes four pairs of buildings along a connected street route. Each of 16 rooms per building has a two-byte descriptor. The camera queries 128 resident candidates and activates the nearest 32 pairs of lights and movers. Mesh slots rotate on eviction. A reconstructed building is deterministic at a fixed time. Resident geometry stays at 864 triangles while the descriptor table grows with logical city size. Geometry outside the window contributes no visibility or lighting.

The screen quad and Android Activity both present a host copy of the Vulkan compute image. This path has no hardware ray tracing dependency. Retain 28 and 29 as alternative controls, particularly during motion. See [30 results](experiments/30-scale.md).

## 29 implementation

[Dynamic](../../../src/rendering/gi/lighting.go) accepts a fixed-size triangle array with a static prefix and mutable suffix. Albedo can change anywhere. All-zero vertex positions disable a slot. Keep identity stable across removal and return. A size change or a fixed position edit requires a new graph. Validate inputs before mutation. The solver owns its snapshots and lends its output until the next update. Use serially.

[Motion](../../../src/rendering/gi/motion.go) refits the Wide8 tree. Full repair retraces all active rows. Selective repair uses the padded union of changed faces in their old and new poses. Retrace changed receivers and paths that could cross the edit. Include escape rays, old hits and segments from the lifted hit to a candidate donor, even when the previous guard rejected it. Retest affected spatial filter edges. All descriptors are scanned. Above 2,097,152 links use full repair to bound the extra cache. The original hard limits still apply.

Each site sums separately shadowed contributions from up to 32 points and one sun with uniform sky weighted by the fraction of escaping rays. Add face emission to reflected direct light. Apply receiver reflectance once per diffuse exchange. This allows a black emitting face to light its neighbors. Any change to sources, albedo, geometry or order count starts a fresh temporal pair. Camera changes preserve the solution. Direct mode skips propagation and filtering, retaining visibility for sky and toggling.

The desktop dynamic surface refreshes the mesh synchronously on geometry changes and uploads new light samples through the atlas. The Android raster invalidates projected bins on either pose or camera changes. The [29 report](experiments/29-dynamic.md) covers the storage trade and tests. Retain the 28 entry points for static use.

## 28 implementation

[gi.New](../../../src/rendering/gi/solver.go) accepts a static world-space triangle snapshot, with the reflective front defined by its winding and both sides occluding. Rebuild after material or geometry edits. The identity draw has private face vertices carrying barycentrics, face normal and the base address of a triangular lattice. A face with n intervals stores (n+1)(n+2)/2 sites. Each site traces two cosine-weighted sets into TinyBVH once. Store a donor selected by barycentric probability on the actual hit microtriangle. Test the finite segment from the hit to the lifted donor. Missing support, back faces and escapes contribute zero.

A point-light edit retraces finite shadow segments. Store direct outgoing radiance, then for each indirect order gather the preceding order through the links, divide by the full sample count and multiply by receiver albedo once. Nonnegative gains have row sum at most the receiver reflectance per channel. The finite order cap is five. There is no global flux conservation claim. The first frame uses half the directions, the second accumulates the remaining estimate with sample-count weighting. A changed lamp or bounce count discards history immediately. The static camera-independent solution survives cuts. Two optional spatial exchanges use visibility-checked edges, area weights and an indirect contrast guard. They leave direct light intact. The signal has no dependence on future frames or offline references.

[Desktop](../../../src/rendering/gi/surface/surface.go) uses the engine's opaque material, an RGB plus shared exponent atlas and a fragment lookup in one of the two possible microtriangles. The mesh, texture and program live in host caches. Destroy the draw instance with its entity. Only upload changes synchronously. [Android](../../../src/rendering/gi/raster/raster.go) uses the same solver with a Kaiju offscreen Vulkan compute pass, projected triangle bins and perspective interpolation. The Activity displays the resulting ARGB bitmap. Its single outstanding request bounds buffering. The mapped GPU view expires at callback exit. Both apply the same display transform. Direct-only skips transfer and filtering. Feature setup is opt-in and leaves unrelated material paths unchanged.

Rooms require 9,792 sites. The solver refuses more than 262,144 sites or 16,777,216 links before allocating. Reject invalid mesh requests and keep the caller's ordinary drawing. Invalid lights return black. Do not assume the face lattice is a shipping scalability solution. The E27 failures still apply, particularly when a partition cuts between adjacent shading sites. No learned or screen-space-only lighting estimator was needed to establish the baseline.

## Archived research and invariants

The hypotheses below document earlier decisions. The [current roadmap](ROADMAP.md) supersedes their sequencing.

The research code lives in [gilab](../../../src/integration_testing/gilab). Frozen v1 is E17 Visibility as selected at E20. The mesh fixture uses triangle instances, TinyBVH, dot-product cosine sampling, bounded surface storage, fine and persistent lighting layers, and a five-bounce reference. E26 indexes visibility. Its region graph corrects a fine solver that still visits thousands of histories.

## Generation two hypothesis

For fixed diffuse transport, outgoing light satisfies L = D + T L. D is reflected direct radiance. T includes geometry, visibility and the receiver's reflectance. An equivalent irradiance convention puts donor albedo into T and applies the final albedo at lookup. Do not apply albedo twice. Exact change obeys ΔL = ΔD + ΔT L_old + T_new ΔL. A truncated bounce series and a compressed matrix approximate this model. Never build a dense global inverse.

Evaluate stored transport as the main solve. Compare local surface rows with coarser distant exchange, a competing compressed response and a hybrid retaining accurate fine-path measurements where aggregation fails. Keep camera sampling separate from transport whenever possible. Bound storage by the working region. Treat escaped energy as zero in closed-sky fixtures. Never renormalize lost or blocked paths into extra light. Check sample validity at visibility discontinuities. A change to geometry or materials must invalidate derived data or explicitly use a safe rebuild.

Measure construction at runtime with no external bake. A later optional serialized operator may move this work offline. E28 tackles reversible dynamic overlays and E29 many-source injection. Design contiguous stages for NEON/AVX or persistent compute buffers, then prove the allocation with measured work and end-to-end cost. TinyBVH already supplies SIMD intersections. No assumption that Go transport loops are vectorized.

## After E27

Keep the tested operators as controls in [meshgi](../../../src/integration_testing/gilab/meshgi/operator27.go). The [diagnostic](../../../src/integration_testing/gilab/meshgi/resolve27_test.go) evaluates a sampled hit with its own direct term plus the donor's remaining radiance after removing the donor's direct term. With a missing donor the tail is zero. This avoids double counting. It improves the side and oblique views in two reference streams. The next architecture should share this first-bounce information over visible regions, account for hidden receivers and measure approximation error separately from coverage and lag. No candidate is enabled in the shipping renderer.

## Fixed layer outcome

[First-hit alternatives](experiments/fixed-layer.md) share a world grid for incoming light. The first term F includes lamp illumination reflected by the first hit, before final receiver albedo. Propagate F four more times with a cosine operator containing each donor albedo. Preserve zeros for escapes and unsupported paths. Apply the final receiver albedo once. Reuse the texture across camera changes only while the lighting and layout are invariant. The test fixture rebuilds on geometry or screen change.

Separate two requirements in the next design. Hidden reflectors need stable energy transfer on connected mesh surfaces, including both sides of thin partitions. Visible receivers need accurate location, normal and material at the actual hit. Test per-order energy and visibility independently before combining them. Keep arbitrary hit lookup and include off-screen paths even with screen-assisted display. The high-sample diagnostic in visiblefirst_test.go is an offline intervention only.

## Split transport and display

[Split evaluation](experiments/split.md) provides connected and oriented mesh strata, position/normal clusters and a separate receiver. Keep the first term and orders two through five observable. A visible hit can gather reflected direct plus the donor's first four indirect terms. Multiplying by the receiver reflectance exactly once yields five orders. Cache escapes as zeros. The GPU variant consumes one static visibility snapshot and rebuilds after geometry edits. It is an opt-in test, with no production binding.

The next hypothesis is that the later response can be represented as bounded, local maps from a small set of incident lighting coefficients to many oriented receiver values. Test the sum of orders against independent input illuminations before building an online update. Preserve sparse high-frequency detail where a map fails. Require accurate direct visibility, positivity, area-weighted exchange and independent measurements of transient and resident workspace. Avoid dense global inversion.

## Bounded response

[Experiments and implementation](experiments/response.md) retain three CPU families as controls, plus two desktop source-space interventions. Factor uses a positive matrix polynomial on local groups. Directional integrates spherical samples at free-space probes. Exchange couples the former with oriented visible-area allocation. The finite source table interpolates positive radiance between lamp positions and uses the same oriented receiver layout. None of these changes the production renderer.

Keep source continuity and receiver continuity as separate hypotheses. A valid lamp position does not imply that the surrounding interpolation corners are in the same room. Testing visibility can prevent cross-wall assignment while removing needed weight. Measure this loss. The new source-space result depends strongly on accurate receiver positions. Expose loss from visibility, angular approximation, spatial reconstruction and storage separately, with an exact-hit control and held-out camera changes.

## Verified path reuse

[Path kernels](experiments/reuse.md) store sampled geometry, visibility and outgoing order sums. Distinguish transport visibility, source interpolation visibility and final receiver support. A successful test at one stage gives no guarantee about the next. Segment checks are necessary for the demonstrated divider. Full visibility to a single point is also insufficient to represent a partially obscured area.

For the next estimator, represent the reflecting footprint with orientation, extent, reflectance and outgoing radiance per order. At a receiving point integrate projected solid angle over the visible subset. The cosine-weighted hemisphere has unit mass after dividing by pi. Do not count overlapping projected footprints twice or replace missing mass. Reuse the same transfer measure across orders when geometry is unchanged. First compare to known uniform emitters and high-sample donor radiance. Charge visibility, clustering, storage and refinement. A representative point with a binary visibility bit repeats the earlier flux failure.

## Integrated area

[The area experiment](experiments/area.md) provides a nearest-hit integral, a clipped solid-angle control and an independent projected-disk reference. The guarded table is fixed to the exact hit set. It may move the lamp, but changes to geometry, material, receiving points or screens require new visibility and donor data. Pool only within one oriented subtriangle and test the segment to the replacement. This prevents the measured wall leak. A segment along the face still cannot certify identical visible solid angles.

The next representation must amortize *visibility* across receivers before evaluating outgoing light. Projecting a bundle of rays onto a plane gives a shared area measure for surfaces perpendicular to the bundle. Preserve projected overlap and orientation on both sides when transferring between adjacent depth layers. Charge edge refinement, overlapping occluders, missing support, changes to those layers and real shaded lookup. Test lamp visibility separately. Keep both per-order and final response observable.

## Shared visibility

[Solvers and data](experiments/shared.md) separate the angular quadrature, the world depth layers, source footprints and receiver addresses. Safe64 builds one hierarchy per lamp without camera input and verifies subfootprints. Its exact visibility work is too expensive on mobile. Preserve the independent first-term reference. With precomputed samples, distinguish continuum response at actual hits from sparse value interpolation. Treat near-wall lost signal as a failure even when the far side stays black.

For the next representation encode unit-light response before quantization. Apply the lamp spectrum after decoding. Model spatial and source variation jointly over connected surfaces, preserve high-frequency residuals, and explicitly charge unsupported regions and changes of visibility. Require a measured runtime-only path. Offline resident data can establish a feasibility ceiling.

## Regional response

[The regional study](experiments/regional.md) separates a camera-independent address from the variation in incident radiance with source position. A compact 3-bit index and a tree of adaptive leaf replacements both interpolate a 3D grid. A single gain shared across source positions fails when a shadow moves through the subtriangle. A reachability test can remove sealed leaks and also reject all valid light under a partial shadow. Explicit source charts with clear edges are useful for known partitions. Count private fine records when connections fail.

For the next decision retain a bounded list of active lighting addresses, decouple the lighting update from full-resolution shading and test what the renderer can observe at runtime. A missing off-screen observation cannot be inferred reliably from two identical images with different hidden sources. Use current direct lighting plus independent world measurements. Preserve the high-sample synthetic references exclusively for scoring. Keep learned weights independent of every evaluation scene.
