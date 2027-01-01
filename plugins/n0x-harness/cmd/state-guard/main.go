package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

type ToolCall struct {
	ID   string         `json:"id"`
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

type HookInput struct {
	ConversationID     string   `json:"conversationId"`
	HookEventName      string   `json:"hookEventName"`
	Cwd                string   `json:"cwd"`
	ToolCall           ToolCall `json:"toolCall"`
	Error              string   `json:"error"`
	TerminationReason  string   `json:"terminationReason"`
	ContinuationActive bool     `json:"continuationActive"`
}

type GrokHookInput struct {
	SessionID      string         `json:"sessionId"`
	HookEventName  string         `json:"hookEventName"`
	HookEventSnake string         `json:"hook_event_name"`
	Cwd            string         `json:"cwd"`
	WorkspaceRoot  string         `json:"workspaceRoot"`
	ToolUseID      string         `json:"toolUseId"`
	ToolName       string         `json:"toolName"`
	ResolvedPath   string         `json:"resolvedPath"`
	ToolInput      map[string]any `json:"toolInput"`
	StopHookActive bool           `json:"stopHookActive"`
	Reason         string         `json:"reason"`
}

type PreToolOutput struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason,omitempty"`
}

type PostToolOutput struct {
	OverwriteResult string `json:"overwriteResult,omitempty"`
}

type GrokPostOutput struct {
	Decision string `json:"decision,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

type StopOutput struct {
	Decision string `json:"decision,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

type GateViolation struct {
	Rule    string `json:"rule"`
	Line    int    `json:"line"`
	Message string `json:"message"`
}

type GuardRulesFile struct {
	RunCommand    string   `json:"runCommand"`
	TestOnly      string   `json:"testOnly"`
	VerifyCommand string   `json:"verifyCommand"`
	RuntimeSuffix string   `json:"runtimeSuffix"`
	GatedSuffix   string   `json:"gatedSuffix"`
	InPlaceEdit   string   `json:"inPlaceEdit"`
	PageVerb      string   `json:"pageVerb"`
	TempPrefixes  []string `json:"tempPrefixes"`
	MaxShellGated int      `json:"maxShellGated"`
}

type CompiledRules struct {
	runCmd        *regexp.Regexp
	testOnly      *regexp.Regexp
	verifyCmd     *regexp.Regexp
	runtimeSuffix *regexp.Regexp
	gatedSuffix   *regexp.Regexp
	inPlaceEdit   *regexp.Regexp
	pageVerb      *regexp.Regexp
	tempPrefixes  []string
	maxShellGated int
}

type SessionState struct {
	Read       map[string]bool              `json:"read"`
	Dirty      map[string]bool              `json:"dirty"`
	Violations map[string][]string          `json:"violations"`
	Snapshots  map[string]map[string]string `json:"snapshots,omitempty"`
	Proof      bool                         `json:"proof"`
}

var (
	errEmptyInput       = errors.New("empty path or cwd")
	errPairAssert       = errors.New("state-guard: pair-assert failed after state write")
	gateTimeout         = 15 * time.Second
	stateDir            = filepath.Join(os.TempDir(), "agy-state-guard")
	redirectRe = regexp.MustCompile(
		`(?:^|[\s;&|()])>>?\s*(?:"([^"]+)"|'([^']+)'|([^\s|;&>()]+))`,
	)
	teeRe = regexp.MustCompile(
		`\btee\b\s*(?:-a\s*)?(?:"([^"]+)"|'([^']+)'|([^\s|;&>()]+))`,
	)
	segDelimRe          = regexp.MustCompile(`[;&|()\n]+`)
	envAssignRe         = regexp.MustCompile(`^(?:[A-Za-z_][A-Za-z0-9_]*=\S*\s+)+`)
	safeIDRe            = regexp.MustCompile(`[^A-Za-z0-9._-]`)
	fingerprintStatusRe = regexp.MustCompile(`^\s*(\S{1,2})\s+(.+)$`)
)

func loadRules() (CompiledRules, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return CompiledRules{}, err
	}
	path := filepath.Join(home, ".pi", "agent", "primitives", "state-guard.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return CompiledRules{}, err
	}
	var f GuardRulesFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return CompiledRules{}, err
	}
	if f.MaxShellGated <= 0 {
		f.MaxShellGated = 10
	}
	return compileRules(f)
}

