"""Create a fresh private R8 SDK copy, or audit its inputs and launch logs.

Run from the repository root. The original game data remains byte-identical.

    python -B tools/gi-production/retention.py --audit
    python -B tools/gi-production/retention.py .cache/gi-retention-proof
    cd .cache/gi-retention-proof/gallery/src
    go build -tags=surfacegi,uniformmaps -o ../build/game.exe ./
    cd ../kaiju
    go test -tags=surfacegi,uniformmaps -count=1 -run ^TestRetention ./rendering

Use a fresh process for each standard AFTERLIGHT_CAPTURE or AFTERLIGHT_MEASURE
launch. Save stderr and stdout. Check each log with --check LOG --route ROUTE
--mode MODE. Use the unmodified measure.py reader for timing CSVs as well.
Default output never omits a draw. Use --reuse with a new output directory
to build the opt-in challenger. Check capture logs with --reuse --check LOG
--route ROUTE --mode MODE. For timed runs add --csv FILE. The reuse validator
joins every real timestamp sample to the corresponding CSV row. Keep the
ordinary timing reader unchanged for all other builds.
"""
import argparse
import base64
from collections import Counter
import csv
import hashlib
import json
from pathlib import Path
import re
import shutil
import struct

from kaiju_cache import CACHE_ROOT

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
SOURCE = CACHE_ROOT / "gi-bary8/gallery"
RENDERER = "kaiju/rendering"
GAMEPLAY = "src/gameplay"
GAME_DATA = "0a7c918b309134dbcfe1515f943c92dd5c9b6f723f26b2453390ee05eef9b174"
RENDER_HASH = "b3c4191432f44737eaaca639e6db756627837844c2f2af98876069e10a8363f0"
MODULES = {
    "Vertex": "325222afb4307b40bde9ba5dc76d4851e048eb35b588a54ae338891975cf0bad",
    "Fragment": "3e151dc729df488ecfc55324cdb1aeeaeed847f9357348a895d9e54eb328b9af",
}


def require(condition, message):
    if not condition:
        raise ValueError(message)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def module_proof(stage, data):
    """Inspect the pinned binaries. This is not a general SPIR-V verifier."""
    require(digest(data) == MODULES[stage], f"unreviewed {stage} SPIR-V")
    words = struct.unpack(f"<{len(data)//4}I", data)
    ops = []
    i = 5
    while i < len(words):
        n = words[i] >> 16
        require(0 < n <= len(words)-i, "invalid instruction size")
        ops.append((words[i] & 65535, words[i+1:i+n]))
        i += n
    # Pinned modules only use OpAccessChain for indexed pointers. Verify
    # all OpStore destinations, descriptor bindings and global member reads.
    variables = {v[1]: v[2] for op, v in ops if op == 59}
    pointers = {v[1]: v[2] for op, v in ops if op == 65}
    stores = [variables[pointers.get(v[0], v[0])] for op, v in ops if op == 62]
    require(set(stores) <= {3, 7}, "store outside Output or Function")
    require(not any(op in {63, 64, 99} or 227 <= op <= 242 for op, v in ops), "side effect")
    builtins = [v[2] for op, v in ops if op == 71 and v[1] == 11]
    require(builtins == ([42] if stage == "Vertex" else []), "unexpected builtin")
    bindings = {v[2]: v[0] for op, v in ops if op == 71 and v[1] == 33}
    expected = {0, 12} if stage == "Vertex" else {0, 1, 2, 3, 8, 12}
    require(set(bindings) == expected, "unexpected bindings")
    ubo = bindings[0]
    constants = {v[1]: v[2] for op, v in ops if op == 43}
    fields = sorted({constants[v[3]] for op, v in ops if op == 65 and v[2] == ubo})
    pointer = next(v[0] for op, v in ops if op == 59 and v[1] == ubo)
    block = next(v[2] for op, v in ops if op == 32 and v[0] == pointer)
    require((72, (block, 6, 35, 284)) in ops and 6 not in fields, "global clock dependency")
    require(all(op in {43, 59, 65, 71} for op, v in ops if ubo in v), "indirect global access")
    return dict(sha256=digest(data), bytes=len(data), bindings=sorted(bindings),
                fields=fields, stores=sorted(stores), builtins=builtins)


