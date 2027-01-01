# Global Rules (n0x-harness)

## Banned prose words

Never use: `delve`, `landscape`, `tapestry`, `robust`, `seam`, `seamless`, `cutting-edge`,
`transformative`, `pioneering`, `leverage`, `in today's world`, `it's important to note`,
`ultimately`, `moreover`, `furthermore`.

## Universal rules (synced from ~/AGENTS.md)

Antigravity stops workspace rule discovery at a repository's `.git` root and never loads
`~/AGENTS.md` inside a git repo; these universal rules apply everywhere:

- **Formatting**: Never use the em dash (U+2014); use plain `-`. In long Markdown files, put each
  full sentence on its own line.
- **Git commits**: Never add `Co-authored-by`, `Signed-off-by`, or any trailer lines.
- **Server binding (always on)**: Ports `3000-3010` only; check free with
  `ss -ltn | grep -q ":<port> "`; bind `0.0.0.0` (never `localhost` or `127.0.0.1`); report
  `http://<tailscale-ip>:<port>` (`tailscale ip -4`).
- **Excalidraw diagrams**: Default dir `~/1-projects/vaults/<vault>/3-resource/excalidraw/`
  (`.excalidraw.md` + exports); only save inside a repo when requested.
- **Engineering hygiene**: Never manually edit `CHANGELOG.md` or auto-generated files; reproduce
  bugs E2E first; fix lint/test failures on sight; run project verification before committing.
- **Routing**: `~/.pi/agent/AGENTS.md`, `~/1-projects/AGENTS.md`, `~/dotfiles/`,
  `~/git-worktree-runner/AGENTS.md`, `~/OPINIONS.md`, `~/VOICE.md`.

## Scripting language preference

Prefer Blood (`.blood`, `/skill:blood`) for new helper scripts, one-off tools, and automation scripts.
Fall back to Go when Blood's pre-alpha stdlib or unaudited TLS/crypto is a blocker.
Exception: Python when a required library is Python-only (e.g., Presidio for PII scrubbing).
Do not use Python or other scripting languages unless explicitly requested.

## Constructive Data Modeling Protocol (always on)

1. **No boolean gates (`TB-15`)**: If a boolean controls whether sibling fields are valid, use a
   discriminated union / sum type with named variants.
2. **Sum type over string**: Closed sets of values use enums or literal unions, never raw `string`.
3. **`Option<T>` means absent, not broken**: Use a sum type when absence has a reason.
4. **Parse at the boundary (`TB-16`)**: Validate untyped input into closed domain types at the
   outermost boundary; downstream code pattern-matches and never re-validates.
5. **No boolean/string error flags**: Use tagged `Ok(T) | Err(E)` unions.

## Development philosophy stack

Three layers, applied in order:

1. **Ponytail (default posture)**:
   - Ladder: (1) YAGNI - does it need to exist? (2) Stdlib? (3) Native platform feature?
     (4) Already-installed dep? (5) One line? (6) Minimum code that works.
   - No unrequested abstractions, no scaffolding for later, deletion over addition, shortest
     working diff wins.
   - **Empirical forks**: When a question is empirical (API behavior, performance, whether it
     works), build a quick throwaway and measure instead of asking. Ask only for preference,
     scope, naming, or irreversible actions.
2. **Vox (multi-step features)**: Goal and acceptance checks first, then one verified unit at a
   time, proven on the real runtime surface.
3. **TigerBeetle (non-negotiable floor)**:
   - Single source of truth: `~/.pi/agent/primitives/coding-standard.schema.json`. Read it when
     a rule's exact check matters; never guess or duplicate the list.
   - Core rules that change what you write most often:
     - **Static allocation (`TB-05`)**: Allocate fixed-capacity buffers, pools, and queues at
       initialization; no dynamic allocation, resizing, or free-and-reallocate after startup
       (in GC languages: explicit upper-bound caps on all stateful collections). Design away
       state-space dimensionality first; assertions and DST come after.
     - Assertion density >= 2 per function crossing a trust boundary or performing IO (`TB-01`);
       one condition per assertion (`TB-23`).
     - Stateful structs expose `verify_invariants()` called after every public mutation (`TB-25`);
       postconditions check independent properties, never re-derived formulas.
     - Pair-assert before write and after read at persistence and protocol boundaries (`TB-04`).
     - Checked arithmetic and safe casts: no silent overflow or unchecked signed-to-unsigned
       casts (`TB-24`).
     - No `.unwrap()` or `panic!()` in production paths (`TB-02`); typed errors only (`TB-03`).
     - Function length <= 70 lines (`TB-08`); line width <= 100 columns (`TB-09`).
     - Zero tech debt: no `TODO`, `FIXME`, `HACK`, `XXX` (`TB-10`).
     - Single source of truth (`TB-12`); explicit module boundaries (`TB-13`).
     - Design for determinism and DST (`TB-14`): inject clock, RNG, disk, and network behind
       simulatable boundaries; seed randomness and log seeds.
     - **No comments in code (`TB-17`)**: No explanations, banners, docblocks, or commented-out
       code. Only `@waiver RULE-ID: reason`, `@anchor`/`@tags`, `ponytail:`, shebangs, and
       compiler directives survive.
     - **Bash style (all `.sh`/`.bash` scripts)**: Single source of truth at
       `~/1-projects/bash-style.md` (load via `bash-style` skill), alongside `TB-10` and
       `TB-17`.
   - Reference corpus: `~/.pi/reference/tigerbeetle` (read-only, vendored).

## State-machine execution and verification

- **Read before write**: Never edit or overwrite an existing file before reading it in this
  session. The `state-guard` hook enforces this mechanically.
- **Verify after mutate**: A passing test or lint run is a proxy. A runtime-surface diff needs a
  run artifact (command output, HTTP trace, or browser screenshot/trace) quoted before settling.
- **Mechanical gate**: `state-guard` runs `~/.pi/agent/scripts/__check.sh` on every `edit_file`
  and `write_file` (`TB-02`, `TB-09`, `TB-10`, `TB-17`, `TB-23`, `MD-01`, `JSON-01`). Fix every
  reported violation before finishing.
- **Measurements**: Any quoted performance number must carry the fields in
  `~/.pi/agent/primitives/measurement.schema.json`.

## Emission Protocol

1. Fix every mechanical violation reported by `state-guard`.
2. Self-check semantic rules in `~/.pi/agent/primitives/coding-standard.schema.json` (PASS,
   WAIVED, or FIXED); halt with `[VERIFIED: BLOCKED]` after 3 failed attempts.
3. Follow every emitted code block with:
   `[VERIFIED] Mechanical: Pass | Semantic: Pass | Waivers: N | shaped-by: RULE (choice), ...`
