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
4. **One sync command (`sync-agy-skills.sh`) with walk-test drift checking (`walk-test`).**
   It reads that list, writes `~/.gemini/config/skills.json` so Antigravity (`agy`) only loads `orchestrator` and `both` skills, and runs `walk-test` to flag stale paths or unindexed authored config while ignoring runtime state directories.
5. **One checker (`__check.sh`) and one guard rule primitive (`primitives/state-guard.json`).**
   Both `pi` (`state-guard.ts`) and `agy` (`bin/state-guard`) load the exact same classification regexes from `primitives/state-guard.json`, track indirect shell writes via git fingerprints, and run `__check.sh` after every mutation.
6. **Lean, deduplicated always-on prompts.**
   Universal rules live once in `~/AGENTS.md`, while `APPEND_SYSTEM.md` and `n0x-harness/rules/AGENTS.md` stay compact and point to on-demand skills and `primitives/` instead of repeating conditional walkthroughs.

## Design Goals

- Keep `~/.pi` as the canonical source of truth for rules, schemas, guard regexes (`primitives/state-guard.json`), mechanical gates, and first-party skills.
- Keep `~/.agents/skills/` as the third-party skill pool managed via `.skill-lock.json`, symlinked into `~/.pi/agent/skills/` without dirtying git history.
- Partition skills by role in `skill-profiles.json` so each harness loads only the workflows matching its job (`orchestrator`, `worker`, or `both`).
- Enforce identical mechanical code quality checks (`__check.sh`) and shell-write detection across every harness regardless of which CLI executes the edit.
- Detect workspace and DOX map drift automatically via `walk-test` on every sync, explicitly ignoring runtime state (`sessions/`, `pi-fff/`, `web-search-cache/`, `models-store.json`).

## Architecture

### 1. System Topology

```mermaid
%%{init: {"theme": "base", "themeVariables": {"background": "#ffffff", "primaryColor": "#f8fafc", "primaryTextColor": "#0f172a", "primaryBorderColor": "#cbd5e1", "lineColor": "#64748b", "textColor": "#0f172a", "edgeLabelBackground": "#ffffff", "clusterBkg": "#f8fafc", "clusterBorder": "#cbd5e1", "fontFamily": "ui-sans-serif, -apple-system, BlinkMacSystemFont, Segoe UI, Inter, sans-serif", "fontSize": "13px"}, "flowchart": {"curve": "basis", "nodeSpacing": 36, "rankSpacing": 52, "padding": 18, "htmlLabels": true}}}%%
flowchart TB
    subgraph POOL["Third-Party Pool · ~/.agents/"]
        direction TB
        LOCK("<b>Skill Lockfile</b><br/><small>.skill-lock.json</small>")
        AG_SKILLS("<b>Installed Skills</b><br/><small>skills/*</small>")
        LOCK --> AG_SKILLS
    end

    subgraph CANON["Canonical Source of Truth · ~/.pi/agent/"]
        direction TB
        subgraph CANON_SKILLS["Skill Registry & Sync"]
            direction TB
            PI_SKILLS("<b>First-Party Skills</b><br/><small>skills/</small>")
            PONY("<b>Package Skills</b><br/><small>ponytail/skills/</small>")
            MANIFEST("<b>Role Manifest</b><br/><small>skill-profiles.json</small>")
            SYNC("<b>Sync Runner</b><br/><small>scripts/sync-agy-skills.sh</small>")
            PI_SKILLS --> SYNC
            PONY --> SYNC
            MANIFEST --> SYNC
        end

        subgraph CANON_GATES["Standards & Mechanical Gate"]
            direction TB
            SG_RULES("<b>Guard Rules</b><br/><small>primitives/state-guard.json</small>")
            SCHEMA("<b>Coding Standard</b><br/><small>primitives/coding-standard.schema.json</small>")
            GATE("<b>Quality Checker</b><br/><small>scripts/__check.sh</small>")
            SCHEMA --> GATE
        end
    end

    subgraph AGY["Antigravity Adapter"]
        direction LR
        AGY_SKILLS("<b>Generated Skill Config</b><br/><small>~/.gemini/config/skills.json</small>")
        AGY_PLUGIN("<b>n0x-harness Plugin</b><br/><small>plugins/n0x-harness/<br/>state-guard + walk-test</small>")
    end

    AG_SKILLS -.->|"symlinks (gitignored)"| PI_SKILLS
    SYNC -->|"absolute $HOME paths"| AGY_SKILLS
    SYNC -.->|"walk-test drift audit"| AGY_PLUGIN
    SG_RULES -.->|"shared regexes"| AGY_PLUGIN
    GATE -->|"exec"| AGY_PLUGIN

    classDef store fill:#ffffff,stroke:#cbd5e1,stroke-width:1.25px,color:#0f172a
    classDef config fill:#eff6ff,stroke:#60a5fa,stroke-width:1.25px,color:#1e3a8a
    classDef runner fill:#f0fdfa,stroke:#2dd4bf,stroke-width:1.25px,color:#115e59
    classDef gate fill:#fffbeb,stroke:#f59e0b,stroke-width:1.25px,color:#78350f
    classDef adapter fill:#eff6ff,stroke:#3b82f6,stroke-width:1.5px,color:#1e3a8a

    class LOCK,AG_SKILLS,PI_SKILLS,PONY store
    class MANIFEST,SCHEMA,SG_RULES config
    class SYNC runner
    class GATE gate
    class AGY_SKILLS,AGY_PLUGIN adapter

    style POOL fill:#f8fafc,stroke:#cbd5e1,stroke-width:1.25px,stroke-dasharray:4 3,color:#334155
    style CANON fill:#f8fafc,stroke:#94a3b8,stroke-width:1.5px,color:#0f172a
    style CANON_SKILLS fill:#ffffff,stroke:#e2e8f0,stroke-width:1px,color:#475569
    style CANON_GATES fill:#ffffff,stroke:#e2e8f0,stroke-width:1px,color:#475569
    style AGY fill:#f8fafc,stroke:#93c5fd,stroke-width:1.25px,color:#1e3a8a
```

