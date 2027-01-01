package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type binaryPair struct {
	name   string
	cmdRel string
}

type agySkillEntry struct {
	Path        string   `json:"path"`
	IncludeOnly []string `json:"include_only"`
}

type agySkillsConfig struct {
	Exclude []string        `json:"exclude"`
	Entries []agySkillEntry `json:"entries"`
}

type piSettingsConfig struct {
	Skills []string `json:"skills"`
}

type mirrorPair struct {
	label  string
	live   string
	mirror string
}

type SkillEntry struct {
	Source string `json:"source"`
	Role   string `json:"role"`
}

type SkillProfiles struct {
	Sources map[string]string     `json:"sources"`
	Skills  map[string]SkillEntry `json:"skills"`
}

var (
	tableCellRe = regexp.MustCompile("`([^`]+)`")
	errBadPath  = errors.New("walk-test: empty or non-absolute path")

	piRuntimeIgnore = map[string]bool{
		"AGENTS.md":           true,
		"APPEND_SYSTEM.md":    true,
		"auth.json":           true,
		"bin":                 true,
		"crashes.json":        true,
		"extensions":          true,
		"git":                 true,
		"harness-map.md":      true,
		"install":             true,
		"keybindings.json":    true,
		"mcp.json":            true,
		"model-router.json":   true,
		"models-store.json":   true,
		"models.json":         true,
		"npm":                 true,
		"pi-fff":              true,
		"pi-web-access":       true,
		"primitives":          true,
		"prompts":             true,
		"sandbox.json":        true,
		"scripts":             true,
		"sessions":            true,
		"settings.json":       true,
		"skill-profiles.json": true,
		"skills":              true,
		"themes":              true,
		"trust.json":          true,
		"tsconfig.json":       true,
		"web-search-cache":    true,
	}
)

func assertAbsDir(path string) error {
	if path == "" || !filepath.IsAbs(path) {
		return errBadPath
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("walk-test: not a directory: %s", path)
	}
	return nil
}

func extractTableRows(mdPath string) ([][]string, error) {
	if mdPath == "" {
		return nil, errBadPath
	}
	if !filepath.IsAbs(mdPath) {
		return nil, errBadPath
	}
	raw, err := os.ReadFile(mdPath)
	if err != nil {
		return nil, err
	}
	rows := [][]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "|") {
			continue
		}
		cells := strings.Split(trimmed, "|")
		if len(cells) < 3 {
			continue
		}
		rows = append(rows, cells[1:len(cells)-1])
	}
	return rows, nil
}

func extractTablePaths(mdPath string, col int) ([]string, error) {
	if mdPath == "" || col < 0 {
		return nil, errBadPath
	}
	rows, err := extractTableRows(mdPath)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, cells := range rows {
		if len(cells) <= col {
			continue
		}
		m := tableCellRe.FindStringSubmatch(cells[col])
		if len(m) == 2 {
			out = append(out, m[1])
		}
	}
	return out, nil
}

func checkProjectsRouter(home string) []string {
	dir := filepath.Join(home, "1-projects")
	router := filepath.Join(dir, "AGENTS.md")
	if err := assertAbsDir(dir); err != nil {
		return []string{err.Error()}
	}
	listed, err := extractTablePaths(router, 0)
	if err != nil {
		return []string{fmt.Sprintf("projects-router: %v", err)}
	}
	docs, err := extractTablePaths(router, 1)
	if err != nil {
		return []string{fmt.Sprintf("projects-router docs: %v", err)}
	}
	issues := []string{}
	seen := map[string]bool{}
	for _, rel := range listed {
		name := strings.TrimSuffix(rel, "/")
		seen[name] = true
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			issues = append(issues, fmt.Sprintf("missing project in 1-projects/AGENTS.md: %s", rel))
		}
	}
	for _, rel := range docs {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			issues = append(issues, fmt.Sprintf("missing entry doc in 1-projects/AGENTS.md: %s", rel))
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return append(issues, err.Error())
	}
	unlisted := []string{}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || seen[e.Name()] {
			continue
		}
		unlisted = append(unlisted, e.Name())
	}
	if len(unlisted) > 0 {
		sort.Strings(unlisted)
		issues = append(issues, fmt.Sprintf(
			"unlisted dirs in 1-projects/ (%d): %s",
			len(unlisted), strings.Join(unlisted, ", "),
		))
	}
	return issues
}

