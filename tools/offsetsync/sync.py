#!/usr/bin/env python3
"""sync.py — apply extracted.json to lilith's offset_tables.go.

Rewrites the authoritative, always-changing parts that can be extracted with
certainty:
  * the base94995 Offset literal (the table lilith uses for the live/unknown
    build -- i.e. the current retail build after any D2R update), and
  * knownVersions (the build codes with dedicated tables).

It then sanity-checks the per-version delta constants in offsetsForVersion
against what was extracted and reports any mismatch, because the delta field
*structure* (which fields shift, 17 vs 15) is not auto-rewritten -- if the
deltas changed, the report tells you to review offsetsForVersion by hand.

Usage:  python sync.py [--check]
  --check  report what would change but do not write the file (CI / dry run)
"""
import json, re, sys, os

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
GO = os.path.join(ROOT, "third_party", "d2go", "pkg", "memory", "offset_tables.go")
JSON = os.path.join(os.path.dirname(os.path.abspath(__file__)), "extracted.json")

# struct order; GameData/Quests are unset (never emitted in the literal)
ORDER = ["UnitTable", "UI", "Hover", "Expansion", "RosterOffset",
         "PanelManagerContainerOffset", "WidgetStatesOffset", "WaypointTableOffset", "FPS",
         "KeyBindingsOffset", "KeyBindingsSkillsOffset", "QuestInfo", "TZ", "Ping",
         "LegacyGraphics", "CharData", "SelectedCharName", "LastGameName", "LastGamePassword"]


def render_base(base):
    width = max(len(k) for k in ORDER) + 1
    lines = ["var base94995 = Offset{"]
    for k in ORDER:
        v = base.get(k, 0)
        lines.append(f"\t{(k+':').ljust(width)} 0x{v:X},")
    lines.append("}")
    return "\n".join(lines)


def main():
    check = "--check" in sys.argv
    data = json.load(open(JSON))
    base, codes, deltas = data["base"], data["codes"], data.get("deltas", [])
    src = open(GO, encoding="utf-8").read()
    orig = src
    report = []

    # 1) base table literal
    new_base = render_base(base)
    m = re.search(r"var base94995 = Offset\{.*?\n\}", src, re.S)
    if not m:
        raise SystemExit("could not find base94995 block in offset_tables.go")
    old_vals = dict(re.findall(r"(\w+):\s*0x([0-9A-Fa-f]+)", m.group(0)))
    changed = [k for k in ORDER if int(old_vals.get(k, "0"), 16) != base.get(k, 0)]
    report.append(f"base table: {len(changed)} field(s) changed"
                  + (": " + ", ".join(changed) if changed else " (up to date)"))
    src = src[:m.start()] + new_base + src[m.end():]

    # 2) knownVersions (dispatcher codes + whatever base label is already there)
    mk = re.search(r"var knownVersions = \[\]int\{([^}]*)\}", src)
    cur_codes = [int(x) for x in re.findall(r"\d+", mk.group(1))] if mk else []
    base_labels = [c for c in cur_codes if c not in codes]   # e.g. the base 94995
    new_codes = sorted(set(codes) | set(base_labels))
    if mk and new_codes != cur_codes:
        report.append(f"knownVersions: {cur_codes} -> {new_codes}")
        src = src[:mk.start()] + "var knownVersions = []int{" + ", ".join(map(str, new_codes)) + "}" + src[mk.end():]
    else:
        report.append(f"knownVersions: {cur_codes} (up to date)")

    # 3) delta sanity-check (informational; structure not auto-rewritten)
    extracted_consts = sorted({int(x, 16) for d in deltas for x in d["deltaLiterals"]})
    src_consts = sorted({int(x, 16) for x in re.findall(r"0x([0-9A-Fa-f]{3,5})", src)
                         if 0xDFF0 <= int(x, 16) <= 0xF200})
    missing = [hex(c) for c in extracted_consts if c not in src_consts]
    extra = [hex(c) for c in src_consts if c not in extracted_consts]
    if missing or extra:
        report.append("DELTA MISMATCH -> review offsetsForVersion by hand:")
        if missing:
            report.append(f"    extracted but not in source: {missing}")
        if extra:
            report.append(f"    in source but not extracted: {extra}")
    else:
        report.append(f"version deltas: constants match {[hex(c) for c in extracted_consts]}")

    print("\n".join(report))
    if check:
        print("\n--check: no files written")
        return
    if src != orig:
        open(GO, "w", encoding="utf-8", newline="\n").write(src)
        print(f"\nwrote {os.path.relpath(GO, ROOT)}")
    else:
        print("\noffset_tables.go already up to date")


if __name__ == "__main__":
    main()
