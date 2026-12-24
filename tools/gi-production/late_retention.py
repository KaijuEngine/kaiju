"""Private R8 experiment. Record the full draw, decide only at graphics submission.

python -B tools/gi-production/late_retention.py --audit
python -B tools/gi-production/late_retention.py .cache/gi-late-proof [--android-present]

Build, capture and validate using the existing retention.py --reuse instructions.
Run go test -tags=surfacegi,uniformmaps -count=1 -run ^TestRetention ./rendering
from the generated gallery/kaiju. No changes to the original SDK or retention.py.
"""
import argparse
import json
from pathlib import Path
import shutil

import retention as base
from retention import digest, require


def changes(android_present=False):
    files = base.changes(reuse=True, android_present=android_present)

    def key(name):
        return f"{base.RENDERER}/{name}.go"

    def edit(name, old, new, count=1):
        path = key(name)
        if path not in files:
            files[path] = (base.SOURCE/path).read_text(encoding="utf8")
        require(files[path].count(old) == count, f"{name}: unknown {old!r}")
        files[path] = files[path].replace(old, new)

    def discard(name, first, last):
        src = files[key(name)]
        require(src.count(first) == src.count(last) == 1 and src.index(first) < src.index(last), name)
        edit(name, src[src.index(first):src.index(last)], "")

    for name in ("late_retention", "late_retention_test"):
        require(not (base.SOURCE/key(name)).exists(), f"unexpected {name}")
        files[key(name)] = (base.HERE/"testdata"/f"{name}.go.txt").read_text(encoding="utf8")

    # Keep the reviewed attachment and combine proofs. Replace the early
    # omission, its panic path and its tests with an explicit submit witness.
    reuse = "retention_reuse"
    edit(reuse, '\tvk "kaijuengine.com/rendering/vulkan"\n', "")
    discard(reuse, "func (g *GPUDevice) reuseOpaque(", "func (g *GPUDevice) retentionCombineInputs(")
    discard(reuse, "// Verify command identity", "func (g *GPUDevice) RetentionReused()")
    tests = key("retention_reuse_test")
    files[tests] = files[tests][:files[tests].index("func TestRetentionRecheck(")]
    # Unit test of presentation alone supplies the successful submit witness.
    edit("retention_test", "\t\tr.finishBlit(4)", "\t\tr.finishBlit(4)\n\t\tr.checked = true")
    proof = "retention"
    edit(proof, "type opaqueRetention struct {", """type opaqueRetention struct {
	late lateFrame
	producer vk.Queue""")
    edit(proof, "\tr.disallowPending(reason)\n", "")
    edit(proof, '\tr.disallowPending("abandoned")\n\tr.checked = false', """	r.late = lateFrame{}
	r.reused, r.checked = false, false""")
    edit(proof, "r.commandCount(2)", "2")
    edit(proof, "r.commandCount(4)", "4")
    edit(proof, "if r.reused && (!r.checked || !r.exactHit()) {", """if !r.checked || (r.reused && !r.exactHit()) ||
		r.late.queue != vk.Queue(g.LogicalDevice.graphicsQueue) {""")
    edit(proof, "\t\tr.valid = true", "\t\tr.valid = true\n\t\tr.producer = r.late.queue")
    draw = "gpu_device_drawing_vulkan"
    edit(draw, "\tif g.reuseOpaque(renderPass) {\n\t\treturn\n\t}",
         "\tif g.retention.phase == retentionCombine {\n\t\tg.retentionRecord(renderPass)\n\t}")
    edit(draw, "if g.retention.reused {", "if g.retention.phase == retentionCombine && g.retention.late.candidate {")
    edit("gpu_device_vulkan", "\tg.retentionCheckSubmit()\n", "")

    # The original recorder only logs begin errors. A failed reset, begin or
    # end cannot establish evidence that this generation was fully recorded.
    cmd = "vk_command_buffer"
    edit(cmd, "type CommandRecorder struct {", "type CommandRecorder struct {\n\tlateOK, lateClosed bool")
    edit(cmd, "func (c *CommandRecorder) Reset() { vk.ResetCommandBuffer(c.buffer, 0) }",
         """func (c *CommandRecorder) Reset() {
	c.lateClosed = false
	c.lateOK = vk.ResetCommandBuffer(c.buffer, 0) == vulkan_const.Success
}""")
    edit(cmd, "func (c *CommandRecorder) End()   { vk.EndCommandBuffer(c.buffer) }",
         """func (c *CommandRecorder) End() {
	c.lateClosed = vk.EndCommandBuffer(c.buffer) == vulkan_const.Success && c.lateOK
}""")
    edit(cmd, '\t\tslog.Error("Failed to begin recording command buffer")',
         '\t\tc.lateOK = false\n\t\tslog.Error("Failed to begin recording command buffer")', 2)

    # Track actual timestamp locations, pool and primary at both endpoints.
    # Unmodified slots still read their ordinary first query.
    timer = "gpu_timing_vulkan"
    edit(timer, "type gpuQuerySlot struct {", """type gpuQuerySlot struct {
	latePairs [4]latePair
	lateOffset uint32""")
    edit(timer, "type gpuTimingScope struct {", "type gpuTimingScope struct {\n\tpair *latePair")
    edit(timer, "scope := gpuTimingScope{cmd, t.pool, uint32(2 * (g.Painter.currentFrame*maxTimedPasses + slot.count))}",
         """scope := gpuTimingScope{cmd: cmd, pool: t.pool, query: uint32(2 * (g.Painter.currentFrame*maxTimedPasses + slot.count))}
	if slot.count < len(slot.latePairs) {
		scope.pair = &slot.latePairs[slot.count]
		*scope.pair = latePair{cmd: cmd, pool: t.pool, query: scope.query}
	}""")
    end = "vk.CmdWriteTimestamp(s.cmd, vulkan_const.PipelineStageBottomOfPipeBit, s.pool, s.query+1)"
    edit(timer, end, end+"""
		if p := s.pair; p != nil {
			p.ends++
			p.complete = p.cmd == s.cmd && p.pool == s.pool && p.query == s.query
		}""")
    edit(timer, "t.pool, uint32(2*maxTimedPasses*frame), count,", "t.pool, slot.lateFirst(frame), count,")
    edit(timer, "\tlateOffset uint32", "\tlateOffset uint32\n\tlateRead [3]uint32")
    edit(timer, "\tRetentionProof string", "\tRetentionProof string\n\tRetentionRead [3]uint32")
    edit(timer, "\t\t\tt.publish(slot)",
         "\t\t\tslot.lateRead = [3]uint32{uint32(frame), slot.lateFirst(frame), count}\n\t\t\tt.publish(slot)")
    edit(timer, "\tsample.RetentionProof = slot.retention",
         "\tsample.RetentionProof = slot.retention\n\tsample.RetentionRead = slot.lateRead")

    # Add CPU submit and physical query range to the post-measurement proof
    # without changing any ordinary CSV, presentation or reuse record.
    counters = f"{base.GAMEPLAY}/scene_counters.go"
    old = files[counters]
    files[counters] = old.replace('if Measure == "log" {\n', '''late := fmt.Sprintf("AFTERLIGHT_LATE %s %s %d %d %d %d %d %d %d",
				Route, Mode, s.Sequence, s.CPU.Record, s.CPU.Submit, s.CPU.Present,
				s.RetentionRead[0], s.RetentionRead[1], s.RetentionRead[2])
			if Measure == "log" {
''', 1).replace("logging.ExtPlatformLogInfo(proof)",
               "logging.ExtPlatformLogInfo(proof)\n\t\t\t\tlogging.ExtPlatformLogInfo(late)").replace(
               "fmt.Fprintln(os.Stderr, proof)", "fmt.Fprintln(os.Stderr, proof)\n\t\t\t\tfmt.Fprintln(os.Stderr, late)")
    require(files[counters].count("AFTERLIGHT_LATE ") == 1, "missing timing witness")
    if android_present:
        files[counters] = files[counters].replace("if i%8 == 0", "if i%4 == 0")
        launch = f"{base.GAMEPLAY}/session_android.go"
        old = (base.SOURCE/launch).read_text(encoding="utf8")
        anchor = "if tourPixels {\n\t\t\t\t\thost.RunAfterFrames(8, identify)"
        require(old.count(anchor) == 1, "unrecognized Android startup")
        files[launch] = old.replace(anchor, anchor.replace("if tourPixels {",
            'if tourPixels || strings.HasPrefix(request, "short:") || Route == "idle" {'))

    # The submit checkpoint includes the late decision and the real queue
    # call. A fence reset failure takes the ordinary error path beforehand.
    edit("queued_command_submitter_vulkan",
         "eCode := vk.QueueSubmit(vk.Queue(s.device.LogicalDevice.graphicsQueue), 1, &scratch.info, scratch.fence)",
         """queue := vk.Queue(s.device.LogicalDevice.graphicsQueue)
	choice := s.device.retentionSelect(queue, options)
	eCode := vk.QueueSubmit(queue, 1, &scratch.info, scratch.fence)
	s.device.retentionSubmitted(choice, eCode == vulkan_const.Success)""")
    return files


