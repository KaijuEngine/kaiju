"""Private R8 Vulkan experiment. Reuse both stored passes on exact stationary frames.

    python -B tools/gi-production/combined_retention.py --audit
    python -B tools/gi-production/combined_retention.py OUT [--android-present]
    python -B tools/gi-production/combined_retention.py --check LOG --route idle --mode shared [--csv CSV]
    python -B tools/gi-production/combined_retention.py --measure DEST --game EXE
    python -B tools/gi-production/combined_retention.py --measure DEST/blocks.zip
    python -B tools/gi-production/combined_retention.py --phone short --serial SERIAL --apk APK --output DIR

From OUT/gallery/kaiju run go test -tags=surfacegi,uniformmaps -count=1 -run ^TestRetention ./rendering.
"""
import argparse
from collections import Counter
import json
from pathlib import Path
import shutil
import struct
import sys

import late_retention as late
from late_retention import base, digest, require

capture_check = base.check_reuse


MODULES = {
    "vert": "7d46bcbd51fc000892b49294a710bca09991f3127ed4575e8ee8a60c3ccc17fe",
    "frag": "5e6ad490e4e0fa681e6bb1f785fab6a9399ddc1caae5c73a44e8701a2b8867d1",
}


def module(stage):
    """Pinned stock shaders. Verify stores, indexed reads and absence of the global clock."""
    data = (base.SOURCE / f"database/stock/combine.{stage}.spv").read_bytes()
    require(digest(data) == MODULES[stage], "changed composite shader")
    words = struct.unpack(f"<{len(data)//4}I", data)
    ops, i = [], 5
    while i < len(words):
        n = words[i] >> 16
        require(0 < n <= len(words)-i, "invalid instruction size")
        ops.append((words[i] & 65535, words[i+1:i+n]))
        i += n
    variables = {v[1]: v[2] for op, v in ops if op == 59}
    pointers = {v[1]: v[2] for op, v in ops if op == 65}
    stores = Counter(variables[pointers.get(v[0], v[0])] for op, v in ops if op == 62)
    require(set(stores) <= {3, 7} and not any(op in {63, 64, 99} or 227 <= op <= 242 for op, _ in ops),
            "side effects")
    builtins = [v[2] for op, v in ops if op == 71 and v[1] == 11]
    require(builtins == ([] if stage == "vert" else [15]), "unexpected builtin")
    bindings = {v[2]: v[0] for op, v in ops if op == 71 and v[1] == 33}
    require(set(bindings) == ({0} if stage == "vert" else {0, 1, 9}), "unexpected bindings")
    ubo = bindings[0]
    constants = {v[1]: v[2] for op, v in ops if op == 43}
    fields = sorted({constants[v[3]] for op, v in ops if op == 65 and v[2] == ubo})
    pointer = next(v[0] for op, v in ops if op == 59 and v[1] == ubo)
    block = next(v[2] for op, v in ops if op == 32 and v[0] == pointer)
    require((72, (block, 6, 35, 284)) in ops and 6 not in fields, "global clock dependency")
    require(all(op in {5, 43, 59, 65, 71} for op, v in ops if ubo in v), "indirect global access")
    return dict(sha256=digest(data), bytes=len(data), bindings=sorted(bindings),
                fields=fields, stores=dict(stores), builtins=builtins)


