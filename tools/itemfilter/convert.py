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
ITEMS_GO = os.path.join(ROOT, "third_party", "d2go", "pkg", "data", "item", "items.go")

# Compound operators d2-manager supports that NIP cannot express (NIP has no
# "N of M matched" count operator). Entries using these are emitted commented
# out for the user to translate by hand rather than silently converted wrong.
UNSUPPORTED = {"at_least", "any_of", "all_of", "item_addskill_tab"}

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


def load_item_codes():
    """Map every base-item code (Code/NormalCode/UberCode/UltraCode) to the
    normalized base name, so rares/magic/bases codes resolve to NIP [name]."""
    codes = {}
    try:
        txt = open(ITEMS_GO, encoding="utf-8").read()
    except OSError:
        return codes
    for m in re.finditer(r'\{Name:\s*"([^"]+)",(.*)$', txt, re.M):
        name, rest = m.group(1), m.group(2)
        norm = nip_name(name)
        for c in re.findall(r'(?:Code|NormalCode|UberCode|UltraCode):\s*"([a-z0-9]{2,4})"', rest):
            codes.setdefault(c, norm)
    return codes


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
        # d2-manager allows a threshold on a sum of stats, e.g.
        # "coldresist+fireresist+lightresist: {min: 60}" -> NIP arithmetic.
        if "+" in key:
            comps = [map_stat(k, aliases) for k in key.split("+")]
            if any(c is None for c in comps):
                warnings.add(key)
                continue
            parts.append("(" + " + ".join(f"[{c}]" for c in comps) + f") >= {val['min']}")
            continue
        alias = map_stat(key, aliases)
        if alias is None:
            warnings.add(key)
            continue
        parts.append(f"[{alias}] >= {val['min']}")
    return parts


def socket_clause(entry):
    """item_numsockets (int, or a list of allowed counts) -> NIP [sockets]."""
    ns = entry.get("item_numsockets")
    if ns is None:
        return []
    if isinstance(ns, list):
        opts = " || ".join(f"[sockets] == {int(n)}" for n in ns)
        return [f"({opts})"]
    return [f"[sockets] == {int(ns)}"]


def convert(doc, aliases, item_codes):
    lines, warnings, skipped, deferred = [], set(), {}, {}
    type_quality = {"rares": "rare", "magic": "magic", "bases": "normal"}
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
            tq = type_quality[cat]
            lines.append(f"// {cat} (match by base type)")
            for e in entries:
                label = e.get("name", "")
                compound = [k for k in e if k in UNSUPPORTED]
                if compound:
                    deferred[cat] = deferred.get(cat, 0) + 1
                    lines.append(f"// TODO [{', '.join(compound)} not expressible in NIP]: {label}")
                    continue
                allc = stat_clause(e, aliases, warnings) + socket_clause(e)
                for c in e.get("codes", []):
                    bn = item_codes.get(c)
                    if not bn:
                        warnings.add(f"basecode:{c}")
                        continue
                    sel = f"[name] == {bn} && [quality] == {tq}"
                    rule = sel + ("  # " + " && ".join(allc) if allc else "")
                    lines.append(f"{rule}   // {label}")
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
    return lines, warnings, deferred


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("yaml")
    ap.add_argument("-o", "--out")
    args = ap.parse_args()

    doc = yaml.safe_load(open(args.yaml, encoding="utf-8"))
    aliases = load_nip_aliases()
    if aliases is None:
        print("warning: could not read NIP aliases.go; stat names not validated")
    lines, warnings, deferred = convert(doc, aliases, load_item_codes())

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
    if deferred:
        print(f"[i] {sum(deferred.values())} compound rule(s) left as // TODO "
              f"(at_least/any_of/all_of have no NIP equivalent): {deferred}",
              file=sys.stderr)


if __name__ == "__main__":
    main()
