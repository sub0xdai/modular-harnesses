# Modular Harnesses

<img width="370" height="245" alt="image" src="https://github.com/user-attachments/assets/2af43a37-9d6c-463c-9c4d-02fe0bc0da19" />

## How It Works

If you use more than one AI coding CLI, each tool keeps its own skills, rules, and checks, leading to drift.

I am aware other tools do this.
But this is how I do this.

## Centrally Organized

1. **One home for first-party skills and rules (`~/.pi`).**
   Your own skills, coding rules, and code checker (`__check.sh`) live here.
2. **One folder for third-party skills (`~/.agents/skills/`).**
   Third-party skills stay directly in `~/.agents/skills/` as the `"agents"` source pool in `skill-profiles.json`, with no symlinks cluttering `~/.pi` git history.
3. **One list of who gets what (`skill-profiles.json`).**
   Each skill is tagged with a `source` (`pi`, `agents`, or `ponytail`) and a `role`: `orchestrator` (planning, reviews, research), `worker` (editing, builds, local tools), or `both`.
4. **One sync command (`sync-agy-skills.sh`) with Grok chaining (`sync-grok-skills.sh`) and drift checking (`walk-test`).**
   It reads `skill-profiles.json`, writes `~/.gemini/config/skills.json` (with per-source `include_only` lists and a top-level `exclude` list for `worker` skills), updates `~/.pi/agent/settings.json` (top-level `skills` filters plus the `ponytail` package skill filter), chains `sync-grok-skills.sh` to sync `orchestrator` and `both` skills into `~/.grok/config.toml` `[skills]` when present, and runs `walk-test` to flag stale paths, missing `~/.grok` adapter files, or unindexed authored config while ignoring runtime state directories.
5. **One checker (`__check.sh`) and one guard rule primitive (`primitives/state-guard.json`).**
   `pi` (`state-guard.ts`), Antigravity (`agy`, `bin/state-guard`), and Grok Build (`grok`, `bin/state-guard --harness grok`) all load the exact same classification regexes from `primitives/state-guard.json`, track indirect shell writes via git fingerprints, and run `__check.sh` after every mutation.
   In `agy`, `bin/state-guard` serializes parallel hook calls with `flock` and atomic rename, matches `call_mcp_tool` calls targeting `kitesurf` for UI proof, surfaces `__check.sh` violations immediately via `PostToolUse` `overwriteResult`, and returns `{}` on second-turn `Stop` (`ContinuationActive`) to respect `agy`'s `Stop` schema.
   In `grok`, `~/.grok/hooks/state-guard.json` invokes the exact same Go binary with `--harness grok`, mapping Grok's hook payloads and `kitesurf` tool calls onto the shared state-guard and `__check.sh` gate.
6. **Lean always-on prompts with `.git`-root safety and peer orchestrator parity.**
   Universal rules live in `~/AGENTS.md`, and because `agy` stops workspace rule discovery at a repository's `.git` root, `plugins/n0x-harness/rules/AGENTS.md` mirrors those universal rules alongside the `[VERIFIED]` emission protocol while pointing to on-demand skills and `primitives/`.
   Grok Build (`grok`, `grok-4.7`) operates as a peer Orchestrator alongside Antigravity (`agy`, Gemini) and the `pi.dev` (`pi`, DeepSeek) Worker: it loads `plugins/n0x-harness/rules/AGENTS.md` directly via `[paths] extra_rule_dirs`, adds its own Fellow Orchestrator persona in `~/.grok/rules/00-orchestrator.md`, and disables Claude/Cursor compat and legacy plugins in `~/.grok/config.toml`.

## Design Goals

- Keep `~/.pi` as the canonical source of truth for rules, schemas, guard regexes (`primitives/state-guard.json`), mechanical gates, and first-party skills.
- Keep `~/.agents/skills/` as a direct `"agents"` source pool in `skill-profiles.json` without creating symlinks inside `~/.pi/agent/skills/`.
- Partition skills by role in `skill-profiles.json` so `sync-agy-skills.sh` and `sync-grok-skills.sh` configure `agy` (`~/.gemini/config/skills.json`), `grok` (`~/.grok/config.toml`), and `pi` (`~/.pi/agent/settings.json`) to load only the workflows matching each harness's role.
- Enforce identical mechanical code quality checks (`__check.sh`) and shell-write detection across every harness regardless of which CLI executes the edit.
- Detect workspace, `~/.grok` adapter, and DOX map drift automatically via `walk-test` on every sync, explicitly ignoring runtime state (`sessions/`, `pi-fff/`, `web-search-cache/`, `models-store.json`).

