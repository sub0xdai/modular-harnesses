# New Machine Bootstrap Runbook

This runbook sets up the unified `pi.dev`, Antigravity (`agy`), and `~/.agents/` skill architecture on a fresh machine.

## Prerequisites

- `git`
- `jq`
- `node` / `npm` (for `pi` and `npx skills`)
- `go` (to build the Antigravity `state-guard` hook binary if not prebuilt)
- `pi` CLI and `agy` CLI installed in `PATH`

## 1. Clone the Canonical Config and This Repo

Clone your private `~/.pi` configuration repository and `modular-harnesses`:

```bash
git clone <your-pi-repo-url> "$HOME/.pi"
git clone <your-modular-harnesses-repo-url> "$HOME/modular-harnesses"
```

Enable the repo-local pre-commit hook inside `~/.pi` so PII and secret scans run automatically:

```bash
git -C "$HOME/.pi" config core.hooksPath .githooks
```

## 2. Install `pi` Packages

Run `pi list` once to reconcile packages declared in `~/.pi/agent/settings.json` (including `ponytail`, `pi-sandbox`, `pi-fff`, and `pi-model-router`):

```bash
pi list
```

Confirm the `ponytail` skills directory exists at:

```bash
ls -la "$HOME/.pi/agent/git/github.com/DietrichGebert/ponytail/skills"
```

## 3. Restore Third-Party Skills in `~/.agents/`

If you carry over `~/.agents/.skill-lock.json`, reinstall each skill listed in `.skill-lock.json` into `~/.agents/skills/` using `npx skills add`:

```bash
jq -r '.skills | to_entries[] | .value.source' "$HOME/.agents/.skill-lock.json" | sort -u | while read -r repo; do
  npx -y skills add "$repo" -g -y
done
```

Verify that skill directories exist under `$HOME/.agents/skills/`:

```bash
find "$HOME/.agents/skills" -mindepth 1 -maxdepth 1 -type d ! -name '.*' | sort
```

## 4. Seed `skill-profiles.json` (Only If Missing)

If `~/.pi` already tracks `~/.pi/agent/skill-profiles.json`, skip this step.
Otherwise copy the starter template and adjust paths or roles for your machine:

```bash
cp "$HOME/modular-harnesses/templates/skill-profiles.json" "$HOME/.pi/agent/skill-profiles.json"
```

## 5. Run the Portable Bootstrap Script

Run `bootstrap.sh` from `modular-harnesses`:

```bash
"$HOME/modular-harnesses/scripts/bootstrap.sh"
```

This script is idempotent and performs three actions:

1. Symlinks every skill directory in `~/.agents/skills/` into `~/.pi/agent/skills/` without overwriting existing directories.
2. Appends each symlinked skill path (`agent/skills/<name>`) to `~/.pi/.gitignore` if missing.
3. Runs `sync-agy-skills.sh` to generate `~/.gemini/config/skills.json` with absolute `$HOME`-resolved paths and zero `~/` prefixes.

## 6. Build the Antigravity `state-guard` Hook (If Applicable)

If `~/.gemini/config/plugins/n0x-harness/cmd/state-guard/main.go` is present on the new machine, compile the hook binary for the local OS and CPU architecture:

```bash
(cd "$HOME/.gemini/config/plugins/n0x-harness" && go build -o ./bin/state-guard ./cmd/state-guard)
```

## 7. Verify Everything

Run the verification suite to confirm all gates and configs are clean:

```bash
jq . "$HOME/.gemini/config/skills.json" >/dev/null
grep -c '~/' "$HOME/.gemini/config/skills.json" || true
bash "$HOME/.pi/agent/scripts/__check.test.sh"
git -C "$HOME/.pi" status -s
```

Expected results:

- `jq .` exits `0`.
- `grep -c '~/'` returns `0`.
- `__check.test.sh` passes all tests.
- `git status` in `~/.pi` shows zero untracked third-party symlinks.