def changes(android_present=False):
    files = late.changes(android_present)

    def key(name):
        return f"{base.RENDERER}/{name}.go"

    def edit(name, old, new, n=1):
        path = key(name)
        if path not in files:
            files[path] = (base.SOURCE / path).read_text(encoding="utf8")
        require(files[path].count(old) == n, f"unexpected {name} at {old!r}")
        files[path] = files[path].replace(old, new)

    for name in ("combined_retention", "combined_retention_test"):
        require(not (base.SOURCE/key(name)).exists(), f"unexpected {name}")
        files[key(name)] = (base.HERE/"testdata"/f"{name}.go.txt").read_text(encoding="utf8")
    for sha in MODULES.values():
        require(sha in files[key("combined_retention")], "missing runtime module check")
    edit("render_id.vk", "retention uint64", "retention, combined uint64")
    edit("gpu_device_shader_vulkan", "shader.RenderId.retention = 0",
         "shader.RenderId.retention, shader.RenderId.combined = 0, 0")
    edit("gpu_device_shader_vulkan", "shader.RenderId.retention = retentionPipeline(shader, vMem, fMem)",
         """shader.RenderId.retention = retentionPipeline(shader, vMem, fMem)
	shader.RenderId.combined = combinedPipeline(shader, vMem, fMem)""")
    edit("vk_render_pass", "type RenderPass struct {", """type RenderPass struct {
	combinedGeneration uint64
	combinedTarget combinedAttachment""")
    edit("vk_render_pass", "\tp.Handle = handle", """	p.Handle = handle
	p.combinedGeneration = combinedStored(&info)
	p.combinedTarget = combinedAttachment{}""")
    edit("gpu_device_vulkan", "\tframeBuffer.Handle = unsafe.Pointer(fb)", """	frameBuffer.Handle = unsafe.Pointer(fb)
	if renderPass.combinedGeneration != 0 && renderPass.construction.Name == combineRenderPassName {
		renderPass.bindCombined(&framebufferInfo, fb)
	}""")
    edit("retention", "type retentionKey struct {", "type retentionKey struct {\n\toutput combinedKey")
    edit("retention", "\t\tr.phase = retentionBlit", """		if !g.captureCombined(p, view, drawings, materials, ext, clears) {
			r.reject("composite")
			return
		}
		r.phase = retentionBlit""")
    edit("retention", "(r.reused && !r.exactHit())",
         "(r.reused && (!r.exactHit() || r.keys[r.next].output != r.keys[1-r.next].output))")
    draw = "gpu_device_drawing_vulkan"
    edit(draw, "\t\t\tvk.CmdDrawIndexed(cmd, meshId.indexCount, n, 0, 0, first)", """			if s.RenderId.combined != 0 && g.retention.phase == retentionBlit {
				r := &g.retention
				o, b := &r.keys[r.next].output, &r.late.output
				if b.quad != nil || s != o.shader.Value() || state != o.instance.Value() ||
					boundPipeline != vk.Pipeline(o.graphics.Handle) || materialSet != vk.DescriptorSet(b.set.Handle) ||
					meshId.vertexBuffer != o.vertices || meshId.indexBuffer != o.indices ||
					instances != vk.Buffer(b.buffer.Handle) || offset != b.offset ||
					meshId.indexCount != 6 || n != 1 || first != 0 {
					r.reject("quad")
				} else {
					b.quad = cmd
				}
			}
			vk.CmdDrawIndexed(cmd, meshId.indexCount, n, 0, 0, first)""")
    # Mark the actual blit only after recording. A nil or substituted source
    # and an early return both invalidate the late witness.
    edit(draw, "\tg.TransitionImageLayout(img, gpu_types.ImageLayoutColorAttachmentOptimal,\n"
         "\t\tgpu_types.ImageAspectColorBit, gpu_types.AccessColorAttachmentReadBit|gpu_types.AccessColorAttachmentWriteBit, cmd)\n"
         "\tg.TransitionImageLayout(&swapChain.Images[idxSF]", """	g.retention.late.output.blit = g.retainedSource(img)
	g.TransitionImageLayout(img, gpu_types.ImageLayoutColorAttachmentOptimal,
		gpu_types.ImageAspectColorBit, gpu_types.AccessColorAttachmentReadBit|gpu_types.AccessColorAttachmentWriteBit, cmd)
	g.TransitionImageLayout(&swapChain.Images[idxSF]""")
    proof = "late_retention"
    edit(proof, "type lateFrame struct {", """type lateFrame struct {
	compact [2]vk.CommandBuffer
	output combinedSlot""")
    edit(proof, "\tif b.candidate {\n\t\tg.submission.info.PCommandBuffers = &g.submission.commands[1]\n"
         "\t\tg.submission.info.CommandBufferCount = 3", """	if !k.checkOutput(g, k.output.pass.Value(), b.frame, true) || !k.checkQuad(g, b.frame, true) ||
		b.candidate && k.output != r.keys[1-r.next].output {
		r.reject("late_composite")
		return lateChoice{}
	}
	if b.candidate {
		b.compact = [2]vk.CommandBuffer{g.submission.commands[1], g.submission.commands[3]}
		g.submission.info.PCommandBuffers = &b.compact[0]
		g.submission.info.CommandBufferCount = 2""")
    edit(proof, """	// Opaque's reset and timestamps were never executed. Only read the
	// contiguous suffix. A later presentation failure cannot undo submission.""",
         "\t// Publish only the two physically executed timestamp pairs.")
    edit(proof, """		copy(s.names[:3], s.names[1:4])
		s.names[3] = ""
		s.count, s.lateOffset = 3, 2""", """		s.names[0], s.names[1] = s.names[1], s.names[3]
		clear(s.names[2:4])
		s.count, s.lateOffset = 2, 2""")
    timer = "gpu_timing_vulkan"
    edit(timer, "lateRead [3]uint32", "lateRead [4]uint32")
    edit(timer, "RetentionRead [3]uint32", "RetentionRead [4]uint32")
    edit(timer, """res := vk.GetQueryPoolResults(vk.Device(g.LogicalDevice.Handle), t.pool, slot.lateFirst(frame), count,
			uint(count)*8, unsafe.Pointer(&t.values[0]), 8, vk.QueryResultFlags(vulkan_const.QueryResult64Bit))""",
         """res := slot.combinedRead(frame, func(first, n, dst uint32) vulkan_const.Result {
			slot.lateRead[1+dst] = first
			return vk.GetQueryPoolResults(vk.Device(g.LogicalDevice.Handle), t.pool, first, n,
				uint(n)*8, unsafe.Pointer(&t.values[dst]), 8, vk.QueryResultFlags(vulkan_const.QueryResult64Bit))
		})""")
    edit(timer, "slot.lateRead = [3]uint32{uint32(frame), slot.lateFirst(frame), count}",
         "slot.lateRead[0], slot.lateRead[2] = uint32(frame), count")
    counters = f"{base.GAMEPLAY}/scene_counters.go"
    old = files[counters]
    files[counters] = old.replace('AFTERLIGHT_LATE %s %s %d', 'AFTERLIGHT_LATE %s %s %d %d').replace(
        "s.RetentionRead[2])", "s.RetentionRead[2], s.RetentionRead[3])")
    require(files[counters].count("s.RetentionRead[3]") == 1, "missing timing witness")

    # Exercise the identical selection routine with the full synthetic batch.
    test = "late_retention_test"
    edit(test, "\tr.keys[1] = *k", "\tcombinedFixture(t, g, c, k, f)\n\tr.keys[1] = *k")
    edit(test, "\tg.retentionRecord(p)", """	output := r.late.output
	g.retentionRecord(p)
	output.quad, output.blit = c.cmdSecondary[f].buffer, true
	r.late.output = output""")
    edit(test, "scratch.info.PCommandBuffers != &scratch.commands[n] || scratch.info.CommandBufferCount != uint32(4-n)",
         "!combinedOrder(g, match)")
    edit(test, "slot.count != 3 || slot.lateFirst", "slot.count != 3-n || slot.lateFirst")
    edit(test, "if a.Count != 3 || a.Passes[0].Name != first || a.Passes[1].Name != \"combine\" ||\n"
         "\t\t\t\t\ta.Passes[2].Name != \"blit\" || a.Duration != 20",
         """if a.Count != 3-n || a.Passes[0].Name != first || (!match && a.Passes[1].Name != "combine") ||
					a.Passes[2-n].Name != "blit" || a.Duration != time.Duration(20-7*n)""")
    return files