## Anti-Drift Policy

Divergence across harnesses is split into intentional adaptation and zero-drift shared layers:

- **Intentional adaptation (isolated):** per-harness persona and prompt files (`00-orchestrator.md`, `APPEND_SYSTEM.md`), role tags in `skill-profiles.json`, and native hook/tool adapters.
- **Zero-drift shared floor (symlinked):** identical sync scripts (`sync-agy-skills.sh`, `sync-grok-skills.sh`), the shared rules directory (`extra_rule_dirs` in `grok`), and Go hook and drift-checker source (`plugins/n0x-harness/cmd/*`).
- **Generated and gated:** schema-translated configs (`skills.json`, `settings.json`, `config.toml`) and compiled Go binaries are verified mechanically by `walk-test --strict` in `.githooks/pre-commit` for both `~/.pi` and `modular-harnesses`.

## Architecture

### 1. System Topology

```mermaid
%%{init: {"theme": "base", "themeVariables": {"background": "#ffffff", "primaryColor": "#f8fafc", "primaryTextColor": "#0f172a", "primaryBorderColor": "#cbd5e1", "lineColor": "#64748b", "textColor": "#0f172a", "edgeLabelBackground": "#ffffff", "clusterBkg": "#f8fafc", "clusterBorder": "#cbd5e1"}, "flowchart": {"curve": "basis", "nodeSpacing": 36, "rankSpacing": 50, "padding": 18, "wrappingWidth": 260, "htmlLabels": true}}}%%
flowchart TB
    subgraph CANVAS[" "]
        direction TB

        subgraph POOL["Third-Party Pool · ~/.agents/"]
            direction TB
            LOCK("<b>Skill Lockfile</b><br/>.skill-lock.json")
            AG_SKILLS("<b>agents Source Pool</b><br/>~/.agents/skills/*")
            LOCK --> AG_SKILLS
        end

        subgraph CANON["Canonical Source of Truth · ~/.pi/agent/"]
            direction TB
            subgraph CANON_SKILLS["Skill Registry & Sync"]
                direction TB
                PI_SKILLS("<b>First-Party Skills</b><br/>skills/")
                PONY("<b>Package Skills</b><br/>ponytail/skills/")
                MANIFEST("<b>Role Manifest</b><br/>skill-profiles.json")
                SYNC("<b>Sync Runner</b><br/>sync-agy-skills.sh")
                GROK_SYNC("<b>Grok Sync</b><br/>sync-grok-skills.sh")
                PI_SKILLS --> MANIFEST
                PONY --> MANIFEST
                MANIFEST --> SYNC
                SYNC -->|"chains"| GROK_SYNC
            end

            subgraph CANON_GATES["Standards & Mechanical Gate"]
                direction TB
                SG_RULES("<b>Guard Rules</b><br/>state-guard.json")
                SCHEMA("<b>Coding Standard</b><br/>coding-standard.schema.json")
                GATE("<b>Quality Checker</b><br/>__check.sh")
                SCHEMA --> GATE
            end
        end

        subgraph TARGETS["Synced Harness Configs & Adapters"]
            direction LR
            PI_SET("<b>pi.dev Skill Filters</b><br/>~/.pi/agent/<br/>settings.json")
            AGY_SKILLS("<b>Antigravity Skill Config</b><br/>~/.gemini/config/<br/>skills.json")
            AGY_PLUGIN("<b>n0x-harness Plugin</b><br/>plugins/n0x-harness/<br/>state-guard · walk-test · rules")
            GROK_CFG("<b>Grok Build Adapter</b><br/>~/.grok/config.toml<br/>hooks · 00-orchestrator.md")
        end

        AG_SKILLS -->|"source: agents"| MANIFEST
        SYNC -->|"skills + ponytail filters"| PI_SET
        SYNC -->|"include_only + exclude"| AGY_SKILLS
        GROK_SYNC -->|"paths + ignore"| GROK_CFG
        SYNC -.->|"walk-test drift audit"| AGY_PLUGIN
        SG_RULES -.->|"shared regexes"| AGY_PLUGIN
        GATE -->|"exec"| AGY_PLUGIN
        AGY_PLUGIN -.->|"extra_rule_dirs + --harness grok"| GROK_CFG
    end

    classDef store fill:#ffffff,stroke:#cbd5e1,stroke-width:1.25px,color:#0f172a
    classDef config fill:#eff6ff,stroke:#60a5fa,stroke-width:1.25px,color:#1e3a8a
    classDef runner fill:#f0fdfa,stroke:#2dd4bf,stroke-width:1.25px,color:#115e59
    classDef gate fill:#fffbeb,stroke:#f59e0b,stroke-width:1.25px,color:#78350f
    classDef adapter fill:#eff6ff,stroke:#3b82f6,stroke-width:1.5px,color:#1e3a8a
    classDef grok fill:#f5f3ff,stroke:#6366f1,stroke-width:1.5px,color:#312e81
    classDef pi fill:#f0fdfa,stroke:#14b8a6,stroke-width:1.5px,color:#115e59

    class LOCK,AG_SKILLS,PI_SKILLS,PONY store
    class MANIFEST,SCHEMA,SG_RULES config
    class SYNC,GROK_SYNC runner
    class GATE gate
    class PI_SET pi
    class AGY_SKILLS,AGY_PLUGIN adapter
    class GROK_CFG grok

    style CANVAS fill:#ffffff,stroke:#e2e8f0,stroke-width:1.5px,color:#0f172a
    style POOL fill:#f8fafc,stroke:#cbd5e1,stroke-width:1.25px,stroke-dasharray:4 3,color:#334155
    style CANON fill:#f8fafc,stroke:#94a3b8,stroke-width:1.5px,color:#0f172a
    style CANON_SKILLS fill:#ffffff,stroke:#e2e8f0,stroke-width:1px,color:#475569
    style CANON_GATES fill:#ffffff,stroke:#e2e8f0,stroke-width:1px,color:#475569
    style TARGETS fill:#f8fafc,stroke:#93c5fd,stroke-width:1.25px,color:#1e3a8a
```

