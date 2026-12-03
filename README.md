# Modular Harnesses

Single source of truth for running multiple AI coding harnesses (`pi.dev`, Antigravity `agy`, and `~/.agents/`) side by side with shared guardrails and role-partitioned skills.

## How It Works

If you use more than one AI coding CLI, each tool normally keeps its own skills, rules, and checks.
That drifts fast.

This setup keeps everything in one place and gives each tool only what it needs:

1. **One home for skills and rules (`~/.pi`).**
   Your own skills, coding rules, and code checker (`__check.sh`) live here.
2. **One folder for third-party skills (`~/.agents/skills/`).**
   Skills you install from other people stay here and link into `~/.pi` automatically, so they never clutter your git history.
3. **One list of who gets what (`skill-profiles.json`).**
   Each skill is tagged as `orchestrator` (planning, reviews, research), `worker` (editing, builds, local tools), or `both`.
4. **One sync command (`sync-agy-skills.sh`).**
   It reads that list and writes `~/.gemini/config/skills.json` so Antigravity (`agy`) only loads `orchestrator` and `both` skills.
5. **One checker for every edit (`__check.sh`).**
   Both `pi` and `agy` run the same check script after editing files, so both follow the exact same rules.

## Design Goals

- Keep `~/.pi` as the canonical source of truth for rules, schemas, mechanical gates, and first-party skills.
- Keep `~/.agents/skills/` as the third-party skill pool managed via `.skill-lock.json`, symlinked into `~/.pi/agent/skills/` without dirtying git history.
- Partition skills by role in `skill-profiles.json` so each harness loads only the workflows matching its job (`orchestrator`, `worker`, or `both`).
- Enforce identical mechanical code quality checks (`__check.sh`) across every harness regardless of which CLI executes the edit.

## Architecture

### 1. System Topology

```mermaid
flowchart TB
    subgraph CANON["~/.pi (Canonical Source of Truth)"]
        PI_SKILLS["~/.pi/agent/skills/"]
        PONY["~/.pi/agent/git/.../ponytail/skills/"]
        MANIFEST["~/.pi/agent/skill-profiles.json"]
        SYNC["~/.pi/agent/scripts/sync-agy-skills.sh"]
        GATE["~/.pi/agent/scripts/__check.sh"]
        SCHEMA["~/.pi/agent/primitives/coding-standard.schema.json"]
    end

    subgraph POOL["~/.agents/ (Third-Party Skill Pool)"]
        LOCK["~/.agents/.skill-lock.json"]
        AG_SKILLS["~/.agents/skills/*"]
    end

    subgraph AGY["~/.gemini/config/ (Antigravity Adapter)"]
        AGY_SKILLS["~/.gemini/config/skills.json"]
        AGY_PLUGIN["plugins/n0x-harness/"]
    end

    LOCK --> AG_SKILLS
    AG_SKILLS -. "symlinks (gitignored in ~/.pi)" .-> PI_SKILLS
    PI_SKILLS --> SYNC
    PONY --> SYNC
    MANIFEST --> SYNC
    SYNC -->|"absolute $HOME paths (zero ~/)"| AGY_SKILLS
    SCHEMA --> GATE
    GATE --> AGY_PLUGIN
```

### 2. Execution and Gate Flow

```mermaid
flowchart TB
    subgraph WORKER["pi.dev (Worker)"]
        PI_LOOP["pi agent loop"]
        PI_GUARD["extensions/state-guard.ts"]
    end

    subgraph ORCH["Antigravity agy (Orchestrator)"]
        AGY_LOOP["agy agent loop"]
        AGY_GUARD["plugins/n0x-harness/bin/state-guard (Go)"]
    end

    CHECK["~/.pi/agent/scripts/__check.sh"]
    RULES["TB-02, TB-09, TB-10, TB-17, TB-23, MD-01, JSON-01"]
    STOP["Settle / Stop Hook (unverified mutation check)"]

    PI_LOOP -->|"read / edit / write / bash"| PI_GUARD
    AGY_LOOP -->|"PreToolUse / PostToolUse"| AGY_GUARD
    PI_GUARD -->|"exec"| CHECK
    AGY_GUARD -->|"exec"| CHECK
    CHECK --> RULES
    RULES -->|"violations -> block & re-edit"| STOP
    PI_GUARD --> STOP
    AGY_GUARD --> STOP
```

### 3. Role Partitioning

```mermaid
flowchart LR
    subgraph UNIFIED["Unified Skill Pool"]
        FIRST["First-party skills (~/.pi/agent/skills/)"]
        THIRD["Third-party skills (~/.agents/skills/ -> symlinked)"]
        PACK["Package skills (ponytail/skills/)"]
    end

    MANIFEST["skill-profiles.json"]

    subgraph ROLES["Role Profiles"]
        ORCH["orchestrator (synthesis, architecture, audits, research)"]
        BOTH["both (shared baseline, context, gates, UI proof)"]
        WORK["worker (editing, builds, deploys, local CLI ops)"]
    end

    AGY_OUT["agy / Gemini (orchestrator + both)"]
    PI_OUT["pi / DeepSeek (full unified pool, worker focus)"]

    FIRST --> MANIFEST
    THIRD --> MANIFEST
    PACK --> MANIFEST

    MANIFEST --> ORCH
    MANIFEST --> BOTH
    MANIFEST --> WORK

    ORCH --> AGY_OUT
    BOTH --> AGY_OUT
    BOTH --> PI_OUT
    WORK --> PI_OUT
```

## Repository Layout

| Path | Purpose |
| --- | --- |
| `README.md` | Architecture overview, Mermaid diagrams, and quickstart. |
| `docs/BOOTSTRAP.md` | Step-by-step new machine setup runbook. |
| `docs/ADD_HARNESS.md` | Contract and checklist for onboarding a new agent CLI. |
| `docs/MAINTENANCE.md` | Workflows for adding, pruning, and reassigning skills. |
| `scripts/bootstrap.sh` | Portable, idempotent bootstrapper resolving `$HOME` dynamically. |
| `scripts/sync-agy-skills.sh` | Generates `~/.gemini/config/skills.json` from `skill-profiles.json`. |
| `templates/skill-profiles.json` | Sanitized role manifest template using `$HOME` placeholders. |
| `templates/skills.json` | Sanitized Antigravity skills config template using `$HOME` placeholders. |

## Quickstart

1. Clone `~/.pi` and this repository on the target machine.
2. Restore third-party skills into `~/.agents/skills/` from `~/.agents/.skill-lock.json`.
3. Run `./scripts/bootstrap.sh` to create symlinks, update `~/.pi/.gitignore`, and generate `~/.gemini/config/skills.json`.
4. Verify the generated config with `jq . "$HOME/.gemini/config/skills.json"`.

See [docs/BOOTSTRAP.md](docs/BOOTSTRAP.md) for the full runbook.
