"""Build a local ARM64 NativeActivity APK. Does not install or start it."""
import argparse
import hashlib
import os
from pathlib import Path
import sys
import subprocess
import uuid
from tempfile import TemporaryDirectory
import zipfile
from toolchain import BASE_PACKAGE, PACKAGE, build_tools


sys.path.append(str(Path(__file__).resolve().parents[1]))
from kaiju_cache import CACHE_ROOT, DEFAULT_CACHE_ROOT

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
CACHE = CACHE_ROOT / "gi-android"
ABI = "arm64-v8a"


def run(*args, **kwargs):
    subprocess.run(list(map(str, args)), check=True, **kwargs)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=["original", "off", "lookup", "live", "indirect", "shared", "shared-indirect", "session"])
    parser.add_argument("--output-dir", type=Path, help="Use a separate directory for this APK")
    parser.add_argument("--route", choices=["tour", "idle", "vault", "lamp"], default="tour")
    parser.add_argument("--receiver", choices=["spatial", "lattice"], default="spatial")
    parser.add_argument("--subdivisions", choices=["6", "13"], default="6")
    run_mode = parser.add_mutually_exclusive_group()
    run_mode.add_argument("--measure", action="store_true", help="Report the 120-frame timing block and quit")
    run_mode.add_argument("--sustain", action="store_true", help="Run a 30-minute tour and report batches via logcat")
    parser.add_argument("--project", type=Path)
    parser.add_argument("--engine", type=Path, help="Kaiju checkout matching the game's exported SDK")
    parser.add_argument("--ndk", type=Path, default=CACHE / "android-ndk-r27d")
    parser.add_argument("--sdk", type=Path, default=Path(os.environ["LOCALAPPDATA"]) / "Android/Sdk")
    parser.add_argument("--store-archive",action="store_true",help="Allow the NDK to open game.dat by file descriptor")
    parser.add_argument("--reuse-archive", action="store_true", help="Use an existing matching release game.dat and bindings")
    parser.add_argument("--uniform-maps", action="store_true", help="Enable the optional uniformmaps Studio cook in the runtime")
    diagnostic = parser.add_mutually_exclusive_group()
    parser.add_argument("--material-texels", action="store_true", help="Read eligible RGBA8 maps via the checked texel buffer")
    parser.add_argument("--chart-compute", action="store_true", help="Publish the frozen zero and placement controls via compute")
    parser.add_argument("--point-shadows", action="store_true", help="Enable ordinary point shadows for chart diagnostics")
    trial = parser.add_mutually_exclusive_group()
    parser.add_argument("--stationary", choices=("proof", "reuse"), help="Record opaque reuse decisions on chart diagnostics")
    parser.add_argument("--tile-winner", action="store_true", help="Resolve local irradiance at final depth in the research demand player")
    trial.add_argument("--opaque-depth", action="store_const", dest="opaque", const="depth")
    trial.add_argument("--opaque-replacement", action="store_const", dest="opaque", const="replacement")
    diagnostic.add_argument("--charts", action="store_true", help="Enable stationary chart checks with pixel verification")
    diagnostic.add_argument("--visible", action="store_true", help="Enable live first hits and matched off play or pixel verification")
    parser.add_argument("--visible-requests", choices=("0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "18", "19", "20", "21", "22", "24", "26"),
                        help="Tile (0), original triangle (1), filtered (2), cache zero (3), frozen (4), "
                             "vertex (5), direct (6), sparse transfer zero/live (7), frozen (8), variable (9), "
                             "quadrature (10), shared (11), exposed zero (18), bins zero (19), relay zero (20), intervals (21), tile (22), paged tile (24) or receiver demand (26)")
    parser.add_argument("--visible-rays", type=int, help="1..64 directions per visible receiver, default 32")
    parser.add_argument("--demand-timing", action="store_true",
                        help="Include a nested GPU timer for the cache request raster")
    diagnostic.add_argument("--chart-cost", action="store_true", help="Short paired off and placement lookup trials without readback")
    diagnostic.add_argument("--temporal16", action="store_true", help="Ordinary adaptive materials and 16-order propagation")
    diagnostic.add_argument("--published", action="store_true", help="Enable only the compact atlas publication receiver")
    diagnostic.add_argument("--filtered", action="store_true", help="Enable the filtered receiver in a marked diagnostic session APK")
    parser.add_argument("--verify-pixels", action="store_true", help="Enable 720p idle hashes and the separate temporal16 tour pixel check")
    parser.add_argument("--peak", action="store_true", help="Build a temporal16 or visible 24/26 memory diagnostic accepting only peak launches")
    args = parser.parse_args()
    session = args.mode == "session"
    visible_depth = args.visible and args.opaque == "depth"
    transfer = args.visible_requests in ("7", "8", "9", "10", "11", "18", "19", "20", "21", "22", "24", "26")
    visible_reuse = args.visible and args.stationary == "reuse" and transfer
    interval_peak = args.peak and args.visible and args.visible_requests in ("24", "26")
    if args.tile_winner and (PACKAGE != BASE_PACKAGE+".research" or args.visible_requests != "26" or args.peak
                             or not (session and visible_depth and visible_reuse and args.material_texels)):
        parser.error("--tile-winner requires the mirrored research demand session with opaque depth and reuse")
    if interval_peak and (PACKAGE != BASE_PACKAGE+".research" or not args.material_texels or args.verify_pixels):
        parser.error("Visible peak requires the research package and --material-texels without --verify-pixels")
    if args.visible_requests in ("20", "22", "24", "26") and not (visible_depth and visible_reuse):
        parser.error("Relay and tile require --visible --opaque-depth --stationary reuse")
    if args.stationary and args.opaque and not (visible_depth and visible_reuse):
        parser.error("Only visible transfer accepts --stationary reuse together with --opaque-depth")
    if (args.stationary or args.opaque) and (not session or not (args.chart_cost or args.charts or visible_depth or visible_reuse) or not args.point_shadows
                                            or args.chart_compute or args.uniform_maps or args.peak and not interval_peak):
        parser.error("Opaque diagnostics require session --point-shadows and --charts or --chart-cost without compute, or --visible with --opaque-depth or transfer reuse")
    receiver = next((r for r in ("published", "filtered", "temporal16", "charts", "visible") if getattr(args, r)), "")
    if args.visible_requests is not None and (not session or not args.visible):
        parser.error("--visible-requests requires a visible session")
    if (transfer or args.visible_requests in ("3", "4", "5", "6")) and args.visible_rays not in (None, 32):
        parser.error("Surface cache and sparse transfer controls require --visible-rays 32")
    if args.demand_timing and args.visible_requests not in ("3", "4"):
        parser.error("--demand-timing requires --visible --visible-requests 3 or 4")
    if args.visible_rays is not None and (not args.visible or not 1 <= args.visible_rays <= 64):
        parser.error("--visible-rays requires --visible and a value from 1 to 64")
    if args.visible:
        if not args.point_shadows or args.uniform_maps or args.peak and not interval_peak or args.chart_compute:
            parser.error("--visible requires --point-shadows and ordinary materials without competing diagnostics")
        if interval_peak:
            receiver = "intervalpeak"
        else:
            args.verify_pixels = True
    if args.chart_cost:
        if not session or not args.point_shadows or args.verify_pixels or args.uniform_maps or args.peak:
            parser.error("--chart-cost requires session --point-shadows without pixel, uniform-map or pressure diagnostics")
        receiver = "chartcost"
    if (args.material_texels or args.point_shadows) and not (args.charts or args.chart_cost or args.visible):
        parser.error("--material-texels and --point-shadows require --charts, --chart-cost or --visible")
    if args.chart_compute and not args.charts:
        parser.error("--chart-compute requires --charts")
    if args.charts:
        args.verify_pixels = True
    if receiver and not session:
        parser.error(f"--{receiver} requires session")
    if args.peak and not interval_peak and (not args.temporal16 or args.verify_pixels):
        parser.error("--peak requires session --temporal16 without --verify-pixels")
    if args.published and not args.reuse_archive:
        parser.error("--published uses the dedicated cook, supply --reuse-archive")
    if args.verify_pixels and not receiver:
        parser.error("--verify-pixels requires session --filtered, --published, --temporal16 or --charts")
    if session and (args.measure or args.sustain or args.route != "tour" or args.receiver != "spatial" or args.subdivisions != "6"):
        parser.error("Choose the session mode, route and receiver at launch")
    if args.sustain and (args.mode not in ("off", "shared") or args.route != "tour"):
        parser.error("--sustain requires off or shared on the tour route")
    original = args.mode == "original"
    engine = (args.engine or (CACHE_ROOT / "gi-original" if original else ROOT)).resolve()
    game = (args.project or CACHE_ROOT / ("gi-production" if original else "gi-live")).resolve()
    if args.peak:
        for name in ("session_android.go", "pressure_android.go", "pressure.go", "door.go", "surface.go"):
            src = game / "src/gameplay" / name
            if not src.is_file() or src.read_text(encoding="utf8") != (HERE.parent / "gameplay" / name).read_text(encoding="utf8"):
                parser.error(f"Copy current {name} into the Gallery diagnostic project before building --peak")
    if args.verify_pixels and not (game / "src/gameplay/pixels_android.go").is_file():
        parser.error("Copy pixels_android.go and session_android.go from tools/gi-production/gameplay into the test project")
    if args.charts or args.chart_cost or args.visible:
        sources = ("tour.go",) if args.chart_cost else ("pixels_android.go",)
        if args.visible:
            sources += ("tour.go",)
        for name in ("session_android.go", "bench.go", "surface.go", "visible.go", *sources):
            src = game / "src/gameplay" / name
            if not src.is_file() or src.read_text(encoding="utf8") != (HERE.parent / "gameplay" / name).read_text(encoding="utf8"):
                parser.error(f"Copy current {name} into the chart diagnostic project")
    if args.published:
        for name in ("session_android.go", "pixels_android.go") if args.verify_pixels else ("session_android.go",):
            src = game / "src/gameplay" / name
            if not src.is_file() or src.read_bytes() != (HERE.parent / "gameplay" / name).read_bytes():
                parser.error(f"Copy {name} from tools/gi-production/gameplay into the published project")
        surface = (game / "src/gameplay/surface.go").read_text(encoding="utf8")
        if ('Receiver == "published"' not in surface or "go:embed" in surface
                or not (game / "kaiju/rendering/published_atlas.go").is_file()):
            parser.error("Expected the compact transport and texture publication project from publish.py")
    tools = build_tools(args.sdk.resolve())
    android = args.sdk.resolve() / "platforms/android-37.0/android.jar"
    if not android.is_file():
        android = args.sdk.resolve() / "platforms/android-36/android.jar"
    print("Android tools:", tools, android, args.ndk.resolve(), PACKAGE, flush=True)
    glue = args.ndk.resolve() / "sources/android/native_app_glue"
    llvm = args.ndk.resolve() / "toolchains/llvm/prebuilt/windows-x86_64/bin"
    clang = llvm / "clang.exe"
    for path in [clang, android, tools / "aapt2.exe", game / ("src/go.mod" if args.published else "database/project.json")]:
        if not path.is_file():
            parser.error(f"Missing {path}")
    tags = [] if original else ["surfacegi"]
    if args.peak:
        tags.append("gipeak")
    if args.uniform_maps:
        if not args.temporal16:
            parser.error("--uniform-maps requires --temporal16")
        tags.append("uniformmaps")
    if not args.reuse_archive:
        run("go", "run", "-tags=editor,debug,rawsrc,filedrop", HERE / "archive.go",
            game, *tags, cwd=engine / "src")
    archive = game / "build/game.dat"
    if not archive.is_file():
        parser.error(f"Missing {archive}")

    CACHE.mkdir(parents=True, exist_ok=True)
    # Keep the signing identity stable even with a volatile build directory.
    key = DEFAULT_CACHE_ROOT / "gi-android/afterlight-debug.p12"
    key.parent.mkdir(parents=True, exist_ok=True)
    suffix = "-long" if args.sustain else "-log" if args.measure else ""
    output = CACHE if args.receiver == "spatial" else CACHE / "lattice"
    if args.subdivisions != "6":
        output = output / ("n" + args.subdivisions)
    output = args.output_dir.resolve() if args.output_dir else output
    output.mkdir(parents=True, exist_ok=True)
    identity = (f"session-{receiver}-" if receiver else "session-") + uuid.uuid4().hex
    apk = output / (f"afterlight-{identity}.apk" if session else f"{args.mode}-{args.route}{suffix}.apk")
    if session and apk.exists():
        parser.error("Preserve prior session builds. Choose a new --output-dir")
    with TemporaryDirectory(dir=CACHE) as tmp:
        work = Path(tmp)
        lib = work / "lib" / ABI
        lib.mkdir(parents=True)
        target = "aarch64-linux-android28"
        env = dict(os.environ, GOOS="android", GOARCH="arm64", CGO_ENABLED="1",
                   CC=(llvm / f"{target}-clang.cmd").as_posix(),
                   CXX=(llvm / f"{target}-clang++.cmd").as_posix(),
                   CGO_CFLAGS=f'-D__android__=1 "-I{glue.as_posix()}"',
                   CGO_LDFLAGS="-landroid -llog -Wl,-z,max-page-size=16384")
        flags = f"-X game/gameplay.Mode={args.mode} -X game/gameplay.Route={args.route}"
        if not original:
            flags += f" -X game/gameplay.Receiver={args.receiver}"
            flags += f" -X game/gameplay.Subdivisions={args.subdivisions}"
        if args.measure:
            flags += " -X game/gameplay.Measure=log"
        elif args.sustain:
            flags += " -X game/gameplay.Sustain=log"
        if session:
            tags.append("afterlight_session")
            if args.demand_timing:
                tags.append("surfacedemandtiming")
            if args.verify_pixels:
                tags.append("afterlightpixels")
            flags = "-X game/gameplay.Mode=off"
            if receiver:
                if "sessionDiagnostic" not in (game / "src/gameplay/session_android.go").read_text(encoding="utf-8"):
                    parser.error("Copy the diagnostic session gameplay files into the project before building")
                flags += f" -X game/gameplay.sessionDiagnostic={receiver}"
                if args.published or args.temporal16 or args.charts or args.chart_cost or args.visible:
                    flags += f" -X game/gameplay.sessionBuild={identity}"
                if args.visible:
                    flags += f" -X game/gameplay.Visible=1 -X game/gameplay.VisibleRays={args.visible_rays or 32}"
                    if args.visible_requests is not None:
                        flags += f" -X game/gameplay.PrimitiveRequests={args.visible_requests}"
                if args.stationary:
                    flags += f" -X game/gameplay.Stationary={args.stationary}"
                if args.opaque:
                    flags += f" -X game/gameplay.sessionOpaque={args.opaque}"
                    if args.opaque == "depth":
                        flags += " -X kaijuengine.com/rendering.opaqueDepthOption=1"
                        if args.visible_requests in ("22", "24", "26"):
                            flags += " -X kaijuengine.com/rendering.opaqueTileOption=1"
                            if args.tile_winner:
                                flags += " -X kaijuengine.com/rendering.opaqueTileWinnerOption=1"
                    else:
                        flags += " -X game/gameplay.OpaqueReplacement=1"
                if args.chart_cost or args.stationary or args.opaque or args.visible:
                    with archive.open("rb") as data:
                        flags += " -X game/gameplay.chartCostArchive=" + hashlib.file_digest(data, "sha256").hexdigest()
        if args.point_shadows:
            flags += " -X game/gameplay.PointShadows=1"
        if args.material_texels:
            flags += " -X game/gameplay.MaterialTexels=1"
        if args.chart_compute:
            flags += " -X game/gameplay.ChartCompute=1"
        run("go", "build", "-buildmode=c-shared", "-tags=" + ",".join(tags),
            "-ldflags", flags, "-o", lib / "libkaiju_android.so", ".", env=env, cwd=game / "src")
        bridge = engine / "src/editor/project_templates/android/app/src/main/cpp/native-lib.cpp"
        if session:
            bridge = HERE / "session/native.cpp"
        run(clang, "--target=" + target, "-fPIC", "-c", glue / "android_native_app_glue.c",
            "-o", work / "glue.o")
        run(clang, "--target=" + target, "-fPIC", "-shared", "-I", glue, "-I", lib,
            bridge, work / "glue.o", "-L", lib, "-lkaiju_android", "-landroid", "-llog",
            "-Wl,-z,defs,-z,max-page-size=16384", "-o", lib / "libkaijuengine.so")
        version = ["--version-name", identity] if session else []
        manifest = HERE / "AndroidManifest.xml"
        activity = HERE / ("session/MainActivity.java" if session else "MainActivity.java")
        if PACKAGE != BASE_PACKAGE:
            for source in (manifest, activity):
                (work / source.name).write_text(source.read_text().replace(BASE_PACKAGE, PACKAGE), encoding="utf8")
            manifest, activity = work / manifest.name, work / activity.name
        run(tools / "aapt2.exe", "link", *version, "-I", android, "--manifest", manifest,
            "-o", work / "raw.apk")
        run("javac", "--release", "11", "-classpath", android, "-d", work, activity)
        run("java", "-cp", tools / "lib/d8.jar", "com.android.tools.r8.D8", "--min-api", "28",
            "--lib", android, "--output", work, work / PACKAGE.replace(".", "/") / "MainActivity.class")
        with zipfile.ZipFile(work / "raw.apk", "a", compression=zipfile.ZIP_DEFLATED, compresslevel=1) as z:
            z.write(archive, "assets/game.dat", compress_type=zipfile.ZIP_STORED if args.store_archive else None)
            for path in [work / "classes.dex", *sorted(lib.glob("*.so"))]:
                z.write(path, path.relative_to(work).as_posix())
        run(tools / "zipalign.exe", "-f", "4", work / "raw.apk", work / "aligned.apk")
        if not key.exists():
            run("keytool", "-genkeypair", "-keystore", key, "-storepass", "android",
                "-keypass", "android", "-alias", "afterlight", "-keyalg", "RSA", "-validity",
                "3650", "-dname", "CN=Afterlight Local Test")
        signer = tools / "lib/apksigner.jar"
        run("java", "-jar", signer, "sign", "--ks", key, "--ks-pass", "pass:android",
            "--out", work / "signed.apk", work / "aligned.apk")
        run("java", "-jar", signer, "verify", work / "signed.apk")
        (work / "signed.apk").replace(apk)
    for path in [archive, apk]:
        with path.open("rb") as stream:
            print(hashlib.file_digest(stream, "sha256").hexdigest(), path)


if __name__ == "__main__":
    main()