### 2. Execution and Gate Flow

```mermaid
%%{init: {"theme": "base", "themeVariables": {"background": "#ffffff", "primaryColor": "#f8fafc", "primaryTextColor": "#0f172a", "primaryBorderColor": "#cbd5e1", "lineColor": "#64748b", "textColor": "#0f172a", "edgeLabelBackground": "#ffffff", "clusterBkg": "#f8fafc", "clusterBorder": "#cbd5e1"}, "flowchart": {"curve": "basis", "nodeSpacing": 40, "rankSpacing": 48, "padding": 18, "wrappingWidth": 260, "htmlLabels": true}}}%%
flowchart TB
    subgraph CANVAS[" "]
        direction TB

        SG_JSON("<b>Shared Guard Spec</b><br/>primitives/state-guard.json<br/>regexes & shell caps")

        subgraph WORKER["pi.dev · Worker"]
            direction TB
            PI_LOOP(["<b>pi Agent Loop</b><br/>read · edit · write · bash"])
            PI_GUARD("<b>State Guard</b><br/>state-guard.ts")
            PI_LOOP -->|"tool calls + git fingerprint"| PI_GUARD
        end

        subgraph ORCH["Antigravity agy · Orchestrator"]
            direction TB
            AGY_LOOP(["<b>agy Agent Loop</b><br/>PreToolUse · PostToolUse · Stop"])
            AGY_GUARD("<b>State Guard</b><br/>bin/state-guard (Go)<br/>flock + atomic rename")
            AGY_LOOP -->|"hooks + call_mcp_tool kitesurf"| AGY_GUARD
        end

        subgraph GROK_ORCH["Grok Build grok · Orchestrator"]
            direction TB
            GROK_LOOP(["<b>grok Agent Loop</b><br/>PreToolUse · PostToolUse · Stop"])
            GROK_GUARD("<b>State Guard</b><br/>bin/state-guard --harness grok<br/>flock + atomic rename")
            GROK_LOOP -->|"hooks + kitesurf tools"| GROK_GUARD
        end

        subgraph GATE_PIPE["Shared Mechanical Gate"]
            direction TB
            CHECK("<b>Quality Checker</b><br/>scripts/__check.sh")
            RULES("<b>Static Rule Checks</b><br/>TB-02 · TB-09 · TB-10 · TB-17<br/>TB-23 · MD-01 · JSON-01")
            CHECK --> RULES
        end

        STOP(["<b>Settle / Stop Gate</b><br/>overwrite / block on violation +<br/>Stop continue / block (first pass)"])

        SG_JSON -.->|"loads rules"| PI_GUARD
        SG_JSON -.->|"loads rules"| AGY_GUARD
        SG_JSON -.->|"loads rules"| GROK_GUARD
        PI_GUARD -.->|"stop check"| STOP
        PI_GUARD -->|"exec on mutate"| CHECK
        AGY_GUARD -->|"exec on mutate"| CHECK
        AGY_GUARD -.->|"stop check"| STOP
        GROK_GUARD -->|"exec on mutate"| CHECK
        GROK_GUARD -.->|"stop check"| STOP
        RULES -->|"violations -> overwrite / block"| STOP
    end

    classDef config fill:#eff6ff,stroke:#60a5fa,stroke-width:1.25px,color:#1e3a8a
    classDef worker fill:#f0fdfa,stroke:#2dd4bf,stroke-width:1.25px,color:#115e59
    classDef orch fill:#eff6ff,stroke:#3b82f6,stroke-width:1.25px,color:#1e3a8a
    classDef grok fill:#f5f3ff,stroke:#6366f1,stroke-width:1.25px,color:#312e81
    classDef gate fill:#fffbeb,stroke:#f59e0b,stroke-width:1.25px,color:#78350f
    classDef stop fill:#fff1f2,stroke:#f43f5e,stroke-width:1.5px,color:#881337

    class SG_JSON config
    class PI_LOOP,PI_GUARD worker
    class AGY_LOOP,AGY_GUARD orch
    class GROK_LOOP,GROK_GUARD grok
    class CHECK,RULES gate
    class STOP stop

    style CANVAS fill:#ffffff,stroke:#e2e8f0,stroke-width:1.5px,color:#0f172a
    style WORKER fill:#f8fafc,stroke:#99f6e4,stroke-width:1.25px,color:#115e59
    style ORCH fill:#f8fafc,stroke:#93c5fd,stroke-width:1.25px,color:#1e3a8a
    style GROK_ORCH fill:#f8fafc,stroke:#c7d2fe,stroke-width:1.25px,color:#312e81
    style GATE_PIPE fill:#fffdf7,stroke:#fcd34d,stroke-width:1.25px,color:#78350f
```

