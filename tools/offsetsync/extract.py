#!/usr/bin/env python3
"""extract.py — pull its offset data out of offset.exe into extracted.json.

What it extracts (all static, no execution):
  * base table  - the one builder that stores the 21-field Offset struct as a
                  run of literal `mov [frame+disp], imm32`. GameData (field 0)
                  and Quests (field 14) are left unset, so the lowest-disp store
                  is UnitTable (field 1); that pins the struct's frame base.
  * build codes - the dispatcher's clustered `cmp [reg+disp], imm32` sites
                  (D2R build numbers), i.e. the versions with dedicated tables.
  * version deltas - each non-base builder calls the base builder then adds a
                  delta; we report the delta literals found in those functions.

After a D2R/ update the live build is a *new* (uncoded) build, so lilith
falls back to the base table -- which is why the base table + codes are the
load-bearing output and the deltas are informational.

Usage:  python extract.py <offset.exe> [--json]
"""
import sys, json
import pefile
from capstone import Cs, CS_ARCH_X86, CS_MODE_64, CS_OP_MEM, CS_OP_IMM

FIELDS = ["GameData", "UnitTable", "UI", "Hover", "Expansion", "RosterOffset",
          "PanelManagerContainerOffset", "WidgetStatesOffset", "WaypointTableOffset", "FPS",
          "KeyBindingsOffset", "KeyBindingsSkillsOffset", "QuestInfo", "TZ", "Quests", "Ping",
          "LegacyGraphics", "CharData", "SelectedCharName", "LastGameName", "LastGamePassword"]
UNSET = {0, 14}
OFFSET_MIN, OFFSET_MAX = 0x1000000, 0x3000000


def load_text(exe):
    pe = pefile.PE(exe, fast_load=True)
    base = pe.OPTIONAL_HEADER.ImageBase
    for s in pe.sections:
        if s.Name.rstrip(b"\x00") == b".text":
            return base, base + s.VirtualAddress, s.get_data()
    raise SystemExit("no .text section")


def scan_stores(text, text_va, md):
    out, n, i = [], len(text), 0
    while i < n:
        c = text[i]
        if c == 0xC7 or (0x48 <= c <= 0x4F and i + 1 < n and text[i+1] == 0xC7):
            try:
                ins = next(md.disasm(text[i:i+11], text_va + i, count=1))
            except StopIteration:
                i += 1; continue
            if ins.mnemonic == "mov" and len(ins.operands) == 2:
                dst, src = ins.operands
                if dst.type == CS_OP_MEM and src.type == CS_OP_IMM:
                    m = dst.mem
                    if m.base and not m.index and 0 <= m.disp <= 0x200 and m.disp % 8 == 0:
                        out.append((ins.address, m.disp, src.imm & 0xFFFFFFFFFFFFFFFF))
        i += 1
    return out


def base_table(stores):
    stores.sort()
    clusters, cur = [], []
    for st in stores:
        if cur and st[0] - cur[-1][0] > 96:
            clusters.append(cur); cur = []
        cur.append(st)
    if cur:
        clusters.append(cur)
    for c in clusters:
        big = [(d, v) for _, d, v in c if OFFSET_MIN <= v <= OFFSET_MAX]
        if len(big) < 12:
            continue
        frame = min(d for d, _ in big) - 8   # UnitTable is field 1
        vals = {}
        for _, d, v in c:
            idx = (d - frame) // 8
            if 0 <= idx <= 20 and OFFSET_MIN <= v <= OFFSET_MAX:
                vals[idx] = v
        if all(i in vals for i in (1, 2, 3, 4, 5, 6)) and 18 in vals:
            return c[0][0], frame, vals
    raise SystemExit("base offset table not found")