### 2. Execution and Gate Flow

```mermaid
%%{init: {"theme": "base", "themeVariables": {"background": "#ffffff", "primaryColor": "#f8fafc", "primaryTextColor": "#0f172a", "primaryBorderColor": "#cbd5e1", "lineColor": "#64748b", "textColor": "#0f172a", "edgeLabelBackground": "#ffffff", "clusterBkg": "#f8fafc", "clusterBorder": "#cbd5e1", "fontFamily": "ui-sans-serif, -apple-system, BlinkMacSystemFont, Segoe UI, Inter, sans-serif", "fontSize": "13px"}, "flowchart": {"curve": "basis", "nodeSpacing": 40, "rankSpacing": 48, "padding": 18, "htmlLabels": true}}}%%
flowchart TB
    SG_JSON("<b>Shared Guard Spec</b><br/><small>~/.pi/agent/primitives/state-guard.json<br/>shared regexes & shell caps</small>")

    subgraph WORKER["pi.dev · Worker"]
        direction TB
        PI_LOOP(["<b>pi Agent Loop</b><br/><small>read · edit · write · bash</small>"])
        PI_GUARD("<b>State Guard</b><br/><small>extensions/state-guard.ts</small>")
        PI_LOOP -->|"tool calls + git fingerprint"| PI_GUARD
    end

    subgraph ORCH["Antigravity agy · Orchestrator"]
        direction TB
        AGY_LOOP(["<b>agy Agent Loop</b><br/><small>PreToolUse · PostToolUse</small>"])
        AGY_GUARD("<b>State Guard</b><br/><small>n0x-harness/bin/state-guard (Go)</small>")
        AGY_LOOP -->|"hook events + git fingerprint"| AGY_GUARD
    end

    subgraph GATE_PIPE["Shared Mechanical Gate"]
        direction TB
        CHECK("<b>Quality Checker</b><br/><small>~/.pi/agent/scripts/__check.sh</small>")
        RULES("<b>Static Rule Checks</b><br/><small>TB-02 · TB-09 · TB-10 · TB-17 · TB-23<br/>MD-01 · JSON-01</small>")
        CHECK --> RULES
    end

    STOP(["<b>Settle / Stop Gate</b><br/><small>blocks on violations or<br/>unverified mutations</small>"])

    SG_JSON -.->|"loads rules"| PI_GUARD
    SG_JSON -.->|"loads rules"| AGY_GUARD
    PI_GUARD -.->|"stop check"| STOP
    PI_GUARD -->|"exec on mutate"| CHECK
    AGY_GUARD -->|"exec on mutate"| CHECK
    AGY_GUARD -.->|"stop check"| STOP
    RULES -->|"violations → block & re-edit"| STOP

    classDef config fill:#eff6ff,stroke:#60a5fa,stroke-width:1.25px,color:#1e3a8a
    classDef worker fill:#f0fdfa,stroke:#2dd4bf,stroke-width:1.25px,color:#115e59
    classDef orch fill:#eff6ff,stroke:#3b82f6,stroke-width:1.25px,color:#1e3a8a
    classDef gate fill:#fffbeb,stroke:#f59e0b,stroke-width:1.25px,color:#78350f
    classDef stop fill:#fff1f2,stroke:#f43f5e,stroke-width:1.5px,color:#881337

    class SG_JSON config
    class PI_LOOP,PI_GUARD worker
    class AGY_LOOP,AGY_GUARD orch
    class CHECK,RULES gate
    class STOP stop

    style WORKER fill:#f8fafc,stroke:#99f6e4,stroke-width:1.25px,color:#115e59
    style ORCH fill:#f8fafc,stroke:#93c5fd,stroke-width:1.25px,color:#1e3a8a
    style GATE_PIPE fill:#fffdf7,stroke:#fcd34d,stroke-width:1.25px,color:#78350f
```