func checkPiTopLevel(piDir string) []string {
	if err := assertAbsDir(piDir); err != nil {
		return []string{err.Error()}
	}
	entries, err := os.ReadDir(piDir)
	if err != nil {
		return []string{err.Error()}
	}
	unexpected := []string{}
	for _, e := range entries {
		if !piRuntimeIgnore[e.Name()] {
			unexpected = append(unexpected, e.Name())
		}
	}
	sort.Strings(unexpected)
	issues := make([]string, 0, len(unexpected))
	for _, name := range unexpected {
		issues = append(issues, fmt.Sprintf("unexpected entry in ~/.pi/agent/: %s", name))
	}
	return issues
}

func checkPiAuthoredTree(home string) []string {
	piDir := filepath.Join(home, ".pi", "agent")
	if err := assertAbsDir(piDir); err != nil {
		return []string{err.Error()}
	}
	issues := []string{}
	children, err := extractTablePaths(filepath.Join(piDir, "AGENTS.md"), 0)
	if err != nil {
		issues = append(issues, fmt.Sprintf("pi root AGENTS.md: %v", err))
	}
	for _, rel := range children {
		if strings.HasPrefix(rel, "~") || !strings.HasSuffix(rel, "AGENTS.md") {
			continue
		}
		if _, err := os.Stat(filepath.Join(piDir, rel)); err != nil {
			issues = append(issues, fmt.Sprintf("missing child DOX: %s", rel))
		}
	}
	issues = append(issues, checkPiTopLevel(piDir)...)
	issues = append(issues, checkPrimitives(piDir)...)
	issues = append(issues, checkExtensions(piDir)...)
	issues = append(issues, checkSkillsIndex(piDir)...)
	issues = append(issues, checkPromptsIndex(piDir)...)
	issues = append(issues, checkThemesIndex(piDir)...)
	issues = append(issues, checkSkillProfiles(piDir)...)
	return issues
}

func checkPrimitives(piDir string) []string {
	primDir := filepath.Join(piDir, "primitives")
	listed, err := extractTablePaths(filepath.Join(primDir, "AGENTS.md"), 0)
	if err != nil {
		return []string{fmt.Sprintf("primitives/AGENTS.md: %v", err)}
	}
	issues := []string{}
	indexed := map[string]bool{}
	for _, name := range listed {
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		indexed[name] = true
		full := filepath.Join(primDir, name)
		raw, err := os.ReadFile(full)
		if err != nil {
			issues = append(issues, fmt.Sprintf("missing primitive: %s", name))
			continue
		}
		if !json.Valid(raw) {
			issues = append(issues, fmt.Sprintf("invalid JSON primitive: %s", name))
		}
	}
	entries, err := os.ReadDir(primDir)
	if err != nil {
		return append(issues, err.Error())
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || indexed[e.Name()] {
			continue
		}
		issues = append(issues, fmt.Sprintf("unindexed primitive: %s", e.Name()))
	}
	return issues
}

func checkExtensions(piDir string) []string {
	extDir := filepath.Join(piDir, "extensions")
	listed, err := extractTablePaths(filepath.Join(extDir, "AGENTS.md"), 0)
	if err != nil {
		return []string{fmt.Sprintf("extensions/AGENTS.md: %v", err)}
	}
	issues := []string{}
	indexed := map[string]bool{}
	for _, rel := range listed {
		if !strings.HasSuffix(rel, ".ts") {
			continue
		}
		indexed[rel] = true
		if _, err := os.Stat(filepath.Join(extDir, rel)); err != nil {
			issues = append(issues, fmt.Sprintf("missing extension in index: %s", rel))
		}
	}
	entries, err := os.ReadDir(extDir)
	if err != nil {
		return append(issues, err.Error())
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			cand := filepath.Join(name, "index.ts")
			if _, err := os.Stat(filepath.Join(extDir, cand)); err == nil && !indexed[cand] {
				issues = append(issues, fmt.Sprintf("unindexed extension dir: %s", cand))
			}
			continue
		}
		if strings.HasSuffix(name, ".ts") && !indexed[name] {
			issues = append(issues, fmt.Sprintf("unindexed extension: %s", name))
		}
	}
	return issues
}

