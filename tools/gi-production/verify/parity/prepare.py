"""Prepare an isolated disabled-only idle replay. No package install or device access."""
import argparse
import hashlib
from pathlib import Path
import shutil
import subprocess
import sys

sys.path.append(str(Path(__file__).resolve().parents[2]))
from kaiju_cache import CACHE_ROOT

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SOURCE = CACHE_ROOT / "gi-published-game2"
ARCHIVE = "4e4bd345f4ef025bc5cb471751d82423bc6a8998311b6977746f41e9553a35aa"
GAME = HERE / "game"
ANDROID = ROOT / "tools/gi-production/android"


def change(path, before, after):
    text = path.read_text(encoding="utf8")
    if text.count(before) != 1:
        raise ValueError(f"{path}: anchor {before!r}")
    path.write_text(text.replace(before, after), encoding="utf8", newline="\n")


def check():
    for game in (SOURCE, GAME):
        if hashlib.sha256((game / "build/game.dat").read_bytes()).hexdigest() != ARCHIVE:
            raise ValueError("Changed Gallery archive")
    for src in ("src/gameplay/session_android.go", "src/gameplay/pixels_android.go"):
        if (SOURCE / src).read_bytes() != (GAME / src).read_bytes():
            raise ValueError(f"Changed session file {src}")


def prepare():
    GAME.mkdir()
    for folder in ("kaiju", "src"):
        shutil.copytree(SOURCE / folder, GAME / folder)
    (GAME / "build").mkdir()
    for file in ("go.work", "build/game.dat"):
        shutil.copyfile(SOURCE / file, GAME / file)
    check()
    renderer = GAME / "kaiju/rendering"
    if args.constant:
        # All three images are spatially uniform. Keep their descriptors,
        # image views and UV computations. Only change the sampler.
        texture = renderer / "gpu_device_texture_vulkan.go"
        change(texture, 'if texture.Key == "afterlight-filtered" {',
               '''if texture.Key == "afterlight-filtered" || texture.Key == "square.png" ||
                texture.Key == "blank_square.png" || texture.Key == "pbr_default_normal.png" {''')
        subprocess.run(["gofmt", "-w", texture], check=True)
    gameplay = GAME / "src/gameplay"
    for src, dst in (("parity.go.txt", renderer/"parity.go"), ("trial.go.txt", gameplay/"trial.go")):
        shutil.copyfile(HERE / (("planes_" if args.attachments else "") + src), dst)
    if args.gather:
        import gather
        gather.prepare(GAME, change)
    if args.inline:
        import inline
        inline.prepare(GAME, change)
    if args.active:
        import active
        active.prepare(GAME, change)
    # Barrier calls must remain outside a render pass in the primary command buffer.
    render = renderer / "vk_render_pass.go"
    change(render, "vk.CmdBeginRenderPass(cmd.buffer,", "parityBefore(cmd.buffer, r.construction.Name)\n\t\tvk.CmdBeginRenderPass(cmd.buffer,")
    change(render, "vk.CmdEndRenderPass(cmd.buffer)", "vk.CmdEndRenderPass(cmd.buffer)\n\tparityAfter(cmd.buffer)")
    surface = gameplay / "surface.go"
    change(surface, "loadSession(host)", """loadSession(host)
    if Receiver != "published" || Mode != "off" || Route != "idle" || Measure != "" || Sustain != "" {
        panic("parity diagnostic requires published off idle play")
    }
    startParity(host)""")
    if args.active:
        change(surface, 'Mode != "off" || Route', '(Mode != "lookup" && Mode != "shared") || Route')
        change(surface, 'published off idle play', 'published lookup or shared idle play')
    subprocess.run(["gofmt", "-w", render, surface, renderer/"parity.go", gameplay/"trial.go"], check=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--attachments", action="store_true", help="Read G-buffer planes instead of cycling dependencies")
    parser.add_argument("--active", action="store_true", help="Probe active paired lookup and shared shading")
    parser.add_argument("--gather", action="store_true", help="Expose material inputs in opaque attachments")
    parser.add_argument("--inline", action="store_true", help="Replace only three verified uniform material inputs")
    parser.add_argument("--constant", action="store_true", help="Clamp uniform default images to level zero without anisotropy")
    parser.add_argument("--source", type=Path, default=SOURCE, help="Matching published project")
    parser.add_argument("--archive", default=ARCHIVE, help="Expected SHA-256 of the dedicated cook")
    parser.add_argument("action", choices=("prepare", "check", "apk"))
    args = parser.parse_args()
    SOURCE, ARCHIVE = args.source.resolve(), args.archive.lower()
    work = CACHE_ROOT / ("gi-attachment-replay" if args.attachments else "gi-barrier-replay")
    if args.constant:
        if not args.attachments:
            parser.error("--constant requires --attachments")
        work = CACHE_ROOT / "gi-constant-replay"
    if args.gather:
        if args.constant or not args.attachments:
            parser.error("--gather requires --attachments without --constant")
        work = CACHE_ROOT / "gi-gather-replay"
    if args.inline:
        if args.constant or args.gather or not args.attachments:
            parser.error("--inline requires --attachments without --constant or --gather")
        work = CACHE_ROOT / "gi-inline-replay"
    if args.active:
        if args.constant or args.gather or args.inline:
            parser.error("--active selects its own paired diagnostic")
        import specialize
        args.attachments = True
        SOURCE = CACHE_ROOT / "gi-stable"
        ARCHIVE = specialize.RELAXED
        work = CACHE_ROOT / "gi-active-replay"
    work.mkdir(parents=True, exist_ok=True)
    GAME = work / "game"
    if args.action == "prepare":
        prepare()
    check()
    if args.inline:
        import inline
        inline.check(GAME)
    if args.active:
        import active
        active.check(GAME)
    if args.action == "apk":
        subprocess.run([sys.executable, "-B", ANDROID/"build.py", "session", "--published", "--verify-pixels",
                        "--reuse-archive", "--project", GAME, "--output-dir", work/"apks"], check=True)
    else:
        subprocess.run(["go", "build", "-tags=surfacegi", "-o", "../build/parity.exe", "."],
                       cwd=GAME/"src", check=True)
