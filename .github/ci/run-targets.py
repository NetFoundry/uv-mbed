#!/usr/bin/env python3
"""Build and test the native CI targets for one runner platform."""

import argparse
import json
import os
from pathlib import Path
import shlex
import shutil
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[2]


def run(command: list[str]) -> None:
    print(f"+ {shlex.join(command)}", flush=True)
    subprocess.run(command, cwd=ROOT, check=True)


def run_target(platform: str, target: dict[str, str]) -> None:
    preset = target["target"]
    tls = target["tls"]
    http = target["http"]
    name = f"{preset}-{tls}" + ("-nohttp" if http == "OFF" else "")
    build_dir = ROOT / "build" / name

    print(f"::group::{name}", flush=True)
    try:
        if build_dir.exists():
            shutil.rmtree(build_dir)

        features = ["http", "test", "samples", tls]
        if tls in {"mbedtls", "applesec"}:
            features.append("peer-tests")

        run([
            "cmake",
            "--preset", preset,
            "-B", str(build_dir),
            f"-DTLSUV_TLSLIB={tls}",
            f"-DTLSUV_HTTP={http}",
            f"-DVCPKG_MANIFEST_FEATURES={';'.join(features)}",
            "-DVCPKG_MANIFEST_NO_DEFAULT_FEATURES=ON",
        ])
        run(["cmake", "--build", str(build_dir)])

        ctest = [
            "ctest",
            "--test-dir", str(build_dir),
            "--output-on-failure",
            "--no-compress-output",
        ]
        if preset == "arm64-ios-simulator":
            ctest.extend(["-C", "Debug"])
        run([*ctest, "-T", "test"])
        if platform == "ubuntu":
            run([*ctest, "-T", "memcheck"])

        print(f"{name} passed", flush=True)
    except (OSError, subprocess.CalledProcessError) as error:
        print(f"::error::{name} failed: {error}", file=sys.stderr, flush=True)
        raise
    finally:
        print("::endgroup::", flush=True)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--platform", required=True, choices=["ubuntu", "macOS", "windows"])
    args = parser.parse_args()
    targets = json.loads(os.environ["TARGETS"])

    failed = False
    for target in targets:
        try:
            run_target(args.platform, target)
        except (OSError, subprocess.CalledProcessError):
            failed = True
    return int(failed)


if __name__ == "__main__":
    sys.exit(main())