func checkSkillsIndex(piDir string) []string {
	skillsDir := filepath.Join(piDir, "skills")
	if err := assertAbsDir(skillsDir); err != nil {
		return []string{err.Error()}
	}
	listed, err := extractTablePaths(filepath.Join(skillsDir, "AGENTS.md"), 0)
	if err != nil {
		return []string{fmt.Sprintf("skills/AGENTS.md: %v", err)}
	}
	issues := []string{}
	indexed := map[string]bool{}
	for _, raw := range listed {
		name := strings.TrimSuffix(raw, "/")
		indexed[name] = true
		info, err := os.Stat(filepath.Join(skillsDir, name))
		if err != nil || !info.IsDir() {
			issues = append(issues, fmt.Sprintf("missing skill dir in skills/AGENTS.md: %s", name))
		}
	}
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return append(issues, err.Error())
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || indexed[e.Name()] {
			continue
		}
		issues = append(issues, fmt.Sprintf("unindexed skill dir: %s", e.Name()))
	}
	return issues
}

func checkPromptsIndex(piDir string) []string {
	promptsDir := filepath.Join(piDir, "prompts")
	if err := assertAbsDir(promptsDir); err != nil {
		return []string{err.Error()}
	}
	listed, err := extractTablePaths(filepath.Join(promptsDir, "AGENTS.md"), 0)
	if err != nil {
		return []string{fmt.Sprintf("prompts/AGENTS.md: %v", err)}
	}
	issues := []string{}
	indexed := map[string]bool{}
	for _, raw := range listed {
		name := strings.TrimSuffix(raw, ".md")
		indexed[name] = true
		if _, err := os.Stat(filepath.Join(promptsDir, name+".md")); err != nil {
			issues = append(issues, fmt.Sprintf("missing prompt in prompts/AGENTS.md: %s", name))
		}
	}
	entries, err := os.ReadDir(promptsDir)
	if err != nil {
		return append(issues, err.Error())
	}
	for _, e := range entries {
		if e.IsDir() || e.Name() == "AGENTS.md" || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		stem := strings.TrimSuffix(e.Name(), ".md")
		if !indexed[stem] {
			issues = append(issues, fmt.Sprintf("unindexed prompt: %s", e.Name()))
		}
	}
	return issues
}

func isExternalThemeSource(source string) bool {
	s := strings.ToLower(source)
	return strings.Contains(s, "package") ||
		strings.Contains(s, "built-in") ||
		strings.Contains(s, "builtin")
}

func checkThemesIndex(piDir string) []string {
	themesDir := filepath.Join(piDir, "themes")
	if err := assertAbsDir(themesDir); err != nil {
		return []string{err.Error()}
	}
	rows, err := extractTableRows(filepath.Join(themesDir, "AGENTS.md"))
	if err != nil {
		return []string{fmt.Sprintf("themes/AGENTS.md: %v", err)}
	}
	issues := []string{}
	indexed := map[string]bool{}
	for _, cells := range rows {
		m := tableCellRe.FindStringSubmatch(cells[0])
		if len(m) != 2 {
			continue
		}
		name := strings.TrimSuffix(m[1], ".json")
		indexed[name] = true
		source := ""
		if len(cells) > 1 {
			source = cells[1]
		}
		if isExternalThemeSource(source) {
			continue
		}
		full := filepath.Join(themesDir, name+".json")
		raw, err := os.ReadFile(full)
		if err != nil {
			issues = append(issues, fmt.Sprintf("missing theme in themes/AGENTS.md: %s.json", name))
			continue
		}
		if !json.Valid(raw) {
			issues = append(issues, fmt.Sprintf("invalid JSON theme: %s.json", name))
		}
	}
	entries, err := os.ReadDir(themesDir)
	if err != nil {
		return append(issues, err.Error())
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		stem := strings.TrimSuffix(e.Name(), ".json")
		if !indexed[stem] {
			issues = append(issues, fmt.Sprintf("unindexed theme: %s", e.Name()))
		}
	}
	return issues
}