### 3. Role Partitioning

```mermaid
%%{init: {"theme": "base", "themeVariables": {"background": "#ffffff", "primaryColor": "#f8fafc", "primaryTextColor": "#0f172a", "primaryBorderColor": "#cbd5e1", "lineColor": "#64748b", "textColor": "#0f172a", "edgeLabelBackground": "#ffffff", "clusterBkg": "#f8fafc", "clusterBorder": "#cbd5e1", "fontFamily": "ui-sans-serif, -apple-system, BlinkMacSystemFont, Segoe UI, Inter, sans-serif", "fontSize": "13px"}, "flowchart": {"curve": "basis", "nodeSpacing": 30, "rankSpacing": 52, "padding": 16, "htmlLabels": true}}}%%
flowchart LR
    subgraph UNIFIED["Unified Skill Pool"]
        direction TB
        FIRST("<b>First-Party Skills</b><br/><small>~/.pi/agent/skills/</small>")
        THIRD("<b>Third-Party Skills</b><br/><small>~/.agents/skills/ (symlinked)</small>")
        PACK("<b>Package Skills</b><br/><small>ponytail/skills/</small>")
    end

    MANIFEST("<b>Role Manifest</b><br/><small>skill-profiles.json</small>")

    subgraph ROLES["Role Profiles"]
        direction TB
        ORCH("<b>orchestrator</b><br/><small>synthesis · architecture · audits · research</small>")
        BOTH("<b>both</b><br/><small>baseline · context · gates · UI proof</small>")
        WORK("<b>worker</b><br/><small>editing · builds · deploys · local CLI</small>")
    end

    subgraph TARGETS["Target Harnesses"]
        direction TB
        AGY_OUT(["<b>Antigravity agy · Gemini</b><br/><small>orchestrator + both</small>"])
        PI_OUT(["<b>pi.dev · DeepSeek</b><br/><small>full unified pool · worker focus</small>"])
    end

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

    classDef store fill:#ffffff,stroke:#cbd5e1,stroke-width:1.25px,color:#0f172a
    classDef config fill:#f8fafc,stroke:#64748b,stroke-width:1.5px,color:#0f172a
    classDef orch fill:#eff6ff,stroke:#3b82f6,stroke-width:1.25px,color:#1e3a8a
    classDef shared fill:#fffbeb,stroke:#f59e0b,stroke-width:1.25px,color:#78350f
    classDef worker fill:#f0fdfa,stroke:#14b8a6,stroke-width:1.25px,color:#115e59

    class FIRST,THIRD,PACK store
    class MANIFEST config
    class ORCH,AGY_OUT orch
    class BOTH shared
    class WORK,PI_OUT worker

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
| `scripts/bootstrap.sh` | Portable, idempotent bootstrapper resolving `$HOME` dynamically. |
| `scripts/sync-agy-skills.sh` | Generates `~/.gemini/config/skills.json` from `skill-profiles.json`. |
| `templates/skill-profiles.json` | Sanitized role manifest template using `$HOME` placeholders. |
| `templates/skills.json` | Sanitized Antigravity skills config template using `$HOME` placeholders. |
| `templates/state-guard.json` | Canonical shared `state-guard` regex and shell-cap primitive template. |

## Quickstart

1. Clone `~/.pi` and this repository on the target machine.
2. Restore third-party skills into `~/.agents/skills/` from `~/.agents/.skill-lock.json`.
3. Run `./scripts/bootstrap.sh` to create symlinks, update `~/.pi/.gitignore`, and generate `~/.gemini/config/skills.json`.
4. Verify the generated config with `jq . "$HOME/.gemini/config/skills.json"`.

See [docs/BOOTSTRAP.md](docs/BOOTSTRAP.md) for the full runbook.
