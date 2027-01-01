# New Machine Bootstrap Runbook

This runbook sets up the unified `pi.dev`, Antigravity (`agy`), Grok Build (`grok`), and `~/.agents/` skill architecture on a fresh machine.

## Prerequisites

- `git`
- `jq`
- `node` / `npm` (for `pi` and `npx skills`)
- `go` (to compile the shared `state-guard` and `walk-test` binaries)
- `pi` CLI and `agy` CLI installed in `PATH` (`grok` CLI optional for the peer Orchestrator)

## 1. Clone the Canonical Config and This Repo

Clone your private `~/.pi` configuration repository and `modular-harnesses`:

```bash
git clone <your-pi-repo-url> "$HOME/.pi"
git clone <your-modular-harnesses-repo-url> "$HOME/modular-harnesses"
```

Enable the repo-local pre-commit hooks inside `~/.pi` and `modular-harnesses` so PII, privacy, and `walk-test --strict` drift checks run automatically:

```bash
git -C "$HOME/.pi" config core.hooksPath .githooks
git -C "$HOME/modular-harnesses" config core.hooksPath .githooks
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

## 3. Restore Third-Party Skills in `~/.agents/skills/`

Third-party skills live directly under `~/.agents/skills/` as the `"agents"` source pool in `skill-profiles.json`.
No symlinks are created inside `~/.pi/agent/skills/`.

If you carry over `~/.agents/.skill-lock.json`, reinstall the lockfile-tracked skills using `npx skills add`:

```bash
jq -r '.skills | to_entries[] | .value.source' "$HOME/.agents/.skill-lock.json" | sort -u | while read -r repo; do
  npx -y skills add "$repo" -g -y
done
```

Note that `.skill-lock.json` only restores skills installed via `npx skills`.
Any manually installed directories under `~/.agents/skills/` must be restored separately (for example from backup or their upstream repos) before running sync.

Verify that all expected skill directories exist under `$HOME/.agents/skills/`:

```bash
find "$HOME/.agents/skills" -mindepth 1 -maxdepth 1 -type d ! -name '.*' | sort
```

## 4. Seed `skill-profiles.json` and `state-guard.json` (Only If Missing)

If `~/.pi` already tracks `~/.pi/agent/skill-profiles.json` and `~/.pi/agent/primitives/state-guard.json`, skip this step.
Otherwise copy the starter templates and adjust paths or roles for your machine:

```bash
cp "$HOME/modular-harnesses/templates/skill-profiles.json" "$HOME/.pi/agent/skill-profiles.json"
cp "$HOME/modular-harnesses/templates/state-guard.json" "$HOME/.pi/agent/primitives/state-guard.json"
```

## 5. Run the Portable Bootstrap Script

Run `bootstrap.sh` from `modular-harnesses`:

```bash
"$HOME/modular-harnesses/scripts/bootstrap.sh"
```

This script is idempotent and performs five actions:

1. Verifies `jq`, `~/.pi/agent/skills`, and `~/.pi/agent/skill-profiles.json` exist.
2. Installs `modular-harnesses/plugins/n0x-harness/` to `~/.gemini/config/plugins/n0x-harness/` if missing, rendering `mcp_config.json.template` to `mcp_config.json` with `$HOME` resolved.
3. Compiles `./bin/state-guard` and `./bin/walk-test` if `go` is installed and either binary is missing.
4. If `~/.grok` exists, installs `templates/grok/00-orchestrator.md` to `~/.grok/rules/00-orchestrator.md` and renders `templates/grok/state-guard.json` (resolving `$HOME`) to `~/.grok/hooks/state-guard.json` when missing.
5. Runs `sync-agy-skills.sh` to update `~/.gemini/config/skills.json` and `~/.pi/agent/settings.json`, chains `sync-grok-skills.sh` to update `~/.grok/config.toml` `[skills]` when present, and executes `walk-test`.

## 6. Build and Test the `n0x-harness` Plugin

If you need to install or rebuild the plugin manually from `modular-harnesses/plugins/n0x-harness/`, copy it into `~/.gemini/config/plugins/n0x-harness/`, resolve `$HOME` in `mcp_config.json.template` into `mcp_config.json`, compile both Go binaries, and run the Go test suite with the race detector:

```bash
(
  cd "$HOME/.gemini/config/plugins/n0x-harness" &&
  go build -o ./bin/state-guard ./cmd/state-guard &&
  go build -o ./bin/walk-test ./cmd/walk-test &&
  go test -count=1 -race ./...
)
```

## 7. Onboard Grok Build (`grok`)

To enable Grok Build (`grok-4.7`) as a peer Orchestrator sharing the same rules, skills, and `state-guard` binary:

1. Install the unified CLI and authenticate:

```bash
curl -fsSL https://x.ai/cli/unified/install.sh | bash
grok login
```

2. Seed `~/.grok/config.toml` from `templates/grok/config.toml.template` if you do not have one yet, replacing `$HOME` with your home directory and `<kitesurf-host>` with your browser devtools host.
3. Re-run `"$HOME/modular-harnesses/scripts/bootstrap.sh"` so it installs `~/.grok/rules/00-orchestrator.md`, renders `~/.grok/hooks/state-guard.json`, and runs `sync-grok-skills.sh` to populate `[skills]` in `~/.grok/config.toml`.
4. Verify the loaded rules, hooks, MCP servers, and skills:

```bash
grok inspect
```

## 8. Verify Everything

Run the verification suite to confirm all gates, guards, plugin tests, and configs are clean:

```bash
jq empty "$HOME/.gemini/config/skills.json"
jq empty "$HOME/.pi/agent/settings.json"
jq empty "$HOME/.pi/agent/primitives/state-guard.json"
grep -cE '~/|\$HOME' "$HOME/.gemini/config/skills.json" || true
node "$HOME/.pi/agent/extensions/state-guard.check.mjs"
node "$HOME/.pi/agent/extensions/compact-tui.check.mjs"
bash "$HOME/.pi/agent/scripts/__check.test.sh"
(cd "$HOME/.gemini/config/plugins/n0x-harness" && go test -count=1 -race ./...)
"$HOME/.gemini/config/plugins/n0x-harness/bin/walk-test" --strict
git -C "$HOME/.pi" status -s
```

Expected results:

- `jq empty` exits `0` on `skills.json`, `settings.json`, and `primitives/state-guard.json`.
- `grep -cE '~/|\$HOME'` returns `0` on `skills.json`.
- `state-guard.check.mjs` and `compact-tui.check.mjs` pass all assertions.
- `__check.test.sh` passes all tests.
- `go test -count=1 -race ./...` passes both `cmd/state-guard` (including `--harness grok`) and `cmd/walk-test`.
- `walk-test --strict` prints `walk-test: clean (0 drift findings)` (including `~/.grok` rules, hooks, and config when `~/.grok` exists) and exits `0`.
- `git status` in `~/.pi` is clean with zero stray third-party symlinks.