func checkListedSkills(prof SkillProfiles) []string {
	issues := []string{}
	names := make([]string, 0, len(prof.Skills))
	for k := range prof.Skills {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		entry := prof.Skills[name]
		srcDir, ok := prof.Sources[entry.Source]
		if !ok {
			issues = append(issues, fmt.Sprintf("unknown source %q for skill %s", entry.Source, name))
			continue
		}
		skillFile := filepath.Join(srcDir, name, "SKILL.md")
		if _, err := os.Stat(skillFile); err != nil {
			issues = append(issues, fmt.Sprintf("missing SKILL.md for %s: %s", name, skillFile))
		}
	}
	return issues
}

func checkSourceSkillDirs(prof SkillProfiles) []string {
	issues := []string{}
	srcNames := make([]string, 0, len(prof.Sources))
	for k := range prof.Sources {
		srcNames = append(srcNames, k)
	}
	sort.Strings(srcNames)
	for _, srcName := range srcNames {
		srcDir := prof.Sources[srcName]
		entries, err := os.ReadDir(srcDir)
		if err != nil {
			issues = append(issues, fmt.Sprintf("skill-profiles source %s: %v", srcName, err))
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			info, err := os.Stat(filepath.Join(srcDir, name))
			if err != nil || !info.IsDir() {
				continue
			}
			if _, err := os.Stat(filepath.Join(srcDir, name, "SKILL.md")); err != nil {
				continue
			}
			if _, ok := prof.Skills[name]; !ok {
				issues = append(
					issues,
					fmt.Sprintf("unlisted skill in skill-profiles.json (%s): %s", srcName, name),
				)
			}
		}
	}
	return issues
}

func checkSkillProfiles(piDir string) []string {
	if err := assertAbsDir(piDir); err != nil {
		return []string{err.Error()}
	}
	raw, err := os.ReadFile(filepath.Join(piDir, "skill-profiles.json"))
	if err != nil {
		return []string{fmt.Sprintf("skill-profiles.json: %v", err)}
	}
	var prof SkillProfiles
	if err := json.Unmarshal(raw, &prof); err != nil {
		return []string{fmt.Sprintf("invalid skill-profiles.json: %v", err)}
	}
	issues := checkListedSkills(prof)
	issues = append(issues, checkSourceSkillDirs(prof)...)
	return issues
}

func checkGrokHarness(home string) []string {
	if home == "" {
		return []string{errBadPath.Error()}
	}
	if !filepath.IsAbs(home) {
		return []string{errBadPath.Error()}
	}
	grokDir := filepath.Join(home, ".grok")
	info, err := os.Stat(grokDir)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}
	}
	if err != nil {
		return []string{fmt.Sprintf("grok harness: %v", err)}
	}
	if !info.IsDir() {
		return []string{fmt.Sprintf("grok harness: not a directory: %s", grokDir)}
	}
	issues := []string{}
	rulePath := filepath.Join(grokDir, "rules", "00-orchestrator.md")
	if st, err := os.Stat(rulePath); err != nil || st.IsDir() {
		issues = append(issues, "missing grok rule: ~/.grok/rules/00-orchestrator.md")
	}
	hookPath := filepath.Join(grokDir, "hooks", "state-guard.json")
	raw, err := os.ReadFile(hookPath)
	if err != nil {
		issues = append(issues, "missing grok hook config: ~/.grok/hooks/state-guard.json")
	} else if !json.Valid(raw) {
		issues = append(issues, "invalid JSON in grok hook config: ~/.grok/hooks/state-guard.json")
	}
	cfgPath := filepath.Join(grokDir, "config.toml")
	if st, err := os.Stat(cfgPath); err != nil || st.IsDir() {
		issues = append(issues, "missing grok config: ~/.grok/config.toml")
	}
	return issues
}