func compileRules(f GuardRulesFile) (CompiledRules, error) {
	var r CompiledRules
	var err error
	if r.runCmd, err = regexp.Compile(f.RunCommand); err != nil {
		return r, err
	}
	if r.testOnly, err = regexp.Compile(f.TestOnly); err != nil {
		return r, err
	}
	if r.verifyCmd, err = regexp.Compile(f.VerifyCommand); err != nil {
		return r, err
	}
	if r.runtimeSuffix, err = regexp.Compile("(?i)" + f.RuntimeSuffix); err != nil {
		return r, err
	}
	if r.gatedSuffix, err = regexp.Compile(f.GatedSuffix); err != nil {
		return r, err
	}
	if r.inPlaceEdit, err = regexp.Compile(f.InPlaceEdit); err != nil {
		return r, err
	}
	if r.pageVerb, err = regexp.Compile(f.PageVerb); err != nil {
		return r, err
	}
	r.tempPrefixes = f.TempPrefixes
	r.maxShellGated = f.MaxShellGated
	return r, nil
}

func newState() SessionState {
	return SessionState{
		Read:       map[string]bool{},
		Dirty:      map[string]bool{},
		Violations: map[string][]string{},
		Snapshots:  map[string]map[string]string{},
	}
}

func safeConversationID(conversationID string) string {
	id := safeIDRe.ReplaceAllString(conversationID, "_")
	if id == "" {
		id = "default"
	}
	return id
}

func stateFilePath(conversationID string) string {
	return filepath.Join(stateDir, safeConversationID(conversationID)+".json")
}

func stateLockPath(conversationID string) string {
	return filepath.Join(stateDir, safeConversationID(conversationID)+".lock")
}