### 3. Role Partitioning

```mermaid
%%{init: {"theme": "base", "themeVariables": {"background": "#ffffff", "primaryColor": "#f8fafc", "primaryTextColor": "#0f172a", "primaryBorderColor": "#cbd5e1", "lineColor": "#64748b", "textColor": "#0f172a", "edgeLabelBackground": "#ffffff", "clusterBkg": "#f8fafc", "clusterBorder": "#cbd5e1"}, "flowchart": {"curve": "basis", "nodeSpacing": 30, "rankSpacing": 52, "padding": 16, "wrappingWidth": 260, "htmlLabels": true}}}%%
flowchart LR
    subgraph CANVAS[" "]
        direction LR

        subgraph UNIFIED["Skill Source Pools"]
            direction TB
            FIRST("<b>pi Source</b><br/>~/.pi/agent/skills/")
            THIRD("<b>agents Source</b><br/>~/.agents/skills/")
            PACK("<b>ponytail Source</b><br/>ponytail/skills/")
        end

        MANIFEST("<b>Role Manifest</b><br/>skill-profiles.json")

        subgraph ROLES["Role Profiles"]
            direction TB
            ORCH("<b>orchestrator</b><br/>synthesis · architecture<br/>audits · research")
            BOTH("<b>both</b><br/>baseline · context<br/>gates · UI proof")
            WORK("<b>worker</b><br/>editing · builds<br/>deploys · local CLI")
        end

        subgraph TARGETS["Target Harnesses"]
            direction TB
            AGY_OUT(["<b>Antigravity agy · Gemini</b><br/>include_only: orchestrator + both<br/>exclude: worker"])
            GROK_OUT(["<b>Grok Build grok · grok-4.7</b><br/>config.toml: orchestrator + both<br/>ignore: worker + .claude/.cursor"])
            PI_OUT(["<b>pi.dev · DeepSeek</b><br/>settings.json: worker + both<br/>excludes orchestrator-only"])
        end

        FIRST --> MANIFEST
        THIRD --> MANIFEST
        PACK --> MANIFEST

        MANIFEST --> ORCH
        MANIFEST --> BOTH
        MANIFEST --> WORK

        ORCH --> AGY_OUT
        BOTH --> AGY_OUT
        ORCH --> GROK_OUT
        BOTH --> GROK_OUT
        BOTH --> PI_OUT
        WORK --> PI_OUT
    end

    classDef store fill:#ffffff,stroke:#cbd5e1,stroke-width:1.25px,color:#0f172a
    classDef config fill:#f8fafc,stroke:#64748b,stroke-width:1.5px,color:#0f172a
    classDef orch fill:#eff6ff,stroke:#3b82f6,stroke-width:1.25px,color:#1e3a8a
    classDef grok fill:#f5f3ff,stroke:#6366f1,stroke-width:1.25px,color:#312e81
    classDef shared fill:#fffbeb,stroke:#f59e0b,stroke-width:1.25px,color:#78350f
    classDef worker fill:#f0fdfa,stroke:#14b8a6,stroke-width:1.25px,color:#115e59

    class FIRST,THIRD,PACK store
    class MANIFEST config
    class ORCH,AGY_OUT orch
    class GROK_OUT grok
    class BOTH shared
    class WORK,PI_OUT worker

    style CANVAS fill:#ffffff,stroke:#e2e8f0,stroke-width:1.5px,color:#0f172a
    style UNIFIED fill:#f8fafc,stroke:#cbd5e1,stroke-width:1.25px,color:#334155
    style ROLES fill:#f8fafc,stroke:#cbd5e1,stroke-width:1.25px,color:#334155
    style TARGETS fill:#f8fafc,stroke:#94a3b8,stroke-width:1.25px,color:#0f172a
```

