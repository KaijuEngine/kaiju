"""Offline protocol tests. The simulated sender reuses the archived U5 grids."""
import base64
from contextlib import contextmanager
from copy import deepcopy
import io
import json
import unittest
import zipfile
import zlib

import kaiju_phone as k


def fake_control():
    info = dict(format="kaiju-u5-v1", package=k.PACKAGE, model="Surface Duo 2", archive=k.GAME,
                scene=k.SCENE, calibration=k.CALIBRATION, complete=True, apk_sha256="d"*64,
                version="session-temporal16-"+"a"*32, launches=[])
    data = {"Gallery.json": k.gallery()}
    scene, views = json.loads(data["Gallery.json"]), k.reference_views()
    with zipfile.ZipFile(k.CONTROL) as control:
        for i, (route, mode) in enumerate(k.ARMS, 1):
            pid, token = str(i*10), str(i)*16
            spec = k.request(route, mode, token)
            version = info["version"]
            identity = f"{token} {pid} {version} {route} {mode}"
            lines = ["AFTERLIGHT_SESSION "+spec, "AFTERLIGHT_DIAGNOSTIC temporal16 "+token,
                     f"AFTERLIGHT_BUILD {version} {token}",
                     f"AFTERLIGHT_U5_START {identity} opaque.color RGBA16F 1280x720 160x90"]
            digest = k.hashlib.sha256()
            on, door = mode == "shared", route == "door"
            for tick in k.ticks(route):
                if tick == 40:
                    lines.append(k.VIEW)
                raw = control.read(f"samples/kaiju/{route}/{'on' if on else 'off'}/{tick:03}.rgba16")
                data[f"{k.stem(route, mode)}/{tick:03}.rgba16"] = raw
                pose = scene["frames"][0 if door else (tick-1) % 360]
                settings = dict(Mode=int(on), Subdivisions=6, Directions=168 if on else 32,
                                DonorCell=.35 if on else 0, AuditDonors=False, VertexLattice=on, Adaptive=on,
                                AreaSampling=on, RefinedSampling=on, CompactDonors=on, Orders=16*on,
                                GuideOpenings=on, TemporalPropagation=on and not door)
                state = dict(Faces=276*on, Sites=6228*on, Lights=int(pose["power"] != 0)*on, Skipped=0,
                             Orders=16*on, Donors=10048*on, Fallback="",
                             Updates=(1 if door else tick if tick < 325 else 325 if tick <= 360 else tick-35)*on,
                             FeedbackAge=(0 if door or not pose["power"] else (tick-1)%360)*on)
                encoded = zlib.compress(raw)
                frame = dict(tick=tick, route=route, mode=mode, settings=settings, gi=state, size=[1280, 720]*2,
                             eye=[5.7, 1.55, 2.6] if door else pose["position"], rotation=pose["rotation"],
                             partition=[4.1, 12 if door and (tick-1)//40 % 2 else 2, 0],
                             lamp=[*pose["lamp"], pose["power"]], attenuation=[0, 0, 1],
                             view="b"*64 if door else views[tick][0], projection=views[tick][1],
                             peak16=0x7bff if pose["power"] else 0, grid=k.sha(raw), hdr=k.sha(raw),
                             rgba=k.sha(raw), compressed=len(encoded))
                line = f"AFTERLIGHT_U5 {token} "+json.dumps(frame)
                lines.append(line)
                digest.update((line+"\n").encode())
                payload = base64.b64encode(encoded).decode()
                for j in range(0, len(payload), 3000):
                    lines.append(f"AFTERLIGHT_GRID {token} {tick} {j} "+payload[j:j+3000])
            lines.append(f"AFTERLIGHT_U5_END {identity} {len(k.ticks(route))} {digest.hexdigest()}")
            launch = dict(pid=pid, request=spec, lines=lines)
            _, grids = k.stream(launch, version, route, mode, True)
            assert all(raw == data[f"{k.stem(route, mode)}/{tick:03}.rgba16"] for tick, raw in grids.items())
            launch["lines"] = [s for s in lines if not s.startswith("AFTERLIGHT_GRID ")]
            info["launches"].append(launch)
    return info, data


def replay(info, data):
    with io.BytesIO() as buf:
        with zipfile.ZipFile(buf, "w") as z:
            z.writestr("host.json", json.dumps(info))
            for name, raw in data.items():
                z.writestr(name, raw)
        return k.replay(buf)


class TestU5(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.info, cls.files = fake_control()

    def test_56_archived_grids(self):
        result = replay(self.info, self.files)
        self.assertEqual(result["grids"], 56)
        self.assertEqual(result["max_desktop_direct_gap"], 0)

    def test_missing_marker_pid_failure_and_corruption(self):
        for i in (0, 2, 3, 4, 5, -1):
            info = deepcopy(self.info)
            del info["launches"][0]["lines"][i]
            with self.assertRaises(ValueError):
                replay(info, self.files)
        for key, bad in (("pid", "99"), ("request", "pixels:off:door:temporal16:6:"+"1"*16)):
            info = deepcopy(self.info)
            info["launches"][0][key] = bad
            with self.assertRaises(ValueError):
                replay(info, self.files)
        with self.assertRaises(ValueError):
            replay(self.info, {**self.files, "linear-tour-off/010.rgba16": bytes(k.GRID_BYTES)})
        for change in (dict(archive="a"*64), dict(package="org.kaiju.afterlight"), dict(complete=False)):
            with self.assertRaises(ValueError):
                replay({**self.info, **change}, self.files)

    def test_bad_pose_sampler_and_blackout(self):
        scene, views = json.loads(self.files["Gallery.json"]), k.reference_views()
        for route, mode, index in (("tour", "shared", 1), ("door", "shared", 3)):
            frames, _ = k.stream(self.info["launches"][index], self.info["version"], route, mode)
            original = frames[41]
            for fields in (dict(eye=[0, 0, 0]), dict(attenuation=[1, .05, .45]), dict(size=[0]*4),
                           dict(settings={**original["settings"], "TemporalPropagation": route == "door"}),
                           dict(gi={**original["gi"], "Orders": 1}), dict(partition=[1, 1, 1])):
                with self.assertRaises(ValueError):
                    k.validate({**original, **fields}, scene, views)
            if route == "tour":
                with self.assertRaises(ValueError):
                    k.validate({**frames[325], "peak16": 1}, scene, views)

    def test_chunk_integrity(self):
        raw = bytes(k.GRID_BYTES)
        encoded = zlib.compress(raw)
        for offset, payload in [(1, encoded), (0, encoded+encoded), (0, encoded[:-1]),
                                (0, zlib.compress(raw+b"0"))]:
            with self.assertRaises(ValueError):
                k.unpack([f"AFTERLIGHT_GRID token 10 {offset} "+base64.b64encode(payload).decode()], 0, "token",
                         dict(tick=10, grid=k.sha(raw), compressed=len(payload)))

    def test_late_interruption_and_changed_process(self):
        launch = self.info["launches"][0]

        class Device:
            @contextmanager
            def launch_stream(self, action, mode, route):
                q = k.queue.Queue()
                for line in launch["lines"]:
                    q.put(line)
                    if line.startswith("AFTERLIGHT_U5 "):
                        tick = json.loads(line.split(" ", 2)[2])["tick"]
                        data = base64.b64encode(zlib.compress(files[f"linear-tour-off/{tick:03}.rgba16"])).decode()
                        for j in range(0, len(data), 3000):
                            q.put(f"AFTERLIGHT_GRID {'1'*16} {tick} {j} "+data[j:j+3000])
                yield launch["pid"], launch["request"], q
                if self.paused:
                    q.put("AFTERLIGHT_INVALID paused")
                q.put(None)

            def check(self, foreground):
                if not foreground:
                    raise AssertionError("foreground check required")

            def pid(self):
                return self.current

        files = self.files
        device = Device()
        device.version = self.info["version"]
        device.current = launch["pid"]
        device.paused = False
        self.assertEqual(len(k.collect(device, "tour", "off", {})), 17)
        device.paused = True
        with self.assertRaisesRegex(ValueError, "interrupted"):
            k.collect(device, "tour", "off", {})
        device.current = "9999"
        with self.assertRaisesRegex(ValueError, "process changed"):
            k.collect(device, "tour", "off", {})


if __name__ == "__main__":
    unittest.main()