def audit():
    require(digest((SOURCE / "build/game.dat").read_bytes()) == GAME_DATA, "R8 game.dat changed")
    h = hashlib.sha256()
    for f in sorted((SOURCE / RENDERER).glob("*.go")):
        if not f.name.endswith("_test.go"):
            h.update(f.name.encode() + b"\0" + hashlib.sha256(f.read_bytes().replace(b"\r\n", b"\n")).digest())
    require(h.hexdigest() == RENDER_HASH, "R8 SDK changed, review the new renderer before use")
    materials = sorted((SOURCE / "Content/Finishes").glob("*.material"))
    require(len(materials) == 4, "expected the four R8 finishes")
    modules = {}
    for f in materials:
        d = json.loads(f.read_text(encoding="utf8"))
        require(d["RenderPass"] == "opaque.renderpass" and d["ShaderPipeline"] == "basic.shaderpipeline",
                f"unexpected pipeline for {f}")
        program = d["Program"]["UniformSurface"]
        for stage in MODULES:
            modules[stage] = module_proof(stage, base64.b64decode(program[stage], validate=True))
    return dict(renderer=h.hexdigest(), game_dat=GAME_DATA, modules=modules)


def changes(reuse=False, android_present=False):
    """Prepare every replacement in memory before creating the output."""
    files = {}

    def edit(name, text, replacement, count=1):
        key = f"{GAMEPLAY if name in ('capture.go', 'scene_counters.go') else RENDERER}/{name}"
        body = files.get(key)
        if body is None:
            body = (SOURCE / key).read_text(encoding="utf8")
        require(body.count(text) == count, f"{key} expected {count} matches for {text!r}")
        files[key] = body.replace(text, replacement)

    def after(name, text, addition, count=1):
        edit(name, text, text + "\n" + addition, count)

    def before(name, text, addition):
        edit(name, text, addition + "\n" + text)

    for name in ("retention.go", "retention_test.go"):
        key = f"{RENDERER}/{name}"
        require(not (SOURCE / key).exists(), f"unexpected pre-existing file {key}")
        files[key] = (HERE / "testdata" / (name + ".txt")).read_text(encoding="utf8")
    for sha in MODULES.values():
        require(sha in files[f"{RENDERER}/retention.go"], "runtime shader identity drift")

    after("gpu_device.go", "type GPUDevice struct {", "\tretention opaqueRetention")
    after("render_id.vk.go", "type ShaderId struct {", "\tretention uint64")
    after("gpu_device_shader_vulkan.go", "\tshader.RenderId.selectionFree = false",
          "\tshader.RenderId.retention = 0")
    before("gpu_device_shader_vulkan.go", "\tshader.cleanup = runtime.AddCleanup(shader, func(state ShaderCleanup) {",
           "\tshader.RenderId.retention = retentionPipeline(shader, vMem, fMem)")
    after("gpu_device_vulkan.go", '\tdefer tracing.NewRegion("Vulkan.readyFrameImpl").End()',
          "\tg.retention.begin()")
    before("drawing.go", "\tfor _, step := range d.plan {\n\t\trp := d.renderPassGroups[step.group].renderPass",
           "\tdevice.retentionPlanFor(d, views, hasShadows)")
    draw = "gpu_device_drawing_vulkan.go"
    before(draw, "\trenderPass.beginNextSubpass(g, ext, clears, &g.geometry.compute)",
           "\tg.retentionDrawPass(renderPass, view, layerMask, drawings, viewMaterials, doDrawings, ext, clears, shadows)")
    # Any descriptor preparation failure invalidates the entire predecessor.
    edit(draw, "g.passes.shadowFailed = true", 'g.retention.reject("descriptor")\n\t\t\tg.passes.shadowFailed = true', 5)
    after(draw, "\tg.TransitionImageLayout(&swapChain.Images[idxSF], gpu_types.ImageLayoutPresentSrc,\n"
          "\t\tgpu_types.ImageAspectColorBit, gpu_types.AccessTransferWriteBit, cmd)",
          "\tg.retention.finishBlit(len(g.Painter.writtenCommands))")
    after("gpu_device_vulkan.go", "\tres := vk.QueuePresent(vk.Queue(g.LogicalDevice.presentQueue), &scratch.present)",
          "\tg.retentionPresented(res == vulkan_const.Success)")
    before("queued_command_submitter_vulkan.go", "\tdefer func() {\n\t\ts.device.submission.info = vk.SubmitInfo{}",
           '\tif options.waitForFence {\n\t\ts.device.retention.reject("partial_submit")\n\t}')
    after("queued_command_submitter_vulkan.go", "\t\tif !submitted {", '\t\t\ts.device.retention.reject("submit")')
    after("gpu_logical_device.go", '\tdefer tracing.NewRegion("GPULogicalDevice.RemakeSwapChain").End()',
          '\tdevice.retention.reject("resize")')
    after("vk_render_pass.go", "func (p *RenderPass) Recontstruct(device *GPUDevice) error {",
          '\tdevice.retention.reject("reconstruct")')
    # A borrowed texture can write without advancing its owner's revision.
    # Count the actual copy even if the queued wrapper no longer exists.
    after("gpu_image_write_ring_vulkan.go", "\t\tpw.texture.contentRevision++", "\t\tg.retention.writes++")
    after("gpu_device_texture.go", '\tdefer tracing.NewRegion("GPUDevice.GenerateMipMaps").End()',
          "\tg.retention.writes++")
    after("gpu_painter_vulkan.go", "\tif len(g.computeTasks) == 0 {\n\t\treturn\n\t}",
          '\tdevice.retention.reject("compute")')
    after("gpu_timing_vulkan.go", "type GPUFrameTiming struct {", "\tRetentionProof string")
    after("gpu_timing_vulkan.go", "type gpuQuerySlot struct {", "\tretention string")
    after("gpu_timing_vulkan.go", "\tsample.SelectionFreeScenes = slot.selectionFreeScenes",
          "\tsample.RetentionProof = slot.retention")
    # Timing samples are already complete before reportSceneCounters runs.
    after("scene_counters.go", "\t\tfor i := range samples {",
          '\t\t\tproof := fmt.Sprintf("AFTERLIGHT_RETENTION %s %s sequence %d %s %d 0", Route, Mode, '
          'samples[i].Sequence, samples[i].RetentionProof, rendering.RetentionKeyBytes)\n'
          '\t\t\tif Measure == "log" {\n\t\t\t\tlogging.ExtPlatformLogInfo(proof)\n'
          '\t\t\t} else {\n\t\t\t\tfmt.Fprintln(os.Stderr, proof)\n\t\t\t}')
    after("capture.go", "\t\t\t\tpixels, err = g.ScreenshotRGBA()",
          '\t\t\t\tfmt.Fprintf(os.Stderr, "AFTERLIGHT_RETENTION %s %s tick %d %s %d 0\\n", '
          'Route, Mode, tick, g.RetentionProof(), rendering.RetentionKeyBytes)')
    if reuse:
        for name in ("retention_reuse.go", "retention_reuse_test.go"):
            files[f"{RENDERER}/{name}"] = (HERE / "testdata" / (name + ".txt")).read_text(encoding="utf8")
        proof = "retention.go"
        edit(proof, "// Private Vulkan experiment. There is deliberately no draw bypass in this version.",
             "// Private Vulkan experiment with independently checked reuse.")
        after(proof, "type opaqueRetention struct {", "\treused, checked, lastReused, presented bool")
        after(proof, "func (r *opaqueRetention) reject(reason string) {",
              '\tr.disallowPending(reason)')
        after(proof, "func (r *opaqueRetention) begin() {",
              '\tr.disallowPending("abandoned")\n\tr.checked = false')
        edit(proof, "!selectionClearPass(p, []*RenderPass{p})", "!retentionStored(p) || !selectionClearPass(p, []*RenderPass{p})")
        edit(proof, "len(g.Painter.writtenCommands) != 2", "len(g.Painter.writtenCommands) != r.commandCount(2)")
        edit(proof, "commands != 4", "commands != r.commandCount(4)")
        after(proof, "\tif r.phase == retentionCombine {",
              "\t\tg.retentionCombineInputs(drawings, active)\n\t\tif r.phase == retentionRejected {\n\t\t\treturn\n\t\t}")
        before(proof, "\tif !success || r.phase != retentionPresent {",
               '\tif r.reused && (!r.checked || !r.exactHit()) {\n\t\tr.reject("unverified")\n\t}')
        after(proof, "\tr.last = r.result",
              "\tr.lastReused, r.presented, r.reused = r.reused, success, false")
        after(proof, "\t\tt.active.retention = r.last",
              "\t\tt.active.reused, t.active.presented = g.RetentionReused(), success")
        after(draw, "\tg.retentionDrawPass(renderPass, view, layerMask, drawings, viewMaterials, doDrawings, ext, clears, shadows)",
              "\tif g.reuseOpaque(renderPass) {\n\t\treturn\n\t}")
        before(draw, "\tfor i := range draws[0].instanceGroups {\n\t\tmi := draws[0].instanceGroups[i].MaterialInstance",
               '\tif g.retention.reused {\n\t\tdefer g.beginGPUTiming(cmd.buffer, "retained-inputs").end()\n\t}')
        after("gpu_device.go", "\tif !g.LogicalDevice.SwapChain.IsValid() || len(g.Painter.writtenCommands) == 0 {",
              '\t\tg.retention.reject("no_swap")')
        before("gpu_device_vulkan.go", "\tif t != nil && t.active != nil {\n\t\tt.active.cpu.Record = t.checkpoint()",
               "\tg.retentionCheckSubmit()")
        after("gpu_timing_vulkan.go", "\tRetentionProof string", "\tRetentionReused int\n\tRetentionPresented bool")
        after("gpu_timing_vulkan.go", "\tretention string", "\treused int\n\tpresented bool")
        after("gpu_timing_vulkan.go", "\tsample.RetentionProof = slot.retention",
              "\tsample.RetentionReused, sample.RetentionPresented = slot.reused, slot.presented")
        edit("capture.go", 'AFTERLIGHT_RETENTION %s %s tick %d %s %d 0\\n", '
             'Route, Mode, tick, g.RetentionProof(), rendering.RetentionKeyBytes)',
             'AFTERLIGHT_REUSE %s %s tick %d %s %d %d %t\\n", '
             'Route, Mode, tick, g.RetentionProof(), rendering.RetentionKeyBytes, g.RetentionReused(), g.RetentionPresented())')
        edit("scene_counters.go", 'proof := fmt.Sprintf("AFTERLIGHT_RETENTION %s %s sequence %d %s %d 0", Route, Mode, '
             'samples[i].Sequence, samples[i].RetentionProof, rendering.RetentionKeyBytes)',
             '''s := &samples[i]
			proof := fmt.Sprintf("AFTERLIGHT_REUSE %s %s sequence %d %s %d %d %t %d %d %d",
				Route, Mode, s.Sequence, s.RetentionProof, rendering.RetentionKeyBytes, s.RetentionReused,
				s.RetentionPresented, s.Duration.Nanoseconds(), s.Dropped, s.SelectionFreeScenes)
			for _, p := range s.Passes[:s.Count] {
				proof += fmt.Sprintf(" %s=%d", p.Name, p.Duration.Nanoseconds())
			}''')
    if android_present:
        require(reuse, "same-extent presentation trial requires --reuse")
        # This compositor can report SUBOPTIMAL on every frame. Mirror
        # the engine's swapchain policy and label each actual occurrence.
        edit("gpu_device_vulkan.go", "g.retentionPresented(res == vulkan_const.Success)",
             """if res == vulkan_const.Suboptimal {
            w,h := window.GetDrawableSize()
            extent := g.LogicalDevice.SwapChain.Extent
            same := w > 0 && h > 0 && int32(w) == extent.Width() && int32(h) == extent.Height()
            if t != nil && t.active != nil { t.active.sameExtent = same }
            g.retentionPresented(same)
        } else {
            if t != nil && t.active != nil { t.active.sameExtent = false }
            g.retentionPresented(res == vulkan_const.Success)
        }""")
        after("gpu_timing_vulkan.go", "\tpresented bool", "\tsameExtent bool")
        after("gpu_timing_vulkan.go", "\tsample.RetentionProof = slot.retention",
              '\tif slot.sameExtent { sample.RetentionProof = "same_extent_" + sample.RetentionProof }')
        after("scene_counters.go", '\t"os"', '\t"time"')
        before("scene_counters.go", "\t\t\t\tlogging.ExtPlatformLogInfo(proof)",
               "\t\t\t\tif i%8 == 0 { time.Sleep(5*time.Millisecond) }")
    return files