func checkOneBinaryFreshness(pluginDir string, pair binaryPair) []string {
	cmdDir := filepath.Join(pluginDir, pair.cmdRel)
	cmdInfo, err := os.Stat(cmdDir)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}
	}
	if err != nil {
		return []string{fmt.Sprintf("stat cmd dir %s: %v", pair.cmdRel, err)}
	}
	if !cmdInfo.IsDir() {
		return []string{}
	}
	binPath := filepath.Join(pluginDir, "bin", pair.name)
	binInfo, err := os.Stat(binPath)
	if errors.Is(err, os.ErrNotExist) {
		return []string{"missing compiled binary: " + pair.name}
	}
	if err != nil {
		return []string{fmt.Sprintf("stat binary %s: %v", pair.name, err)}
	}
	entries, err := os.ReadDir(cmdDir)
	if err != nil {
		return []string{fmt.Sprintf("read cmd dir %s: %v", pair.cmdRel, err)}
	}
	issues := []string{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		srcPath := filepath.Join(cmdDir, name)
		srcInfo, err := os.Stat(srcPath)
		if err != nil {
			issues = append(issues, fmt.Sprintf("stat source %s: %v", srcPath, err))
			continue
		}
		if srcInfo.IsDir() {
			continue
		}
		if srcInfo.ModTime().After(binInfo.ModTime()) {
			relSrc := filepath.Join(pair.cmdRel, name)
			issues = append(issues, "stale binary "+pair.name+": rebuild from "+relSrc)
		}
	}
	return issues
}

func checkBinaryFreshness(home string) []string {
	if home == "" {
		return []string{errBadPath.Error()}
	}
	if !filepath.IsAbs(home) {
		return []string{errBadPath.Error()}
	}
	pluginDir := filepath.Join(home, ".gemini", "config", "plugins", "n0x-harness")
	info, err := os.Stat(pluginDir)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}
	}
	if err != nil {
		return []string{fmt.Sprintf("binary freshness: %v", err)}
	}
	if !info.IsDir() {
		return []string{fmt.Sprintf("binary freshness: not a directory: %s", pluginDir)}
	}
	pairs := []binaryPair{
		{name: "state-guard", cmdRel: filepath.Join("cmd", "state-guard")},
		{name: "walk-test", cmdRel: filepath.Join("cmd", "walk-test")},
	}
	issues := []string{}
	for _, pair := range pairs {
		issues = append(issues, checkOneBinaryFreshness(pluginDir, pair)...)
	}
	return issues
}

func sortedSkillNames(skills map[string]SkillEntry) []string {
	names := make([]string, 0, len(skills))
	for k := range skills {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

func checkAgySkillsConfig(home string, prof SkillProfiles, names []string) []string {
	cfgPath := filepath.Join(home, ".gemini", "config", "skills.json")
	raw, err := os.ReadFile(cfgPath)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}
	}
	if err != nil {
		return []string{fmt.Sprintf("agy skills.json: %v", err)}
	}
	var cfg agySkillsConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return []string{fmt.Sprintf("invalid ~/.gemini/config/skills.json: %v", err)}
	}
	excluded := make(map[string]bool, len(cfg.Exclude))
	for _, name := range cfg.Exclude {
		excluded[name] = true
	}
	byPath := make(map[string]map[string]bool, len(cfg.Entries))
	for _, entry := range cfg.Entries {
		clean := filepath.Clean(entry.Path)
		set, ok := byPath[clean]
		if !ok {
			set = make(map[string]bool, len(entry.IncludeOnly))
			byPath[clean] = set
		}
		for _, name := range entry.IncludeOnly {
			set[name] = true
		}
	}
	issues := []string{}
	for _, name := range names {
		entry := prof.Skills[name]
		if entry.Role == "worker" {
			if !excluded[name] {
				msg := fmt.Sprintf("skills.json drift: worker skill %s missing from exclude", name)
				issues = append(issues, msg)
			}
			continue
		}
		if entry.Role != "orchestrator" && entry.Role != "both" {
			continue
		}
		srcDir, ok := prof.Sources[entry.Source]
		if !ok {
			continue
		}
		incSet := byPath[filepath.Clean(srcDir)]
		if !incSet[name] {
			msg := fmt.Sprintf("skills.json drift: missing %s skill %s", entry.Role, name)
			issues = append(issues, msg)
		}
	}
	return issues
}

