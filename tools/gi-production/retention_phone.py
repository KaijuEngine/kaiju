"""Run the private R8 reuse trial on an already installed Surface Duo 2 APK.

Set AFTERLIGHT_SIDE_BY_SIDE to match the reviewed build. Use a fresh process
for each command. The timing reader accepts only fully proven reuse logs.

    python -B tools/gi-production/retention_phone.py short --serial SERIAL --apk APK --output DIR
    python -B tools/gi-production/retention_phone.py pixels --serial SERIAL --apk APK --output TOUR.json
    python -B tools/gi-production/retention_phone.py pixels --replay TOUR.json
"""
import argparse
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent / "android"))
import retention
import session
import tour_pixels


def main(argv):
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("action", choices=("short", "pixels"))
    action = parser.parse_args(argv[:1]).action
    if action == "pixels":
        return tour_pixels.main(argv[1:])
    args = session.parse_args(["short", "--receiver", "temporal16", "--size", "720p",
                               "--model", "Surface Duo 2", *argv[1:]])
    if (args.receiver, args.size, args.model) != ("temporal16", "720p", "Surface Duo 2") or not (
            set(args.routes) <= {"tour", "idle"}):
        parser.error("Short reuse trials require Surface Duo 2, temporal16, 720p and tour or idle")
    retention.install_session_reader(session)
    session.run(args)


if __name__ == "__main__":
    try:
        main(sys.argv[1:])
    except session.ReviewRequired as exc:
        sys.exit(str(exc))