def check(log, route, mode):
    require(route and mode, "specify --route and --mode for --check")
    rows = []
    for line in log.read_text(encoding="utf8", errors="strict").splitlines():
        if "AFTERLIGHT_RETENTION " not in line:
            continue
        row = line.split("AFTERLIGHT_RETENTION ", 1)[1].split()
        require(len(row) == 7 and row[:2] == [route, mode], f"unexpected record {line}")
        _, _, kind, number, reason, size, reused = row
        require(16224 <= int(size) <= 65536 and reused == "0", "key overflow or unexpected reuse")
        require(re.fullmatch("[a-z_]+", reason), "missing or invalid proof")
        rows.append((kind, int(number), reason, int(size)))
    require(rows and len({(k, n) for k, _, _, n in rows}) == 1, "missing or mixed proof records")
    kind = rows[0][0]
    if kind == "sequence":
        expected = range(33, 153)
    else:
        require(kind == "tick", "unknown proof record")
        expected = {"idle": [12], "tour": range(10, 373), "door": range(10, 161)}[route]
    require([i for _, i, _, _ in rows] == list(expected), "missing, duplicated or shifted records")
    counts = Counter(reason for _, _, reason, _ in rows)
    print(json.dumps(dict(route=route, mode=mode, kind=kind, key_bytes=rows[0][3], frames=len(rows),
                          decisions=counts, reused=0), sort_keys=True))
    if route == "idle":
        require(counts["hit"] == len(rows), "missed warmed idle frames")
    if route == "tour":
        require(not counts["hit"] and counts["globals"] == len(rows),
                "unexpected motion hit or missing complete key comparison")
    if route == "door" and kind == "tick":
        for _, tick, reason, _ in rows:
            if tick in (41, 81, 121):
                require(reason != "hit", "door reused a changed pose")