def check(log, route, mode, csv_path):
    rows = base.check_reuse(log, route, mode, csv_path)
    if not csv_path:
        return
    lines = log.read_text(encoding="utf8").splitlines()
    def parts(marker):
        return [s.split(marker, 1)[1].split() for s in lines if marker in s]
    proof, late = parts("AFTERLIGHT_REUSE "), parts("AFTERLIGHT_LATE ")
    require(len(late) == len(rows), "missing late records")
    submit = []
    for r, p, witness in zip(rows, proof, late, strict=True):
        require(len(witness) == 9 and witness[:2] == [route, mode]
                and all(v.isdecimal() for v in witness[2:]), "malformed late witness")
        seq, record, ns, present, frame, first, count = map(int, witness[2:])
        require((seq, record, present) == (r["sequence"], r["record_ns"], r["present_ns"])
                and 0 <= frame < 10 and first == 128*frame+2*int(p[6])
                and count == 2*(len(p)-11), f"late timing identity at {seq}")
        submit.append(ns)
    print(json.dumps(dict(cpu_submit_mean_ns=sum(submit)/len(submit), rows=len(rows))))


def main():
    cli = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    cli.add_argument("out", nargs="?", type=Path)
    cli.add_argument("--audit", action="store_true")
    cli.add_argument("--android-present", action="store_true")
    cli.add_argument("--check", type=Path)
    cli.add_argument("--csv", type=Path)
    cli.add_argument("--route", choices=("idle", "tour", "door"))
    cli.add_argument("--mode", choices=("off", "lookup", "shared", "shared-indirect"))
    args = cli.parse_args()
    require(sum(map(bool, (args.audit, args.out, args.check))) == 1, "specify OUT, --audit or --check")
    if args.check:
        check(args.check, args.route, args.mode, args.csv)
        return
    manifest = base.audit()
    files = changes(args.android_present)
    manifest.update(reuse=True, late=True, android_present=args.android_present,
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