def check(log, route, mode, csv_path=None, *, report=True):
    """Cross-check the frame decisions, physical query pairs, pass names and completed CSV."""
    require(route in ("tour", "idle", "door") and mode in ("off", "lookup", "shared", "shared-indirect"),
            "require explicit --route and --mode")
    text = log.read_text(encoding="utf8")
    lines = text.splitlines()
    require(not any(s in text for s in ("AFTERLIGHT_RETENTION", "AFTERLIGHT_INVALID", "panic:", "fatal error:",
                                        '"level":"ERROR"', "# skipped tick")), "failed or mixed diagnostic")

    def records(prefix):
        return [s.split(prefix, 1)[1].split() for s in lines if prefix in s]

    proof, witness = records("AFTERLIGHT_REUSE "), records("AFTERLIGHT_LATE ")
    sizes = {int(p[5]) for p in proof if len(p) >= 8}
    require(len(sizes) == 1 and 44440 < next(iter(sizes)) <= 65536, "missing, old or mixed composite key")
    if not csv_path:
        require(not witness, "unexpected timing records")
        return capture_check(log, route, mode, report=report)
    source, rows = base.timing_rows(csv_path, route, mode)
    require(len(proof) == len(witness) == len(rows) and
            sum("AFTERLIGHT_SCENES frames=120 selection_free=120" in s for s in lines) == 1,
            "missing, duplicate or incomplete records")
    decisions, totals, counts = Counter(), Counter(), Counter()
    submit = 0
    for r, p, w in zip(rows, proof, witness, strict=True):
        seq = r["sequence"]
        require(len(p) >= 13 and p[:4] == [route, mode, "sequence", str(seq)] and
                p[7:11] == ["true", str(r["gpu_ns"]), "0", "1"], f"bad frame identity {seq}")
        reason = p[4]
        if reason.startswith("same_extent_"):
            require(" gpu=Adreno " in source[0], "unexpected same-extent platform")
            reason = reason.removeprefix("same_extent_")
        hit = reason == "hit"
        require(p[6] == str(int(hit)), f"unproven omission at {seq}")
        if route == "idle":
            require(hit, f"missed idle frame {seq}: {reason}")
        elif route == "tour":
            require(reason == "globals", f"missing complete motion comparison at {seq}: {reason}")
        else:
            require(reason in {"cold", "reject_opaque", "globals", "draw", "resources", "count", "hit"} and
                    (seq not in {41, 81, 121} or not hit), f"invalid door proof at {seq}: {reason}")
        decisions[reason] += 1
        passes = {}
        for entry in p[11:]:
            name, _, ns = entry.partition("=")
            require(name not in passes and ns.isdecimal() and int(ns) > 0, f"invalid query at {seq}")
            passes[name] = int(ns)
            totals[name] += int(ns)
            counts[name] += 1
        required = ["retained-inputs", "blit"] if hit else ["opaque", "combine", "blit"]
        if not hit and route == "door" and "sky_visibility" in passes:
            required.insert(0, "sky_visibility")
        require(list(passes) == required and passes.get("opaque", 0) == r["opaque_ns"],
                f"query order, count or opaque duration mismatch at {seq}")
        require(len(w) == 10 and w[:2] == [route, mode] and all(v.isdecimal() for v in w[2:]),
                f"malformed submission witness at {seq}")
        n, record, ns, present, frame, first, count, second = map(int, w[2:])
        require((n, record, present) == (seq, r["record_ns"], r["present_ns"]) and
                0 <= frame < 10 and first == 128*frame + 2*int(hit) and
                count == 2*len(required) and second == (first+4 if hit else 0), f"bad query ranges at {seq}")
        submit += ns
    if any(line.startswith("AFTERLIGHT_SESSION ") for line in lines):
        require([s.removeprefix("AFTERLIGHT ") for s in lines if s.startswith("AFTERLIGHT ")] == source,
                "phone log differs from timing file")
        summaries = [json.loads(s.removeprefix("AFTERLIGHT_PASSES ")) for s in lines
                     if s.startswith("AFTERLIGHT_PASSES ")]
        require(len(summaries) == 1, "missing or duplicate pass report")
        summary = summaries[0]
        require(summary["Frames"] == len(rows) and summary["GPU"] == sum(r["gpu_ns"] for r in rows)
                and summary["PassNS"] == sum(totals.values()) and
                summary["Passes"] == {k: {"Count": counts[k], "NS": total} for k, total in totals.items()},
                "pass totals disagree with individual query records")
    if report:
        print(json.dumps(dict(route=route, mode=mode, key_bytes=sizes.pop(), frames=len(rows), decisions=decisions,
                              reused=decisions["hit"], query_ns=totals, cpu_submit_mean_ns=submit/len(rows))))
    return rows


