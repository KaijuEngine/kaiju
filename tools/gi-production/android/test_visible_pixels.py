"""Synthetic session and replay checks. These fixtures contain no device results."""
import contextlib
import io
import json
import os
from pathlib import Path
import re
import subprocess
from tempfile import TemporaryDirectory
from types import SimpleNamespace
import unittest
from unittest.mock import patch
import zipfile

import build
import chart_pixels
import session
import test_chart_pixels as frozen
import visible_door as door
import visible_pixels as visible


def fixture(scene="gallery", *, android=False, texels=False, zero=False, cache=None, counters=False, transfer=None, lamp=False):
    prior = frozen.fixture(scene)
    data = dict(format=visible.FORMAT, scene=scene, rays=32, platform="android" if android else "windows",
                executable="d"*64, archive=prior["archive"], material_texels=texels, launches=[])
    if android:
        data.update(package=prior["package"], model=prior["model"], version="session-visible-"+"a"*32)
    faces = visible.FACES[scene]
    if transfer:
        zero = transfer not in ("demand", "pages", "queue", "flux", "bands", "intervals", "tile", "live", "variable", "quadrature", "shared", "device", "pieces", "exposed", "packets", "compressed")
        data.update(format=visible.TRANSFER_LOOKUP if zero else visible.FORMAT, transfer=transfer)
        if transfer == "variable":
            data["preparation"] = dict(transfer=9, directions=1024, max_width=96)
        if transfer == "quadrature":
            data["preparation"] = dict(transfer=10, directions=4096, max_width=48, max_hits=1_000_000)
        if transfer == "shared":
            data["preparation"] = dict(transfer=11, directions=4096, max_width=128, max_links=1_250_000, max_donors=65535)
        if transfer in ("intervals", "tile"):
            data["preparation"] = dict(transfer=21 if transfer == "intervals" else 22, strata=4, max_donors=16384, max_members=64,
                                       max_intervals=5250000, max_sites=40000, max_row=512)
        if transfer in ("pages", "demand"):
            data["preparation"] = dict(transfer=24, strata=4, max_donors=16384, max_members=64,
                                       max_intervals=5250000, max_sites=40000, max_row=512, page_rows=256)
            if transfer == "demand":
                data["preparation"].update(transfer=26, view_demand=1)
        if transfer == "queue":
            data["preparation"] = dict(transfer=23, strata=4, max_donors=16384, max_members=64,
                                       max_intervals=5250000, max_sites=40000, max_row=1024, batch_rows=128, dispatches=2, push_bytes=64)
        if transfer in ("flux", "bands"):
            data["preparation"] = dict(transfer=25, strata=4, max_donors=16384, max_members=64,
                                       max_intervals=6000000, max_sites=40000, max_row=1024, batch_rows=128,
                                       dispatches=2, push_bytes=64, max_cuts=24, threshold_divisor=8192, swept=1)
            if transfer == "bands":
                data["preparation"].update(transfer=27, bands=1)
        if transfer == "device":
            data["preparation"] = dict(transfer=12, directions=32, max_donors=16384, dispatches=2, push_bytes=64)
        patches = {"pieces": 13, "pieces-zero": 14, "exposed": 15, "packets": 16, "compressed": 17,
                   "exposed-zero": 18, "bins-zero": 19, "relay-zero": 20}
        if transfer in patches:
            data["preparation"] = dict(transfer=patches[transfer], max_donors=65535,
                                       max_width=1024, max_height=512)
            if transfer == "packets":
                data["preparation"].update(max_packets=384, large=128, packet_width=8)
            elif transfer == "compressed":
                data["preparation"].update(max_packets=128, packet_width=8, max_packed_bytes=60_000_000)
            else:
                data["preparation"].update(directions=32)
            if transfer == "relay-zero":
                data["preparation"].update(scratch_bytes=3_686_400)
            if not zero:
                data["preparation"].update(dispatches=2, push_bytes=64)
        push = transfer in ("queue", "flux", "bands", "device", "pieces", "exposed", "packets", "compressed")
        counters = True
    elif cache:
        data.update(format=visible.CACHE_FORMAT, cache=cache)
        zero = True
    elif zero:
        data["format"] = visible.ZERO_FORMAT
    route = "lamp" if lamp else "tour"
    if lamp:
        data.update(format=visible.LAMP_FORMAT, stationary="reuse")
    for i, mode in enumerate(visible.ZERO_MODES if zero else visible.MODES):
        token = str(i+1)*16
        lines = []
        if android:
            lines.extend([f"AFTERLIGHT_SESSION pixels:{mode}:{route}:visible:6:{token}",
                          "AFTERLIGHT_DIAGNOSTIC visible "+token, f"AFTERLIGHT_BUILD {data['version']} {token}"])
        for src in prior["launches"][0 if zero else i]:
            if src == visible.VIEW and android:
                lines.append(src)
            m = chart_pixels.SAMPLE.fullmatch(src)
            if not m:
                continue
            tick, lit = int(m[2]), int(m[11][0])
            if lamp:
                if tick > 90:
                    continue
                lit = int(not 37 <= tick <= 54)
            gain = i if "frozen" in (cache, transfer) else int(mode == "live")*lit
            total, rgb = int(m[9])+gain*10, f"{int(m[4], 16)+gain*1000:064x}"
            size, upload, images, headers, groups, slots, reads = map(int, m[12].split(","))
            if not texels:
                size, upload, images, headers, groups, slots, reads = 64, 0, 0, 0, 0, 0, tick*40
            flag = str(texels).lower()
            proof = (f"tick={tick} mode={mode} route=tour rays=32 faces={faces} raster=1280x720 geometry=Original "
                     f"shadows=true texels={flag} view={m[5]} projection={m[6]} eye={m[7]} lamp={m[8]} "
                     f"cube={{Published:{lit} Faces:{lit*6} Overflow:0 Invalid:0 Bytes:3145728 Fallback:}} "
                     f"mirror={{Enabled:{flag} GPUBytes:{size} Images:{images} CapturedBytes:{upload} Headers:{headers} "
                     f"ActiveGroups:{groups} ActiveSlots:{slots} ImageSlots:{reads} Invalidations:0 Rejected:0}} "
                     f"GI={{Faces:{i*faces} Sites:{i*32768} Lights:{i*lit} CPUBytes:{i*10} GPUBytes:{i*15} "
                     f"UploadedBytes:{i*4} Skipped:0 Updates:{i*tick} Fallback: Donors:0 RelativeError:0 "
                     f"Orders:{int(mode == 'live')} FeedbackAge:0 Restored:false Applied:{{Version:0 Orders:0 Temporal:false "
                     f"GuideOpenings:false IndirectOnly:false}} SiteCount:{i*(tick-10+zero)} SiteFailure:0}}")
            if counters:
                active = i if cache else 0
                proof = proof[:-1]+f" CacheRejected:{tick*active} CacheDrawBytes:{4*tick*active}}}"
            if transfer:
                donors = {"quadrature": 360000, "shared": 65535}.get(transfer, 2000)
                update = 1 if zero else tick-max(0, min(35, tick-325))
                sites = 524288 if transfer in patches else 7500
                sent = (128 if push else 4) if not zero and not 326 <= tick <= 360 else 0
                if transfer in ("intervals", "tile", "pages", "demand") and sent:
                    sent = 524288
                proof = (proof.replace("Sites:32768 ", f"Sites:{sites} ")
                         .replace("Donors:0 ", f"Donors:{i*donors} ")
                         .replace(f"SiteCount:{i*(tick-10+zero)} ", f"SiteCount:{i*sites} ")
                         .replace(f"Updates:{i*tick} ", f"Updates:{i*update} ")
                         .replace("UploadedBytes:4 ", f"UploadedBytes:{sent} ")
                         + visible.cache_marker(data))
                if transfer == "relay-zero":
                    proof = proof.replace("GPUBytes:15 ", "GPUBytes:23686400 ")
            if cache:
                proof += " cache="+cache
            if lamp:
                changed = tick in (19, 37, 55, 73)
                state = 0 if not lit else 2 if 19 <= tick < 73 else 1
                total = 1000+state*(100+i)
                rgb = f"{total:064x}"
                proof = re.sub(r"view=\w+", "view="+"f"*64, proof.replace("route=tour", "route=lamp"))
                proof = re.sub(r"eye=\S+ lamp=\S+",
                               f"eye=0,1.55,3.5 lamp=-3,2.35,{2.1 if state == 1 else .85},{12*lit}", proof)
                proof = re.sub(r"Updates:\d+", f"Updates:{i*(1+(tick-1)//18)}", proof)
                sent = 128 if push else 262144
                if transfer in ("intervals", "tile", "pages", "demand"):
                    sent = 524288
                proof = re.sub(r"UploadedBytes:\d+", f"UploadedBytes:{i*sent*changed}", proof)
                if android and i:
                    proof = proof.replace("GPUBytes:15 ", f"GPUBytes:{815552+sent*((tick-1)//18)} ")
                proof += f" stationary=reuse:{'globals' if changed else 'reused'}:{data['archive']}"
            if android:
                lines.append(f"AFTERLIGHT_TOUR {token} rgb={rgb} sum={total} archive={prior['archive']} {proof}")
            else:
                lines.append("AFTERLIGHT_VISIBLE "+proof)
                lines.append(f"AFTERLIGHT_RGB {route} {mode} {tick} 1280x720 1280x720 {rgb} {total}")
        if android:
            lines.append("")
            frozen.seal(lines)
        data["launches"].append(lines)
    return data


