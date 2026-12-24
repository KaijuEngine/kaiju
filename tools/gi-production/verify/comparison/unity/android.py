"""Prepare a separate Unity Android project and replay pulled evidence. No device I/O."""
import argparse
import csv
import hashlib
import json
import math
from pathlib import Path
import re
import secrets
from statistics import mean

import player
import prepare


PACKAGE = "org.kaiju.afterlight.urp"
REMOTE = f"/sdcard/Android/data/{PACKAGE}/files/gallery"
TICKS = {"tour": (10, 40, 160, 221, 324, 325, 360, 361, 370, 372),
         "idle": (10, 90), "door": (10, 40, 41, 80, 81, 120, 121, 160)}
LINEAR = (10, 40, 41, 44, 60, 80, 81, 84, 120, 121, 160, 221, 325, 328, 360, 361, 372)

# RenderGraph inspection uses these members only during capture. Pin them
# explicitly through IL2CPP stripping instead of preserving entire assemblies.
LINK = """<linker>
  <assembly fullname="Unity.RenderPipelines.Core.Runtime">
    <type fullname="UnityEngine.Rendering.RenderGraphModule.RenderGraph">
      <field name="m_RenderPasses"/>
    </type>
    <type fullname="UnityEngine.Rendering.RenderGraphModule.RenderGraphPass">
      <property name="name" accessors="get"/>
    </type>
  </assembly>
  <assembly fullname="Unity.RenderPipelines.Universal.Runtime">
    <type fullname="UnityEngine.Rendering.Universal.UniversalResourceData">
      <property name="irradianceTexture" accessors="get"/>
    </type>
  </assembly>
</linker>
"""


def require(condition, message):
    if not condition:
        raise ValueError(message)


def pc_quality(text, guid):
    """Keep the template's PC quality and renderer together on Android."""
    require(re.fullmatch("[0-9a-f]{32}", guid), "Invalid PC_RPAsset GUID")
    parts = text.split("    excludedTargetPlatforms:\n")
    require(len(parts) == 3 and "    name: Mobile\n" in parts[0] and
            "    name: PC\n" in parts[1] and f"guid: {guid}," in parts[1] and
            "    - Android\n" not in parts[1] and parts[2].count("    - Android\n") == 1 and
            parts[2].count("    Android: 0\n") == 1 and "  m_CurrentQuality: 1\n" in parts[0],
            "Unexpected Unity 6.7 URP template quality settings")
    parts[1] = "    - Android\n" + parts[1]
    parts[2] = parts[2].replace("    - Android\n", "").replace("    Android: 0\n", "    Android: 1\n")
    return "    excludedTargetPlatforms:\n".join(parts)


def project(editor, dest, gallery):
    data = editor.parent / "Data"
    settings = data / "PlaybackEngines/AndroidPlayer/Variations/il2cpp/Release/StaticLibs/arm64-v8a/compile.rsp"
    flags = settings.read_text(encoding="utf8").splitlines()
    require("-DSURFACE_CACHE_SUPPORTED=1" in flags and
            "-DINCLUDE_UNIFIED_RAYTRACING_COMPUTE_BACKEND=1" in flags, "Unsupported Android player")
    require(editor.parent.parent.name == "6000.7.1f1", "The observer targets Unity 6000.7.1f1")
    prepare.prepare(editor, dest, gallery)
    manifest = dest / "Packages/manifest.json"
    packages = json.loads(manifest.read_bytes())
    require(packages["dependencies"][prepare.URP] == "17.7.0", "Expected URP 17.7.0")
    packages["dependencies"]["com.unity.modules.androidjni"] = "1.0.0"
    manifest.write_text(json.dumps(packages, indent=2), encoding="utf8")
    meta = (dest / "Assets/Settings/PC_RPAsset.asset.meta").read_text(encoding="utf8")
    guid, = re.findall(r"^guid: ([0-9a-f]{32})$", meta, re.MULTILINE)
    quality = dest / "ProjectSettings/QualitySettings.asset"
    quality.write_text(pc_quality(quality.read_text(encoding="utf8"), guid), encoding="utf8")
    (dest / "Assets/Afterlight/link.xml").write_text(LINK, encoding="utf8")


