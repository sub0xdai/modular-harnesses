# Skill Maintenance Guide

Skills live across three canonical source pools declared in `~/.pi/agent/skill-profiles.json`:
- `pi`: `~/.pi/agent/skills` (first-party skills tracked in `~/.pi`)
- `agents`: `~/.agents/skills` (third-party skills, kept out of `~/.pi`)
- `ponytail`: `~/.pi/agent/git/github.com/DietrichGebert/ponytail/skills` (package skills)

`sync-agy-skills.sh` reads `skill-profiles.json`, updates `~/.gemini/config/skills.json` (Antigravity `include_only` + top-level `exclude`) and `~/.pi/agent/settings.json` (`pi` top-level `skills` filters + `ponytail` package filter), and chains `sync-grok-skills.sh` to update `~/.grok/config.toml` `[skills]` whenever `~/.grok/config.toml` exists.

## Adding a First-Party Skill

1. Create `~/.pi/agent/skills/<name>/SKILL.md` with YAML frontmatter (`name` and `description`).
2. Add the skill to `~/.pi/agent/skills/AGENTS.md` and `~/.pi/agent/skill-profiles.json`:

```json
"<name>": { "source": "pi", "role": "orchestrator" }
```

3. Run the sync script:

```bash
"$HOME/.pi/agent/scripts/sync-agy-skills.sh"
```

4. Verify the skill file, generated `agy` config, updated `pi` settings, and `~/.grok/config.toml` `[skills]` (if Grok Build is installed):

```bash
"$HOME/.pi/agent/scripts/__check.sh" "$HOME/.pi/agent/skills/<name>/SKILL.md"
jq -e --arg s "<name>" '.entries[] | select(.path | endswith("/.pi/agent/skills")) | .include_only | index($s) != null' "$HOME/.gemini/config/skills.json"
jq .skills "$HOME/.pi/agent/settings.json"
```

5. Commit the new skill, `skills/AGENTS.md`, and `skill-profiles.json` inside `~/.pi`.

## Adding a Third-Party Skill (`~/.agents/skills/`)

1. Install the skill into `~/.agents/skills/<name>` (for example via `npx skills add <repo> -g`, or manually).
2. Add an entry using `"source": "agents"` to `~/.pi/agent/skill-profiles.json`:

```json
"<name>": { "source": "agents", "role": "orchestrator" }
```

   Choose `"orchestrator"`, `"worker"`, or `"both"` for `"role"`.
3. Re-run `sync-agy-skills.sh`:

```bash
"$HOME/.pi/agent/scripts/sync-agy-skills.sh"
```

   This updates `~/.gemini/config/skills.json`, `~/.pi/agent/settings.json`, and `~/.grok/config.toml` `[skills]` (when present) without creating any symlinks in `~/.pi/agent/skills/`.
4. Confirm `git -C "$HOME/.pi" status -s` only shows `agent/skill-profiles.json` and `agent/settings.json`.

## Reassigning a Skill's Role

1. Edit the `"role"` field (`"orchestrator"`, `"worker"`, or `"both"`) for that skill in `~/.pi/agent/skill-profiles.json`.
2. Re-run `"$HOME/.pi/agent/scripts/sync-agy-skills.sh"`.
3. Confirm the change in `~/.gemini/config/skills.json`, `~/.pi/agent/settings.json`, and `~/.grok/config.toml` `[skills]` (when present).

## Pruning or Removing a Skill

### First-Party Skill

1. Remove the directory `~/.pi/agent/skills/<name>`.
2. Remove `<name>` from `~/.pi/agent/skills/AGENTS.md` and `~/.pi/agent/skill-profiles.json`.
3. Re-run `"$HOME/.pi/agent/scripts/sync-agy-skills.sh"`.

### Third-Party Skill

1. Remove the source directory `~/.agents/skills/<name>` (and update `~/.agents/.skill-lock.json` if it was installed via `npx skills`).
2. Remove `"<name>"` from `~/.pi/agent/skill-profiles.json`.
3. Re-run `"$HOME/.pi/agent/scripts/sync-agy-skills.sh"`.

## Auditing Drift Between Disk and Manifest

Run this diff to confirm every skill directory across all three source pools is present in `skill-profiles.json`:

```bash
diff -u \
  <(for d in "$HOME/.pi/agent/skills" "$HOME/.agents/skills" "$HOME/.pi/agent/git/github.com/DietrichGebert/ponytail/skills"; do
      find "$d" -mindepth 1 -maxdepth 1 \( -type d -o -type l \) ! -name '.*' -printf '%f\n'
    done | sort) \
  <(jq -r '.skills | keys[]' "$HOME/.pi/agent/skill-profiles.json" | sort)
```

An empty diff means disk and manifest match 100%.

## Automated Walk-Test Drift Check (`walk-test`)

`sync-agy-skills.sh` automatically chains `sync-grok-skills.sh` (when `~/.grok/config.toml` exists) and invokes `~/.gemini/config/plugins/n0x-harness/bin/walk-test` after syncing `skills.json` and `settings.json`.
`walk-test` audits authored configuration and routing maps while explicitly ignoring known runtime state entries (`sessions/`, `pi-fff/`, `web-search-cache/`, `models-store.json`, `install/`, `npm/`, `git/`, `bin/`, `auth.json`, `pi-web-access/`):

- `~/1-projects/AGENTS.md` (missing listed projects, broken entry docs, and unlisted directories)
- Top-level `~/.pi/agent/` (flags unexpected files or directories outside the known authored and runtime allowlist, plus checks child DOX links in `~/.pi/agent/AGENTS.md`)
- `~/.pi/agent/skills/AGENTS.md` (missing or unindexed first-party skill directories)
- `~/.pi/agent/prompts/AGENTS.md` (missing or unindexed prompt templates)
- `~/.pi/agent/themes/AGENTS.md` (missing, invalid JSON, or unindexed local theme files)
- `~/.pi/agent/extensions/AGENTS.md` (missing or unindexed local extensions)
- `~/.pi/agent/primitives/AGENTS.md` (missing, invalid JSON, or unindexed primitives)
- Bidirectional `~/.pi/agent/skill-profiles.json` (every declared skill has a `SKILL.md` in its source root, and every skill directory with a `SKILL.md` across all declared sources is listed in `skill-profiles.json`)
- `~/.grok` adapter when `~/.grok` is present (verifies `~/.grok/rules/00-orchestrator.md`, valid JSON in `~/.grok/hooks/state-guard.json`, and `~/.grok/config.toml`)

Pass `--strict` to exit non-zero on any drift finding (for example in CI or pre-push checks):

```bash
"$HOME/.gemini/config/plugins/n0x-harness/bin/walk-test" --strict
```

## Updating Shared Guard Rules (`primitives/state-guard.json`)

`pi.dev` (`~/.pi/agent/extensions/state-guard.ts`), Antigravity (`n0x-harness/bin/state-guard`), and Grok Build (`n0x-harness/bin/state-guard --harness grok`) all load command classification regexes, runtime/gated suffixes, temp prefixes, and `maxShellGated` from `~/.pi/agent/primitives/state-guard.json` at runtime.

1. Edit `~/.pi/agent/primitives/state-guard.json` (keep patterns RE2-compatible so both Go and JavaScript compile them identically).
2. Mirror the update to `templates/state-guard.json` in `modular-harnesses`.
3. Verify all harnesses without recompiling:

```bash
jq empty "$HOME/.pi/agent/primitives/state-guard.json"
node "$HOME/.pi/agent/extensions/state-guard.check.mjs"
(cd "$HOME/.gemini/config/plugins/n0x-harness" && go test -count=1 -race ./...)
```
