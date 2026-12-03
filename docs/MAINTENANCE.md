# Skill Maintenance Guide

All skills live in one unified storage pool under `~/.pi/agent/skills/` (plus package skill directories like `ponytail/skills`) and are partitioned by role in `~/.pi/agent/skill-profiles.json`.

## Adding a First-Party Skill

1. Create `~/.pi/agent/skills/<name>/SKILL.md` with YAML frontmatter (`name` and `description`).
2. Add the skill to `~/.pi/agent/skill-profiles.json`:

```json
"<name>": { "source": "pi", "role": "orchestrator" }
```

3. Run the sync script:

```bash
"$HOME/.pi/agent/scripts/sync-agy-skills.sh"
```

4. Verify both the skill file and generated config:

```bash
"$HOME/.pi/agent/scripts/__check.sh" "$HOME/.pi/agent/skills/<name>/SKILL.md"
jq -e --arg s "<name>" '.entries[0].include_only | index($s) != null' "$HOME/.gemini/config/skills.json"
```

5. Commit the new skill and `skill-profiles.json` inside `~/.pi`.

## Adding a Third-Party Skill (`~/.agents/skills/`)

1. Install the skill into `~/.agents/skills/<name>` (for example via `npx skills add <repo> -g`).
2. Run `bootstrap.sh` to create the symlink into `~/.pi/agent/skills/<name>` and ignore it in `~/.pi/.gitignore`:

```bash
"$HOME/modular-harnesses/scripts/bootstrap.sh"
```

3. Add `"<name>": { "source": "pi", "role": "orchestrator" | "worker" | "both" }` to `~/.pi/agent/skill-profiles.json`.
4. Re-run `sync-agy-skills.sh`:

```bash
"$HOME/.pi/agent/scripts/sync-agy-skills.sh"
```

5. Confirm `git -C "$HOME/.pi" status -s` shows no untracked third-party files.

## Reassigning a Skill's Role

1. Edit the `"role"` field (`"orchestrator"`, `"worker"`, or `"both"`) for that skill in `~/.pi/agent/skill-profiles.json`.
2. Re-run `"$HOME/.pi/agent/scripts/sync-agy-skills.sh"`.
3. Confirm the change in `~/.gemini/config/skills.json` with `jq .`.

## Pruning or Removing a Skill

### First-Party Skill

1. Remove the directory `~/.pi/agent/skills/<name>`.
2. Remove `"<name>"` from `~/.pi/agent/skill-profiles.json`.
3. Re-run `"$HOME/.pi/agent/scripts/sync-agy-skills.sh"`.

### Third-Party Skill

1. Remove the symlink `~/.pi/agent/skills/<name>`.
2. Remove the source directory `~/.agents/skills/<name>` (and update `.skill-lock.json` if needed).
3. Remove `agent/skills/<name>` from `~/.pi/.gitignore`.
4. Remove `"<name>"` from `~/.pi/agent/skill-profiles.json`.
5. Re-run `"$HOME/.pi/agent/scripts/sync-agy-skills.sh"`.

## Auditing Drift Between Disk and Manifest

Run this diff to confirm every skill directory on disk is present in `skill-profiles.json`:

```bash
diff -u \
  <(for d in "$HOME/.pi/agent/skills" "$HOME/.pi/agent/git/github.com/DietrichGebert/ponytail/skills"; do
      find "$d" -mindepth 1 -maxdepth 1 \( -type d -o -type l \) ! -name '.*' -printf '%f\n'
    done | sort) \
  <(jq -r '.skills | keys[]' "$HOME/.pi/agent/skill-profiles.json" | sort)
```

An empty diff means disk and manifest match 100%.