def timing_rows(path, route, mode):
    """Retain the ordinary reader's checks except for the separately proven zero."""
    lines = path.read_text(encoding="utf8").splitlines()
    require(len(lines) == 122, "expected one header, column names and 120 timing rows")
    header = re.fullmatch(rf"# mode={re.escape(mode)} route={re.escape(route)} size=1280x720 raster=1280x720 "
                          r"elapsed_ns=(\d+) timestamp_ns=(\S+) bits=(\d+) gpu=(.+)", lines[0])
    require(header and 0 < float(header[2]) < float("inf") and 0 < int(header[3]) <= 64, "invalid GPU timing header")
    require(lines[1] == "tick,ns,sequence,gpu_ns,dropped,record_ns,present_ns,pacing_ns,opaque_ns",
            "unexpected timing columns")
    rows = []
    for i, raw in enumerate(csv.DictReader(lines[1:])):
        require(None not in raw and all(v and v.isdecimal() for v in raw.values()), "malformed timing row")
        r = {k: int(v) for k, v in raw.items()}
        require(r["tick"] == 34+i and r["sequence"] == 33+i and not r["dropped"] and not r["pacing_ns"] and
                min(r["ns"], r["gpu_ns"]) > 0, f"invalid timing row {i}")
        rows.append(r)
    require(len(rows) == 120 and sum(r["ns"] for r in rows) == int(header[1]), "bad interval sum or sample count")
    return lines, rows


