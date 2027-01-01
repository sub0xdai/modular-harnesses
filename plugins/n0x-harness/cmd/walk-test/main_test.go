package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func hasIssueContaining(issues []string, substr string) bool {
	for _, issue := range issues {
		if strings.Contains(issue, substr) {
			return true
		}
	}
	return false
}

func TestCheckPiTopLevelRuntimeIgnore(t *testing.T) {
	piDir := t.TempDir()
	knownDirs := []string{
		"sessions", "pi-fff", "web-search-cache", "install", "npm",
		"git", "bin", "pi-web-access", "skills", "prompts",
		"extensions", "primitives", "themes", "scripts",
	}
	for _, d := range knownDirs {
		if err := os.MkdirAll(filepath.Join(piDir, d), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	knownFiles := []string{
		"AGENTS.md", "APPEND_SYSTEM.md", "harness-map.md", "auth.json",
		"keybindings.json", "mcp.json", "model-router.json", "models.json",
		"models-store.json", "sandbox.json", "settings.json",
		"skill-profiles.json", "trust.json", "tsconfig.json",
	}
	for _, f := range knownFiles {
		mustWriteFile(t, filepath.Join(piDir, f), "{}\n")
	}

	if issues := checkPiTopLevel(piDir); len(issues) != 0 {
		t.Fatalf("expected 0 issues for known entries, got %v", issues)
	}

	mustWriteFile(t, filepath.Join(piDir, "rogue-file.txt"), "drift\n")
	if err := os.MkdirAll(filepath.Join(piDir, "rogue-dir"), 0o755); err != nil {
		t.Fatalf("mkdir rogue-dir: %v", err)
	}

	issues := checkPiTopLevel(piDir)
	if len(issues) != 2 {
		t.Fatalf("expected 2 unexpected entry issues, got %v", issues)
	}
	if !hasIssueContaining(issues, "rogue-dir") {
		t.Errorf("expected rogue-dir in issues, got %v", issues)
	}
	if !hasIssueContaining(issues, "rogue-file.txt") {
		t.Errorf("expected rogue-file.txt in issues, got %v", issues)
	}
}

func TestCheckSkillsIndex(t *testing.T) {
	piDir := t.TempDir()
	skillsDir := filepath.Join(piDir, "skills")
	mustWriteFile(t, filepath.Join(skillsDir, "alpha", "SKILL.md"), "# alpha\n")
	mustWriteFile(t, filepath.Join(skillsDir, "AGENTS.md"), strings.Join([]string{
		"| Skill | Invocation |",
		"|-------|------------|",
		"| `alpha` | `/skill:alpha` |",
	}, "\n"))

	if issues := checkSkillsIndex(piDir); len(issues) != 0 {
		t.Fatalf("expected clean skills index, got %v", issues)
	}

	mustWriteFile(t, filepath.Join(skillsDir, "beta", "SKILL.md"), "# beta\n")
	mustWriteFile(t, filepath.Join(skillsDir, "AGENTS.md"), strings.Join([]string{
		"| Skill | Invocation |",
		"|-------|------------|",
		"| `alpha` | `/skill:alpha` |",
		"| `ghost` | `/skill:ghost` |",
	}, "\n"))

	issues := checkSkillsIndex(piDir)
	if !hasIssueContaining(issues, "missing skill dir in skills/AGENTS.md: ghost") {
		t.Errorf("expected missing ghost skill issue, got %v", issues)
	}
	if !hasIssueContaining(issues, "unindexed skill dir: beta") {
		t.Errorf("expected unindexed beta skill issue, got %v", issues)
	}
}

func TestCheckPromptsIndex(t *testing.T) {
	piDir := t.TempDir()
	promptsDir := filepath.Join(piDir, "prompts")
	mustWriteFile(t, filepath.Join(promptsDir, "brainstorm.md"), "# brainstorm\n")
	mustWriteFile(t, filepath.Join(promptsDir, "AGENTS.md"), strings.Join([]string{
		"| Template | Invocation |",
		"|----------|------------|",
		"| `brainstorm` | `/brainstorm` |",
	}, "\n"))

	if issues := checkPromptsIndex(piDir); len(issues) != 0 {
		t.Fatalf("expected clean prompts index, got %v", issues)
	}

	mustWriteFile(t, filepath.Join(promptsDir, "orphan.md"), "# orphan\n")
	mustWriteFile(t, filepath.Join(promptsDir, "AGENTS.md"), strings.Join([]string{
		"| Template | Invocation |",
		"|----------|------------|",
		"| `brainstorm` | `/brainstorm` |",
		"| `missing-prompt` | `/missing-prompt` |",
	}, "\n"))

	issues := checkPromptsIndex(piDir)
	if !hasIssueContaining(issues, "missing prompt in prompts/AGENTS.md: missing-prompt") {
		t.Errorf("expected missing-prompt issue, got %v", issues)
	}
	if !hasIssueContaining(issues, "unindexed prompt: orphan.md") {
		t.Errorf("expected unindexed orphan.md issue, got %v", issues)
	}
}

func TestCheckThemesIndex(t *testing.T) {
	piDir := t.TempDir()
	themesDir := filepath.Join(piDir, "themes")
	mustWriteFile(t, filepath.Join(themesDir, "ink.json"), `{"name":"ink"}`)
	mustWriteFile(t, filepath.Join(themesDir, "AGENTS.md"), strings.Join([]string{
		"| Theme | Source | Notes |",
		"|-------|--------|-------|",
		"| `system` | built-in | default |",
		"| `ink` | `~/.pi/agent/themes/ink.json` | local |",
		"| `blackboard` | `pi-blackboard-theme` package | npm |",
	}, "\n"))

	if issues := checkThemesIndex(piDir); len(issues) != 0 {
		t.Fatalf("expected clean themes index, got %v", issues)
	}

	mustWriteFile(t, filepath.Join(themesDir, "stray.json"), `{"name":"stray"}`)
	mustWriteFile(t, filepath.Join(themesDir, "AGENTS.md"), strings.Join([]string{
		"| Theme | Source | Notes |",
		"|-------|--------|-------|",
		"| `system` | built-in | default |",
		"| `ink` | `~/.pi/agent/themes/ink.json` | local |",
		"| `ghost` | `~/.pi/agent/themes/ghost.json` | local |",
		"| `blackboard` | `pi-blackboard-theme` package | npm |",
	}, "\n"))

	issues := checkThemesIndex(piDir)
	if !hasIssueContaining(issues, "missing theme in themes/AGENTS.md: ghost.json") {
		t.Errorf("expected missing ghost.json issue, got %v", issues)
	}
	if !hasIssueContaining(issues, "unindexed theme: stray.json") {
		t.Errorf("expected unindexed stray.json issue, got %v", issues)
	}
}

func TestCheckSkillProfilesBidirectional(t *testing.T) {
	piDir := t.TempDir()
	srcOne := filepath.Join(piDir, "src-one")
	srcTwo := filepath.Join(piDir, "src-two")
	mustWriteFile(t, filepath.Join(srcOne, "alpha", "SKILL.md"), "# alpha\n")
	mustWriteFile(t, filepath.Join(srcTwo, "beta", "SKILL.md"), "# beta\n")

	clean := SkillProfiles{
		Sources: map[string]string{"one": srcOne, "two": srcTwo},
		Skills: map[string]SkillEntry{
			"alpha": {Source: "one", Role: "both"},
			"beta":  {Source: "two", Role: "worker"},
		},
	}
	raw, err := json.Marshal(clean)
	if err != nil {
		t.Fatalf("marshal clean profiles: %v", err)
	}
	mustWriteFile(t, filepath.Join(piDir, "skill-profiles.json"), string(raw))

	if issues := checkSkillProfiles(piDir); len(issues) != 0 {
		t.Fatalf("expected clean skill profiles, got %v", issues)
	}

	mustWriteFile(t, filepath.Join(srcTwo, "unlisted-disk", "SKILL.md"), "# unlisted\n")
	clean.Skills["ghost-listed"] = SkillEntry{Source: "one", Role: "worker"}
	dirtyRaw, err := json.Marshal(clean)
	if err != nil {
		t.Fatalf("marshal dirty profiles: %v", err)
	}
	mustWriteFile(t, filepath.Join(piDir, "skill-profiles.json"), string(dirtyRaw))

	issues := checkSkillProfiles(piDir)
	if !hasIssueContaining(issues, "missing SKILL.md for ghost-listed") {
		t.Errorf("expected missing SKILL.md issue for ghost-listed, got %v", issues)
	}
	if !hasIssueContaining(issues, "unlisted skill in skill-profiles.json (two): unlisted-disk") {
		t.Errorf("expected unlisted-disk issue, got %v", issues)
	}
}

func TestCheckGrokHarness(t *testing.T) {
	home := t.TempDir()
	if issues := checkGrokHarness(home); len(issues) != 0 {
		t.Fatalf("expected 0 issues when ~/.grok does not exist, got %v", issues)
	}

	grokDir := filepath.Join(home, ".grok")
	if err := os.MkdirAll(grokDir, 0o755); err != nil {
		t.Fatalf("mkdir .grok: %v", err)
	}
	missing := checkGrokHarness(home)
	if len(missing) != 3 {
		t.Fatalf("expected 3 missing-file issues, got %v", missing)
	}
	if !hasIssueContaining(missing, "00-orchestrator.md") {
		t.Errorf("expected missing 00-orchestrator.md issue, got %v", missing)
	}
	if !hasIssueContaining(missing, "state-guard.json") {
		t.Errorf("expected missing state-guard.json issue, got %v", missing)
	}
	if !hasIssueContaining(missing, "config.toml") {
		t.Errorf("expected missing config.toml issue, got %v", missing)
	}

	mustWriteFile(t, filepath.Join(grokDir, "rules", "00-orchestrator.md"), "# rules\n")
	mustWriteFile(t, filepath.Join(grokDir, "hooks", "state-guard.json"), "{invalid")
	mustWriteFile(t, filepath.Join(grokDir, "config.toml"), "model = \"grok\"\n")
	badJSON := checkGrokHarness(home)
	if len(badJSON) != 1 || !hasIssueContaining(badJSON, "invalid JSON") {
		t.Fatalf("expected 1 invalid JSON issue, got %v", badJSON)
	}

	mustWriteFile(t, filepath.Join(grokDir, "hooks", "state-guard.json"), `{"hooks":{}}`)
	if clean := checkGrokHarness(home); len(clean) != 0 {
		t.Fatalf("expected 0 issues for valid grok harness, got %v", clean)
	}
}

func mustChtimes(t *testing.T, path string, when time.Time) {
	t.Helper()
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
}

func TestCheckBinaryFreshness(t *testing.T) {
	home := t.TempDir()
	if issues := checkBinaryFreshness(home); len(issues) != 0 {
		t.Fatalf("expected 0 issues when plugin dir absent, got %v", issues)
	}

	pluginDir := filepath.Join(home, ".gemini", "config", "plugins", "n0x-harness")
	wtSrc := filepath.Join(pluginDir, "cmd", "walk-test", "main.go")
	wtTest := filepath.Join(pluginDir, "cmd", "walk-test", "main_test.go")
	wtBin := filepath.Join(pluginDir, "bin", "walk-test")
	mustWriteFile(t, wtSrc, "package main\n")
	mustWriteFile(t, wtTest, "package main\n")

	missing := checkBinaryFreshness(home)
	if !hasIssueContaining(missing, "missing compiled binary: walk-test") {
		t.Fatalf("expected missing binary issue, got %v", missing)
	}

	now := time.Now().Truncate(time.Second)
	mustWriteFile(t, wtBin, "bin")
	mustChtimes(t, wtSrc, now.Add(-10*time.Second))
	mustChtimes(t, wtBin, now)
	mustChtimes(t, wtTest, now.Add(10*time.Second))

	if clean := checkBinaryFreshness(home); len(clean) != 0 {
		t.Fatalf("expected fresh binary ignoring *_test.go, got %v", clean)
	}

	mustChtimes(t, wtSrc, now.Add(20*time.Second))
	stale := checkBinaryFreshness(home)
	want := "stale binary walk-test: rebuild from cmd/walk-test/main.go"
	if !hasIssueContaining(stale, want) {
		t.Fatalf("expected %q, got %v", want, stale)
	}
}

func writeSyncedSkillsFixture(t *testing.T, home string) (string, string) {
	t.Helper()
	piSkills := filepath.Join(home, ".pi", "agent", "skills")
	agentsSkills := filepath.Join(home, ".agents", "skills")
	prof := SkillProfiles{
		Sources: map[string]string{"pi": piSkills, "agents": agentsSkills},
		Skills: map[string]SkillEntry{
			"orch-pi":     {Source: "pi", Role: "orchestrator"},
			"both-agents": {Source: "agents", Role: "both"},
			"work-agents": {Source: "agents", Role: "worker"},
			"work-pi":     {Source: "pi", Role: "worker"},
		},
	}
	profRaw, err := json.Marshal(prof)
	if err != nil {
		t.Fatalf("marshal profiles: %v", err)
	}
	mustWriteFile(t, filepath.Join(home, ".pi", "agent", "skill-profiles.json"), string(profRaw))

	agyCfg := agySkillsConfig{
		Exclude: []string{"work-agents", "work-pi"},
		Entries: []agySkillEntry{
			{Path: piSkills, IncludeOnly: []string{"orch-pi"}},
			{Path: agentsSkills, IncludeOnly: []string{"both-agents"}},
		},
	}
	agyRaw, err := json.Marshal(agyCfg)
	if err != nil {
		t.Fatalf("marshal agy skills: %v", err)
	}
	mustWriteFile(t, filepath.Join(home, ".gemini", "config", "skills.json"), string(agyRaw))

	piSet := piSettingsConfig{
		Skills: []string{
			"!~/.agents/skills/**",
			"+~/.agents/skills/both-agents/SKILL.md",
			"+~/.agents/skills/work-agents/SKILL.md",
			"-skills/orch-pi/SKILL.md",
		},
	}
	piRaw, err := json.Marshal(piSet)
	if err != nil {
		t.Fatalf("marshal pi settings: %v", err)
	}
	mustWriteFile(t, filepath.Join(home, ".pi", "agent", "settings.json"), string(piRaw))

	grokCfg := strings.Join([]string{
		"[skills]",
		"ignore = [",
		`    "` + filepath.Join(agentsSkills, "work-agents") + `",`,
		`    "` + filepath.Join(piSkills, "work-pi") + `",`,
		"]",
	}, "\n")
	mustWriteFile(t, filepath.Join(home, ".grok", "config.toml"), grokCfg)
	return piSkills, agentsSkills
}

func TestCheckGeneratedSkills(t *testing.T) {
	home := t.TempDir()
	piSkills, agentsSkills := writeSyncedSkillsFixture(t, home)
	if clean := checkGeneratedSkills(home); len(clean) != 0 {
		t.Fatalf("expected 0 issues for synced configs, got %v", clean)
	}

	driftedAgy := agySkillsConfig{
		Exclude: []string{"work-agents"},
		Entries: []agySkillEntry{
			{Path: piSkills, IncludeOnly: []string{}},
			{Path: agentsSkills, IncludeOnly: []string{"both-agents"}},
		},
	}
	raw, err := json.Marshal(driftedAgy)
	if err != nil {
		t.Fatalf("marshal drifted agy: %v", err)
	}
	mustWriteFile(t, filepath.Join(home, ".gemini", "config", "skills.json"), string(raw))

	driftedPi := piSettingsConfig{
		Skills: []string{
			"!~/.agents/skills/**",
			"+~/.agents/skills/work-agents/SKILL.md",
			"-skills/orch-pi/SKILL.md",
		},
	}
	piRaw, err := json.Marshal(driftedPi)
	if err != nil {
		t.Fatalf("marshal drifted pi: %v", err)
	}
	mustWriteFile(t, filepath.Join(home, ".pi", "agent", "settings.json"), string(piRaw))

	mustWriteFile(t, filepath.Join(home, ".grok", "config.toml"), "[skills]\nignore = []\n")

	issues := checkGeneratedSkills(home)
	if !hasIssueContaining(issues, "skills.json drift: missing orchestrator skill orch-pi") {
		t.Errorf("expected missing orch-pi in skills.json, got %v", issues)
	}
	if !hasIssueContaining(issues, "skills.json drift: worker skill work-pi missing") {
		t.Errorf("expected missing work-pi exclude in skills.json, got %v", issues)
	}
	if !hasIssueContaining(issues, "settings.json drift: missing +~/.agents/skills/both-agents") {
		t.Errorf("expected missing both-agents in settings.json, got %v", issues)
	}
	if !hasIssueContaining(issues, "grok config.toml drift: worker skill work-agents missing") {
		t.Errorf("expected missing work-agents in grok config.toml, got %v", issues)
	}
}

func TestCheckMirrorParity(t *testing.T) {
	home := t.TempDir()
	if issues := checkMirrorParity(home); len(issues) != 0 {
		t.Fatalf("expected 0 issues when modular-harnesses absent, got %v", issues)
	}

	live := filepath.Join(home, ".pi", "agent", "primitives", "state-guard.json")
	mirror := filepath.Join(home, "modular-harnesses", "templates", "state-guard.json")
	mustWriteFile(t, live, `{"version":1}`+"\n")
	mustWriteFile(t, mirror, `{"version":1}`+"\n")

	if clean := checkMirrorParity(home); len(clean) != 0 {
		t.Fatalf("expected 0 issues when files identical, got %v", clean)
	}

	mustWriteFile(t, mirror, `{"version":2}`+"\n")
	issues := checkMirrorParity(home)
	want := "mirror drift: state-guard.json differs from modular-harnesses"
	if !hasIssueContaining(issues, want) {
		t.Fatalf("expected %q, got %v", want, issues)
	}
}