func withStateLock(conversationID string, fn func()) error {
	if stateDir == "" {
		return errEmptyInput
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(stateLockPath(conversationID), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	fn()
	return nil
}

func loadState(conversationID string) SessionState {
	raw, err := os.ReadFile(stateFilePath(conversationID))
	if err != nil {
		return newState()
	}
	st := newState()
	if err := json.Unmarshal(raw, &st); err != nil {
		return newState()
	}
	if st.Read == nil {
		st.Read = map[string]bool{}
	}
	if st.Dirty == nil {
		st.Dirty = map[string]bool{}
	}
	if st.Violations == nil {
		st.Violations = map[string][]string{}
	}
	if st.Snapshots == nil {
		st.Snapshots = map[string]map[string]string{}
	}
	return st
}

func saveState(conversationID string, st SessionState) error {
	if conversationID == "" {
		return errEmptyInput
	}
	if stateDir == "" {
		return errEmptyInput
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	encoded, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(stateDir, safeConversationID(conversationID)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(encoded); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	check, err := os.ReadFile(tmpName)
	if err != nil {
		return err
	}
	if !bytes.Equal(check, encoded) {
		return errPairAssert
	}
	if err := os.Rename(tmpName, stateFilePath(conversationID)); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func normalizePath(cwd, raw string) (string, error) {
	if raw == "" || cwd == "" {
		return "", errEmptyInput
	}
	p := strings.TrimPrefix(raw, "@")
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(cwd, p)
	}
	p = filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		p = resolved
	}
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("non-absolute path: %s", p)
	}
	return p, nil
}

func isTemporary(rules CompiledRules, target string) bool {
	envTmp := os.TempDir()
	if envTmp != "" && strings.HasPrefix(target, envTmp+"/") {
		return true
	}
	for _, prefix := range rules.tempPrefixes {
		if strings.HasPrefix(target, prefix) {
			return true
		}
	}
	return false
}

func isVendored(target string) bool {
	if strings.Contains(target, "/node_modules/") {
		return true
	}
	dir := filepath.Dir(target)
	for {
		marker := filepath.Join(dir, "VENDOR")
		if info, err := os.Stat(marker); err == nil && info.Mode().IsRegular() {
			if data, err := os.ReadFile(marker); err == nil {
				if strings.Contains(string(data), "Upstream:") {
					return true
				}
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir || dir == "." {
			return false
		}
		dir = parent
	}
}

func gateScriptPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".pi", "agent", "scripts", "__check.sh")
}

func runGate(file string) []string {
	script := gateScriptPath()
	if script == "" {
		return []string{"the gate path could not be resolved"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), gateTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, script, file).Output()
	if err != nil {
		return []string{fmt.Sprintf("the gate did not run: %v", err)}
	}
	var items []GateViolation
	if err := json.Unmarshal(out, &items); err != nil {
		return []string{fmt.Sprintf("invalid gate JSON for %s", file)}
	}
	res := make([]string, 0, len(items))
	for _, item := range items {
		rule := item.Rule
		if rule == "" {
			rule = "unknown"
		}
		res = append(res, fmt.Sprintf("%s line %d: %s", rule, item.Line, item.Message))
	}
	return res
}

func segmentsOf(command string) []string {
	parts := segDelimRe.Split(command, -1)
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		trimmed = envAssignRe.ReplaceAllString(trimmed, "")
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func ranSomething(rules CompiledRules, command string) bool {
	for _, seg := range segmentsOf(command) {
		if rules.runCmd.MatchString(seg) && !rules.testOnly.MatchString(seg) {
			return true
		}
	}
	return false
}

func checkedSomething(rules CompiledRules, command string) bool {
	for _, seg := range segmentsOf(command) {
		if rules.testOnly.MatchString(seg) || rules.verifyCmd.MatchString(seg) {
			return true
		}
	}
	return false
}

func shellWriteBlock(rules CompiledRules, command, cwd string) string {
	targets := []string{}
	for _, m := range redirectRe.FindAllStringSubmatch(command, -1) {
		for _, g := range m[1:] {
			if g != "" {
				targets = append(targets, g)
				break
			}
		}
	}
	for _, m := range teeRe.FindAllStringSubmatch(command, -1) {
		for _, g := range m[1:] {
			if g != "" {
				targets = append(targets, g)
				break
			}
		}
	}
	if rules.inPlaceEdit.MatchString(command) && rules.gatedSuffix.MatchString(command) {
		targets = append(targets, command)
	}
	for _, target := range targets {
		if !rules.gatedSuffix.MatchString(target) || strings.Contains(target, "$(") {
			continue
		}
		abs := target
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(cwd, abs)
		}
		if isTemporary(rules, abs) || isVendored(abs) {
			continue
		}
		return fmt.Sprintf(
			"State invariant violation: bash writing %s is not gated. "+
				"Use edit_file or write_file so state-guard can verify the change.",
			target,
		)
	}
	return ""
}

func gitFingerprint(cwd string) map[string]string {
	if cwd == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), gateTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "status", "--porcelain", "-uall")
	cmd.Dir = cwd
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	fp := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		m := fingerprintStatusRe.FindStringSubmatch(line)
		if len(m) != 3 {
			continue
		}
		raw := strings.TrimSpace(m[2])
		if idx := strings.Index(raw, " -> "); idx >= 0 {
			raw = raw[idx+4:]
		}
		raw = strings.Trim(raw, "\"")
		full := filepath.Clean(filepath.Join(cwd, raw))
		if info, err := os.Stat(full); err == nil {
			fp[full] = fmt.Sprintf("%s|%d|%d", m[1], info.Size(), info.ModTime().UnixNano())
		} else {
			fp[full] = m[1] + "|deleted"
		}
	}
	return fp
}