def dispatcher_codes(text, text_va, md):
    """Clustered `cmp [reg+disp], imm` sites with build-number imms."""
    hits, n, i = [], len(text), 0
    while i < n:
        c = text[i]
        if c == 0x81 or (0x48 <= c <= 0x4F and i + 1 < n and text[i+1] == 0x81):
            try:
                ins = next(md.disasm(text[i:i+11], text_va + i, count=1))
            except StopIteration:
                i += 1; continue
            if ins.mnemonic == "cmp" and len(ins.operands) == 2:
                dst, src = ins.operands
                if dst.type == CS_OP_MEM and src.type == CS_OP_IMM:
                    code = src.imm & 0xFFFFFFFF
                    if 80000 <= code <= 130000:
                        hits.append((ins.address, dst.mem.disp, code))
        i += 1
    # keep the tightest cluster reading from one struct slot (the dispatcher)
    hits.sort()
    best = []
    for j, h in enumerate(hits):
        grp = [h]
        for k in range(j + 1, len(hits)):
            if hits[k][0] - grp[-1][0] <= 64 and hits[k][1] == h[1]:
                grp.append(hits[k])
            elif hits[k][0] - grp[-1][0] > 64:
                break
        if len(grp) > len(best):
            best = grp
    return sorted({code for _, _, code in best}), best


def call_targets(text, text_va, md):
    """All `call rel32` targets and their call-site addresses."""
    targets = {}   # target_va -> [call_site_va]
    n, i = len(text), 0
    while i < n - 4:
        if text[i] == 0xE8:
            rel = int.from_bytes(text[i+1:i+5], "little", signed=True)
            site = text_va + i
            tgt = site + 5 + rel
            targets.setdefault(tgt, []).append(site)
            i += 5
        else:
            i += 1
    return targets


def nonbase_deltas(text, text_va, base_entry, callers, md):
    """For each function that calls the base builder, report delta literals."""
    KNOWN = {0xF180, 0xF000, 0xF200, 0xE180, 0xDFF0, 0xE1F0, 0x2000}
    out = []
    for site in callers:
        # function body heuristically spans from the call site forward ~0x300
        off = site - text_va
        seg = text[off:off + 0x300]
        found = []
        for const in sorted(KNOWN):
            le = const.to_bytes(4, "little")
            if le in seg:
                found.append(const)
        # also any big absolute offset reassigned (e.g. TZ) in range
        out.append({"callSite": site, "deltaLiterals": [hex(x) for x in found]})
    return out


def main():
    if len(sys.argv) < 2:
        raise SystemExit(__doc__)
    exe = sys.argv[1]
    image_base, text_va, text = load_text(exe)
    md = Cs(CS_ARCH_X86, CS_MODE_64); md.detail = True

    stores = scan_stores(text, text_va, md)
    tbl_start, frame, vals = base_table(stores)
    codes, cmp_sites = dispatcher_codes(text, text_va, md)

    # base builder entry = the call target just below the base table start
    targets = call_targets(text, text_va, md)
    cand = [t for t in targets if tbl_start - 0x200 <= t <= tbl_start]
    base_entry = max(cand) if cand else None
    callers = targets.get(base_entry, []) if base_entry else []
    deltas = nonbase_deltas(text, text_va, base_entry, callers, md) if base_entry else []

    base_vals = {FIELDS[i]: vals.get(i, 0) for i in range(21)}
    print(f"image base      0x{image_base:x}")
    print(f"base table      @ 0x{tbl_start:x} (frame 0x{frame:x})  entry 0x{(base_entry or 0):x}")
    print(f"dispatcher codes {codes}")
    print(f"non-base builders {len(callers)}")
    print("\nbase table:")
    for i in range(21):
        tag = " (unset)" if i in UNSET and not vals.get(i) else ""
        print(f"   {FIELDS[i]:30} 0x{vals.get(i,0):X}{tag}")
    print("\nversion delta literals:")
    for d in deltas:
        print(f"   builder called from 0x{d['callSite']:x}: {d['deltaLiterals']}")

    out = {"imageBase": image_base, "baseTableVA": tbl_start, "baseEntryVA": base_entry,
           "codes": codes, "base": base_vals, "deltas": deltas}
    if "--json" in sys.argv:
        path = "tools/offsetsync/extracted.json"
        open(path, "w").write(json.dumps(out, indent=2))
        print(f"\nwrote {path}")


if __name__ == "__main__":
    main()