def sessions(linear):
    for action in ("capture", "linear") if linear else ("capture",):
        for route in ("tour", "door", "idle"):
            if action == "linear" and route == "idle":
                continue
            for mode in ("off", "on"):
                yield f"{action}-{route}-{mode}", action, route, mode
    for route, trial, slot, mode in player.blocks():
        yield f"{route}-{trial}-{slot}-{mode}", "measure", route, mode


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def plan(project_dir, out, linear):
    apk = project_dir / "Android/Afterlight.apk"
    source = project_dir / "Assets/Inputs/Gallery.json"
    metadata = json.loads((project_dir / "Assets/Inputs/manifest.json").read_bytes())
    require(metadata["outputs"]["Gallery.json"] == digest(source), "Gallery input changed")
    records = []
    for name, action, route, mode in sessions(linear):
        token = secrets.token_hex(8)
        records.append(dict(name=name, token=token, intent=f"{action}:{route}:{mode}:{token}",
                            remote=f"{REMOTE}/{token}"))
    result = dict(package=PACKAGE, activity="com.unity3d.player.UnityPlayerActivity",
                  apk_sha256=digest(apk), scene_sha256=digest(source), linear=linear, sessions=records)
    out.mkdir(parents=True, exist_ok=False)
    (out / "Gallery.json").write_bytes(source.read_bytes())
    (out / "plan.json").write_text(json.dumps(result, indent=2), encoding="utf8")
    print(json.dumps(result, indent=2))


