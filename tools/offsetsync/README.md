# offsetsync — re-sync lilith's game offsets

When D2R gets a patch, the in-memory offsets lilith uses (unit table, UI flags,
waypoints, …) move. This tool reads per-build offset tables straight out of a
reference binary and writes them into lilith's
`third_party/d2go/pkg/memory/offset_tables.go`.

## Use it

```
python tools/offsetsync/run.py "<path to exe>"
```

- No argument → uses the `$OFFSET_EXE` env var, else the default path baked into `run.py`.
- `--check` → dry run: report what would change, write nothing.

Then rebuild lilith with your normal build script. That's the whole loop: drop
in the updated binary, run this, rebuild.

## What it syncs (and what it doesn't)

**Fully, with certainty:**

- **The base table** — the 19 literal offsets stored as a `mov`-immediate run.
  This is the table lilith uses for the **current/live build**: after any D2R
  patch the live build is a *new, uncoded* build, so lilith falls back to the
  base table. This is the load-bearing output.
- **`knownVersions`** — the build codes the dispatcher has dedicated tables for
  (its `cmp [reg+off], <buildnumber>` sites).

**Reported for review, not auto-rewritten:**

- **Per-version deltas** (`offsetsForVersion`). The non-base tables are "base +
  a delta applied to N fields". The tool extracts and checks the delta
  *constants* and warns on a `DELTA MISMATCH`, but it does not rewrite which
  fields shift (the 17-vs-15 structure), since that is rare to change and risky
  to infer. A mismatch means: open `offset_tables.go` and adjust
  `offsetsForVersion` by hand. These only matter for players on an *old* coded
  build; the live build uses the base table.

## How it works

The reference binary is a (stripped) Go binary, but the offset tables are
unmistakable:

1. **extract.py** scans `.text` for the builder that writes the 21-field
   `Offset` struct as literal `mov [frame+disp], imm32` stores. `GameData`
   (field 0) and `Quests` (field 14) are never written, so the lowest-disp
   store is `UnitTable` (field 1) — that pins the struct's base within the
   stack frame and gives an exact field→value mapping. It also finds the
   dispatcher's clustered `cmp …, <buildnumber>` sites (the build codes) and the
   delta literals in the functions that `call` the base builder. Output:
   `extracted.json`.
2. **sync.py** rewrites the `base94995` literal and `knownVersions` in
   `offset_tables.go`, and sanity-checks the deltas.
3. **run.py** chains both and runs `go test ./pkg/memory/` to confirm the
   generated Go compiles and passes.

Nothing is hardcoded to the current build's addresses — it keys off the struct
*shape* and the version *build numbers*, so it survives updates. The previous
`offset_tables.go` is always in git; `git checkout` reverts a bad sync.

## Files

- `run.py` — the entry point (extract → sync → validate).
- `extract.py` — static extraction from the reference binary → `extracted.json`.
- `sync.py` — apply `extracted.json` to `offset_tables.go` (`--check` to dry-run).
- `dump.py` — small disassembly helper (`dump.py <exe> <lo_va> <hi_va>`) for
  eyeballing a region when something looks off.

## Guardrail

Read-only against the reference binary; it only ever *reads* that binary and
writes lilith's own source. It does not redistribute any third-party code —
only the numeric game offsets, which are facts about D2R.