def depth(data, offsets=(0, 0)):
    data["opaque"] = "depth"
    for lines, offset in zip(data["launches"], offsets, strict=True):
        for i, line in enumerate(lines):
            if line.startswith(("AFTERLIGHT_TOUR ", "AFTERLIGHT_VISIBLE ")):
                tick = int(re.search(r"tick=(\d+)", line)[1])
                lines[i] += f" opaque=depth:{tick+offset}:0:0:{data['archive']}"
        if data["platform"] == "android":
            frozen.seal(lines)
    return data


def reuse(data):
    data["stationary"] = "reuse"
    for lines in data["launches"]:
        for i, line in enumerate(lines):
            if line.startswith(("AFTERLIGHT_TOUR ", "AFTERLIGHT_VISIBLE ")):
                tick = int(re.search(r"tick=(\d+)", line)[1])
                decision = "globals"
                if data["format"] == visible.DOOR_FORMAT:
                    decision = "reused"
                    for t in door.SWITCH:
                        if t <= tick < t+3:
                            decision = "reject_batch"
                        if tick == t+3:
                            decision = "cold"
                lines[i] += f" stationary=reuse:{decision}:{data['archive']}"
        if data["platform"] == "android":
            frozen.seal(lines)
    return data


class Visible(unittest.TestCase):
    def test_band_uploads(self):
        visible.verify(reuse(fixture(transfer="bands")))
        with self.assertRaises(ValueError):
            visible.check_transfer_apk(None, "bands")

    def test_flux_uploads(self):
        data = reuse(fixture(transfer="flux"))
        visible.verify(data)
        data["preparation"]["swept"] = 0
        with self.assertRaises(ValueError):
            visible.verify(data)
        with self.assertRaises(ValueError):
            visible.check_transfer_apk(None, "flux")

    def test_queue_uploads(self):
        visible.verify(reuse(fixture(transfer="queue")))
        visible.verify(fixture(transfer="queue", lamp=True))
        with self.assertRaisesRegex(ValueError, "requires Windows"):
            visible.check_transfer_apk(None, "queue")
        with self.assertRaisesRegex(ValueError, "device interval count"):
            visible.check_transfer([276, 35668, 1, 1, 1, 128, 1, 16385, 1, 35668],
                                   "gallery", "live", True, "queue")

    def test_paged_uploads(self):
        for android in (True, False):
            for transfer in ("pages", "demand"):
                visible.verify(depth(reuse(fixture(transfer=transfer, android=android))))
                visible.verify(depth(fixture(transfer=transfer, android=android, lamp=True)))
        for stationary, depth_flag in ((None, True), ("reuse", False)):
            with self.assertRaises(ValueError):
                visible.check_transfer_apk(None, "pages", stationary, opaque_depth=depth_flag)

    def test_tile_uploads(self):
        for android in (True, False):
            visible.verify(depth(reuse(fixture(transfer="tile", android=android))))
            visible.verify(depth(fixture(transfer="tile", android=android, lamp=True)))
        for data in (depth(fixture(transfer="tile")), reuse(fixture(transfer="tile"))):
            with self.assertRaises(ValueError):
                visible.verify(data)

    def test_interval_uploads(self):
        for android in (True, False):
            for lamp in (True, False):
                visible.verify(fixture(transfer="intervals", android=android, texels=android, lamp=lamp))
        fields = [276, 33949, 1, 24160564, 1714524, 1182876, 1, 16380, 1, 33949]
        visible.check_transfer(fields, "gallery", "live", True, "intervals", rebuild=True)
        with self.assertRaises(ValueError):
            visible.check_transfer(fields, "gallery", "live", True, "intervals")
        for i, value in ((5, 524288), (4, 1714520), (7, 16385), (1, 40001)):
            with self.assertRaises(ValueError):
                visible.check_transfer(fields[:i]+[value]+fields[i+1:], "gallery", "live", True, "intervals", rebuild=True)

    def test_lamp_only_changes(self):
        for android in (False, True):
            data = fixture(android=android, texels=android, lamp=True, transfer="live")
            result = visible.verify(data)
            self.assertEqual(result["live"]["added_staging_slot_ticks"], [19, 37, 55, 73] if android else [])
            if android:
                self.assertEqual(result["live"]["gpu_bytes"], 1864128)
                with patch.object(visible, "MAX_IN_FLIGHT", 4), self.assertRaisesRegex(ValueError, "flight limit"):
                    visible.verify(data)
            self.assertEqual((result["reused_frames"], result["blackout_equal"], result["live"]["upload_frames"]),
                             (77, 18, 4))
            for opts in (dict(scene="nocturne"), dict(stationary="proof"), dict(transfer="zero")):
                with self.assertRaises(ValueError):
                    visible.verify(dict(data, **opts))
            for i, lines in enumerate(data["launches"]):
                cases = [(tick, ":globals:", ":reused:") for tick in (19, 37, 55, 73)]
                cases += [(56, ":reused:", ":globals:"), (20, "eye=0", "eye=1"), (37, ".85,0", ".85,12")]
                if i:
                    cases += [(55, "Updates:4 ", "Updates:3 "), (37, "UploadedBytes:262144", "UploadedBytes:0")]
                    if android:
                        cases += [(19, "GPUBytes:1077696", "GPUBytes:1077697"),
                                  (20, "GPUBytes:1077696", "GPUBytes:1339840"),
                                  (55, "GPUBytes:1601984", "GPUBytes:815552")]
                for tick, old, new in cases:
                    j = next(j for j, line in enumerate(lines) if f"tick={tick} " in line)
                    original = lines[j]
                    self.assertIn(old, original)
                    lines[j] = original.replace(old, new)
                    if android:
                        frozen.seal(lines)
                    with self.subTest(android=android, arm=i, tick=tick, old=old), self.assertRaises(ValueError):
                        visible.verify(data)
                    lines[j] = original
                    if android:
                        frozen.seal(lines)
            for tick in (19, 37, 55, 73):
                j = next(j for j, line in enumerate(lines) if f"tick={tick} " in line)
                j += int(not android)
                original = lines[j]
                lines[j] = (re.sub(r"sum=\d+", "sum=1234", original) if android else original.rsplit(" ", 1)[0]+" 1234")
                if android:
                    frozen.seal(lines)
                with self.assertRaises(ValueError):
                    visible.verify(data)
                lines[j] = original

    def test_changed_pose_during_blackout(self):
        data = reuse(fixture(transfer="live"))
        for lines in data["launches"]:
            for tick in (324, 325, 326, 360, 361):
                j = next(i for i, line in enumerate(lines) if f"tick={tick} " in line)
                old = lines[j]
                lines[j] = old.replace(":globals:", ":reused:")
                with self.assertRaisesRegex(ValueError, "stationary decision"):
                    visible.verify(data)
                lines[j] = old

    def test_door_redraw_schedule(self):
        for n in range(1, 6):
            batches = {}
            for start in door.SWITCH:
                for i, expected in enumerate(["reject_batch"]*n+["cold", "reused"]):
                    if expected != "reused":
                        with self.assertRaises(ValueError):
                            door.check_door_decision(start+i, "reused", batches.copy())
                    if i == 5 or expected == "reused":
                        with self.assertRaises(ValueError):
                            door.check_door_decision(start+i, "reject_batch", batches.copy())
                    door.check_door_decision(start+i, expected, batches)
                self.assertEqual(batches[start], n)

    def test_transfer_stationary(self):
        for android in (False, True):
            data = reuse(fixture(android=android, transfer="live"))
            self.assertEqual(visible.verify(data)["stationary"], "reuse")
            for lines in data["launches"]:
                j = next(i for i, line in enumerate(lines) if " stationary=" in line)
                old = lines[j]
                for changed in ("reused", "hit", "", "unknown"):
                    lines[j] = old.replace(":globals:", ":"+changed+":")
                    if android:
                        frozen.seal(lines)
                    with self.assertRaisesRegex(ValueError, "stationary decision"):
                        visible.verify(data)
                lines[j] = old
                if android:
                    frozen.seal(lines)

    def test_transfer_apk_preflight(self):
        with TemporaryDirectory() as root:
            device = SimpleNamespace(apk=Path(root)/"test.apk", version="session-visible-"+"a"*32, archive="c"*64)
            def flags(selector):
                return (f'build\t-ldflags="-X game/gameplay.sessionBuild={device.version} '
                        f'-X game/gameplay.sessionDiagnostic=visible -X game/gameplay.Visible=1 '
                        f'-X game/gameplay.VisibleRays=32 -X game/gameplay.PrimitiveRequests={selector} '
                        f'-X game/gameplay.chartCostArchive={device.archive}"\n')
            for records in (flags(7)*2, flags(2), flags(7)+flags(8), ""):
                with zipfile.ZipFile(device.apk, "w") as package:
                    package.writestr("lib/arm64-v8a/libkaiju_android.so", records)
                if records == flags(7)*2:
                    for control in ("live", "zero"):
                        visible.check_transfer_apk(device, control)
                else:
                    with self.assertRaises(ValueError):
                        visible.check_transfer_apk(device, "live")
                with self.assertRaises(ValueError):
                    visible.check_transfer_apk(device, "frozen")
            with zipfile.ZipFile(device.apk, "w") as package:
                package.writestr("lib/arm64-v8a/libkaiju_android.so",
                                 flags(7).replace("-X game/gameplay.Visible=", "-X game/gameplay.Stationary=reuse -X game/gameplay.Visible="))
            visible.check_transfer_apk(device, "live", "reuse")
            with self.assertRaises(ValueError):
                visible.check_transfer_apk(device, "live")
            with self.assertRaises(ValueError):
                visible.check_transfer_apk(device, "variable", "reuse")
            with zipfile.ZipFile(device.apk, "w") as package:
                package.writestr("lib/arm64-v8a/libkaiju_android.so", flags(9))
            visible.check_transfer_apk(device, "variable")
            for incorrect in ("live", "frozen", "zero", "quadrature"):
                with self.assertRaises(ValueError):
                    visible.check_transfer_apk(device, incorrect)
            with zipfile.ZipFile(device.apk, "w") as package:
                package.writestr("lib/arm64-v8a/libkaiju_android.so", flags(10))
            visible.check_transfer_apk(device, "quadrature")
            with self.assertRaises(ValueError):
                visible.check_transfer_apk(device, "variable")
            with self.assertRaises(ValueError):
                visible.check_transfer_apk(device, "shared")
            with zipfile.ZipFile(device.apk, "w") as package:
                package.writestr("lib/arm64-v8a/libkaiju_android.so", flags(11))
            visible.check_transfer_apk(device, "shared")
            with self.assertRaises(ValueError):
                visible.check_transfer_apk(device, "quadrature")
            session_depth = "-X game/gameplay.sessionOpaque=depth"
            renderer_depth = "-X kaijuengine.com/rendering.opaqueDepthOption=1"
            both = f"-X game/gameplay.Stationary=reuse {session_depth} {renderer_depth}"
            tile = " -X kaijuengine.com/rendering.opaqueTileOption=1"
            winner = " -X kaijuengine.com/rendering.opaqueTileWinnerOption=1"
            for linked in ("", winner, winner*2, winner.replace("=1", "=0")):
                with zipfile.ZipFile(device.apk, "w") as package:
                    package.writestr("lib/arm64-v8a/libkaiju_android.so", flags(26).replace("-X ", both+tile+linked+" -X ", 1))
                for name in ("demand", "winner"):
                    if linked == (winner if name == "winner" else ""):
                        visible.check_transfer_apk(device, name, "reuse", opaque_depth=True)
                    else:
                        with self.assertRaisesRegex(ValueError, "final depth"):
                            visible.check_transfer_apk(device, name, "reuse", opaque_depth=True)
            for linked in ("", tile, tile*2, tile.replace("=1", "=0")):
                with zipfile.ZipFile(device.apk, "w") as package:
                    package.writestr("lib/arm64-v8a/libkaiju_android.so", flags(22).replace("-X ", both+linked+" -X ", 1))
                if linked == tile:
                    visible.check_transfer_apk(device, "tile", "reuse", opaque_depth=True)
                    with self.assertRaisesRegex(ValueError, "local input"):
                        visible.check_transfer_apk(device, "intervals", "reuse", opaque_depth=True)
                else:
                    with self.assertRaisesRegex(ValueError, "local input"):
                        visible.check_transfer_apk(device, "tile", "reuse", opaque_depth=True)
            for selector, control in ((18, "exposed-zero"), (19, "bins-zero"), (20, "relay-zero")):
                with zipfile.ZipFile(device.apk, "w") as package:
                    package.writestr("lib/arm64-v8a/libkaiju_android.so", flags(selector).replace("-X ", both+" -X ", 1))
                visible.check_transfer_apk(device, control, "reuse", opaque_depth=True)
                for wrong in {"live", "exposed-zero", "bins-zero", "relay-zero"} - {control}:
                    with self.assertRaisesRegex(ValueError, "PrimitiveRequests"):
                        visible.check_transfer_apk(device, wrong, "reuse", opaque_depth=True)
            for opts in (both, both.replace(session_depth, ""), both.replace(renderer_depth, ""),
                         both.replace("=depth", "=replacement"), both.replace("Option=1", "Option=0"),
                         both+" "+renderer_depth, both+" -X game/gameplay.OpaqueReplacement=1"):
                with zipfile.ZipFile(device.apk, "w") as package:
                    package.writestr("lib/arm64-v8a/libkaiju_android.so", flags(7).replace("-X ", opts+" -X ", 1))
                if opts == both:
                    visible.check_transfer_apk(device, "live", "reuse", opaque_depth=True)
                    with self.assertRaises(ValueError):
                        visible.check_transfer_apk(device, "live", "reuse")
                else:
                    with self.assertRaises(ValueError):
                        visible.check_transfer_apk(device, "live", "reuse", opaque_depth=True)

    def test_runtime_hit_builder(self):
        manifest = dict(transfer="hits", format=visible.DOOR_FORMAT)
        elapsed = "KAIJU_GI_PREPARED elapsed_us=1094987"
        visible.check_prepared([elapsed]*4, manifest, "live")
        for line in ("KAIJU_GI_PREPARED loaded", elapsed+"x", "KAIJU_GI_PREPARED elapsed_us=-1"):
            with self.assertRaises(ValueError):
                visible.check_prepared([elapsed, line], manifest, "live")
        with self.assertRaises(ValueError):
            visible.check_prepared([elapsed], manifest, "off")
        self.assertNotIn("hits", visible.PREPARABLE)
        self.assertNotIn("balance", visible.PREPARABLE)
        balanced = (276, 35232, 1, 704256, 25573360, 128, 2, 1984, 1, 35232)
        visible.check_transfer(balanced, "gallery", "live", True, "balance")
        with self.assertRaisesRegex(ValueError, "balanced cache"):
            visible.check_transfer((*balanced[:7], 1983, 1, 35232), "gallery", "live", True, "balance")
        fields = (276, 35232, 1, 704248, 29931168, 128, 2, 1127424, 1, 35232)
        visible.check_transfer(fields, "gallery", "live", True, "hits")
        for index, value in ((7, 1127423), (4, 1127424*24-1)):
            bad = list(fields)
            bad[index] = value
            with self.assertRaisesRegex(ValueError, "runtime hit cache"):
                visible.check_transfer(bad, "gallery", "live", True, "hits")

    def test_device_selector(self):
        data = depth(reuse(fixture("nocturne", transfer="device")))
        result = visible.verify(data)
        self.assertEqual(result["live"]["upload_sum_bytes"], 328*128)
        self.assertEqual(result["off"]["upload_sum_bytes"], 0)
        cpu = depth(reuse(fixture("nocturne", transfer="live")))
        self.assertEqual(visible.compare_live(data, cpu)["display_gain_ratio"], 1)
        for key, bad in (("transfer", 7), ("directions", 4096), ("dispatches", 1), ("push_bytes", 128)):
            with self.assertRaises(ValueError):
                visible.verify(dict(data, preparation={**data["preparation"], key: bad}))
        lamp = fixture(transfer="device", lamp=True)
        result = visible.verify(lamp)
        self.assertEqual(result["live"]["added_staging_slot_ticks"], [])
        self.assertEqual(result["live"]["upload_sum_bytes"], 4*128)
        for sample, arm, tick, old, new in (
                (data, 0, 10, "transfer=12", "transfer=7"), (data, 1, 10, "transfer=12", "transfer=1"),
                (data, 1, 325, "UploadedBytes:128", "UploadedBytes:64"),
                (data, 1, 326, "UploadedBytes:0", "UploadedBytes:128"),
                (data, 1, 361, "UploadedBytes:128", "UploadedBytes:262144"),
                (data, 1, 13, "Donors:2000", "Donors:16385"),
                (lamp, 1, 19, "GPUBytes:15 ", "GPUBytes:143 "),
                (lamp, 1, 55, "UploadedBytes:128", "UploadedBytes:262144")):
            lines = sample["launches"][arm]
            j = (tick-10)*2
            original = lines[j]
            self.assertIn(old, original)
            lines[j] = original.replace(old, new)
            with self.subTest(tick=tick, old=old), self.assertRaises(ValueError):
                visible.verify(sample)
            lines[j] = original

    def test_contact_patches(self):
        for name, mode, selector in (("pieces", "live", 13), ("pieces-zero", "lookup", 14),
                                     ("exposed-zero", "lookup", 18), ("bins-zero", "lookup", 19),
                                     ("relay-zero", "lookup", 20),
                                     ("exposed", "live", 15), ("packets", "live", 16), ("compressed", "live", 17)):
            data = depth(reuse(fixture("nocturne", transfer=name)))
            result = visible.verify(data)
            self.assertEqual(result[mode]["retired_site_range"], [524288, 524288])
            self.assertEqual(result[mode]["upload_sum_bytes"], 328*128 if mode == "live" else 0)
            if mode == "lookup":
                self.assertEqual(result["equal_rgb"], 363)
            for key, bad in (("max_width", 512), ("max_height", 513), ("max_donors", 65536), ("transfer", 12)):
                with self.assertRaises(ValueError):
                    visible.verify(dict(data, preparation={**data["preparation"], key: bad}))
            for old, new in ((f"transfer={selector}", "transfer=12"), ("Donors:2000 ", "Donors:65536 "),
                             ("524288 ", "524289 "), ("SiteCount:524288 ", "SiteCount:1 "),
                             ("UploadedBytes:128 " if mode == "live" else "UploadedBytes:0 ", "UploadedBytes:64 ")):
                lines = data["launches"][1]
                self.assertIn(old, lines[0])
                changed = [line.replace(old, new) for line in lines]
                with self.subTest(name=name, old=old), self.assertRaises(ValueError):
                    visible.verify(dict(data, launches=[data["launches"][0], changed]))
        for name in ("pieces", "exposed", "packets", "compressed"):
            lamp = fixture(transfer=name, lamp=True)
            self.assertEqual(visible.verify(lamp)["live"]["upload_sum_bytes"], 4*128)

    def test_contact_lookup_android(self):
        for control in ("exposed-zero", "bins-zero", "relay-zero"):
            data = depth(reuse(fixture("nocturne", android=True, transfer=control)))
            result = visible.verify(data)
            self.assertEqual(result["equal_rgb"], 363)
            self.assertEqual(result["lookup"]["upload_sum_bytes"], 0)
            for bad in (dict(data, transfer="live"), dict(data, format=visible.FORMAT), dict(data, rays=16)):
                with self.assertRaises(ValueError):
                    visible.verify(bad)

    def test_relay_requires_depth_reuse_and_scratch(self):
        for stationary, opaque in (("reuse", False), (None, True), (None, False)):
            with self.assertRaisesRegex(ValueError, "Relay lookup"):
                visible.check_transfer_apk(None, "relay-zero", stationary, opaque_depth=opaque)
            data = fixture(transfer="relay-zero")
            if stationary:
                reuse(data)
            if opaque:
                depth(data)
            with self.assertRaises(ValueError):
                visible.verify(data)
        data = depth(reuse(fixture(transfer="relay-zero")))
        with self.assertRaises(ValueError):
            visible.verify(dict(data, preparation=dict(data["preparation"], scratch_bytes=0)))
        data["launches"][1] = [line.replace("GPUBytes:23686400 ", "GPUBytes:3686400 ")
                               for line in data["launches"][1]]
        with self.assertRaisesRegex(ValueError, "relay scratch"):
            visible.verify(data)

    def test_device_forbidden_android(self):
        for name in ("device", "pieces", "pieces-zero", "exposed", "packets", "compressed", "hits", "balance", "cubature", "pool", "stable", "flexible", "projected", "polar"):
            with self.assertRaises(ValueError):
                visible.verify(fixture(android=True, transfer=name))
            with self.assertRaisesRegex(ValueError, "Windows"):
                visible.check_transfer_apk(None, name)
            with patch.object(session, "Device", side_effect=AssertionError("unexpected device access")):
                with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
                    visible.main(["--scene", "gallery", "--transfer", name, "--apk", "bad.apk",
                                  "--serial", "bad", "--output", "unused"])

    def test_shared_selector(self):
        data = reuse(fixture(transfer="shared"))
        result = visible.verify(data)
        self.assertEqual(result["live"]["donors"], 65535)
        self.assertEqual(result["live"]["retired_site_range"], [7500, 7500])
        self.assertEqual(visible.verify(fixture(transfer="shared", lamp=True, android=True))["reused_frames"], 77)
        for key, invalid in (("transfer", 10), ("directions", 1024), ("max_width", 48),
                             ("max_links", 1_250_001), ("max_donors", 65536)):
            with self.assertRaises(ValueError):
                visible.verify(dict(data, preparation={**data["preparation"], key: invalid}))
        for arm, old, new in ((0, "transfer=11", "transfer=1"), (1, "transfer=11", "transfer=10"),
                              (1, "Donors:65535", "Donors:65536"), (1, "Donors:65535", "Donors:0")):
            lines = data["launches"][arm]
            original = lines[0]
            self.assertIn(old, original)
            lines[0] = original.replace(old, new)
            with self.assertRaises(ValueError):
                visible.verify(data)
            lines[0] = original

    def test_quadrature_selector(self):
        data = reuse(fixture(transfer="quadrature"))
        self.assertEqual(visible.verify(data)["live"]["donors"], 360000)
        self.assertEqual(visible.verify(fixture(transfer="quadrature", lamp=True))["reused_frames"], 77)
        for opts in (dict(transfer="variable"), dict(preparation=None), dict(rays=48),
                     dict(preparation=dict(data["preparation"], directions=1024)),
                     dict(preparation=dict(data["preparation"], max_hits=1_000_001))):
            with self.assertRaises(ValueError):
                visible.verify(dict(data, **opts))
        for arm, old, new in ((0, "transfer=10", "transfer=9"), (1, "transfer=10", "transfer=1"),
                              (1, "Donors:360000", "Donors:360001")):
            lines = data["launches"][arm]
            original = lines[0]
            self.assertIn(old, original)
            lines[0] = original.replace(old, new)
            with self.assertRaises(ValueError):
                visible.verify(data)
            lines[0] = original

    def test_variable_selector(self):
        for android in (False, True):
            data = reuse(fixture(android=android, transfer="variable"))
            self.assertEqual(visible.verify(data)["preparation"], dict(transfer=9, directions=1024, max_width=96))
            self.assertEqual(visible.verify(fixture(android=android, lamp=True, transfer="variable"))["reused_frames"], 77)
            for prep in (None, {}, dict(data["preparation"], transfer=7), dict(data["preparation"], directions=32),
                         dict(data["preparation"], max_width=97), dict(data["preparation"], transfer=9.0)):
                with self.assertRaises(ValueError):
                    visible.verify(dict(data, preparation=prep))
            self.assertEqual(visible.compare_live(data, fixture(android=android, transfer="live"))["display_gain_ratio"], 1)
            for lines in data["launches"]:
                j = next(j for j, line in enumerate(lines) if " transfer=9" in line)
                original = lines[j]
                lines[j] = original.replace(" transfer=9", " transfer=7")
                if android:
                    frozen.seal(lines)
                with self.assertRaisesRegex(ValueError, "Incorrect cache control"):
                    visible.verify(data)
                lines[j] = original
                if android:
                    frozen.seal(lines)

    def test_transfer(self):
        for android in (False, True):
            pairs = {k: depth(fixture(android=android, transfer=k)) for k in ("live", "zero", "frozen")}
            live = visible.verify(pairs["live"])
            self.assertEqual(live["live"]["upload_frames"], 328)
            self.assertEqual(live["live"]["donors"], 2000)
            self.assertEqual(live["first_restored_gain"], 10)
            pair = visible.compare_cache(pairs["zero"], pairs["frozen"])
            self.assertEqual(pair["zero"]["lookup"]["updates"], [1, 1])
            self.assertEqual(pair["frozen"]["frozen_positive"], 363)
        data = fixture(transfer="live")
        self.assertEqual(visible.compare_live(data, fixture())["display_gain_ratio"], 1)
        for control in (fixture("nocturne"), fixture(transfer="zero"), fixture(android=True)):
            with self.assertRaises(ValueError):
                visible.compare_live(data, control)
        with self.assertRaises(ValueError):
            visible.verify(dict(data, transfer="zero"))
        lines = data["launches"][1]
        for tick, old, new in [(10, "transfer=7", "transfer=8"), (10, "Donors:2000", "Donors:0"),
                               (20, "SiteCount:7500", "SiteCount:7499"), (20, "CacheRejected:0", "CacheRejected:1"),
                               (325, "UploadedBytes:4", "UploadedBytes:0"), (326, "Updates:325", "Updates:326"),
                               (361, "Updates:326", "Updates:325")]:
            j = (tick-10)*2
            saved = lines[j]
            self.assertIn(old, saved)
            lines[j] = saved.replace(old, new)
            with self.subTest(old=old), self.assertRaises(ValueError):
                visible.verify(data)
            lines[j] = saved

    def test_partial_read_is_not_mapped_zero(self):
        for name in ("vertex", "direct"):
            control = fixture(cache=name, counters=True)
            evidence = visible.verify(control)
            self.assertEqual(evidence["cache"], name)
            self.assertEqual(evidence["equal_rgb"], 363)
            with self.assertRaises(ValueError):
                visible.compare_cache(control, fixture(cache="frozen", counters=True))

    def test_cache_counters(self):
        for android in (False, True):
            zero = fixture(android=android, cache="zero", counters=True)
            markers = fixture(android=android, cache="frozen", counters=True)
            summary = visible.compare_cache(zero, markers)
            for control in ("zero", "frozen"):
                on = summary[control]["lookup"]
                self.assertEqual(summary[control]["off"]["total_uploaded_bytes"]["sum"], 0)
                self.assertEqual(on["cache_rejected"]["range"], [10, 372])
                self.assertEqual(on["cache_draw_bytes"]["sum"], 4*sum(visible.TICKS))
                self.assertEqual(on["total_uploaded_bytes"]["sum"], 4*(363+sum(visible.TICKS)))
                self.assertEqual(on["uploaded_bytes"], 4)
            lines = markers["launches"][1]
            k = next(i for i, s in enumerate(lines) if " tick=325 " in s)
            original = lines[k]
            for change in ("CacheRejected:324 CacheDrawBytes:1300", "CacheRejected:325 CacheDrawBytes:1304"):
                lines[k] = original.replace("CacheRejected:325 CacheDrawBytes:1300", change)
                if android:
                    frozen.seal(lines)
                with self.assertRaisesRegex(ValueError, "Unmatched cache lookup controls at tick 325"):
                    visible.compare_cache(zero, markers)
        visible.verify(fixture(counters=True))
        data = fixture(cache="zero", counters=True)
        for i, previous in enumerate((" CacheRejected:0 CacheDrawBytes:0", " CacheRejected:10 CacheDrawBytes:40")):
            arm = data["launches"][i]
            first = arm[0]
            for invalid in ("", " CacheRejected:0", " CacheDrawBytes:4", " CacheRejected:57601 CacheDrawBytes:4",
                            " CacheRejected:1 CacheDrawBytes:0", " CacheRejected:1 CacheDrawBytes:5",
                            " CacheRejected:0 CacheDrawBytes:4294967296",
                            " CacheRejected:0 CacheDrawBytes:"+("4" if i == 0 else "0")):
                arm[0] = first.replace(previous, invalid)
                with self.subTest(invalid=invalid, arm=i), self.assertRaises(ValueError):
                    visible.verify(data)
            arm[0] = first

    def test_matched_cache_replay(self):
        for android in (True, False):
            zero = fixture(android=android, cache="zero")
            markers = fixture(android=android, cache="frozen")
            if android:
                markers["executable"] = "e"*64
            self.assertEqual(visible.compare_cache(zero, markers)["matched_ticks"], 363)
            with self.assertRaises(ValueError):
                visible.compare_cache(zero, dict(markers, archive="1"*64))
            with self.assertRaises(ValueError):
                visible.compare_cache(markers, zero)
            lookup = markers["launches"][1]
            k = next(i for i, s in enumerate(lookup) if " tick=36 " in s)
            lookup[k] = lookup[k].replace("SiteCount:27 ", "SiteCount:28 ")
            if android:
                frozen.seal(lookup)
            with self.assertRaisesRegex(ValueError, "Unmatched cache lookup controls at tick 36"):
                visible.compare_cache(zero, markers)

    def test_cache_identity_and_dark_frames(self):
        for android in (False, True):
            for cache in ("zero", "frozen"):
                data = depth(fixture("nocturne", android=android, cache=cache))
                result = visible.verify(data)
                self.assertEqual(result["cache"], cache)
                self.assertEqual(result["frozen_positive" if cache == "frozen" else "equal_rgb"], 363)
                if cache == "frozen":
                    self.assertEqual(result["blackout_positive"], 36)
                other = "zero" if cache == "frozen" else "frozen"
                with self.assertRaises(ValueError):
                    visible.verify(dict(data, cache=other))
                for lines in data["launches"]:
                    index = next(i for i, line in enumerate(lines) if " tick=325 " in line)
                    original = lines[index]
                    lines[index] = original.replace(" cache="+cache, "")
                    if android:
                        frozen.seal(lines)
                    with self.assertRaisesRegex(ValueError, "Incorrect cache"):
                        visible.verify(data)
                    lines[index] = original
                    if android:
                        frozen.seal(lines)
        data = fixture(cache="frozen")
        off, lookup = data["launches"]
        k = 2*(325-10)+1
        lookup[k] = off[k].replace("tour off", "tour lookup")
        with self.assertRaisesRegex(ValueError, "mismatches"):
            visible.verify(data)

    def test_ordinary_windows_rejects_extra_diagnostics(self):
        data = fixture()
        lines = data["launches"][0]
        for marker in ("PREPASS", "REUSE", "STATIONARY", "REPLACEMENTS", "OFRAME", "SFRAME"):
            lines.append(f"AFTERLIGHT_{marker} 10 1")
            with self.subTest(marker=marker), self.assertRaises(ValueError):
                visible.verify(data)
            lines.pop()

    def test_transfer_depth_and_reuse(self):
        for android in (True, False):
            data = depth(reuse(fixture("nocturne", android=android, texels=android, transfer="live")))
            result = visible.verify(data)
            for mode, lines in zip(visible.MODES, data["launches"]):
                self.assertEqual(result[mode]["opaque_depth"], dict(first=10, last=372))
                j = next(i for i, line in enumerate(lines) if " tick=325 " in line)
                old = lines[j]
                for before, after in (("depth:325:", "depth:324:"), ("reuse:globals:", "reuse:reused:"),
                                      (" stationary=", " invalid="), (" opaque=", " invalid=")):
                    self.assertIn(before, old)
                    lines[j] = old.replace(before, after)
                    if android:
                        frozen.seal(lines)
                    with self.assertRaises(ValueError):
                        visible.verify(data)
                lines[j] = old
                if android:
                    frozen.seal(lines)
            lamp = depth(fixture(android=android, lamp=True, transfer="live"))
            self.assertEqual(visible.verify(lamp)["live"]["opaque_depth"], dict(first=10, last=90))
            j = next(i for i, line in enumerate(lamp["launches"][0]) if " tick=20 " in line)
            lamp["launches"][0][j] = lamp["launches"][0][j].replace("depth:20:", "depth:19:")
            if android:
                frozen.seal(lamp["launches"][0])
            with self.assertRaisesRegex(ValueError, "duplicate depth"):
                visible.verify(lamp)

    def test_depth_tours(self):
        for android in (True, False):
            for zero in (True, False):
                data = depth(fixture("nocturne", android=android, zero=zero))
                result = visible.verify(data)
                self.assertEqual(result["opaque"], "depth")
                for mode in visible.ZERO_MODES if zero else visible.MODES:
                    self.assertEqual(result[mode]["opaque_depth"], dict(first=10, last=372))
                del data["opaque"]
                with self.assertRaises(ValueError):
                    visible.verify(data)
            with self.assertRaisesRegex(ValueError, "Unmatched"):
                visible.verify(depth(fixture(android=android), (1, 2)))
            data = depth(fixture(android=android))
            for change in (dict(opaque="replacement"), dict(opaque=True), dict(stationary="proof")):
                with self.assertRaises(ValueError):
                    visible.verify(dict(data, **change))
            lines = data["launches"][1]
            for i, original in enumerate(lines):
                if " tick=142 " not in original:
                    continue
                prefix = original.partition(" opaque=")[0]
                for suffix in ("", " opaque=depth:142:0:0:"+"a"*64, " stationary=proof:x",
                               *(f" opaque={marker}:{data['archive']}" for marker in
                                 ("depth:141:0:0", "depth:143:0:0", "depth:142:1:0", "depth:142:0:1",
                                  "depth:0142:0:0", "replacement:142:0:0"))):
                    lines[i] = prefix+suffix
                    if android:
                        frozen.seal(lines)
                    with self.subTest(android=android, suffix=suffix), self.assertRaises(ValueError):
                        visible.verify(data)
                break
            else:
                self.fail("missing sample")

    def test_mapped_zero(self):
        for android in (True, False):
            data = fixture(android=android, zero=True)
            result = visible.verify(data)
            self.assertEqual(result["equal_rgb"], 363)
            self.assertEqual(result["lookup"]["nonempty_retired_slots"], 363)
            self.assertEqual(result["lookup"]["rgb_sha256"], result["off"]["rgb_sha256"])
            with self.assertRaises(ValueError):
                visible.verify(dict(data, format=visible.FORMAT))
        lines = data["launches"][1]
        for i, old, new in [(0, "Orders:0", "Orders:1"), (0, "SiteCount:1", "SiteCount:0"),
                            (0, "SiteFailure:0", "SiteFailure:1"), (2, "Updates:11", "Updates:10"),
                            (1, lines[1].split()[-2], "f"*64), (631, lines[631].split()[-1], "42")]:
            saved = lines[i]
            lines[i] = saved.replace(old, new, 1)
            with self.subTest(old=old), self.assertRaises(ValueError):
                visible.verify(data)
            lines[i] = saved

    def test_partition(self):
        off, live = fixture()["launches"]
        for i, lines in enumerate((off, live)):
            del lines[2*len(door.TICKS):]
            for index, tick in enumerate(door.TICKS):
                j = 2*index
                raw = lines[j]
                m = re.search(r"view=\S+ projection=\S+ eye=\S+ lamp=\S+", raw)
                pose = f"view={'a'*64} projection={'b'*64} eye=5.7,1.55,2.6 lamp=-3,2.35,2.1,12"
                age = 1+(tick-1)%40
                sites = (2 if 41 <= tick <= 80 or tick >= 121 else 1) if age > 3 else 0
                lines[j] = (raw.replace("route=tour", "route=door").replace(m[0], pose)
                            .replace(f"Updates:{i*tick} ", f"Updates:{i*age} ")
                            .replace(f"SiteCount:{i*index} ", f"SiteCount:{i*sites} ")
                            .replace("UploadedBytes:4 ", "UploadedBytes:8 " if age == 1 else "UploadedBytes:4 "))
                gain = 10*(i+1) if 41 <= tick <= 80 or tick >= 121 else 0
                lines[j+1] = (f"AFTERLIGHT_RGB door {visible.MODES[i]} {tick} 1280x720 1280x720 "
                              f"{gain:064x} {120000+gain}")
        data = fixture(android=True)
        data["format"] = "afterlight-visible-door-v1"
        for arm, raw in zip(data["launches"], (off, live)):
            token = arm[0].split(":")[-1]
            arm[0] = arm[0].replace(":tour:", ":door:")
            stream = []
            for proof, code in zip(raw[::2], raw[1::2]):
                rgb, total = code.split()[-2:]
                stream.append(f"AFTERLIGHT_TOUR {token} rgb={rgb} sum={total} archive={data['archive']} "
                              +proof.removeprefix("AFTERLIGHT_VISIBLE "))
            arm[3:] = [stream[0], visible.VIEW, *stream[1:], ""]
            frozen.seal(arm)
        self.assertEqual(visible.verify(data)["open_positive"], 80)
        self.assertEqual(visible.verify(depth(data))["opaque_depth"], dict(first=10, last=160))
        with self.assertRaises(ValueError):
            visible.verify(dict(data, format=visible.FORMAT))
        result = door.verify(off, live)
        self.assertEqual((result["sealed_equal"], result["open_positive"], result["feedback_delay_ticks"]), (71, 80, 3))
        transfer = fixture()
        transfer.update(format=visible.DOOR_FORMAT, transfer="live", launches=[])
        for arm, lines in enumerate((off, live)):
            sparse = lines.copy()
            for index, tick in enumerate(door.TICKS):
                j = index*2
                if arm:
                    sparse[j] = (re.sub(r"Updates:\d+ ", "Updates:1 ", sparse[j])
                                 .replace("UploadedBytes:4 ", "UploadedBytes:0 ")
                                 .replace("Donors:0 ", "Donors:101 ")
                                 .replace("Sites:32768 ", "Sites:64 "))
                    sparse[j] = re.sub(r"SiteCount:\d+ ", "SiteCount:64 ", sparse[j])
                sparse[j] = sparse[j][:-1]+" CacheRejected:0 CacheDrawBytes:0} transfer=7"
            transfer["launches"].append(sparse)
        result = visible.verify(transfer)
        self.assertEqual((result["sealed_equal"], result["open_positive"], result["feedback_delay_ticks"]), (71, 80, 0))
        variable = dict(transfer, transfer="variable", preparation=dict(transfer=9, directions=1024, max_width=96),
                        launches=[[line.replace(" transfer=7", " transfer=9") for line in arm] for arm in transfer["launches"]])
        self.assertEqual(visible.verify(reuse(variable))["reused_frames"], 139)
        quad = dict(transfer, transfer="quadrature", preparation=dict(transfer=10, directions=4096, max_width=48, max_hits=1_000_000),
                    launches=[[line.replace(" transfer=7", " transfer=10") for line in arm] for arm in transfer["launches"]])
        self.assertEqual(visible.verify(reuse(quad))["stored_hits"], {"open": 101, "closed": 101})
        shared = dict(transfer, transfer="shared",
                      preparation=dict(transfer=11, directions=4096, max_width=128, max_links=1_250_000, max_donors=65535),
                      launches=[[line.replace(" transfer=7", " transfer=11") for line in arm] for arm in transfer["launches"]])
        self.assertEqual(visible.verify(reuse(shared))["shared_donors"], {"open": 101, "closed": 101})
        self.assertEqual(visible.verify(depth(shared))["opaque_depth"], dict(first=10, last=160))
        device = dict(transfer, transfer="device", preparation=dict(transfer=12, directions=32, max_donors=16384, dispatches=2, push_bytes=64),
                      launches=[[line.replace(" transfer=7", " transfer=12").replace("UploadedBytes:8 ", "UploadedBytes:530000 ")
                                 for line in arm] for arm in transfer["launches"]])
        self.assertEqual(visible.verify(reuse(device))["reused_frames"], 139)
        device["launches"][1] = [line.replace("UploadedBytes:530000 ", "UploadedBytes:128 ") for line in device["launches"][1]]
        with self.assertRaisesRegex(ValueError, "device rebuild"):
            visible.verify(device)
        for name, selector in (("pieces", 13), ("exposed", 15), ("packets", 16), ("compressed", 17)):
            pieces = dict(transfer, transfer=name, preparation=visible.PREPARATION[name],
                          launches=[[line.replace(" transfer=7", f" transfer={selector}")
                                     .replace("UploadedBytes:8 ", "UploadedBytes:4096 ")
                                     for line in arm] for arm in transfer["launches"]])
            self.assertEqual(visible.verify(reuse(pieces))["donors"], {"open": 101, "closed": 101})
            pieces["launches"][1] = [line.replace("UploadedBytes:4096 ", "UploadedBytes:64 ") for line in pieces["launches"][1]]
            with self.assertRaisesRegex(ValueError, "device push"):
                visible.verify(pieces)
        pos = (81-10)*2
        reuse(transfer)
        self.assertEqual(visible.verify(transfer)["reused_frames"], 139)
        for arm in transfer["launches"]:
            old = arm[pos]
            arm[pos] = old.replace(":reject_batch:", ":reused:")
            with self.assertRaisesRegex(ValueError, "stationary decision"):
                visible.verify(transfer)
            arm[pos] = old
        sparse[pos] = sparse[pos].replace("UploadedBytes:8 ", "UploadedBytes:0 ")
        with self.assertRaisesRegex(ValueError, "Unexpected sparse upload"):
            visible.verify(transfer)
        for tick, marker, bad in ((40, "SiteCount:1", "SiteCount:0"), (41, "Updates:1 ", "Updates:41 "),
                                  (81, "UploadedBytes:8", "UploadedBytes:4"), (121, "SiteFailure:0", "SiteFailure:1"),
                                  (41, "120020", "120010"), (81, "120000", "120001"), (121, "120020", "120021")):
            j = 2*(tick-10) + int(marker.isnumeric())
            original = live[j]
            live[j] = original.replace(marker, bad)
            self.assertNotEqual(original, live[j])
            with self.subTest(tick=tick, marker=marker), self.assertRaises(ValueError):
                door.verify(off, live)
            live[j] = original

    def test_controls(self):
        for scene in visible.FACES:
            for android in (True, False):
                result = visible.verify(fixture(scene, android=android, texels=android))
                self.assertEqual(result["blackout_equal"], 36)
                self.assertEqual(result["powered_positive"], 327)
                self.assertEqual(result["live"]["retired_site_range"], [0, 362])
                self.assertEqual(result["live"]["updates"], [10, 372])
                self.assertEqual(result["first_restored_gain"], 10)

    def test_publication_and_motion(self):
        data = fixture()
        lines = data["launches"][1]
        original = lines[2]
        for old, new in (("rays=32", "rays=31"), ("SiteCount:1 ", "SiteCount:32769 "),
                         ("SiteFailure:0", "SiteFailure:1"), ("SiteCount:1 SiteFailure:0", ""),
                         ("Updates:11", "Updates:10"), ("Fallback: Donors", "Fallback:invalid Donors"),
                         ("Lights:1", "Lights:0"), ("Sites:32768", "Sites:19132"), ("Orders:1", "Orders:0"),
                         ("Faces:276", "Faces:916"), ("Faces:6 ", "Faces:5 "), ("lamp=", "lamp=10"),
                         ("geometry=Original", "geometry=Reduced"), ("raster=1280x720", "raster=640x360"),
                         ("Enabled:false", "Enabled:true"), ("UploadedBytes:4", "UploadedBytes:0")):
            lines[2] = original.replace(old, new)
            self.assertNotEqual(lines[2], original)
            with self.subTest(field=old), self.assertRaises(ValueError):
                visible.verify(data)
        lines[2] = original
        for i, text in enumerate(lines):
            if i % 2 == 0:
                lines[i] = text.replace(f"SiteCount:{i//2} ", "SiteCount:0 ")
        with self.assertRaisesRegex(ValueError, "no retired"):
            visible.verify(data)

    def test_image_failure(self):
        data = fixture()
        off, live = data["launches"]
        for t in (324, 325, 360, 361, 372):
            i = 2*(t-10)+1
            saved = live[i]
            if 325 <= t <= 360:
                live[i] = saved[:-1]+"9" if not saved.endswith("9") else saved[:-1]+"8"
            else:
                live[i] = off[i].replace("tour off", "tour live")
            with self.subTest(tick=t), self.assertRaisesRegex(ValueError, "mismatches"):
                visible.verify(data)
            live[i] = saved

    def test_android_identity(self):
        data = fixture(android=True)
        for changes in (dict(executable=""), dict(capture_error="focus"), dict(package="other"),
                        dict(version="session-charts-"+"a"*32), dict(archive="b"*64), dict(material_texels=True)):
            with self.assertRaises(ValueError):
                visible.verify(dict(data, **changes))
        lines = data["launches"][0]
        lines[3] = lines[3].replace("SiteCount:0 ", "SiteCount:1 ")
        with self.assertRaisesRegex(ValueError, "digest"):
            visible.verify(data)
        frozen.seal(lines)
        with self.assertRaisesRegex(ValueError, "chart state"):
            visible.verify(data)

    def test_session(self):
        version = "session-visible-"+"b"*32
        info = f"package: name='{session.PACKAGE}' versionName='{version}'"
        self.assertEqual(session.apk_version(info, "visible"), version)
        with self.assertRaises(ValueError):
            session.apk_version(info, "charts")
        for action in ("play", "pixels", "short", "long", "peak"):
            for route in (*session.ROUTES, "door"):
                for mode in session.MODES:
                    args = (action, mode, route, "visible", "6", "a"*16)
                    if (mode == "lookup" and (action, route) in (("pixels", "tour"), ("short", "tour"), ("short", "idle"))
                            or mode in visible.MODES and (action, route) in
                            (("play", "tour"), ("play", "idle"), ("pixels", "tour"), ("pixels", "door"), ("pixels", "lamp"),
                             ("short", "tour"), ("short", "idle"))):
                        self.assertEqual(session.request(*args), ":".join(args))
                    else:
                        with self.assertRaises(ValueError):
                            session.request(*args)
        for flags in ("--visible", "--visible-rays 16", "--visible --point-shadows --visible-rays 0",
                      "--visible --point-shadows --stationary reuse --opaque-depth",
                      "--visible --point-shadows --visible-requests 7 --stationary proof --opaque-depth",
                      "--visible --point-shadows --visible-requests 7 --stationary reuse --opaque-replacement",
                      "--visible --point-shadows --visible-requests 7 --demand-timing",
                      "--visible --point-shadows --visible-requests 8 --visible-rays 16",
                      "--visible --point-shadows --visible-requests 9 --visible-rays 96",
                      "--visible --point-shadows --visible-requests 9 --demand-timing",
                      "--visible --point-shadows --visible-requests 10 --visible-rays 48",
                      "--visible --point-shadows --visible-requests 10 --demand-timing",
                      "--visible --point-shadows --visible-requests 11 --visible-rays 128",
                      "--visible --point-shadows --visible-requests 11 --demand-timing",
                      "--visible --point-shadows --visible-requests 12",
                      "--visible --point-shadows --visible-requests 13",
                      "--visible --point-shadows --visible-requests 14",
                      "--visible --point-shadows --visible-requests 15",
                      "--visible --point-shadows --visible-requests 16",
                      "--visible --point-shadows --visible-requests 19 --visible-rays 16",
                      "--visible --point-shadows --visible-requests 19 --demand-timing",
                      "--visible --point-shadows --visible-requests 20",
                      "--visible --point-shadows --visible-requests 20 --opaque-depth",
                      "--visible --point-shadows --visible-requests 20 --stationary reuse",
                      "--visible --point-shadows --visible-requests 20 --stationary reuse --opaque-depth --visible-rays 16",
                      "--visible --point-shadows --visible-requests 20 --stationary reuse --opaque-depth --demand-timing",
                      "--visible --point-shadows --visible-requests 2 --demand-timing",
                      "--visible --point-shadows --demand-timing",
                      "--visible --point-shadows --visible-rays 65", "--visible --point-shadows --opaque-replacement",
                      "--visible --point-shadows --stationary reuse", "--visible --point-shadows --chart-compute",
                      "--visible --point-shadows --charts", "--visible --point-shadows --measure"):
            with patch("sys.argv", ["build.py", "session", *flags.split()]), contextlib.redirect_stderr(io.StringIO()):
                with self.assertRaises(SystemExit):
                    build.main()

    def test_prepared_capture(self):
        for control in ("exposed", "packets", "compressed"):
            with self.subTest(control=control):
                self.check_prepared_capture(control)

    def check_prepared_capture(self, control):
        data = fixture(transfer=control)
        stale = dict(KAIJU_GI_PREPARE="writer", KAIJU_GI_PREPARED="stale", KAIJU_GI_PREPARED_SHA256="bad",
                     KAIJU_GI_EXPORT_PLACEMENTS="writer", KAIJU_GI_PLACEMENTS="stale")
        with TemporaryDirectory() as root, contextlib.redirect_stdout(io.StringIO()), patch.dict(os.environ, stale):
            project = Path(root)
            build_dir = project/"build"
            build_dir.mkdir()
            (build_dir/"game.exe").write_bytes(b"mock")
            (build_dir/"game.dat").write_bytes(b"archive")
            source = project/"geometry.bin"
            source.write_bytes(b"unlit")
            digest = visible.sha(source)
            marker = f"KAIJU_GI_PREPARED loaded sha256={digest} bytes=5"
            for prepared in (True, False):
                output = project/f"capture-{prepared}.json"
                args = ["--project", root, "--scene", "gallery", "--transfer", control, "--output", str(output)]
                if prepared:
                    args += ["--prepared", str(source)]
                def fake(cmd, *, env, **kw):
                    arm = visible.MODES.index(env["AFTERLIGHT_MODE"])
                    self.assertEqual(kw["timeout"], 7200 if arm and control != "exposed" else 900)
                    lines = data["launches"][arm].copy()
                    self.assertNotIn("KAIJU_GI_PREPARE", env)
                    self.assertNotIn("KAIJU_GI_EXPORT_PLACEMENTS", env)
                    self.assertNotIn("KAIJU_GI_PLACEMENTS", env)
                    if arm and prepared:
                        self.assertEqual(env["KAIJU_GI_PREPARED"], str(source.resolve()))
                        self.assertEqual(env["KAIJU_GI_PREPARED_SHA256"], digest)
                        lines.insert(0, marker)
                    else:
                        self.assertFalse(env.keys() & stale.keys())
                    if arm:
                        lines.append("KAIJU_GI_PREPARED elapsed_us=12345")
                    return subprocess.CompletedProcess(cmd, 0, "\n".join(lines).encode())
                with patch.object(subprocess, "run", side_effect=fake):
                    visible.main(args)
                report = json.loads(output.read_bytes())
                self.assertEqual("prepared" in report, prepared)
                if prepared:
                    self.assertEqual(report["prepared"], dict(sha256=digest, bytes=5))
                    source.unlink()
                    visible.main(["--replay", str(output)])
                    off, live = report["launches"]
                    changed = "KAIJU_GI_PREPARED geometry changed, using runtime builder"
                    visible.check_prepared([marker, changed, marker, changed], dict(report, format=visible.DOOR_FORMAT), "live")
                    with self.assertRaisesRegex(ValueError, "prepared geometry"):
                        visible.check_prepared([marker, changed], report, "live")
                    for arms in ((off, live[1:]), ([marker]+off, live), (off, [marker+"0"]+live)):
                        with self.assertRaisesRegex(ValueError, "prepared geometry"):
                            visible.verify(dict(report, launches=list(arms)))
                else:
                    report["launches"][1].insert(0, marker)
                    with self.assertRaisesRegex(ValueError, "prepared geometry"):
                        visible.verify(report)
            for flags in (["--project", root, "--transfer", "pieces"],
                          ["--serial", "test", "--apk", "bad.apk", "--transfer", "live"],
                          ["--serial", "test", "--apk", "bad.apk", "--transfer", control]):
                with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
                    visible.main([*flags, "--scene", "gallery", "--prepared", str(source), "--output", str(output)])

    def test_replay_and_failure_retention(self):
        data = fixture()
        with TemporaryDirectory() as root, contextlib.redirect_stdout(io.StringIO()):
            directory = Path(root)
            game = directory/"build/game.exe"
            game.parent.mkdir()
            game.write_bytes(b"mock")
            (game.parent/"game.dat").write_bytes(b"archive")
            out = directory/"report.json"
            args = ["--project", root, "--scene", "gallery", "--output", str(out)]
            def fake(cmd, *, env, **kw):
                self.assertEqual(env["KAIJU_GI_VISIBLE"], "1")
                if "opaque" in data:
                    self.assertEqual(env["KAIJU_OPAQUE_DEPTH"], "1")
                    self.assertEqual(env["AFTERLIGHT_COST_ARCHIVE"], data["archive"])
                else:
                    self.assertNotIn("KAIJU_OPAQUE_DEPTH", env)
                    self.assertNotIn("AFTERLIGHT_COST_ARCHIVE", env)
                mode = visible.MODES.index(env["AFTERLIGHT_MODE"])
                return subprocess.CompletedProcess(cmd, 0, "\n".join(data["launches"][mode]).encode())
            with patch("subprocess.run", side_effect=fake):
                visible.main(args)
                with self.assertRaises(FileExistsError):
                    visible.main(args)
            visible.main(["--replay", str(out)])
            data["archive"] = visible.sha(game.parent/"game.dat")
            depth(data)
            args[-1] = str(directory/"depth.json")
            with patch("subprocess.run", side_effect=fake):
                visible.main([*args, "--opaque-depth"])
            visible.main(["--replay", args[-1]])
            args[-1] = str(directory/"failed.json")
            with patch("subprocess.run", side_effect=subprocess.TimeoutExpired("test", 2, output=b"first line")):
                with self.assertRaises(subprocess.TimeoutExpired):
                    visible.main(args)
            report = json.loads(Path(args[-1]).read_bytes())
            self.assertEqual(report["launches"], [["first line"]])
            with self.assertRaises(ValueError):
                visible.verify(report)