def expected_pose(scene, route, tick, linear):
    f = scene["frames"][(tick - 1) % 360 if route == "tour" else 0]
    p, y, _ = map(math.radians, f["rotation"])
    x, h, z = (5.7, 1.55, 2.6) if route == "door" else f["position"]
    a, b, c = f["lamp"]
    door = next(obj["position"][1] for obj in scene["objects"] if obj["name"] == "Partition")
    if route == "door" and ((tick - 1) // 40) % 2:
        door += 10
    return (x, h, -z, -math.sin(y), math.sin(p)*math.cos(y), math.cos(p)*math.cos(y),
            a, b, -c, f["power"] / math.pi if linear else f["power"], door)


def check_frames(path, run, scene):
    route = run["route"]
    with (path / "frames.csv").open(encoding="utf-8-sig", newline="") as f:
        rows = list(csv.DictReader(f))
    require(len(rows) == run["presented"], "Missing capture ticks")
    previous = -1
    for i, row in enumerate(rows, 1):
        frame = run["firstFrame"] + i - 1
        require(int(row["tick"]) == i and int(row["frame"]) == frame and
                int(row["host_ticks"]) > previous, f"Discontinuous frame {i}")
        previous = int(row["host_ticks"])
        if i >= 10:
            require(int(row["graph"]) == frame and row["active"] == str(run["mode"] == "on"),
                    f"Wrong Android graph at {i}")
        pose = expected_pose(scene, route, i, run["action"] == "linear")
        keys = "x y z fx fy fz lx ly lz power partition".split()
        require(all(math.isclose(float(row[key]), value, rel_tol=0, abs_tol=2e-5)
                    for key, value in zip(keys, pose, strict=True)), f"Different pose at {i}")


def read_image(file):
    import numpy as np
    # Unity ReadPixels starts at the bottom left. Preserve all four channels on disk.
    pixels = np.fromfile(file, dtype="<f2" if file.suffix == ".rgba16" else "u1")
    rgb = pixels.reshape(720, 1280, 4)[::-1, :, :3].astype(np.float32)
    require(np.isfinite(rgb).all() and rgb.min() >= 0, "Invalid Android pixels")
    return rgb


def start_record(path, run, intent, pid=None):
    token = intent.split(":")[-1]
    file = path / "started.txt"
    require(file.is_file(), "Missing start record")
    process, sep, message = file.read_bytes().decode("utf8").partition(" ")
    require(sep and re.fullmatch("[1-9][0-9]*", process) and (pid is None or pid == process),
            "Unexpected launch PID")
    expected = (f"AFTERLIGHT_ANDROID {token} start {intent} {run['graphics']} {run['gpu']} "
                f"backend={run['backend']} build={run['build']}")
    require(message == expected, "Launch and session metadata differ")
    return message


def check_session(path, scene, intent):
    action, route, mode, token = intent.split(":")
    run = json.loads((path / "done.json").read_bytes())
    expected = dict(token=token, action=action, route=route, mode=mode, player=PACKAGE,
                    version="6000.7.1f1", graphics="Vulkan", quality="Medium", pipeline="PC_RPAsset",
                    width=1280, height=720, multi=True, patches=True, observer=action != "measure",
                    presented=169 if action == "measure" else TICKS[route][-1])
    require(expected.items() <= run.items(), f"Wrong Android run {path.name}")
    require(run["backend"] in ("compute", "hardware") and run["build"] and run["gpu"] and
            "duo 2" in run["device"].lower() and run["frequency"] > 0 and run["targetRate"] > 0 and
            min(run["windowWidth"], run["windowHeight"]) > 0, f"Invalid Android device {path.name}")
    start_record(path, run, intent)
    files = {p.name for p in path.iterdir()}
    if action == "measure":
        require(files == {"timing.csv", "done.json", "started.txt"}, "Unexpected timing artifacts")
        data = player.read(path / "timing.csv", route, mode)
        with (path / "timing.csv").open(encoding="utf-8-sig") as f:
            entries = dict(item.split("=", 1) for item in next(f).strip().split()[1:])
            rows = list(csv.DictReader(f))
        require(int(entries["frequency"]) == run["frequency"] and entries["version"] == run["version"]
                and run["format"].endswith("_SRGB"),
                "Mismatched player or clock")
        samples = [int(row["latest_start"]) for row in rows]
        gpu = [float(row["latest_gpu_ms"]) for row in rows]
        cpu = [float(row["latest_cpu_ms"]) for row in rows]
        require(all(math.isfinite(x) and x >= 0 for x in gpu + cpu) and min(samples) >= 0,
                "Invalid polled CPU or GPU time")
        return run, dict(intervals=len(data), mean_ms=sum(data)/len(data),
                         zero_gpu=gpu.count(0), repeated_polls=len(samples)-len(set(samples)))
    check_frames(path, run, scene)
    linear = action == "linear"
    ticks = tuple(i for i in LINEAR if i <= run["presented"]) if linear else TICKS[route]
    ext = ".rgba16" if linear else ".rgba8"
    require((run["format"] == "R16G16B16A16_SFloat") if linear else run["format"].endswith("_SRGB"),
            "Unexpected readback format")
    require(files == {"done.json", "frames.csv", "started.txt"} | {f"{i:03}{ext}" for i in ticks}, "Missing or extra frames")
    values = {}
    for i in ticks:
        f = path / f"{i:03}{ext}"
        rgb = read_image(f)
        dark = route == "tour" and 325 <= i <= 360
        if mode == "off" and dark:
            require(rgb.max() == 0, "Disabled light still visible with GI off")
        elif not dark:
            require(rgb.max() > rgb.min(), f"Missing scene at {i}")
        values[i] = dict(sha256=digest(f), rgb_sha256=hashlib.sha256(rgb.tobytes()).hexdigest(),
                         mean=float(rgb.mean(dtype="float64")))
    if mode == "off":
        if route == "tour":
            require(len({values[i]["rgb_sha256"] for i in (10, 40, 160, 221)}) == 4, "Missing motion")
            if not linear:
                require(values[10]["rgb_sha256"] == values[370]["rgb_sha256"], "Repeated off pose changed")
        elif route == "idle":
            require(values[10]["rgb_sha256"] == values[90]["rgb_sha256"], "Moving idle control")
        else:
            require(values[10]["rgb_sha256"] == values[81]["rgb_sha256"] != values[41]["rgb_sha256"],
                    "Missing door closure")
    return run, values


def summarize(out):
    # Same U4 mirrored pairing. Session folders keep the raw CSV with its done.json.
    trials = {}
    for route, trial, slot, mode in player.blocks():
        data = player.read(out / f"{route}-{trial}-{slot}-{mode}" / "timing.csv", route, mode)
        arms = trials.setdefault(route, {}).setdefault(trial, {"off": [], "on": []})
        arms[mode].extend(data)
    summary = {}
    for route, blocks in trials.items():
        paired = [[b-a for a, b in zip(arms["off"], arms["on"], strict=True)] for arms in blocks.values()]
        delta = [v for trial in paired for v in trial]
        summary[route] = dict(pairs=len(delta), off=mean(mean(x["off"]) for x in blocks.values()),
                              on=mean(mean(x["on"]) for x in blocks.values()), mean=mean(delta),
                              p95=sorted(delta)[math.ceil(.95 * len(delta))-1],
                              maximum=max(delta), trial_means=[mean(t) for t in paired])
    return summary


def replay(out, name=None, captures_only=False):
    plan = json.loads((out / "plan.json").read_bytes())
    require(digest(out / "Gallery.json") == plan["scene_sha256"], "Changed scene")
    scene = json.loads((out / "Gallery.json").read_bytes())
    expected = list(sessions(plan["linear"]))
    require(len(expected) == len(plan["sessions"]) == len({s["token"] for s in plan["sessions"]}),
            "Missing or repeated session")
    result, identity, capture = {}, None, {}
    for spec, (label, action, route, mode) in zip(plan["sessions"], expected, strict=True):
        token = spec["token"]
        require(re.fullmatch("[a-f0-9]{16}", token) and spec["name"] == label and
                spec["intent"] == f"{action}:{route}:{mode}:{token}", "Unexpected plan")
        if name and name != label or captures_only and action == "measure":
            continue
        run, values = check_session(out / label, scene, spec["intent"])
        fields = ("device", "build", "driver", "gpu", "backend", "windowWidth", "windowHeight",
                  "targetRate", "frequency")
        current = tuple(run[k] for k in fields)
        if identity is None:
            identity = current
        require(identity == current, "Player, window, device or refresh rate changed")
        result[label] = values
        if name or action == "measure":
            continue
        if mode == "off":
            capture = values
        else:
            delta = {i: values[i]["mean"] - capture[i]["mean"] for i in values}
            lit = [i for i in values if not (route == "tour" and 325 <= i <= 360)
                   and not (route == "door" and i <= 40)]
            require(all(delta[i] > 0 for i in lit if route != "door" or 41 <= i <= 80 or i > 120),
                    "No positive GI response on lit samples")
            if route == "door":
                require(all(values[i]["rgb_sha256"] == capture[i]["rgb_sha256"] for i in (10, 40)),
                        "Mismatched initial sealed control")
            result[action + "-" + route + "-added"] = delta
    require(result, "Unknown Android session")
    if not name and not captures_only:
        result["host_ms"] = summarize(out)
    return result


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    commands = cli.add_subparsers(dest="command", required=True)
    p = commands.add_parser("prepare")
    p.add_argument("editor", type=Path)
    p.add_argument("project", type=Path)
    p.add_argument("--gallery", type=Path, required=True)
    p = commands.add_parser("plan")
    p.add_argument("project", type=Path)
    p.add_argument("out", type=Path)
    p.add_argument("--linear", action="store_true")
    p = commands.add_parser("replay")
    p.add_argument("out", type=Path)
    group = p.add_mutually_exclusive_group()
    group.add_argument("--name")
    group.add_argument("--captures-only", action="store_true")
    args = cli.parse_args()
    if args.command == "prepare":
        project(args.editor.resolve(), args.project.resolve(), args.gallery.resolve())
    elif args.command == "plan":
        plan(args.project, args.out, args.linear)
    else:
        print(json.dumps(replay(args.out, args.name, args.captures_only), indent=2))