def self_test():
    """Valid synthetic frame slots and deliberate replay corruption, without running a game."""
    class Record:
        def __init__(self, lines):
            self.text = "\n".join(lines)

        def read_text(self, encoding):
            return self.text

    for route in ("idle", "tour"):
        hit = route == "idle"
        csv = [f"# mode=shared route={route} size=1280x720 raster=1280x720 elapsed_ns=12000 "
               "timestamp_ns=1 bits=48 gpu=synthetic",
               "tick,ns,sequence,gpu_ns,dropped,record_ns,present_ns,pacing_ns,opaque_ns"]
        lines = ["AFTERLIGHT_SCENES frames=120 selection_free=120"]
        for n in range(33, 153):
            frame = n % 3
            csv.append(f"{n+1},100,{n},54,0,11,8,0,{0 if hit else 14}")
            calls = "retained-inputs=18 blit=20" if hit else "opaque=14 combine=10 blit=20"
            lines += [f"AFTERLIGHT_REUSE {route} shared sequence {n} {'hit' if hit else 'globals'} 44720 "
                      f"{int(hit)} true 54 0 1 {calls}",
                      f"AFTERLIGHT_LATE {route} shared {n} 11 4 8 {frame} {frame*128+2*hit} "
                      f"{4 if hit else 6} {frame*128+6 if hit else 0}"]
        table = Record(csv)
        check(Record(lines), route, "shared", table, report=False)
        passes = {k: {"Count": 120, "NS": 120*int(v)} for k, v in (pair.split("=") for pair in calls.split())}
        summary = dict(Frames=120, GPU=120*54, Passes=passes, PassNS=sum(p["NS"] for p in passes.values()))
        mobile = [f"AFTERLIGHT_SESSION short:shared:{route}:temporal16:6:synthetic",
                  *["AFTERLIGHT "+s for s in csv], *lines, "AFTERLIGHT_PASSES "+json.dumps(summary)]
        check(Record(mobile), route, "shared", table, report=False)
        for i, bad in ((1, lines[1]+" combine=1"), (1, lines[1].replace("blit=20", "blit=0")),
                       (2, lines[2][:-1]+"4"), (2, lines[2].replace("11 4", "12 4")), (2, "")):
            try:
                check(Record(lines[:i]+[bad]+lines[i+1:]), route, "shared", table, report=False)
            except ValueError:
                continue
            raise ValueError("accepted damaged proof")
        summary["PassNS"] += 1
        mobile[-1] = "AFTERLIGHT_PASSES "+json.dumps(summary)
        try:
            check(Record(mobile), route, "shared", table, report=False)
        except ValueError:
            continue
        raise ValueError("accepted bad mobile total")


