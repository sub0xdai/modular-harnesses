# Onboarding a New Agent Harness

Use this contract whenever you add another agent CLI (for example Codex, Claude Code, OpenCode, or Cursor) to the unified architecture.
The goal is to keep `~/.pi` as the single source of truth while giving each harness a thin, deterministic adapter.

## Architecture Contract

Every harness MUST satisfy four requirements:

1. **Adapter Config and `.git`-Root Rule Discovery**
   - Point the harness's global rules file at `~/.pi/agent/primitives/coding-standard.schema.json` instead of duplicating full rule lists.
   - Check how the CLI discovers parent rule files when invoked inside a git repository.
   - If the harness stops walking upward at a repository's `.git` root (as Antigravity `agy` does), it will never load `~/AGENTS.md` inside repos; sync the universal rules from `~/AGENTS.md` into the harness's always-loaded global plugin or rules file (for example `plugins/n0x-harness/rules/AGENTS.md`) and keep them in lockstep.
   - Keep the always-on prompt compact and push conditional walkthroughs into on-demand skills or `primitives/`.
   - Keep the adapter self-contained in the harness's own config directory (for example `~/.gemini/config/plugins/n0x-harness/`).

2. **Mechanical Gate Hook (`__check.sh` + `primitives/state-guard.json`)**
   - Load command classification regexes, runtime/gated suffixes, and caps from `~/.pi/agent/primitives/state-guard.json` instead of hardcoding duplicate regexes.
   - Wire the harness's file-mutation lifecycle hook (`PostToolUse`, post-edit hook, or plugin event) to execute `~/.pi/agent/scripts/__check.sh <file>`.
   - Enforce read-before-write on existing files via a pre-edit hook and catch indirect shell writes via pre/post git fingerprints where the harness supports it.
   - Serialize session-state reads and writes with file locking (such as `flock`) and atomic temp-file rename whenever the harness can dispatch parallel tool calls concurrently.
   - Adapt to the platform's exact hook output schema: for example, in `agy`, `PostToolUse` surfaces `__check.sh` violations immediately via `overwriteResult`, `call_mcp_tool` must be inspected for browser proof (such as `kitesurf`), and `Stop` returns `{}` on second-turn `ContinuationActive` to avoid schema loops.
   - Block or demand continuation on stop/settle when any edited file still has gate violations or lacks runtime proof for runtime-surface changes.
   - Never fork `__check.sh`; all harnesses must shell out to the exact same script.

3. **Role Tag in `skill-profiles.json`**
   - Decide which existing role(s) the new harness consumes (`orchestrator`, `worker`, or `both`).
   - Only introduce a new role name in `~/.pi/agent/skill-profiles.json` if the harness has a genuinely distinct responsibility that neither `orchestrator` nor `worker` captures.
   - Keep `sources` in `skill-profiles.json` pointing directly to canonical skill roots (`~/.pi/agent/skills`, `~/.agents/skills`, and package skill dirs).

4. **Deterministic Sync Script**
   - Add an idempotent sync script at `~/.pi/agent/scripts/sync-<harness>-skills.sh` (or extend `sync-agy-skills.sh` when updating an existing paired harness) and mirror a `$HOME`-portable copy in `modular-harnesses/scripts/`.
   - Read `~/.pi/agent/skill-profiles.json`, filter by the harness's role(s), resolve all paths to absolute paths (no `~/` or unexpanded `$HOME`), write atomically via a temp file in the destination directory, and validate the output before replacing the target config.
   - Call the new sync step from `scripts/bootstrap.sh`.

## Onboarding Checklist

- [ ] Identify the harness's global config directory, rules discovery boundary (`.git`-root behavior), skill discovery format, and lifecycle hook schema.
- [ ] Create the thin adapter config pointing to `~/.pi/agent/primitives/coding-standard.schema.json` (mirroring universal rules if the CLI stops at `.git`).
- [ ] Wire pre-edit (read-before-write), post-edit (`__check.sh` with immediate feedback), browser/runtime proof matching, and stop/settle hooks with `flock`-protected atomic state persistence.
- [ ] Add or extend the sync script reading `~/.pi/agent/skill-profiles.json`.
- [ ] Add the new install/build/sync step to `scripts/bootstrap.sh`.
- [ ] Add a template of the harness's generated skills config under `templates/`.
- [ ] Verify the mechanical gate blocks a deliberate violation (`TB-10` or `TB-17`) in a live session on the new harness.
- [ ] Update the System Topology and Execution Flow diagrams in `README.md`.
