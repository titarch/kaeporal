"""Build the developer CLI used by the private lab and release jobs."""

import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
LAB = ROOT / ".kaeporal-lab" / "game-four"
VERSION = "v0.45.0"
COMMIT = "1539b9a995bbb963e0bd2f7e262664003599564e"


def build(source, dest, archive=False):
    pins = json.loads((ROOT / "versions.pins.json").read_text())
    if pins["diagnostics"]["version"] != VERSION or pins["zootr"]["version"] != VERSION:
        raise ValueError("Check the diagnostics source against the pinned zootr version")
    if not source.exists():
        subprocess.run(["git", "clone", "--depth=1", "--branch", VERSION,
                        "https://github.com/TurtIeSocks/zootr-nx.git", source], check=True)

    def git(*args):
        return subprocess.check_output(["git", *args], cwd=source, text=True).strip()

    if git("rev-parse", "HEAD") != COMMIT or git("status", "--porcelain"):
        raise ValueError(f"Expected clean zootr source at {COMMIT}")
    subprocess.run(["cargo", "build", "--release", "--locked", "-p", "zootr-cli", "--bin", "zootr"],
                   cwd=source, check=True)
    suffix = ".exe" if os.name == "nt" else ""
    target = Path(os.environ.get("CARGO_TARGET_DIR", "target"))
    exe = source / target / "release" / ("zootr" + suffix)
    if subprocess.check_output([exe, "--version"], text=True).strip() != "zootr-cli " + VERSION[1:]:
        raise ValueError("Unexpected CLI version")
    for args in (["dev", "state"], ["flagmap", "live"], ["set"], ["give"]):
        subprocess.run([exe, *args, "--help"], check=True, stdout=subprocess.DEVNULL)
    dest.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=dest.parent) as tmp:
        shutil.copy2(exe, Path(tmp) / dest.name)
        os.replace(Path(tmp) / dest.name, dest)
    if archive:
        git("archive", "--format=tar.gz", "--prefix=zootr-nx-0.45.0/",
            "--output=" + str(dest.parent / "zootr-diagnostics-source.tar.gz"), "HEAD")
        shutil.copyfile(source / "LICENSE", dest.parent / "zootr-diagnostics-LICENSE.txt")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", type=Path, default=LAB / "znx")
    parser.add_argument("--output", type=Path, default=LAB / "tools/diagnostics/zootr")
    parser.add_argument("--archive", action="store_true")
    args = parser.parse_args()
    os.umask(0o077)
    build(args.source.resolve(), args.output.resolve(), args.archive)
