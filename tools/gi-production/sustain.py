"""Record sequential, uninterrupted desktop tours with the release benchmark."""
import argparse
import ctypes
from ctypes import wintypes
import hashlib
import os
from pathlib import Path
import subprocess
import time


class Counters(ctypes.Structure):
    _fields_ = [("size", wintypes.DWORD), ("faults", wintypes.DWORD)] + [
        (name, ctypes.c_size_t) for name in
        ("peak", "working", "peak_paged", "paged", "peak_non", "non", "page", "peak_page", "private")]


def memory(pid):
    dll = ctypes.WinDLL("kernel32")
    dll.OpenProcess.restype = wintypes.HANDLE
    handle = dll.OpenProcess(0x0410, False, pid)
    if not handle:
        return ",,"
    c = Counters()
    c.size = ctypes.sizeof(c)
    h = wintypes.HANDLE(handle)
    try:
        if dll.K32GetProcessMemoryInfo(h, ctypes.byref(c), c.size):
            return f"{c.working},{c.peak},{c.private}"
        return ",,"
    finally:
        dll.CloseHandle(h)


def run(game, out, mode, *, environment=None, cwd=None, timeout=None):
    env = dict(os.environ if environment is None else environment, AFTERLIGHT_MODE=mode, AFTERLIGHT_ROUTE="tour",
               AFTERLIGHT_SUSTAIN=str(out / f"{mode}.bin"), AFTERLIGHT_DURATION="30m")
    with (out / f"{mode}.log").open("wb") as log, (out / f"{mode}.csv").open("w") as samples:
        print("seconds,working_B,peak_B,private_B,board_W,gpu_C,clock_MHz", file=samples)
        start = time.monotonic()
        with subprocess.Popen([game], cwd=cwd or game.parent, env=env, stdout=log, stderr=subprocess.STDOUT) as proc:
            while proc.poll() is None:
                elapsed = time.monotonic() - start
                if timeout is not None and elapsed > timeout:
                    proc.kill()
                    raise TimeoutError(f"{mode} timed out, check log")
                try:
                    gpu = subprocess.check_output(["nvidia-smi", "-i", "0",
                        "--query-gpu=power.draw,temperature.gpu,clocks.gr",
                        "--format=csv,noheader,nounits"], text=True, timeout=4).strip()
                except (OSError, subprocess.SubprocessError):
                    gpu = ",,"
                print(f"{elapsed:.3f},{memory(proc.pid)},{gpu}", file=samples, flush=True)
                try:
                    proc.wait(10)
                except subprocess.TimeoutExpired:
                    pass
            if proc.returncode or time.monotonic()-start < 1800:
                raise RuntimeError(f"{mode} interrupted, check log")
    print(mode, "finished", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("game", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    out = args.output.resolve()
    out.mkdir(parents=True)
    game = args.game.resolve()
    for path in (game, game.with_name("game.dat")):
        print(path.name, hashlib.sha256(path.read_bytes()).hexdigest(), flush=True)
    for mode in ("off", "shared"):
        run(game, out, mode)