def check_reuse(log, route, mode, csv_path=None, *, report=True):
    """Bind each claimed reuse to the completed GPU sample or captured tick."""
    require(route in ("tour", "idle", "door") and mode in ("off", "lookup", "shared", "shared-indirect"),
            "require explicit --route and --mode")
    text = log.read_text(encoding="utf8")
    require(not any(s in text for s in ("AFTERLIGHT_RETENTION", "AFTERLIGHT_INVALID", "panic:", "fatal error:",
                                       '"level":"ERROR"', "# skipped tick")), "failed or mixed diagnostic")
    lines = text.splitlines()
    rows = []
    if csv_path:
        source, rows = timing_rows(csv_path, route, mode)
        require(sum("AFTERLIGHT_SCENES frames=120 selection_free=120" in line for line in lines) == 1,
                "incomplete selection proof")
        expected = list(range(33, 153))
    else:
        expected = {"idle": [12], "tour": list(range(10, 373)), "door": list(range(10, 161))}[route]
    records = [line.split("AFTERLIGHT_REUSE ", 1)[1].split() for line in lines if "AFTERLIGHT_REUSE " in line]
    require(len(records) == len(expected), "missing or duplicated proof, supply --csv for timed runs")
    key_sizes, decisions, totals, counts = set(), Counter(), Counter(), Counter()
    for i, parts in enumerate(records):
        require(len(parts) >= 8 and parts[:3] == [route, mode, "sequence" if rows else "tick"],
                f"wrong mode, route or record kind at row {i}")
        num, reason, key, reuse, presented = parts[3:8]
        if rows and reason.startswith("same_extent_"):
            require(" gpu=Adreno " in source[0], "unexpected same-extent platform")
            reason = reason.removeprefix("same_extent_")
        require(int(num) == expected[i] and 16224 <= int(key) <= 65536, f"bad identity or key size at {i}")
        key_sizes.add(int(key))
        require(presented == "true" and reuse == ("1" if reason == "hit" else "0"),
                f"missing present or unproven reuse at {num}")
        hit = reuse == "1"
        # The host interval ends one tick after its GPU submission. Match
        # pose changes to GPU sequence, or directly to recorded capture tick.
        tick = int(num)
        if route == "idle":
            require(hit, f"missed idle frame {num}: {reason}")
        elif route == "tour":
            require(reason == "globals", f"missing complete motion comparison at {num}: {reason}")
        else:
            require(reason in {"cold", "reject_opaque", "globals", "draw", "resources", "count", "hit"} and
                    (tick not in {41, 81, 121} or not hit), f"invalid door proof at {num}: {reason}")
        decisions[reason] += 1
        if not rows:
            require(len(parts) == 8, "unexpected capture record")
            continue
        r = rows[i]
        require(len(parts) >= 14 and parts[8:11] == [str(r["gpu_ns"]), "0", "1"],
                f"query identity, drops or selection mismatch at {num}")
        passes = {}
        for entry in parts[11:]:
            name, _, ns = entry.partition("=")
            require(name not in passes and ns.isdecimal() and int(ns) > 0, f"invalid query {entry} at {num}")
            passes[name] = int(ns)
            totals[name] += int(ns)
            counts[name] += 1
        required = ["retained-inputs" if hit else "opaque", "combine", "blit"]
        if not hit and route == "door" and "sky_visibility" in passes:
            required.insert(0, "sky_visibility")
        require(list(passes) == required and passes.get("opaque", 0) == r["opaque_ns"],
                f"query order, count or opaque duration mismatch at {num}")
    require(len(key_sizes) == 1, "mixed key sizes")
    if rows and any(line.startswith("AFTERLIGHT_SESSION ") for line in lines):
        # Android raw logs carry the entire CSV and pass totals. Use the final
        # request only if it is unique. The session runner also checks its token,
        # launch identity, dimensions, receiver, light state and APK metadata.
        require([line.removeprefix("AFTERLIGHT ") for line in lines if line.startswith("AFTERLIGHT ")] == source,
                "phone log differs from timing file")
        summaries = [json.loads(line.removeprefix("AFTERLIGHT_PASSES ")) for line in lines
                     if line.startswith("AFTERLIGHT_PASSES ")]
        require(len(summaries) == 1, "missing or duplicate pass report")
        summary = summaries[0]
        require(summary["Frames"] == 120 and summary["GPU"] == sum(r["gpu_ns"] for r in rows)
                and summary["PassNS"] == sum(totals.values()) and
                summary["Passes"] == {k: {"Count": counts[k], "NS": total} for k, total in totals.items()},
                "pass totals disagree with individual query records")
    if report:
        print(json.dumps(dict(route=route, mode=mode, key_bytes=key_sizes.pop(), frames=len(records),
                              decisions=decisions, reused=decisions["hit"], query_ns=totals), sort_keys=True))
    return rows