## Repository Layout

| Path | Purpose |
| --- | --- |
| `README.md` | Architecture overview, Mermaid diagrams, and quickstart. |
| `docs/BOOTSTRAP.md` | Step-by-step new machine setup runbook. |
| `docs/ADD_HARNESS.md` | Contract and checklist for onboarding a new agent CLI. |
| `docs/MAINTENANCE.md` | Workflows for adding, pruning, and reassigning skills. |
| `plugins/n0x-harness/` | Mirrored Antigravity plugin source (`state-guard`, `walk-test`, hooks, rules, MCP template). |
| `scripts/bootstrap.sh` | Portable, idempotent bootstrapper installing `n0x-harness`, Grok adapter files, Go binaries, and running sync. |
| `scripts/sync-agy-skills.sh` | Syncs `~/.gemini/config/skills.json` and `~/.pi/agent/settings.json`, chains `sync-grok-skills.sh`, and runs `walk-test`. |
| `scripts/sync-grok-skills.sh` | Syncs `orchestrator` and `both` skills from `skill-profiles.json` into `~/.grok/config.toml` `[skills]`. |
| `templates/grok/` | Sanitized Grok Build orchestrator adapter templates (`00-orchestrator.md`, `state-guard.json`, `config.toml.template`). |
| `templates/skill-profiles.json` | Sanitized role manifest template using `$HOME` placeholders. |
| `templates/skills.json` | Sanitized Antigravity skills config template using `$HOME` placeholders. |
| `templates/state-guard.json` | Canonical shared `state-guard` regex and shell-cap primitive template. |

## Quickstart

1. Clone `~/.pi` and this repository on the target machine.
2. Restore third-party skills into `~/.agents/skills/` (from `~/.agents/.skill-lock.json` plus any manually installed skill directories).
3. Run `./scripts/bootstrap.sh` to install `n0x-harness` if missing, build its Go binaries, wire Grok Build rules and hooks when `~/.grok` exists, and sync `~/.gemini/config/skills.json`, `~/.pi/agent/settings.json`, and `~/.grok/config.toml`.
4. Verify the generated configs with `jq . "$HOME/.gemini/config/skills.json"`, `jq .skills "$HOME/.pi/agent/settings.json"`, and `grok inspect` (when Grok Build is installed).

See [docs/BOOTSTRAP.md](docs/BOOTSTRAP.md) for the full runbook.