func checkPiSettingsSkills(home string, prof SkillProfiles, names []string) []string {
	cfgPath := filepath.Join(home, ".pi", "agent", "settings.json")
	raw, err := os.ReadFile(cfgPath)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}
	}
	if err != nil {
		return []string{fmt.Sprintf("pi settings.json: %v", err)}
	}
	var cfg piSettingsConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return []string{fmt.Sprintf("invalid ~/.pi/agent/settings.json: %v", err)}
	}
	skillSet := make(map[string]bool, len(cfg.Skills))
	for _, s := range cfg.Skills {
		skillSet[s] = true
	}
	issues := []string{}
	if !skillSet["!~/.agents/skills/**"] {
		issues = append(issues, "settings.json drift: missing !~/.agents/skills/**")
	}
	for _, name := range names {
		entry := prof.Skills[name]
		if entry.Source == "agents" && (entry.Role == "worker" || entry.Role == "both") {
			want := "+~/.agents/skills/" + name + "/SKILL.md"
			if !skillSet[want] {
				issues = append(issues, fmt.Sprintf("settings.json drift: missing %s", want))
			}
		}
		if entry.Source == "pi" && entry.Role == "orchestrator" {
			want := "-skills/" + name + "/SKILL.md"
			if !skillSet[want] {
				issues = append(issues, fmt.Sprintf("settings.json drift: missing %s", want))
			}
		}
	}
	return issues
}

func checkGrokConfigSkills(home string, prof SkillProfiles, names []string) []string {
	cfgPath := filepath.Join(home, ".grok", "config.toml")
	raw, err := os.ReadFile(cfgPath)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}
	}
	if err != nil {
		return []string{fmt.Sprintf("grok config.toml: %v", err)}
	}
	text := string(raw)
	issues := []string{}
	for _, name := range names {
		entry := prof.Skills[name]
		if entry.Role != "worker" {
			continue
		}
		srcDir, ok := prof.Sources[entry.Source]
		if !ok {
			continue
		}
		target := filepath.Join(srcDir, name)
		if !strings.Contains(text, target) {
			msg := fmt.Sprintf("grok config.toml drift: worker skill %s missing", name)
			issues = append(issues, msg)
		}
	}
	return issues
}

func checkGeneratedSkills(home string) []string {
	if home == "" {
		return []string{errBadPath.Error()}
	}
	if !filepath.IsAbs(home) {
		return []string{errBadPath.Error()}
	}
	profPath := filepath.Join(home, ".pi", "agent", "skill-profiles.json")
	raw, err := os.ReadFile(profPath)
	if err != nil {
		return []string{}
	}
	var prof SkillProfiles
	if err := json.Unmarshal(raw, &prof); err != nil {
		return []string{}
	}
	names := sortedSkillNames(prof.Skills)
	issues := []string{}
	issues = append(issues, checkAgySkillsConfig(home, prof, names)...)
	issues = append(issues, checkPiSettingsSkills(home, prof, names)...)
	issues = append(issues, checkGrokConfigSkills(home, prof, names)...)
	return issues
}

