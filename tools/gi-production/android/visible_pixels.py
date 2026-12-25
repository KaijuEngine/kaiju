"""Verify the live first-hit response at every pose of the public 720p tour.

Use --project DIR for an existing Windows build or --serial ID --apk FILE
for the installed Android session --visible --point-shadows build. Supply
--scene NAME --output NEW.json and match --rays, --material-texels and
--opaque-depth. Select --cache zero or --cache frozen for the surface cache.
Use --transfer live, zero or frozen for fixed world rows. Requests 7 (live
and zero) and 8 (frozen) both use 32 fixed geometric samples per row.
--transfer variable uses request 9 with 1024 preparation directions and
up to 96 links per row. --transfer quadrature uses request 10 with 4096
directions and up to 48 stored hits per row. --transfer shared uses request 11
with 4096 directions and up to 128 links per row. All retain the rays=32 control.
Windows-only --transfer device uses request 12 and two 64-byte pushes
per changed update of the original 32-link field. Windows --transfer pieces
and pieces-zero select the contact patches for live and mapped zero.
Windows --transfer exposed, packets, compressed, queue and flux select requests 15, 16, 17, 23 and 25.
Windows --transfer polar uses request 27 on the angular contact player.
On both platforms --transfer exposed-zero and bins-zero select lookup-only
requests 18 and 19 with the same contact patch limits and no live tracing.
Request 20 (--transfer relay-zero) adds one 720p scratch buffer and
requires --opaque-depth --stationary reuse on both arms.
Add --prepared FILE to load matching geometry for the live arm only.
Replay with --replay FILE.json or compare the two controls using
--replay ZERO.json --compare-frozen FROZEN.json. This is an untimed display check. Full-frame
RGB hashes cannot establish spatial isolation or photometric accuracy.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
from tempfile import TemporaryDirectory
import zipfile

import chart_pixels
import receiver_pixels
import session
import tour_pixels
from tour_pixels import TICKS, VIEW

FORMAT = "afterlight-visible-tour-v1"
ZERO_FORMAT = "afterlight-visible-zero-tour-v1"
CACHE_FORMAT = "afterlight-visible-cache-tour-v1"
CACHE_REQUESTS = {"zero": "3", "frozen": "4", "vertex": "5", "direct": "6"}
ANDROID_TRANSFERS = {"zero": "7", "live": "7", "frozen": "8", "variable": "9", "quadrature": "10", "shared": "11",
                     "exposed-zero": "18", "bins-zero": "19", "relay-zero": "20", "intervals": "21", "tile": "22", "pages": "24", "demand": "26", "winner": "26"}
BALANCED_TRANSFERS = ("balance", "cubature", "pool", "stable", "flexible", "projected", "polar")
WINDOWS_ONLY = {"device": "12", "pieces": "13", "pieces-zero": "14", "exposed": "15", "packets": "16", "compressed": "17", "queue": "23", "flux": "25", "bands": "27", "hits": "27", **dict.fromkeys(BALANCED_TRANSFERS, "27")}
TRANSFER_REQUESTS = {**ANDROID_TRANSFERS, **WINDOWS_ONLY}
PACKET_TRANSFERS = ("packets", "compressed")
INTERVAL_TRANSFERS = ("intervals", "tile", "pages", "demand", "winner")
PREPARABLE = ("exposed", "queue", "flux", "bands", *PACKET_TRANSFERS, *INTERVAL_TRANSFERS)
PIECE_LIVE = ("pieces", "hits", *BALANCED_TRANSFERS, *PREPARABLE)
DEVICE_LIVE = ("queue", "flux", "bands", "hits", *BALANCED_TRANSFERS, "device", "pieces", "exposed", *PACKET_TRANSFERS)
LIVE_TRANSFERS = ("live", "variable", "quadrature", "shared", *INTERVAL_TRANSFERS, *DEVICE_LIVE)
DEVICE_PUSH = 2*64
PIECE_LIMITS = dict(max_donors=65535, max_width=1024, max_height=512)
RELAY_BYTES = 1280*720*4
PREPARATION = {
    "variable": dict(transfer=9, directions=1024, max_width=96),
    "quadrature": dict(transfer=10, directions=4096, max_width=48, max_hits=1_000_000),
    "shared": dict(transfer=11, directions=4096, max_width=128, max_links=1_250_000, max_donors=65535),
    "device": dict(transfer=12, directions=32, max_donors=16384, dispatches=2, push_bytes=64),
    "pieces": dict(transfer=13, directions=32, **PIECE_LIMITS, dispatches=2, push_bytes=64),
    "exposed-zero": dict(transfer=18, directions=32, **PIECE_LIMITS),
    "bins-zero": dict(transfer=19, directions=32, **PIECE_LIMITS),
    "relay-zero": dict(transfer=20, directions=32, scratch_bytes=RELAY_BYTES, **PIECE_LIMITS),
    "intervals": dict(transfer=21, strata=4, max_donors=16384, max_members=64, max_intervals=5250000,
                      max_sites=40000, max_row=512),
    "pieces-zero": dict(transfer=14, directions=32, **PIECE_LIMITS),
    "exposed": dict(transfer=15, directions=32, **PIECE_LIMITS, dispatches=2, push_bytes=64),
    "packets": dict(transfer=16, **PIECE_LIMITS, dispatches=2, push_bytes=64,
                    max_packets=384, large=128, packet_width=8),
    # Packed payload plus one descriptor and one tap word per row.
    "compressed": dict(transfer=17, **PIECE_LIMITS, dispatches=2, push_bytes=64,
                       max_packets=128, packet_width=8, max_packed_bytes=60_000_000),
}
PREPARATION["tile"] = dict(PREPARATION["intervals"], transfer=22)
PREPARATION["pages"] = dict(PREPARATION["intervals"], transfer=24, page_rows=256)
PREPARATION["demand"] = dict(PREPARATION["pages"], transfer=26, view_demand=1)
PREPARATION["winner"] = dict(PREPARATION["demand"], final_depth=1)
LEGACY_QUEUE = dict(PREPARATION["intervals"], transfer=23, dispatches=2, push_bytes=64)
PREPARATION["queue"] = dict(LEGACY_QUEUE, max_row=1024, batch_rows=128)
PREPARATION["flux"] = dict(PREPARATION["queue"], transfer=25, max_intervals=6000000,
                           max_cuts=24, threshold_divisor=8192, swept=1)
PREPARATION["bands"] = dict(PREPARATION["flux"], transfer=27, bands=1)
PREPARATION["balance"] = dict(transfer=27, bands=1, max_sites=40000, directions=32, donors=1984, mask_words=64, dispatches=2, push_bytes=64)
PREPARATION["cubature"] = dict(PREPARATION["balance"], donors=6144, nodes=3, block=24)
PREPARATION["pool"] = dict(PREPARATION["cubature"], shared_words=62)
PREPARATION["stable"] = dict(PREPARATION["pool"], position_phase=1)
PREPARATION["flexible"] = dict(PREPARATION["stable"], max_sites=48000, max_row_words=6560000)
PREPARATION["projected"] = dict(PREPARATION["flexible"], projected=1)
PREPARATION["polar"] = dict(PREPARATION["projected"], polar=1)
PREPARATION["hits"] = dict(transfer=27, bands=1, max_sites=40000, directions=32, hit_words=6, dispatches=2, push_bytes=64)


def queue_preparation(executable):
    # Preserve the two archived 256x512 builds and their replay manifests.
    # Later device writers use the same scratch space with a wider stride.
    if executable in ("f975f88d5e0d0763c7aea943fa9e2a5182fbe325d95e211ebc58c4aae8321387",
                      "c2e75e60984113997dd688acb3192ba81c7aaf641f73afaac1fb9efff01b15d7"):
        return LEGACY_QUEUE.copy()
    return PREPARATION["queue"].copy()


TRANSFER_LOOKUP = "afterlight-transfer-lookup-tour-v1"
DOOR_FORMAT = "afterlight-visible-door-v1"
LAMP_FORMAT = "afterlight-transfer-lamp-v1"
LAMP_TICKS = range(10, 91)
LAMP_CHANGES = (19, 37, 55, 73)  # move, extinguish, restore, return
LAMP_UPLOAD = 32768*8  # Full Gallery RGBA16F atlas, including unsupported taps
MAX_IN_FLIGHT = 10  # vk_config.go upper bound. The active ring may be smaller.
MODES = ("off", "live")
ZERO_MODES = ("off", "lookup")
FACES = receiver_pixels.CHART_FACES
PROBE = re.compile(
    r"tick=(\d+) mode=(off|live|lookup) route=(?:tour|door|idle|lamp) rays=(\d+) faces=(\d+) "
    r"raster=1280x720 geometry=Original shadows=true texels=(true|false) "
    r"view=([0-9a-f]{64}) projection=([0-9a-f]{64}) eye=(\S+) lamp=(\S+) "
    r"cube=\{Published:(\d+) Faces:(\d+) Overflow:0 Invalid:0 Bytes:(\d+) Fallback:\} "
    r"mirror=\{Enabled:(true|false) GPUBytes:(\d+) Images:(\d+) CapturedBytes:(\d+) Headers:(\d+) "
    r"ActiveGroups:(\d+) ActiveSlots:(\d+) ImageSlots:(\d+) Invalidations:0 Rejected:0\} GI=(\{.*\})")
STATE = re.compile(
    r"\{Faces:(\d+) Sites:(\d+) Lights:(\d+) CPUBytes:(\d+) GPUBytes:(\d+) UploadedBytes:(\d+) "
    r"Skipped:0 Updates:(\d+) Fallback: Donors:(\d+) RelativeError:0 Orders:(\d+) FeedbackAge:0 Restored:false "
    r"Applied:\{Version:0 Orders:0 Temporal:false GuideOpenings:false IndirectOnly:false\} "
    r"SiteCount:(\d+) SiteFailure:0(?: CacheRejected:(\d+) CacheDrawBytes:(\d+))?\}")


def parse_state(text, *, cache_lookup=False, transfer=False):
    """Older builds predate the two trailing request counters."""
    match = STATE.fullmatch(text)
    if not match:
        raise ValueError(f"Missing site counters or failed GI publication {text}")
    donors = int(match[8])
    if bool(donors) != transfer or transfer and match[11] is None:
        raise ValueError(f"Unexpected donor count or missing transfer counters {text}")
    counters = None
    if match[11] is not None:
        rejected, draws = counters = int(match[11]), int(match[12])
        if cache_lookup:
            if rejected > 320*180 or not 0 < draws < 2**32 or draws % 4:
                raise ValueError(f"Invalid cache request or draw counters {text}")
        elif counters != (0, 0):
            raise ValueError(f"Unexpected cache work outside lookup {text}")
    return tuple(map(int, match.groups()[:10])), counters


def check_transfer(fields, scene, mode, lit, control, *, rebuild=False):
    faces, sites, lights, cpu, gpu, uploaded, updates, donors, orders, count = fields
    capacity = 32768
    if control in BALANCED_TRANSFERS:
        capacity = PREPARATION[control]["max_sites"]
        if mode != "live" or donors != PREPARATION[control]["donors"] or gpu < min(sites, 40000)*164*4:
            raise ValueError(f"Invalid balanced cache {fields}")
    elif control == "hits":
        capacity = 40000
        if mode != "live" or donors != sites*32 or gpu < donors*24:
            raise ValueError(f"Invalid runtime hit cache {fields}")
    elif control in PIECE_LIVE or control in ("pieces-zero", "exposed-zero", "bins-zero", "relay-zero"):
        capacity = PIECE_LIMITS["max_width"] * PIECE_LIMITS["max_height"]
        if mode != ("live" if control in PIECE_LIVE else "lookup") or donors > PIECE_LIMITS["max_donors"]:
            raise ValueError(f"Invalid contact patch mode or donor count {mode} {donors}")
    # Scratch shares the address allocation. It adds no sites or host uploads.
    if control == "relay-zero" and gpu <= RELAY_BYTES:
        raise ValueError(f"Insufficient GPU bytes for relay scratch and addresses {gpu}")
    if control in ("queue", "flux", "bands") and (donors > 16384 or sites > 40000):
        raise ValueError(f"Invalid device interval count {fields}")
    if control in INTERVAL_TRANSFERS:
        # Replacement posts the new geometry, zero atlas and staging copy.
        # GPU residency also counts Vulkan image and staging allocations
        # (including device padding) and ten reserved mutable headers.
        atlas = 524288 if rebuild else uploaded
        reserved = gpu-uploaded-atlas
        if (donors > 16384 or sites > 40000 or
                rebuild and (uploaded <= 2*atlas or reserved <= 0 or
                             all((reserved-pad) % (4*MAX_IN_FLIGHT) or reserved <= pad for pad in (0, 4096))) or
                atlas and (atlas not in (524288, 1048576, 2097152, 4194304) or atlas < 8*sites)):
            raise ValueError(f"Invalid interval resource count {fields}")
    if ((faces, lights, orders) != (FACES[scene], int(lit), int(mode == "live"))
            or not 0 < sites <= capacity or count != sites or min(cpu, gpu, donors, updates) <= 0
            or mode == "lookup" and (updates != 1 or uploaded)):
        raise ValueError(f"Invalid sparse transfer state {fields}")
    if control == "quadrature":
        limits = PREPARATION[control]
        # Donors is the actual count of retained first hits, with an
        # equal integer allowance per row before discarding misses.
        if mode != "live" or donors > sites*min(limits["max_width"], limits["max_hits"]//sites):
            raise ValueError(f"Invalid quadrature hit count {donors} for {sites} sites")
    if control == "shared" and (mode != "live" or donors > PREPARATION[control]["max_donors"]):
        raise ValueError(f"Invalid shared pool count {donors}")
    if control == "device" and (mode != "live" or donors > PREPARATION[control]["max_donors"]):
        raise ValueError(f"Invalid device donor count {donors}")


def cache_summary(counters, uploaded, *, trace=False):
    """Only request-grid rejection is counted. Draw uploads are additional to the fixed base."""
    if all(item is None for item in counters):
        return {}
    if None in counters:
        raise ValueError("Missing cache counters within a launch")
    rejected, draws = zip(*counters)
    def series(values):
        info = dict(range=[min(values), max(values)], sum=sum(values))
        if trace:
            info["samples"] = list(values)
        return info
    return dict(cache_rejected=series(rejected), cache_draw_bytes=series(draws),
                total_uploaded_bytes=series([uploaded+value for value in draws]))


def cache_marker(manifest):
    if "transfer" in manifest:
        return " transfer="+TRANSFER_REQUESTS[manifest["transfer"]]
    return " cache="+manifest["cache"] if "cache" in manifest else ""


def relay_valid(control, stationary, opaque_depth):
    return control not in ("relay-zero", "tile", "pages", "demand", "winner") or stationary == "reuse" and opaque_depth


def stationary_valid(manifest):
    if not relay_valid(manifest.get("transfer"), manifest.get("stationary"), manifest.get("opaque") == "depth"):
        return False
    return ("stationary" not in manifest or
            manifest["stationary"] == "reuse" and "transfer" in manifest and manifest.get("opaque", "depth") == "depth")


def preparation_valid(manifest):
    control = manifest.get("transfer")
    if "prepared" in manifest:
        file = manifest["prepared"]
        if (control not in PREPARABLE or not isinstance(file, dict) or file.keys() != {"sha256", "bytes"}
                or not isinstance(file["sha256"], str) or not re.fullmatch("[0-9a-f]{64}", file["sha256"])
                or type(file["bytes"]) is not int or file["bytes"] <= 0):
            return False
    if control not in PREPARATION:
        return "preparation" not in manifest
    prep = manifest.get("preparation")
    expected = PREPARATION[control]
    if control == "queue":
        expected = queue_preparation(manifest.get("executable", manifest.get("exe_sha256")))
    return prep == expected and all(type(value) is int for value in prep.values())


def prepared_identity(path):
    if not path.is_file() or not path.stat().st_size:
        raise ValueError("Expected a nonempty prepared geometry file")
    return dict(sha256=sha(path), bytes=path.stat().st_size)


def prepared_env(env, manifest, mode, path):
    # Never inherit the manual writer or an unrelated input on either arm.
    for key in ("KAIJU_GI_PREPARE", "KAIJU_GI_PREPARED", "KAIJU_GI_PREPARED_SHA256",
                "KAIJU_GI_EXPORT_PLACEMENTS", "KAIJU_GI_PLACEMENTS"):
        env.pop(key, None)
    if (path is not None) != ("prepared" in manifest):
        raise ValueError("Missing prepared file or manifest identity")
    if path is not None:
        if manifest.get("transfer") not in PREPARABLE or mode not in MODES:
            raise ValueError("Prepared geometry requires exposed, packets, compressed, intervals, tile or queue transfer")
        if mode == "live":
            env.update(KAIJU_GI_PREPARED=str(path.resolve(strict=True)),
                       KAIJU_GI_PREPARED_SHA256=manifest["prepared"]["sha256"])


def check_prepared(lines, manifest, mode):
    reported = [s for s in lines if s.startswith("KAIJU_GI_PREPARED")]
    if mode == "live" and manifest.get("transfer") in (*PREPARABLE, "hits", *BALANCED_TRANSFERS):
        reported = [s for s in reported if not re.fullmatch(r"KAIJU_GI_PREPARED elapsed_us=\d+", s)]
    if mode == "live" and "prepared" in manifest:
        file = manifest["prepared"]
        loaded = f"KAIJU_GI_PREPARED loaded sha256={file['sha256']} bytes={file['bytes']}"
        allowed = {loaded}
        if manifest["format"] == DOOR_FORMAT:
            allowed.add("KAIJU_GI_PREPARED geometry changed, using runtime builder")
        if not reported or reported[0] != loaded or set(reported) - allowed:
            raise ValueError("Missing or unexpected prepared geometry load")
    elif reported:
        raise ValueError("Missing or unexpected prepared geometry load")


def check_decision(route, tick, decision):
    if route == "lamp":
        expected = ("globals",) if tick in LAMP_CHANGES else ("reused",)
    elif route == "idle":
        expected = ("reused",)
    else:
        expected = ("globals", "cold", "reject_batch", "reject_mutable_chart", "resources",
                    "instances", "placement", "draw", "shadows", "count", "image_write", "texel_write")
    if decision not in expected:
        raise ValueError(f"Invalid stationary decision at {route} {tick}: {decision}")


def select_cache(env, manifest):
    env.pop("KAIJU_OPAQUE_TILE", None)
    if manifest.get("transfer") in ("tile", "pages", "demand", "winner"):
        env["KAIJU_OPAQUE_TILE"] = "1"
    if "stationary" in manifest:
        env.update(AFTERLIGHT_STATIONARY_REUSE="1", AFTERLIGHT_COST_ARCHIVE=manifest["archive"])
    if "transfer" in manifest:
        env["KAIJU_GI_REQUESTS"] = TRANSFER_REQUESTS[manifest["transfer"]]
    elif "cache" in manifest:
        env["KAIJU_GI_REQUESTS"] = CACHE_REQUESTS[manifest["cache"]]
    elif env.get("KAIJU_GI_REQUESTS") in (*CACHE_REQUESTS.values(), *TRANSFER_REQUESTS.values()):
        raise ValueError("Specify --cache or --transfer for these controls")


def check_transfer_apk(device, transfer, stationary=None, *, opaque_depth=False, sustained=False):
    """Reject a mismatched player before even the disabled control launches.

    The older tracing player accepts the same session commands. Checking
    only the reported selector after launch would be too late on Nocturne.
    """
    if transfer is None:
        return
    if transfer not in ANDROID_TRANSFERS:
        raise ValueError("Device transfer requires Windows")
    if not relay_valid(transfer, stationary, opaque_depth):
        raise ValueError("Relay lookup requires opaque depth and stationary reuse")
    with zipfile.ZipFile(device.apk) as package:
        lib = package.read("lib/arm64-v8a/libkaiju_android.so")
    # Go may emit the same build record in more than one ELF section.
    flags = set(re.findall(rb'build\t-ldflags="([^"\n]*)"', lib))
    if len(flags) != 1:
        raise ValueError("Missing or ambiguous Go build flags for sparse transfer")
    linked = flags.pop()
    values = re.findall(rb'(?:^| )-X game/gameplay\.(\w+)=(\S+)', linked)
    if [v for k, v in values if k == b"Stationary"] != ([stationary.encode()] if stationary else []):
        raise ValueError("Incorrect sparse transfer APK stationary mode")
    # Require both the launch-side marker and the renderer option. A
    # mismatched diagnostic must fail here before either arm is started.
    depth = re.findall(rb'(?:^| )-X kaijuengine\.com/rendering\.opaqueDepthOption=(\S+)', linked)
    tile = re.findall(rb'(?:^| )-X kaijuengine\.com/rendering\.opaqueTileOption=(\S+)', linked)
    if tile != ([b"1"] if transfer in ("tile", "pages", "demand", "winner") else []):
        raise ValueError("Incorrect sparse transfer APK local input mode")
    winner = re.findall(rb'(?:^| )-X kaijuengine\.com/rendering\.opaqueTileWinnerOption=(\S+)', linked)
    if winner != ([b"1"] if transfer == "winner" else []):
        raise ValueError("Incorrect sparse transfer APK final depth mode")
    if (depth != ([b"1"] if opaque_depth else [])
            or [v for k, v in values if k == b"sessionOpaque"] != ([b"depth"] if opaque_depth else [])
            or any(k == b"OpaqueReplacement" for k, v in values)):
        raise ValueError("Incorrect sparse transfer APK depth mode")
    expected = dict(sessionBuild=device.version, sessionDiagnostic="visible", Visible="1", VisibleRays="32",
                    PrimitiveRequests=TRANSFER_REQUESTS[transfer], chartCostArchive=device.archive)
    if sustained:
        if (transfer not in ("pages", "demand", "winner") or b"invalid sustained Gallery session" not in lib
                or any(k in (b"ChartCompute", b"Measure", b"Sustain") for k, _ in values)):
            raise ValueError("Unexpected sustained player")
        expected.update(Mode="off", PointShadows="1", MaterialTexels="1")
    for key, value in expected.items():
        if [v for k, v in values if k == key.encode()] != [value.encode()]:
            raise ValueError(f"Incorrect sparse transfer APK {key}")


def android_frames(lines, mode, version, route="tour", ticks=TICKS):
    if len(lines) != len(ticks)+5 or lines.count(VIEW) != 1 or lines.index(VIEW) not in (4, 5):
        raise ValueError("Incomplete 720p Android tour")
    token = lines[0].split(":")[-1]
    spec = session.request("pixels", mode, route, "visible", "6", token)
    session.diagnostic_markers(lines, "visible", token, version)
    if lines[:3] != ["AFTERLIGHT_SESSION "+spec, f"AFTERLIGHT_DIAGNOSTIC visible {token}",
                     f"AFTERLIGHT_BUILD {version} {token}"]:
        raise ValueError("Incorrect session launch")
    frames = [s for s in lines[3:-1] if s != VIEW]
    digest = hashlib.sha256(("\n".join(frames)+"\n").encode()).hexdigest()
    if lines[-1] != f"AFTERLIGHT_TOUR_END {token} {digest}":
        raise ValueError("Corrupt tour digest")
    return token, frames


def samples(data, mode, lines, route="tour", ticks=TICKS, *, witness=None, batches=None):
    if not isinstance(lines, list) or not all(isinstance(s, str) for s in lines):
        raise ValueError("Invalid tour records")
    if "opaque" in data and data["opaque"] != "depth":
        raise ValueError("Invalid visible opaque option")
    previous = None
    if batches is None:
        batches = {}
    for tick, proof, rgb, total in raw_samples(data, mode, lines, route, ticks):
        # The depth counter measures recording, before reuse can strip
        # the opaque command at submission. It advances even when reused.
        if "opaque" in data:
            proof, sep, suffix = proof.rpartition(" opaque=")
            fields = suffix.split(":")
            if not sep or len(fields) != 5 or fields[0] != "depth" or fields[-1] != data["archive"]:
                raise ValueError(f"Wrong opaque depth mode or archive at {tick}")
            previous = chart_pixels.check_opaque(data["scene"], "depth", tick, fields[1:4], previous)
            if witness is not None:
                witness.setdefault("first", previous)
                witness["last"] = previous
        if "stationary" in data:
            proof, sep, suffix = proof.rpartition(" stationary=")
            fields = suffix.split(":")
            if not sep or len(fields) != 3 or fields[0] != "reuse" or fields[2] != data["archive"]:
                raise ValueError(f"Wrong stationary mode or archive at {tick}")
            if route == "door":
                from visible_door import check_door_decision
                check_door_decision(tick, fields[1], batches)
            else:
                check_decision(route, tick, fields[1])
        if " opaque=" in proof or " stationary=" in proof:
            raise ValueError(f"Unexpected opaque or stationary proof at {tick}")
        marker = cache_marker(data)
        if not proof.endswith(marker):
            raise ValueError(f"Incorrect cache control at {tick}")
        proof = proof.removesuffix(marker)
        yield tick, proof, rgb, total


def raw_samples(data, mode, lines, route, ticks):
    if data["platform"] == "android":
        token, frames = android_frames(lines, mode, data["version"], route, ticks)
        for tick, line in zip(ticks, frames, strict=True):
            m = re.fullmatch(r"AFTERLIGHT_TOUR (\w+) rgb=([a-f0-9]{64}) sum=(\d+) archive=(\w+) (.+)", line)
            if not m or m[1] != token or m[4] != data["archive"]:
                raise ValueError(f"Invalid Android frame or archive at {tick}")
            yield tick, m[5], m[2], int(m[3])
        return
    check_prepared(lines, data, mode)
    yield from windows_samples(lines, mode, route, ticks)


def windows_samples(lines, mode, route, ticks):
    frames = [s for s in lines if s.startswith(("AFTERLIGHT_VISIBLE", "AFTERLIGHT_RGB"))]
    markers = ("AFTERLIGHT_POINT_SHADOWS ", "AFTERLIGHT_VISIBLE ", "AFTERLIGHT_RGB ")
    if len(frames) != 2*len(ticks) or any(s.startswith(("panic:", "fatal error:")) or
            s.startswith("AFTERLIGHT_") and not s.startswith(markers) for s in lines):
        raise ValueError("Incomplete Windows capture or invalid launch")
    for tick, proof, line in zip(ticks, frames[::2], frames[1::2], strict=True):
        m = re.fullmatch(r"AFTERLIGHT_RGB (\w+) (\w+) (\d+) 1280x720 1280x720 ([0-9a-f]{64}) (\d+)", line)
        if not m or m.groups()[:3] != (route, mode, str(tick)) or not proof.startswith("AFTERLIGHT_VISIBLE "):
            raise ValueError(f"Invalid Windows sample at {tick}")
        yield tick, proof.removeprefix("AFTERLIGHT_VISIBLE "), m[4], int(m[5])


def probe(proof, route, tick, scene, mode, rays, material_texels, previous, *, cache_counters=None, transfer=None):
    texels = str(material_texels).lower()
    m = PROBE.fullmatch(proof)
    if (not m or m.groups()[:5] != (str(tick), mode, str(rays), str(FACES[scene]), texels)
            or m[13] != texels or f" route={route} " not in proof):
        raise ValueError(f"Invalid {mode} camera or materials at {tick}")
    if route == "door":
        if scene != "gallery" or (m[8], m[9]) != ("5.7,1.55,2.6", "-3,2.35,2.1,12"):
            raise ValueError(f"Incorrect partition camera or lamp at {tick}")
        lit = True
    else:
        lit = chart_pixels.check_pose(scene, tick if route == "tour" else 1, m[8], m[9],
                                      lamp_tick=tick if route == "lamp" else None)
    if (int(m[10]), int(m[11])) != (int(lit), 6*lit) or int(m[12]) < 6*512*512*2:
        raise ValueError(f"Incorrect {mode} shadow publication at {tick}")
    mirror = tuple(int(m[i]) for i in (14, 16, 15, 17, 18, 19, 20))
    chart_pixels.check_mirror(scene, tick, mirror, previous, ordinary=not material_texels)
    state, counters = parse_state(m[21], cache_lookup=cache_counters is not None and mode == "lookup",
                                  transfer=bool(transfer) and mode != "off")
    if cache_counters is not None:
        cache_counters.append(counters)
    faces, capacity, lights, cpu, gpu, uploaded, update, donors, orders, count = state
    if mode == "off":
        receiver_pixels.chart_sites(m[21], mode, scene)
    elif transfer:
        check_transfer(state, scene, mode, lit, transfer, rebuild=route=="door" and tick in (41, 81, 121))
    elif ((faces, capacity, lights, orders) != (FACES[scene], 32768, int(lit), int(mode == "live"))
          or mode == "lookup" and (route != "tour" or rays != 32 or count == 0)
          or count > capacity or min(cpu, gpu, uploaded, update) <= 0):
        raise ValueError(f"Invalid current first-hit publication at tick {tick} {m[21]}")
    return (m[6], m[7], m[8], m[9], int(m[12]), mirror), (cpu, gpu, uploaded, update, count, donors)


def launch(data, mode, lines):
    scene, enabled = data["scene"], mode != "off"
    poses, colors, updates, counts = {}, {}, [], []
    previous, allocations = (0, 0, 0), set()
    depth = {}
    cache_counters = [] if "cache" in data else None
    transfer = data.get("transfer")
    uploads, donor_counts = [], set()
    lamp = data["format"] == LAMP_FORMAT
    added_slots = []
    route, ticks = ("lamp", LAMP_TICKS) if lamp else ("tour", TICKS)
    for tick, proof, rgb, total in samples(data, mode, lines, route, ticks, witness=depth):
        poses[tick], stats = probe(proof, route, tick, scene, mode, data["rays"], data["material_texels"], previous,
                                   cache_counters=cache_counters, transfer=transfer)
        cpu, gpu, uploaded, update, count, donors = stats
        cube, mirror = poses[tick][4:]
        previous = mirror[4:]
        # Tick 325 removes the only source, 326..360 remain dark and
        # 361 restores it. A static lookup never depends on the source.
        advance = enabled and (not transfer or mode == "live" and not 326 <= tick <= 360)
        if lamp:
            advance = enabled and tick in LAMP_CHANGES
            if update != enabled*(1+sum(t <= tick for t in LAMP_CHANGES)):
                raise ValueError(f"Incorrect lamp update at {tick}")
            # updateTransfer lazily allocates one fenced staging slice
            # the first time an edit lands in a particular frame slot.
            if not updates:
                initial_gpu = last_gpu = gpu
            if transfer in DEVICE_LIVE:
                if gpu != initial_gpu:
                    raise ValueError(f"Unexpected device allocation at {tick}")
            elif uploaded != (524288 if transfer in INTERVAL_TRANSFERS else LAMP_UPLOAD)*advance or gpu-last_gpu not in (0, uploaded):
                raise ValueError(f"Unaccounted lamp allocation or upload at {tick}")
            if gpu > last_gpu:
                added_slots.append(tick)
                if 1+len(added_slots) > MAX_IN_FLIGHT:
                    raise ValueError("Exceeded staging flight limit")
            last_gpu = gpu
        if not 0 < total < 1280*720*3*255 or updates and update != updates[-1]+advance:
            raise ValueError(f"Invalid {mode} output or update at {tick}")
        if transfer and bool(uploaded) != advance:
            raise ValueError(f"Incorrect transfer upload at {tick}")
        if transfer in DEVICE_LIVE and uploaded != DEVICE_PUSH*advance:
            raise ValueError(f"Incorrect device push size at {tick}")
        # The returned counter describes the last retired slot. It cannot
        # identify which camera or lamp produced the current RGB sample.
        counts.append(count)
        updates.append(update)
        uploads.append(uploaded)
        donor_counts.add(donors)
        allocations.add((cpu, initial_gpu if lamp else gpu, cube, mirror[:4]))
        colors[tick] = rgb, total
    if (len({p[0] for p in poses.values()}) != (1 if lamp else 360) or len({p[1] for p in poses.values()}) != 1 or
            not lamp and any(poses[t][:4] != poses[t-360][:4] for t in range(370, 373))):
        raise ValueError(f"Incorrect {mode} camera motion or wrap")
    if (len(allocations) != 1 or enabled and not max(counts) or len(donor_counts) != 1
            or len(set(counts if transfer else uploads)) != 1):
        raise ValueError(f"Unstable {mode} allocations or no retired receivers")
    cpu, gpu, cube, mirror = allocations.pop()
    evidence = dict(rgb_sha256=hashlib.sha256(b"".join(bytes.fromhex(c[0]) for c in colors.values())).hexdigest(),
                    updates=[updates[0], updates[-1]], retired_site_range=[min(counts), max(counts)],
                    nonempty_retired_slots=sum(n > 0 for n in counts), cpu_bytes=cpu, gpu_bytes=gpu,
                    uploaded_bytes=max(uploads), cube_bytes=cube, mirror_bytes=mirror[0])
    if transfer:
        evidence.update(donors=donor_counts.pop(), upload_frames=sum(x > 0 for x in uploads),
                        upload_sum_bytes=sum(uploads))
    if lamp:
        evidence.update(initial_gpu_bytes=initial_gpu, gpu_bytes=last_gpu, added_staging_slot_ticks=added_slots)
    if depth:
        evidence["opaque_depth"] = depth
    if cache_counters is not None:
        evidence.update(cache_summary(cache_counters, uploaded))
    return poses, colors, evidence


def verify(data):
    door = isinstance(data, dict) and data.get("format") == DOOR_FORMAT
    lamp = isinstance(data, dict) and data.get("format") == LAMP_FORMAT
    cache = isinstance(data, dict) and data.get("format") == CACHE_FORMAT
    lookup = cache or isinstance(data, dict) and data.get("format") in (ZERO_FORMAT, TRANSFER_LOOKUP)
    if (not isinstance(data, dict) or (not lamp and not door and not lookup and data.get("format") != FORMAT) or "capture_error" in data or
            data.get("platform") not in ("android", "windows") or not isinstance(data.get("scene"), str)
            or data["scene"] not in FACES or type(data.get("rays")) is not int or not 1 <= data["rays"] <= 64
            or not isinstance(data.get("material_texels"), bool) or not isinstance(data.get("launches"), list)
            or len(data["launches"]) != 2 or any(not isinstance(data.get(k), str)
                or not re.fullmatch("[0-9a-f]{64}", data[k]) for k in ("archive", "executable"))):
        raise ValueError("Invalid live first-hit tour manifest")
    android = data["platform"] == "android"
    keys = {"format", "scene", "platform", "rays", "material_texels", "archive", "executable", "launches"}
    if android:
        keys.update(("model", "package", "version"))
    if cache:
        if not isinstance(data.get("cache"), str) or data["cache"] not in CACHE_REQUESTS or data["rays"] != 32:
            raise ValueError("Invalid cache control")
        keys.add("cache")
    if "transfer" in data or data["format"] == TRANSFER_LOOKUP:
        transfer = data.get("transfer")
        allowed = ANDROID_TRANSFERS if android else TRANSFER_REQUESTS
        if (not isinstance(transfer, str) or transfer not in allowed or data["rays"] != 32
                or data["format"] not in ((FORMAT, DOOR_FORMAT, LAMP_FORMAT) if transfer in LIVE_TRANSFERS else (TRANSFER_LOOKUP,))):
            raise ValueError("Invalid sparse transfer control")
        keys.add("transfer")
    if lamp and (data["scene"] != "gallery" or data.get("transfer") not in LIVE_TRANSFERS or data.get("stationary") != "reuse"):
        raise ValueError("Lamp check requires Gallery transfer with stationary reuse")
    if (data.keys() - keys - {"opaque", "stationary", "preparation", "prepared"} or "opaque" in data and data["opaque"] != "depth"
            or not stationary_valid(data) or not preparation_valid(data)):
        raise ValueError("Unexpected visible capture settings")
    options = {k: data[k] for k in ("cache", "opaque", "transfer", "stationary", "preparation", "prepared") if k in data}
    if android and (data.get("model") != "Surface Duo 2" or not isinstance(data.get("version"), str)
                    or data.get("package") not in (session.BASE_PACKAGE, session.BASE_PACKAGE+".research")):
        raise ValueError("Invalid Android manifest")
    a, b = data["launches"]
    if door:
        import visible_door
        if data["scene"] != "gallery" or android and a[0].split(":")[-1] == b[0].split(":")[-1]:
            raise ValueError("Invalid door launches")
        if "opaque" in options:
            # Door verification consumes the same samples via its own
            # reader. Check the two depth ranges without changing its API.
            ranges = [{}, {}]
            for mode, lines, depth in zip(MODES, (a, b), ranges, strict=True):
                for _ in samples(data, mode, lines, "door", visible_door.TICKS, witness=depth):
                    pass
            if ranges[0] != ranges[1]:
                raise ValueError("Unmatched door depth counters")
            options["opaque_depth"] = ranges[0]
        return dict(platform=data["platform"], archive=data["archive"], executable=data["executable"], **options,
                    **visible_door.verify(a, b, data["rays"], data["material_texels"], data=data))
    poses, off, disabled = launch(data, "off", a)
    other, live, enabled = launch(data, "lookup" if lookup else "live", b)
    if disabled.get("opaque_depth") != enabled.get("opaque_depth"):
        raise ValueError("Unmatched tour depth counters")
    if ("cache_rejected" in disabled) != ("cache_rejected" in enabled):
        raise ValueError("Unmatched tour cache counter versions")
    if android and a[0].split(":")[-1] == b[0].split(":")[-1]:
        raise ValueError("Repeated launch token")
    if lamp:
        # A repeated lamp state must restore the same displayed pixels
        # immediately, even when the preceding image was blacked out.
        states = {}
        gains = {}
        for t in LAMP_TICKS:
            pair = off[t], live[t]
            if poses[t] != other[t] or states.setdefault(poses[t][3], pair) != pair:
                raise ValueError(f"Unmatched lamp pose or unstable output at {t}")
            if 37 <= t < 55:
                if off[t] != live[t]:
                    raise ValueError(f"Stale bounce during blackout at {t}")
            else:
                gains[t] = live[t][1]-off[t][1]
                if gains[t] <= 0 or live[t][0] == off[t][0]:
                    raise ValueError(f"Missing lamp response at {t}")
        if any(len({p[arm][0] for p in states.values()}) != 3 for arm in (0, 1)) or gains[18] == gains[19]:
            raise ValueError("Lamp movement did not change direct and indirect lighting")
        return dict(scene=data["scene"], platform=data["platform"], archive=data["archive"], executable=data["executable"],
                    rays=data["rays"], material_texels=data["material_texels"], samples_per_launch=len(LAMP_TICKS),
                    changes=LAMP_CHANGES, reused_frames=len(LAMP_TICKS)-len(LAMP_CHANGES),
                    blackout_equal=18, powered_positive=len(gains), first_restored_gain=gains[55],
                    off=disabled, live=enabled, **options)
    blackout = range(325, 361)
    # Frozen markers are deliberately independent of lamp state. Check
    # every pair including the 36 dark ticks for a positive contribution.
    frozen = data.get("cache") == "frozen" or data.get("transfer") == "frozen"
    zero = lookup and not frozen
    gains = {t: live[t][1]-off[t][1] for t in TICKS if frozen or t not in blackout}
    errors = dict(unmatched=[t for t in TICKS if poses[t] != other[t]],
                  blackout=[t for t in blackout if not frozen and off[t] != live[t]],
                  powered=[t for t in gains if (off[t] != live[t] if zero else gains[t] <= 0 or off[t][0] == live[t][0])],
                  wrap=[(i, t) for i, arm in enumerate((off, live)) for t in range(370, 373) if arm[t] != arm[t-360]],
                  distinct=[i for i, arm in enumerate((off, live)) if len({v[0] for v in arm.values()}) != 360])
    if any(errors.values()):
        raise ValueError("Visible tour mismatches "+json.dumps(errors))
    if frozen:
        return dict(scene=data["scene"], platform=data["platform"], archive=data["archive"], executable=data["executable"],
                    rays=data["rays"], material_texels=data["material_texels"], samples_per_launch=len(TICKS),
                    frozen_positive=len(gains), blackout_positive=len(blackout), minimum_rgb_gain=min(gains.values()),
                    off=disabled, lookup=enabled, **options)
    if zero:
        return dict(scene=data["scene"], platform=data["platform"], archive=data["archive"], executable=data["executable"],
                    rays=data["rays"], material_texels=data["material_texels"], samples_per_launch=len(TICKS),
                    equal_rgb=len(TICKS), off=disabled, lookup=enabled, **options)
    return dict(scene=data["scene"], platform=data["platform"], archive=data["archive"], executable=data["executable"],
                rays=data["rays"], material_texels=data["material_texels"], samples_per_launch=len(TICKS),
                blackout_equal=len(blackout), powered_positive=len(gains), minimum_rgb_gain=min(gains.values()),
                last_lit_gain=gains[324], first_restored_gain=gains[361], off=disabled, live=enabled, **options)


def compare_cache(zero, frozen):
    """Check that the same game, poses and counters supplied both controls."""
    baseline, markers = verify(zero), verify(frozen)
    key = "transfer" if "transfer" in baseline else "cache"
    if baseline.get(key) != "zero" or markers.get(key) != "frozen":
        raise ValueError("Expected zero then frozen cache controls")
    # Android selectors are linked into separate APKs. Their validated
    # launch identities can differ, but the archive must stay unchanged.
    keys = ["platform", "scene", "archive", "material_texels", "opaque", "stationary", "package", "model"]
    if zero["platform"] == "windows":
        keys.append("executable")
    if any(zero.get(k) != frozen.get(k) for k in keys):
        raise ValueError("Unmatched surface cache builds or settings")
    for i, mode in enumerate(ZERO_MODES):
        left = samples(zero, mode, zero["launches"][i])
        right = samples(frozen, mode, frozen["launches"][i])
        for a, b in zip(left, right, strict=True):
            if a[:2] != b[:2] or mode == "off" and a[2:] != b[2:]:
                raise ValueError(f"Unmatched cache {mode} controls at tick {a[0]}")
        if baseline[mode].get("opaque_depth") != markers[mode].get("opaque_depth"):
            raise ValueError("Unmatched cache depth counters")
    return dict(matched_ticks=len(TICKS), zero=baseline, frozen=markers)


def compare_live(data, control):
    """Compare displayed RGB increments only. Neither player supplies linear truth."""
    runs = []
    for item in (data, control):
        result = verify(item)
        if item["format"] != FORMAT or any(item.get(key) != data.get(key)
                                           for key in ("platform", "scene", "material_texels", "model")):
            raise ValueError("Expected two live tours on matching scenes and devices")
        poses, off, _ = launch(item, "off", item["launches"][0])
        _, live, _ = launch(item, "live", item["launches"][1])
        if runs and (poses != saved_poses or off != saved_off):
            raise ValueError("Different camera, lamp, materials or disabled RGB across players")
        saved_poses, saved_off = poses, off
        gains = {t: live[t][1]-off[t][1] for t in TICKS if not 325 <= t <= 360}
        runs.append(dict(archive=item["archive"], executable=item["executable"], rays=item["rays"],
                         transfer=item.get("transfer"), opaque=item.get("opaque"), stationary=item.get("stationary"),
                         off_rgb_sha256=result["off"]["rgb_sha256"], sum_rgb_gain=sum(gains.values()),
                         rgb_gain=gains))
        for key in ("preparation", "prepared"):
            if key in item:
                runs[-1][key] = item[key]
    current, prior = runs
    return dict(platform=data["platform"], scene=data["scene"], matched_ticks=len(TICKS),
                display_gain_ratio=current["sum_rgb_gain"]/prior["sum_rgb_gain"], current=current, control=prior)


def sha(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def windows_timeout(manifest, mode, default=900):
    # A prepared door test can still rebuild when the partition moves.
    return 7200 if mode == "live" and manifest.get("transfer") in PACKET_TRANSFERS else default


def retain_frames(project, game, env, lines, data):
    # The digest-only player discards alpha in place, so record the PNGs
    # on a separate untimed run. Verify every RGB value by digest.
    from PIL import Image
    route, mode = env["AFTERLIGHT_ROUTE"], env["AFTERLIGHT_MODE"]
    ticks = LAMP_TICKS if route == "lamp" else TICKS
    if route == "door":
        import visible_door
        ticks = visible_door.TICKS
    folder = Path(f"{project}-{route}-{mode}-a")
    folder.mkdir()
    env = dict(env, AFTERLIGHT_CAPTURE=str(folder), AFTERLIGHT_DIGESTS="0")
    proc = subprocess.run([game], cwd=project, env=env, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE,
                          timeout=windows_timeout(data, mode), check=True)
    check_prepared(proc.stderr.decode(errors="replace").splitlines(), data, mode)
    for tick, _, digest, _ in windows_samples(lines, mode, route, ticks):
        path = folder/f"{tick:03d}.png"
        with Image.open(path) as image:
            if (image.format != "PNG" or image.size != (1280, 720) or image.mode != "RGB"
                    or hashlib.sha256(image.tobytes()).hexdigest() != digest):
                raise ValueError(f"PNG does not reproduce displayed RGB at {path}")


def windows(data, project, *, keep_frames=False, prepared=None):
    game, archive = project / "build/game.exe", project / "build/game.dat"
    identity = sha(game), sha(archive)
    data.update(platform="windows", executable=identity[0], archive=identity[1])
    if data.get("transfer") == "queue":
        data["preparation"] = queue_preparation(identity[0])
    if prepared is not None:
        data["prepared"] = prepared_identity(prepared)
    env = {k: v for k, v in os.environ.items() if not k.startswith(("AFTERLIGHT_", "KAIJU_GI_VISIBLE"))
           and k not in ("KAIJU_GPU_STATS", "KAIJU_OPAQUE_DEPTH")}
    env.update(KAIJU_GI_VISIBLE="1", KAIJU_GI_VISIBLE_RAYS=str(data["rays"]), AFTERLIGHT_RECEIVER="charts",
               AFTERLIGHT_POINT_SHADOWS="1", AFTERLIGHT_MATERIAL_TEXELS=str(int(data["material_texels"])),
               AFTERLIGHT_RESOLUTION="1280x720", AFTERLIGHT_DIGESTS="1",
               AFTERLIGHT_ROUTE="door" if data["format"] == DOOR_FORMAT else "tour")
    if data.get("opaque") == "depth":
        env.update(KAIJU_OPAQUE_DEPTH="1", AFTERLIGHT_COST_ARCHIVE=data["archive"])
    if data["format"] == LAMP_FORMAT:
        env.update(AFTERLIGHT_ROUTE="lamp", AFTERLIGHT_LAMP_CHECK="1")
    select_cache(env, data)
    for mode in ZERO_MODES if data["format"] in (ZERO_FORMAT, CACHE_FORMAT, TRANSFER_LOOKUP) else MODES:
        launch_env = env.copy()
        prepared_env(launch_env, data, mode, prepared)
        with TemporaryDirectory() as tmp:
            launch_env.update(AFTERLIGHT_CAPTURE=tmp, AFTERLIGHT_MODE=mode)
            try:
                proc = subprocess.run([game], cwd=project, env=launch_env, stdout=subprocess.PIPE,
                                      stderr=subprocess.STDOUT, timeout=windows_timeout(data, mode))
            except subprocess.TimeoutExpired as exc:
                data["launches"].append((exc.stdout or b"").decode(errors="replace").splitlines())
                raise
        data["launches"].append(proc.stdout.decode(errors="replace").splitlines())
        proc.check_returncode()
        check_prepared(data["launches"][-1], data, mode)
        if keep_frames:
            retain_frames(project, game, launch_env, data["launches"][-1], data)
        if (sha(game), sha(archive)) != identity:
            raise ValueError("Windows executable or archive changed during capture")


def android(data, args):
    if args.transfer in WINDOWS_ONLY:
        raise ValueError("Device transfer requires Windows")
    args.sdk = args.sdk or Path(os.environ["LOCALAPPDATA"]) / "Android/Sdk"
    device = session.Device(args)
    check_transfer_apk(device, args.transfer, args.stationary, opaque_depth=args.opaque_depth)
    data.update(platform="android", version=device.version, executable=device.digest, archive=device.archive,
                model=args.model, package=session.PACKAGE)
    for mode in ZERO_MODES if data["format"] in (ZERO_FORMAT, CACHE_FORMAT, TRANSFER_LOOKUP) else MODES:
        if not device.installed():
            raise ValueError("Expected matching installed --visible APK")
        data["launches"].append([])
        if args.door or args.lamp:
            import visible_door
            route, ticks = ("lamp", LAMP_TICKS) if args.lamp else ("door", visible_door.TICKS)
            def validate(lines, name, version):
                return android_frames(lines, name, version, route, ticks)
            tour_pixels.capture(device, mode, data["launches"][-1], validate=validate, timeout=900, route=route)
        else:
            tour_pixels.capture(device, mode, data["launches"][-1], validate=android_frames, timeout=900)


def main(argv=None):
    p = argparse.ArgumentParser(description=__doc__)
    action = p.add_mutually_exclusive_group(required=True)
    action.add_argument("--output", type=Path)
    action.add_argument("--replay", type=Path)
    comparison = p.add_mutually_exclusive_group()
    comparison.add_argument("--compare-frozen", type=Path, help="Compare a frozen tour with --replay ZERO.json")
    comparison.add_argument("--compare-live", type=Path, help="Compare display gains with a prior live tour")
    p.add_argument("--project", type=Path)
    p.add_argument("--keep-frames", action="store_true",
                   help="Repeat each Windows launch for verified PNGs in new PROJECT-ROUTE-MODE-a directories")
    p.add_argument("--door", action="store_true", help="Capture Gallery partition switches")
    p.add_argument("--lamp", action="store_true", help="Capture Gallery lamp changes with a stationary camera")
    p.add_argument("--transfer", choices=TRANSFER_REQUESTS, help="Check sparse first-bounce transfer against off")
    p.add_argument("--prepared", type=Path, metavar="FILE", help="Load unlit geometry for Windows --transfer exposed, packets, compressed, intervals, tile or queue")
    p.add_argument("--stationary", choices=("reuse",))
    p.add_argument("--zero", action="store_true", help="Require bit-identical off and mapped-zero tours at 32 directions")
    p.add_argument("--cache", choices=CACHE_REQUESTS, help="Check the mapped-zero or frozen surface cache against off")
    p.add_argument("--scene", choices=FACES)
    p.add_argument("--apk", type=Path)
    p.add_argument("--serial")
    p.add_argument("--sdk", type=Path)
    p.add_argument("--rays", type=int)
    p.add_argument("--material-texels", action="store_true")
    p.add_argument("--opaque-depth", action="store_true", help="Require depth-first opaque on both arms")
    p.set_defaults(model="Surface Duo 2", receiver="visible", subdivisions="6", size="720p")
    args = p.parse_args(argv)
    if args.prepared and (args.transfer not in PREPARABLE or not args.project or args.replay):
        p.error("--prepared requires a Windows --project capture with --transfer exposed, packets, compressed, intervals, tile or queue")
    if args.project and args.transfer == "winner":
        p.error("winner identifies the Android APK. For Windows use demand and verify the executable linker flags.")
    if args.transfer in WINDOWS_ONLY and not args.project:
        p.error(f"--transfer {args.transfer} requires a Windows --project")
    if args.stationary and not args.transfer:
        p.error("--stationary reuse requires --transfer")
    if not relay_valid(args.transfer, args.stationary, args.opaque_depth):
        p.error(f"--transfer {args.transfer} requires --opaque-depth --stationary reuse")
    if args.keep_frames and (not args.project or args.replay):
        p.error("--keep-frames requires a Windows capture with --project")
    if (args.compare_frozen or args.compare_live) and not args.replay:
        p.error("Tour comparisons require --replay FILE.json")
    if args.cache and (args.zero or args.door or args.replay or args.rays not in (None, 32)):
        p.error("--cache selects a 32-direction lookup tour. Replay uses the saved format")
    if args.zero and (args.door or args.replay or args.rays not in (None, 32)):
        p.error("--zero is a 32-direction tour capture. Replay uses the saved format")
    if args.transfer and (args.zero or args.cache or args.replay or args.rays not in (None, 32)
                          or args.door and args.transfer not in LIVE_TRANSFERS):
        p.error("Use --transfer by itself with --rays 32. Door requires one of "+", ".join(LIVE_TRANSFERS))
    if args.door and (args.scene != "gallery" or args.replay):
        p.error("Use --door with --scene gallery")
    if args.lamp and (args.scene != "gallery" or args.door or args.transfer not in LIVE_TRANSFERS or not args.stationary):
        p.error("Use --lamp with --scene gallery --stationary reuse and --transfer "+", ".join(LIVE_TRANSFERS))
    if args.rays is not None and not 1 <= args.rays <= 64:
        p.error("Choose 1..64 rays")
    if args.replay:
        data = json.loads(args.replay.read_bytes())
        if (args.project or args.serial or args.apk or args.sdk or args.scene and args.scene != data.get("scene")
                or args.rays and args.rays != data.get("rays") or args.material_texels and not data.get("material_texels")
                or args.opaque_depth and data.get("opaque") != "depth"):
            p.error("Replay expects the saved settings without a project or device")
    else:
        if not args.scene or (args.project and (args.apk or args.serial or args.sdk)
                              or not args.project and not (args.apk and args.serial and args.serial.strip())):
            p.error("Use --scene and either --project or --serial and --apk")
        kind = DOOR_FORMAT if args.door else ZERO_FORMAT if args.zero else FORMAT
        if args.lamp:
            kind = LAMP_FORMAT
        data = dict(format=kind, scene=args.scene, material_texels=args.material_texels,
                    rays=args.rays or 32, launches=[])
        if args.cache:
            data.update(format=CACHE_FORMAT, cache=args.cache)
        if args.transfer:
            data["transfer"] = args.transfer
            if args.transfer in PREPARATION:
                data["preparation"] = PREPARATION[args.transfer].copy()
            if args.transfer not in LIVE_TRANSFERS:
                data["format"] = TRANSFER_LOOKUP
        if args.opaque_depth:
            data["opaque"] = "depth"
        if args.stationary:
            data["stationary"] = args.stationary
        with args.output.open("x", encoding="utf8") as out:
            try:
                if args.project:
                    windows(data, args.project.resolve(), keep_frames=args.keep_frames, prepared=args.prepared)
                else:
                    android(data, args)
            except BaseException as exc:
                data["capture_error"] = type(exc).__name__
                raise
            finally:
                json.dump(data, out, indent=2)
    if args.compare_frozen:
        result = compare_cache(data, json.loads(args.compare_frozen.read_bytes()))
    elif args.compare_live:
        result = compare_live(data, json.loads(args.compare_live.read_bytes()))
    else:
        result = verify(data)
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
