#!/usr/bin/env python3
"""run.py — one command to re-sync lilith's game offsets from .

Pipeline:  extract.py (read offset.exe)  ->  sync.py (rewrite offset_tables.go)
           ->  go test the offset package (validate the generated Go compiles).

Run this whenever a new patch ships an update for a new D2R patch:

    python tools/offsetsync/run.py "C:\\path\\to\\\\offset.exe"
    python tools/offsetsync/run.py                # uses $OFFSET_EXE or the default
    python tools/offsetsync/run.py --check <exe>  # dry run, writes nothing

After it reports "base table: N field(s) changed", rebuild lilith with your
normal build script. If it prints a DELTA MISMATCH, review offsetsForVersion in
offset_tables.go by hand (the delta field *structure* is not auto-rewritten).

Note: this reads a offset.exe you already have on disk; it does not download
the reference binary (that binary is licensed). "On every update" means: drop in the new
offset.exe and run this.
"""
import os, sys, subprocess

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(HERE))
D2GO = os.path.join(ROOT, "third_party", "d2go")
DEFAULT_EXE = os.environ.get("OFFSET_EXE",
                             r"C:\Users\FrypanStan\Desktop\offset.exe")


def run(cmd, **kw):
    print(f"\n$ {' '.join(cmd)}")
    return subprocess.run(cmd, **kw)


def main():
    args = sys.argv[1:]
    check = "--check" in args
    args = [a for a in args if a != "--check"]
    exe = args[0] if args else DEFAULT_EXE
    if not os.path.isfile(exe):
        raise SystemExit(f"offset.exe not found: {exe}\n"
                         f"pass a path or set OFFSET_EXE")

    py = sys.executable
    r = run([py, os.path.join(HERE, "extract.py"), exe, "--json"])
    if r.returncode:
        raise SystemExit("extract failed")

    sync_cmd = [py, os.path.join(HERE, "sync.py")] + (["--check"] if check else [])
    r = run(sync_cmd)
    if r.returncode:
        raise SystemExit("sync failed")

    if check:
        print("\n--check: nothing written, skipping go test")
        return

    print("\nvalidating generated Go (go test ./pkg/memory/)...")
    r = run(["go", "test", "./pkg/memory/"], cwd=D2GO)
    if r.returncode:
        raise SystemExit("go test failed -- offset_tables.go may need review; "
                         "the previous version is in git (git checkout to revert)")
    print("\nOK. Offsets synced and validated. Rebuild lilith to ship them.")


if __name__ == "__main__":
    main()
