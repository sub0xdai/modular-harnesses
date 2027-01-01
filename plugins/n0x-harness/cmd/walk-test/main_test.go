package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
