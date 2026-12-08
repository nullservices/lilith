#!/usr/bin/env python3
"""convert.py — compile a d2-manager-style itemfilter.yaml into lilith NIP rules.

d2-manager's filter is a per-category drill-down: within uniques / sets / etc.
you list specific items by name, each with optional stat thresholds
(item_fastercastrate: {min, max}, all_resist: {min}, ...). lilith already runs
NIP pickit rules with exactly that granularity, so this converter maps the
YAML onto NIP and keeps lilith's proven engine.

Mapping:
  uniques/sets   -> [name] == <item> && [quality] == unique|set  (+ stat mins)
  runes          -> [name] == <rune>rune for each rune in [min_tier, max_tier]
  gems           -> [type] == <quality>gem
  stat key       -> NIP alias (underscores stripped; a few special-cased),
                    emitted as `# [alias] >= min`
Categories that select by base type rather than a fixed item name
(rares / magic / bases) need a base-code table and are reported as skipped for
a follow-up rather than emitted wrong.

Usage:  python convert.py <itemfilter.yaml> [-o out.nip]
"""
import sys, re, os, argparse

try:
    import yaml
except ImportError:
    raise SystemExit("pyyaml required: pip install pyyaml")

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(HERE))
ALIASES_GO = os.path.join(ROOT, "third_party", "d2go", "pkg", "nip", "aliases.go")

# d2-manager stat keys whose underscore-stripped form is NOT the NIP alias.
STAT_SPECIAL = {
    "all_resist": "allres",
    "all_stats": "allattributes",   # validated below; dropped if unknown
    "armorclass": "defense",
    "maxhp": "maxhp",
    "fcr": "fcr", "fhr": "fhr", "fbr": "fbr", "ias": "ias", "frw": "frw",
}

# runes El..Zod are tiers 1..33
RUNES = ["el", "eld", "tir", "nef", "eth", "ith", "tal", "ral", "ort", "thul",
         "amn", "sol", "shael", "dol", "hel", "io", "lum", "ko", "fal", "lem",
         "pul", "um", "mal", "ist", "gul", "vex", "ohm", "lo", "sur", "ber",
         "jah", "cham", "zod"]

QUALITY = {"uniques": "unique", "sets": "set", "rares": "rare", "magic": "magic"}
BY_NAME = {"uniques", "sets"}           # safely selectable by item name
BY_TYPE = {"rares", "magic", "bases"}   # need a base-code->type table (skipped)


def load_nip_aliases():
    try:
        txt = open(ALIASES_GO, encoding="utf-8").read()
    except OSError:
        return None
    return set(re.findall(r'"([a-z0-9_]+)":', txt))


def nip_name(s):
    return re.sub(r"[^a-z0-9]", "", s.lower())


def map_stat(key, aliases):
    alias = STAT_SPECIAL.get(key, key.replace("_", ""))
    if aliases is not None and alias not in aliases:
        return None
    return alias


def stat_clause(entry, aliases, warnings):
    parts = []
    for key, val in entry.items():
        if key in ("name", "codes", "quality", "min_tier", "max_tier", "silent", "notify"):
            continue
        if not isinstance(val, dict) or "min" not in val:
            continue
        alias = map_stat(key, aliases)
        if alias is None:
            warnings.add(key)
            continue
        parts.append(f"[{alias}] >= {val['min']}")
    return parts


def convert(doc, aliases):
    lines, warnings, skipped = [], set(), {}
    for cat, entries in (doc or {}).items():
        if not isinstance(entries, list):
            continue
        if cat == "runes":
            lines.append("// runes")
            for e in entries:
                lo = int(e.get("min_tier", 1)); hi = int(e.get("max_tier", 33))
                for t in range(lo, hi + 1):
                    if 1 <= t <= 33:
                        lines.append(f"[name] == {RUNES[t-1]}rune")
            continue
        if cat == "gems":
            lines.append("// gems")
            for e in entries:
                for q in e.get("quality", []):
                    lines.append(f"[type] == {nip_name(q)}gem")
            continue
        if cat in BY_TYPE:
            skipped[cat] = len(entries)
            continue
        if cat not in QUALITY:
            continue
        q = QUALITY[cat]
        lines.append(f"// {cat}")
        for e in entries:
            name = e.get("name")
            if not name:
                continue
            sel = f"[name] == {nip_name(name)} && [quality] == {q}"
            clauses = stat_clause(e, aliases, warnings)
            rule = sel + ("  # " + " && ".join(clauses) if clauses else "")
            lines.append(f"{rule}   // {name}")
    return lines, warnings, skipped


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("yaml")
    ap.add_argument("-o", "--out")
    args = ap.parse_args()

    doc = yaml.safe_load(open(args.yaml, encoding="utf-8"))
    aliases = load_nip_aliases()
    if aliases is None:
        print("warning: could not read NIP aliases.go; stat names not validated")
    lines, warnings, skipped = convert(doc, aliases)

    header = ("// Generated from a d2-manager itemfilter by tools/itemfilter/convert.py.\n"
              "// Drop it into a character's pickit folder (e.g. config/<char>/pickit/).\n")
    out = header + "\n".join(lines) + "\n"
    if args.out:
        open(args.out, "w", encoding="utf-8", newline="\n").write(out)
        print(f"wrote {args.out}  ({sum(1 for l in lines if not l.startswith('//'))} rules)")
    else:
        print(out)

    if warnings:
        print(f"\n[!] {len(warnings)} stat key(s) had no NIP alias (dropped): "
              f"{sorted(warnings)}", file=sys.stderr)
    if skipped:
        print(f"[i] skipped base-type categories (need a base-code table): {skipped}",
              file=sys.stderr)


if __name__ == "__main__":
    main()
