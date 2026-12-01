# Known issues (upstream)

- **pkg/nip tests fail against expr v1.16.9** — the 2025 d2go's NIP rule
  tests were written for an older expr-lang version; 5 of the evaluate
  subtests (basic poison-dmg/ethereal, complex flags, Armor +3 Sorc skills,
  Armor +3 Glacial Spike, basic no-stats) return different tiers under
  expr v1.16.9. This is upstream drift — lilith v0.6.3 pins expr v1.16.9,
  and this codebase pins the same version. The pickit evaluation is validated
  in live testing (Phase 9); a tiering audit is the follow-up if real drops
  mis-tier.
- **lilith pather/astar test expectation** (lilith repo) was stale (546 vs 625
  on the shipped grid) — fixed in our fork.
