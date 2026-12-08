#!/usr/bin/env python3
"""convert.py — compile a d2-manager-style itemfilter.yaml into lilith NIP rules.

d2-manager's filter is a per-category drill-down: within uniques / sets / rares
/ etc. you list items with optional stat thresholds and compound conditions
(at_least N of a set, any_of, all_of). lilith runs NIP pickit rules compiled by
expr-lang, which supports arithmetic and ternaries -- so all of that maps:

  leaf  {item_fastercastrate: {min: 10}}         -> [itemfastercastrate] >= 10
  sum   {coldresist+fireresist: {min: 60}}       -> ([coldresist]+[fireresist]) >= 60
  any_of [A, B]                                  -> (A || B)
  all_of [A, B]                                  -> (A && B)
  at_least {count: N, of: [A, B, C]}             -> ((A?1:0)+(B?1:0)+(C?1:0)) >= N

  uniques/sets   -> [name] == <item>  && [quality] == unique|set
  rares/magic    -> [name] == <base>  && [quality] == rare|magic   (codes -> base)
  bases          -> [name] == <base>  && [quality] == normal
  runes          -> [name] == <rune>rune across min_tier..max_tier
  gems           -> [type] == <quality>gem

Stat keys map to NIP aliases by stripping underscores (a few special-cased) and
are validated against the real nip/aliases.go. item_addskill_tab (per-class
skill-tab index) has no clean alias yet, so entries using it are emitted as
// TODO rather than converted wrong -- nothing is dropped silently.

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

META_KEYS = {"name", "codes", "quality", "min_tier", "max_tier", "silent", "notify",
             "ethereal"}
STAT_SPECIAL = {"all_resist": "allres"}

# D2 skill-tab index -> NIP alias (0-20 standard; 21-23 = Reimagined warlock
# trees). Validated against aliases.go at run time; an unknown tab -> TODO.
TAB_ALIAS = {
    0: "itemaddbowandcrossbowskilltab", 1: "itemaddpassiveandmagicskilltab",
    2: "itemaddjavelinandspearskilltab", 3: "itemaddfireskilltab",
    4: "itemaddlightningskilltab", 5: "itemaddcoldskilltab",
    6: "itemaddcursesskilltab", 7: "itemaddpoisonandboneskilltab",
    8: "itemaddnecromancersummoningskilltab", 9: "itemaddpaladincombatskilltab",
    10: "itemaddoffensiveaurasskilltab", 11: "itemadddefensiveaurasskilltab",
    12: "itemaddbarbariancombatskilltab", 13: "itemaddmasteriesskilltab",
    14: "itemaddwarcriesskilltab", 15: "itemaddsummoningskilltab",
    16: "itemaddshapeshiftingskilltab", 17: "itemaddelementalskilltab",
    18: "itemaddtrapsskilltab", 19: "itemaddshadowdisciplinesskilltab",
    20: "itemaddmartialartsskilltab", 21: "itemaddeldritchskilltab",
    22: "itemaddchaosskilltab", 23: "itemadddemonskilltab",
}

# class index -> per-class "+N class skills" alias
CLASS_SKILL = {0: "itemaddamazonskills", 1: "itemaddsorceressskills",
               2: "itemaddnecromancerskills", 3: "itemaddpaladinskills",
               4: "itemaddbarbarianskills", 5: "itemadddruidskills",
               6: "itemaddassassinskills", 7: "itemaddwarlockskills"}

RUNES = ["el", "eld", "tir", "nef", "eth", "ith", "tal", "ral", "ort", "thul",
         "amn", "sol", "shael", "dol", "hel", "io", "lum", "ko", "fal", "lem",
         "pul", "um", "mal", "ist", "gul", "vex", "ohm", "lo", "sur", "ber",
         "jah", "cham", "zod"]

QUALITY = {"uniques": "unique", "sets": "set"}
TYPE_QUALITY = {"rares": "rare", "magic": "magic", "bases": "normal"}


def nip_name(s):
    return re.sub(r"[^a-z0-9]", "", s.lower())


def load_nip_aliases():
    try:
        return set(re.findall(r'"([a-z0-9_]+)":', open(ALIASES_GO, encoding="utf-8").read()))
    except OSError:
        return None


def load_item_codes():
    codes = {}
    try:
        txt = open(ITEMS_GO, encoding="utf-8").read()
    except OSError:
        return codes
    for m in re.finditer(r'\{Name:\s*"([^"]+)",(.*)$', txt, re.M):
        norm = nip_name(m.group(1))
        for c in re.findall(r'(?:Code|NormalCode|UberCode|UltraCode):\s*"([a-z0-9]{2,4})"', m.group(2)):
            codes.setdefault(c, norm)
    return codes


def map_stat(key, aliases):
    alias = STAT_SPECIAL.get(key, key.replace("_", ""))
    if aliases is not None and alias not in aliases:
        return None
    return alias


class Unmapped(Exception):
    pass


def leaf(key, minval, aliases, warnings):
    if "+" in key:
        comps = [map_stat(k, aliases) for k in key.split("+")]
        if any(c is None for c in comps):
            warnings.add(key); raise Unmapped(key)
        return "(" + " + ".join(f"[{c}]" for c in comps) + f") >= {minval}"
    a = map_stat(key, aliases)
    if a is None:
        warnings.add(key); raise Unmapped(key)
    return f"[{a}] >= {minval}"


def node_expr(node, aliases, warnings):
    """A filter node -> an expr-lang boolean string. Raises Unmapped if it
    contains something with no NIP/expr equivalent (e.g. item_addskill_tab)."""
    terms = []
    for key, val in node.items():
        if key in META_KEYS or key == "item_numsockets":
            continue
        if key == "any_of":
            terms.append("(" + " || ".join(node_expr(s, aliases, warnings) for s in val) + ")")
        elif key == "all_of":
            terms.append("(" + " && ".join(node_expr(s, aliases, warnings) for s in val) + ")")
        elif key == "at_least":
            n = int(val["count"])
            subs = [node_expr(s, aliases, warnings) for s in val["of"]]
            summ = " + ".join(f"({s} ? 1 : 0)" for s in subs)
            terms.append(f"(({summ}) >= {n})")
        elif key == "item_addclassskills" and isinstance(val, dict) and "class" in val:
            alias = CLASS_SKILL.get(int(val["class"]))
            if alias is None or (aliases is not None and alias not in aliases):
                warnings.add(f"classskill:{val.get('class')}"); raise Unmapped(key)
            lvl = val.get("level", 1)
            if isinstance(lvl, dict):
                lvl = lvl.get("min", 1)
            terms.append(f"[{alias}] >= {int(lvl)}")
        elif key == "item_addskill_tab":
            entries = val if isinstance(val, list) else [val]
            subs = []
            for it in entries:
                alias = TAB_ALIAS.get(int(it.get("tab", -1)))
                if alias is None or (aliases is not None and alias not in aliases):
                    warnings.add(f"skilltab:{it.get('tab')}"); raise Unmapped(key)
                lvl = it.get("level", 1)
                if isinstance(lvl, dict):
                    lvl = lvl.get("min", 1)
                subs.append(f"[{alias}] >= {int(lvl)}")
            terms.append("(" + " || ".join(subs) + ")" if len(subs) > 1 else subs[0])
        elif isinstance(val, dict) and "min" in val:
            terms.append(leaf(key, val["min"], aliases, warnings))
        else:
            raise Unmapped(key)
    return " && ".join(terms) if terms else ""


def socket_clause(entry):
    ns = entry.get("item_numsockets")
    if ns is None:
        return None
    if isinstance(ns, list):
        return "(" + " || ".join(f"[sockets] == {int(n)}" for n in ns) + ")"
    if isinstance(ns, dict):
        bits = []
        if "min" in ns:
            bits.append(f"[sockets] >= {int(ns['min'])}")
        if "max" in ns:
            bits.append(f"[sockets] <= {int(ns['max'])}")
        return "(" + " && ".join(bits) + ")" if bits else None
    return f"[sockets] == {int(ns)}"


def rule_for(selector, entry, aliases, warnings):
    """Return a NIP rule line, or a '// TODO' line if unconvertible."""
    try:
        expr = node_expr(entry, aliases, warnings)
    except Unmapped as u:
        return f"// TODO [{u} has no NIP equivalent]: {entry.get('name', '')}"
    except (TypeError, AttributeError, KeyError, ValueError) as ex:
        # Any shape we didn't anticipate becomes a TODO rather than a crash.
        return f"// TODO [unhandled shape: {ex}]: {entry.get('name', '')}"
    sock = socket_clause(entry)
    parts = [p for p in (expr, sock) if p]
    rule = selector + ("  # " + " && ".join(parts) if parts else "")
    return f"{rule}   // {entry.get('name', '')}"


def convert(doc, aliases, item_codes):
    lines, warnings, todo = [], set(), {}
    for cat, entries in (doc or {}).items():
        if not isinstance(entries, list):
            continue
        if cat == "runes":
            lines.append("// runes")
            for e in entries:
                lo, hi = int(e.get("min_tier", 1)), int(e.get("max_tier", 33))
                for t in range(max(lo, 1), min(hi, 33) + 1):
                    lines.append(f"[name] == {RUNES[t-1]}rune")
            continue
        if cat == "gems":
            lines.append("// gems")
            for e in entries:
                for q in e.get("quality", []):
                    lines.append(f"[type] == {nip_name(q)}gem")
            continue
        if cat in QUALITY:
            q = QUALITY[cat]
            lines.append(f"// {cat}")
            for e in entries:
                if not e.get("name"):
                    continue
                r = rule_for(f"[name] == {nip_name(e['name'])} && [quality] == {q}", e, aliases, warnings)
                if r.startswith("// TODO"):
                    todo[cat] = todo.get(cat, 0) + 1
                lines.append(r)
            continue
        if cat in TYPE_QUALITY:
            q = TYPE_QUALITY[cat]
            lines.append(f"// {cat} (match by base type)")
            for e in entries:
                codes = e.get("codes", [])
                bad = False
                for c in codes:
                    bn = item_codes.get(c)
                    if not bn:
                        warnings.add(f"basecode:{c}"); bad = True; continue
                    r = rule_for(f"[name] == {bn} && [quality] == {q}", e, aliases, warnings)
                    if r.startswith("// TODO"):
                        todo[cat] = todo.get(cat, 0) + 1
                    lines.append(r)
                _ = bad
            continue
    return lines, warnings, todo


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("yaml")
    ap.add_argument("-o", "--out")
    args = ap.parse_args()

    doc = yaml.safe_load(open(args.yaml, encoding="utf-8"))
    aliases = load_nip_aliases()
    if aliases is None:
        print("warning: could not read nip/aliases.go; stat names not validated")
    lines, warnings, todo = convert(doc, aliases, load_item_codes())

    header = ("// Generated from a d2-manager itemfilter by tools/itemfilter/convert.py.\n"
              "// Drop into a character's pickit folder (e.g. config/<char>/pickit/).\n")
    out = header + "\n".join(lines) + "\n"
    if args.out:
        open(args.out, "w", encoding="utf-8", newline="\n").write(out)
        print(f"wrote {args.out}  ({sum(1 for l in lines if l and not l.startswith('//'))} rules)")
    else:
        print(out)

    if warnings:
        print(f"\n[!] {len(warnings)} stat key(s) with no NIP alias (dropped): {sorted(warnings)}",
              file=sys.stderr)
    if todo:
        print(f"[i] {sum(todo.values())} entr(ies) left as // TODO "
              f"(item_addskill_tab unmapped): {todo}", file=sys.stderr)


if __name__ == "__main__":
    main()