def install_session_reader(session):
    """Call in a dedicated process after importing android/session.py.

    Use the standard short session only with --receiver temporal16 --size 720p
    and --routes tour idle. The replacement readers never accept a plain CSV.
    No files are patched. Existing launch and manifest checks stay in place.
    """
    def read(path):
        log = path.with_suffix(".log")
        text = log.read_text(encoding="utf8")
        matches = re.findall(r"^AFTERLIGHT_SESSION (\S+)$", text, re.MULTILINE)
        require(len(matches) == 1, "expected one phone session")
        action, mode, route, receiver, n, token = matches[0].split(":")
        require((action, receiver, n) == ("short", "temporal16", "6") and route in ("tour", "idle") and
                text.splitlines().count("AFTERLIGHT_DONE " + token) == 1, "wrong or incomplete session")
        return check_reuse(log, route, mode, path, report=False)

    ordinary_passes = session.validate_passes

    def validate(ticks, stats):
        # check_reuse has already matched every sample and the complete pass
        # summary. A fully retained block has no opaque entry to index.
        if "opaque" in stats["Passes"]:
            return ordinary_passes(ticks, stats)
        names = stats["Passes"]
        require(len(ticks) == stats["Frames"] == 120 and
                all(t["tick"] == i+34 and t["sequence"] == i+33 and t["opaque_ns"] == 0
                    for i, t in enumerate(ticks)) and
                stats["GPU"] == sum(t["gpu_ns"] for t in ticks) and
                set(names) == {"retained-inputs", "combine", "blit"} and
                all(p["Count"] == 120 and p["NS"] > 0 for p in names.values()) and
                stats["PassNS"] == sum(p["NS"] for p in names.values()), "invalid retained timing block")

    session.measure.read = read
    session.validate_passes = validate


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("out", nargs="?", type=Path)
    parser.add_argument("--check", type=Path)
    parser.add_argument("--route", choices=("idle", "tour", "door"))
    parser.add_argument("--mode", choices=("off", "lookup", "shared", "shared-indirect"))
    parser.add_argument("--audit", action="store_true")
    parser.add_argument("--android-present", action="store_true",
                        help="Record suboptimal presentation only with unchanged drawable dimensions")
    parser.add_argument("--reuse", action="store_true", help="Opt in to the private draw bypass or validate that build")
    parser.add_argument("--csv", type=Path, help="Matched reuse timing CSV for --check")
    args = parser.parse_args()
    require(sum(map(bool, (args.check, args.out, args.audit))) == 1, "specify OUT, --audit or --check LOG")
    require(not args.csv or args.check and args.reuse, "--csv requires --reuse --check")
    if args.check:
        if args.reuse:
            check_reuse(args.check, args.route, args.mode, args.csv)
        else:
            check(args.check, args.route, args.mode)
        return
    manifest = audit()
    manifest["reuse"] = args.reuse
    manifest["android_present"] = args.android_present
    files = changes(args.reuse, args.android_present)
    manifest["files"] = {key: digest(text.encode()) for key, text in files.items()}
    if args.audit:
        print(json.dumps(manifest, indent=2))
        return
    out = args.out.resolve()
    require(not out.is_relative_to(SOURCE.resolve()), "output inside the source")
    out.mkdir(parents=True, exist_ok=False)
    dst = out / "gallery"
    shutil.copytree(SOURCE, dst, ignore=shutil.ignore_patterns("*.exe"))
    for key, text in files.items():
        (dst / key).write_text(text, encoding="utf8", newline="\n")
    require(digest((dst / "build/game.dat").read_bytes()) == GAME_DATA, "game.dat changed")
    (out / "retention.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf8")
    print(dst)


if __name__ == "__main__":
    main()