func gateShellSideEffects(rules CompiledRules, st *SessionState, callID, cwd string) {
	before, ok := st.Snapshots[callID]
	if !ok {
		return
	}
	delete(st.Snapshots, callID)
	after := gitFingerprint(cwd)
	if after == nil {
		return
	}
	count := 0
	for path, fp := range after {
		if before[path] == fp {
			continue
		}
		if isTemporary(rules, path) || isVendored(path) || !rules.gatedSuffix.MatchString(path) {
			continue
		}
		if count >= rules.maxShellGated {
			break
		}
		count++
		if violations := runGate(path); len(violations) > 0 {
			st.Read[path] = true
			st.Dirty[path] = true
			st.Violations[path] = violations
			st.Proof = false
		} else {
			delete(st.Violations, path)
		}
	}
}

func argString(args map[string]any, keys ...string) string {
	for _, k := range keys {
		if val, ok := args[k]; ok {
			if s, ok := val.(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

func handleSessionStart(in HookInput) {
	if in.ConversationID == "" {
		return
	}
	_ = withStateLock(in.ConversationID, func() {
		_ = os.Remove(stateFilePath(in.ConversationID))
	})
}

func handlePreToolUse(rules CompiledRules, in HookInput) PreToolOutput {
	out := PreToolOutput{Decision: "allow"}
	_ = withStateLock(in.ConversationID, func() {
		st := loadState(in.ConversationID)
		switch in.ToolCall.Name {
		case "edit_file", "write_file":
			raw := argString(in.ToolCall.Args, "Path", "path", "file_path", "target_file")
			full, err := normalizePath(in.Cwd, raw)
			if err != nil || isVendored(full) {
				return
			}
			if _, err := os.Stat(full); err == nil && !st.Read[full] {
				msg := fmt.Sprintf(
					"%s refused: %s exists and was not read in this session. "+
						"Read it, then repeat the %s.",
					in.ToolCall.Name, raw, in.ToolCall.Name,
				)
				out = PreToolOutput{Decision: "deny", Reason: msg}
			}
		case "run_command":
			cmd := argString(in.ToolCall.Args, "CommandLine", "command")
			if reason := shellWriteBlock(rules, cmd, in.Cwd); reason != "" {
				out = PreToolOutput{Decision: "deny", Reason: reason}
				return
			}
			if in.ToolCall.ID != "" {
				if fp := gitFingerprint(in.Cwd); fp != nil {
					st.Snapshots[in.ToolCall.ID] = fp
					_ = saveState(in.ConversationID, st)
				}
			}
		}
	})
	return out
}

func clearNonViolating(st *SessionState) {
	next := map[string]bool{}
	for path := range st.Violations {
		next[path] = true
	}
	st.Dirty = next
}

func hasRuntimeDirty(rules CompiledRules, st SessionState) bool {
	for path := range st.Dirty {
		if rules.runtimeSuffix.MatchString(path) {
			return true
		}
	}
	return false
}

func isKitesurfProof(rules CompiledRules, tc ToolCall) bool {
	if strings.Contains(tc.Name, "kitesurf") && rules.pageVerb.MatchString(tc.Name) {
		return true
	}
	if tc.Name != "call_mcp_tool" {
		return false
	}
	server := argString(tc.Args, "ServerName", "serverName")
	tool := argString(tc.Args, "ToolName", "toolName")
	return strings.Contains(server, "kitesurf") && rules.pageVerb.MatchString(tool)
}

func formatGateOverwrite(path string, violations []string) string {
	var b strings.Builder
	fmt.Fprintf(
		&b,
		"Updated %s, but [state-guard] __check.sh reported %d violation(s):\n",
		path, len(violations),
	)
	for _, v := range violations {
		fmt.Fprintf(&b, "- %s\n", v)
	}
	b.WriteString("Fix every violation before finishing.")
	return b.String()
}

func handlePostToolUse(rules CompiledRules, in HookInput) PostToolOutput {
	if in.Error != "" {
		return PostToolOutput{}
	}
	var out PostToolOutput
	_ = withStateLock(in.ConversationID, func() {
		st := loadState(in.ConversationID)
		name := in.ToolCall.Name
		switch {
		case name == "read_file" || name == "view_file":
			raw := argString(in.ToolCall.Args, "Path", "path", "file_path", "target_file")
			if full, err := normalizePath(in.Cwd, raw); err == nil && !isVendored(full) {
				st.Read[full] = true
			}
		case name == "edit_file" || name == "write_file":
			raw := argString(in.ToolCall.Args, "Path", "path", "file_path", "target_file")
			if full, err := normalizePath(in.Cwd, raw); err == nil && !isVendored(full) {
				st.Read[full] = true
				st.Dirty[full] = true
				st.Proof = false
				if violations := runGate(full); len(violations) > 0 {
					st.Violations[full] = violations
					out.OverwriteResult = formatGateOverwrite(full, violations)
				} else {
					delete(st.Violations, full)
				}
			}
		case name == "run_command":
			cmd := argString(in.ToolCall.Args, "CommandLine", "command")
			if ranSomething(rules, cmd) {
				st.Proof = true
				clearNonViolating(&st)
			} else if checkedSomething(rules, cmd) && !hasRuntimeDirty(rules, st) {
				clearNonViolating(&st)
			}
			if in.ToolCall.ID != "" {
				gateShellSideEffects(rules, &st, in.ToolCall.ID, in.Cwd)
			}
		case isKitesurfProof(rules, in.ToolCall):
			st.Proof = true
			clearNonViolating(&st)
		default:
			return
		}
		_ = saveState(in.ConversationID, st)
	})
	return out
}

func refreshViolations(st *SessionState) []string {
	failing := []string{}
	for path := range st.Violations {
		if isVendored(path) {
			delete(st.Violations, path)
			continue
		}
		current := runGate(path)
		if len(current) == 0 {
			delete(st.Violations, path)
			if st.Proof {
				delete(st.Dirty, path)
			}
			continue
		}
		st.Violations[path] = current
		failing = append(failing, fmt.Sprintf("%s: %s", path, strings.Join(current, " | ")))
	}
	return failing
}

func handleStop(rules CompiledRules, in HookInput) StopOutput {
	if in.ContinuationActive {
		return StopOutput{}
	}
	if in.TerminationReason != "" && in.TerminationReason != "NO_TOOL_CALL" {
		return StopOutput{}
	}
	var out StopOutput
	_ = withStateLock(in.ConversationID, func() {
		st := loadState(in.ConversationID)
		failing := refreshViolations(&st)
		_ = saveState(in.ConversationID, st)
		dirty := []string{}
		unproven := []string{}
		for path := range st.Dirty {
			if isVendored(path) {
				continue
			}
			dirty = append(dirty, path)
			if rules.runtimeSuffix.MatchString(path) && len(st.Violations[path]) == 0 {
				unproven = append(unproven, path)
			}
		}
		if len(dirty) == 0 {
			return
		}
		out = buildStopOutput(dirty, unproven, failing, st.Proof)
	})
	return out
}

func buildStopOutput(dirty, unproven, failing []string, proof bool) StopOutput {
	needsProof := len(unproven) > 0 && !proof
	gateNote := ""
	if len(failing) > 0 {
		gateNote = " The mechanical gate is failing on " + strings.Join(failing, "; ") + "."
	}
	demand := "Run the project check and quote the result."
	if needsProof {
		demand = fmt.Sprintf(
			"No run artifact for %s. Run it and quote what came back "+
				"(command output, HTTP trace, or screenshot). Tests alone are a proxy.",
			strings.Join(unproven, ", "),
		)
	} else if len(failing) > 0 {
		demand = "Fix every gate violation, then re-run."
	}
	reason := fmt.Sprintf(
		"Unverified mutations this turn: %s.%s %s",
		strings.Join(dirty, ", "), gateNote, demand,
	)
	return StopOutput{Decision: "continue", Reason: reason}
}

func normalizeGrokEvent(snake, camel string) string {
	raw := snake
	if raw == "" {
		raw = camel
	}
	switch raw {
	case "session_start":
		return "SessionStart"
	case "pre_tool_use":
		return "PreToolUse"
	case "post_tool_use":
		return "PostToolUse"
	case "stop":
		return "Stop"
	default:
		return raw
	}
}

func normalizeGrokToolName(name string) string {
	switch name {
	case "read_file", "Read":
		return "read_file"
	case "search_replace", "hashline_edit", "Edit", "StrReplace", "MultiEdit":
		return "edit_file"
	case "write", "Write":
		return "write_file"
	case "run_terminal_command", "Bash", "Shell":
		return "run_command"
	default:
		return name
	}
}

func normalizeGrokInput(g GrokHookInput) HookInput {
	convID := ""
	if g.SessionID != "" {
		convID = "grok-" + g.SessionID
	}
	event := normalizeGrokEvent(g.HookEventSnake, g.HookEventName)
	cwd := g.Cwd
	if cwd == "" {
		cwd = g.WorkspaceRoot
	}
	args := make(map[string]any, len(g.ToolInput)+1)
	for k, v := range g.ToolInput {
		args[k] = v
	}
	if g.ResolvedPath != "" {
		args["path"] = g.ResolvedPath
	}
	termReason := ""
	if event == "Stop" {
		if g.Reason == "" || g.Reason == "end_turn" {
			termReason = "NO_TOOL_CALL"
		} else {
			termReason = g.Reason
		}
	}
	return HookInput{
		ConversationID: convID,
		HookEventName:  event,
		Cwd:            cwd,
		ToolCall: ToolCall{
			ID:   g.ToolUseID,
			Name: normalizeGrokToolName(g.ToolName),
			Args: args,
		},
		TerminationReason:  termReason,
		ContinuationActive: g.StopHookActive,
	}
}

func handleGrokPostToolUse(rules CompiledRules, in HookInput) GrokPostOutput {
	out := handlePostToolUse(rules, in)
	if out.OverwriteResult != "" {
		return GrokPostOutput{Decision: "block", Reason: out.OverwriteResult}
	}
	return GrokPostOutput{}
}

func handleGrokStop(rules CompiledRules, in HookInput) StopOutput {
	out := handleStop(rules, in)
	if out.Decision == "continue" {
		return StopOutput{Decision: "block", Reason: out.Reason}
	}
	return StopOutput{}
}

func dispatchAgy(rules CompiledRules, raw []byte) any {
	var in HookInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return map[string]any{}
	}
	switch in.HookEventName {
	case "SessionStart":
		handleSessionStart(in)
		return map[string]any{}
	case "PreToolUse":
		return handlePreToolUse(rules, in)
	case "PostToolUse":
		return handlePostToolUse(rules, in)
	case "Stop":
		return handleStop(rules, in)
	default:
		return map[string]any{}
	}
}

func dispatchGrokEvent(rules CompiledRules, g GrokHookInput) any {
	in := normalizeGrokInput(g)
	switch in.HookEventName {
	case "SessionStart":
		handleSessionStart(in)
		return map[string]any{}
	case "PreToolUse":
		return handlePreToolUse(rules, in)
	case "PostToolUse":
		return handleGrokPostToolUse(rules, in)
	case "Stop":
		return handleGrokStop(rules, in)
	default:
		return map[string]any{}
	}
}

func dispatchGrok(rules CompiledRules, raw []byte) any {
	var g GrokHookInput
	if err := json.Unmarshal(raw, &g); err != nil {
		return map[string]any{}
	}
	return dispatchGrokEvent(rules, g)
}

func emitJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func main() {
	harness := flag.String("harness", "agy", "hook harness schema")
	flag.Parse()
	raw, err := io.ReadAll(os.Stdin)
	if err != nil || len(bytes.TrimSpace(raw)) == 0 {
		emitJSON(map[string]any{})
		return
	}
	rules, err := loadRules()
	if err != nil {
		emitJSON(map[string]any{})
		return
	}
	switch *harness {
	case "agy":
		emitJSON(dispatchAgy(rules, raw))
	case "grok":
		emitJSON(dispatchGrok(rules, raw))
	default:
		emitJSON(map[string]any{})
	}
}