func checkMirrorPair(pair mirrorPair) []string {
	liveRaw, err := os.ReadFile(pair.live)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}
	}
	if err != nil {
		return []string{fmt.Sprintf("mirror parity read %s: %v", pair.label, err)}
	}
	mirrorRaw, err := os.ReadFile(pair.mirror)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}
	}
	if err != nil {
		return []string{fmt.Sprintf("mirror parity read %s: %v", pair.label, err)}
	}
	if !bytes.Equal(liveRaw, mirrorRaw) {
		msg := fmt.Sprintf("mirror drift: %s differs from modular-harnesses", pair.label)
		return []string{msg}
	}
	return []string{}
}

func checkMirrorParity(home string) []string {
	if home == "" {
		return []string{errBadPath.Error()}
	}
	if !filepath.IsAbs(home) {
		return []string{errBadPath.Error()}
	}
	mhDir := filepath.Join(home, "modular-harnesses")
	info, err := os.Stat(mhDir)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}
	}
	if err != nil {
		return []string{fmt.Sprintf("mirror parity: %v", err)}
	}
	if !info.IsDir() {
		return []string{fmt.Sprintf("mirror parity: not a directory: %s", mhDir)}
	}
	piDir := filepath.Join(home, ".pi", "agent")
	pairs := []mirrorPair{
		{
			label:  "state-guard.json",
			live:   filepath.Join(piDir, "primitives", "state-guard.json"),
			mirror: filepath.Join(mhDir, "templates", "state-guard.json"),
		},
		{
			label:  "sync-agy-skills.sh",
			live:   filepath.Join(piDir, "scripts", "sync-agy-skills.sh"),
			mirror: filepath.Join(mhDir, "scripts", "sync-agy-skills.sh"),
		},
		{
			label:  "sync-grok-skills.sh",
			live:   filepath.Join(piDir, "scripts", "sync-grok-skills.sh"),
			mirror: filepath.Join(mhDir, "scripts", "sync-grok-skills.sh"),
		},
	}
	pluginDir := filepath.Join(home, ".gemini", "config", "plugins", "n0x-harness")
	if pInfo, err := os.Stat(pluginDir); err == nil && pInfo.IsDir() {
		mhPlug := filepath.Join(mhDir, "plugins", "n0x-harness")
		pairs = append(pairs,
			mirrorPair{
				label:  "n0x-harness/cmd/state-guard/main.go",
				live:   filepath.Join(pluginDir, "cmd", "state-guard", "main.go"),
				mirror: filepath.Join(mhPlug, "cmd", "state-guard", "main.go"),
			},
			mirrorPair{
				label:  "n0x-harness/cmd/walk-test/main.go",
				live:   filepath.Join(pluginDir, "cmd", "walk-test", "main.go"),
				mirror: filepath.Join(mhPlug, "cmd", "walk-test", "main.go"),
			},
		)
	}
	issues := []string{}
	for _, pair := range pairs {
		issues = append(issues, checkMirrorPair(pair)...)
	}
	return issues
}

func main() {
	strict := flag.Bool("strict", false, "exit non-zero when drift is detected")
	flag.Parse()

	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		fmt.Fprintf(os.Stderr, "walk-test: cannot resolve home dir: %v\n", err)
		os.Exit(1)
	}

	issues := []string{}
	issues = append(issues, checkProjectsRouter(home)...)
	issues = append(issues, checkPiAuthoredTree(home)...)
	issues = append(issues, checkGrokHarness(home)...)
	issues = append(issues, checkBinaryFreshness(home)...)
	issues = append(issues, checkGeneratedSkills(home)...)
	issues = append(issues, checkMirrorParity(home)...)

	if len(issues) == 0 {
		fmt.Println("walk-test: clean (0 drift findings)")
		return
	}
	fmt.Fprintf(os.Stderr, "walk-test: %d drift finding(s):\n", len(issues))
	for _, issue := range issues {
		fmt.Fprintf(os.Stderr, "  - %s\n", issue)
	}
	if *strict {
		os.Exit(1)
	}
}