def phone(argv):
    """Dedicated process. Keep the existing phone launch and ordinary pass checks."""
    import retention_phone
    session = retention_phone.session
    install = base.install_session_reader

    def replacement(s):
        ordinary = s.validate_passes
        install(s)  # The standard read() calls this module's stricter check for every row.

        def validate(ticks, stats):
            names = stats["Passes"]
            if "opaque" in names:
                return ordinary(ticks, stats)
            require(len(ticks) == stats["Frames"] == 120 and
                    all(t["tick"] == i+34 and t["sequence"] == i+33 and t["opaque_ns"] == 0
                        for i, t in enumerate(ticks)) and
                    stats["GPU"] == sum(t["gpu_ns"] for t in ticks) and
                    set(names) == {"retained-inputs", "blit"} and
                    all(p["Count"] == 120 and p["NS"] > 0 for p in names.values()) and
                    stats["PassNS"] == sum(p["NS"] for p in names.values()), "invalid composite block")
        s.validate_passes = validate
    base.install_session_reader = replacement
    base.check_reuse = check
    try:
        retention_phone.main(argv)
    except session.ReviewRequired as exc:
        sys.exit(str(exc))


def main():
    if sys.argv[1:2] == ["--phone"]:
        return phone(sys.argv[2:])
    cli = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    cli.add_argument("out", nargs="?", type=Path)
    cli.add_argument("--audit", action="store_true")
    cli.add_argument("--android-present", action="store_true")
    cli.add_argument("--check", type=Path)
    cli.add_argument("--csv", type=Path)
    cli.add_argument("--route", choices=("idle", "tour", "door"))
    cli.add_argument("--mode", choices=("off", "lookup", "shared", "shared-indirect"))
    cli.add_argument("--measure", type=Path)
    cli.add_argument("--game", type=Path)
    args = cli.parse_args()
    require(sum(map(bool, (args.audit, args.out, args.check, args.measure))) == 1, "specify OUT or one action")
    require(not args.csv or args.check, "--csv requires --check")
    require(not args.game or args.measure, "--game requires --measure")
    self_test()
    if args.check:
        return check(args.check, args.route, args.mode, args.csv)
    if args.measure:
        import retention_measure
        base.check_reuse = check
        if args.game:
            retention_measure.collect(args.game.resolve(), args.measure.resolve())
            return retention_measure.replay(args.measure/"blocks.zip")
        return retention_measure.replay(args.measure)
    manifest = base.audit()
    files = changes(args.android_present)
    manifest.update(reuse=True, late=True, combined=True, android_present=args.android_present,
                    composite={stage: module(stage) for stage in MODULES},
                    files={k: digest(v.encode()) for k, v in files.items()})
    if args.audit:
        print(json.dumps(manifest, indent=2))
        return
    out = args.out.resolve()
    require(not out.is_relative_to(base.SOURCE.resolve()), "output inside the source")
    out.mkdir(parents=True, exist_ok=False)
    dst = out/"gallery"
    shutil.copytree(base.SOURCE, dst, ignore=shutil.ignore_patterns("*.exe", "authoring.lock"))
    for path, text in files.items():
        (dst/path).write_text(text, encoding="utf8", newline="\n")
    require(digest((dst/"build/game.dat").read_bytes()) == base.GAME_DATA, "game.dat changed")
    (out/"retention.json").write_text(json.dumps(manifest, indent=2)+"\n", encoding="utf8")
    print(dst)


if __name__ == "__main__":
    main()
