package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func testRules(t *testing.T) CompiledRules {
	t.Helper()
	rules, err := compileRules(GuardRulesFile{
		RunCommand:    `(?:^|[;&|(]\s*)(?:go\s+run|node|\./[\w./-]+)`,
		TestOnly:      `\bgo\s+test\b`,
		VerifyCommand: `\b(__check|test|build)\b`,
		RuntimeSuffix: `\.(ts|go|sh)$`,
		GatedSuffix:   `\.(ts|go|sh|json|md)([\s"';)|]|$)`,
		InPlaceEdit:   `\bsed\s+-i`,
		PageVerb:      `screenshot|snapshot|navigate|click|evaluate`,
		TempPrefixes:  []string{"/tmp/"},
		MaxShellGated: 10,
	})
	if err != nil {
		t.Fatalf("compileRules failed: %v", err)
	}
	return rules
}

func useTempStateDir(t *testing.T) string {
	t.Helper()
	orig := stateDir
	dir := t.TempDir()
	stateDir = dir
	t.Cleanup(func() { stateDir = orig })
	return dir
}

func TestConcurrentPostToolUseReadFile(t *testing.T) {
	useTempStateDir(t)
	rules := testRules(t)
	workDir := t.TempDir()
	convID := "conv-concurrent-20"
	const total = 20

	paths := make([]string, total)
	for i := 0; i < total; i++ {
		p := filepath.Join(workDir, fmt.Sprintf("file-%02d.go", i))
		if err := os.WriteFile(p, []byte("package demo\n"), 0o600); err != nil {
			t.Fatalf("write fixture %d: %v", i, err)
		}
		norm, err := normalizePath(workDir, p)
		if err != nil {
			t.Fatalf("normalize %d: %v", i, err)
		}
		paths[i] = norm
	}

	var wg sync.WaitGroup
	for i := 0; i < total; i++ {
		wg.Add(1)
		go func(target string) {
			defer wg.Done()
			handlePostToolUse(rules, HookInput{
				ConversationID: convID,
				HookEventName:  "PostToolUse",
				Cwd:            workDir,
				ToolCall: ToolCall{
					Name: "read_file",
					Args: map[string]any{"Path": target},
				},
			})
		}(paths[i])
	}
	wg.Wait()

	st := loadState(convID)
	if len(st.Read) != total {
		t.Fatalf("expected %d read paths, got %d", total, len(st.Read))
	}
	for _, p := range paths {
		if !st.Read[p] {
			t.Errorf("missing read path %s after concurrent writes", p)
		}
	}
}

func TestKitesurfCallMCPToolProof(t *testing.T) {
	useTempStateDir(t)
	rules := testRules(t)
	workDir := t.TempDir()
	convID := "conv-kitesurf-mcp"
	cleanFile := filepath.Join(workDir, "app.ts")
	badFile := filepath.Join(workDir, "bad.go")

	seed := newState()
	seed.Dirty[cleanFile] = true
	seed.Dirty[badFile] = true
	seed.Violations[badFile] = []string{"TB-17 line 1: Comment in code"}
	seed.Proof = false
	if err := saveState(convID, seed); err != nil {
		t.Fatalf("saveState seed: %v", err)
	}

	handlePostToolUse(rules, HookInput{
		ConversationID: convID,
		HookEventName:  "PostToolUse",
		Cwd:            workDir,
		ToolCall: ToolCall{
			Name: "call_mcp_tool",
			Args: map[string]any{
				"ServerName": "n0x-harness_openboard",
				"ToolName":   "take_screenshot",
			},
		},
	})
	mid := loadState(convID)
	if mid.Proof {
		t.Fatalf("non-kitesurf server must not set Proof=true")
	}

	out := handlePostToolUse(rules, HookInput{
		ConversationID: convID,
		HookEventName:  "PostToolUse",
		Cwd:            workDir,
		ToolCall: ToolCall{
			Name: "call_mcp_tool",
			Args: map[string]any{
				"ServerName": "n0x-harness_kitesurf",
				"ToolName":   "take_screenshot",
			},
		},
	})
	if out.OverwriteResult != "" {
		t.Fatalf("expected empty OverwriteResult, got %q", out.OverwriteResult)
	}

	st := loadState(convID)
	if !st.Proof {
		t.Fatalf("expected Proof=true after kitesurf take_screenshot")
	}
	if st.Dirty[cleanFile] {
		t.Errorf("expected non-violating dirty file %s to be cleared", cleanFile)
	}
	if !st.Dirty[badFile] {
		t.Errorf("expected violating dirty file %s to remain dirty", badFile)
	}
}

func TestEditFileViolationOverwriteResult(t *testing.T) {
	useTempStateDir(t)
	rules := testRules(t)
	workDir := t.TempDir()
	convID := "conv-edit-violation"

	badPath := filepath.Join(workDir, "bad.go")
	badBody := "package demo\n" + strings.Repeat("/", 2) + " forbidden comment\n"
	if err := os.WriteFile(badPath, []byte(badBody), 0o600); err != nil {
		t.Fatalf("write bad.go: %v", err)
	}

	out := handlePostToolUse(rules, HookInput{
		ConversationID: convID,
		HookEventName:  "PostToolUse",
		Cwd:            workDir,
		ToolCall: ToolCall{
			Name: "edit_file",
			Args: map[string]any{"Path": badPath},
		},
	})
	if out.OverwriteResult == "" {
		t.Fatalf("expected non-empty OverwriteResult on gate violation")
	}
	if !strings.Contains(out.OverwriteResult, "[state-guard] __check.sh") {
		t.Errorf("OverwriteResult missing state-guard header: %q", out.OverwriteResult)
	}
	if !strings.Contains(out.OverwriteResult, "TB-17") {
		t.Errorf("OverwriteResult missing TB-17 violation: %q", out.OverwriteResult)
	}

	cleanPath := filepath.Join(workDir, "clean.go")
	if err := os.WriteFile(cleanPath, []byte("package demo\n"), 0o600); err != nil {
		t.Fatalf("write clean.go: %v", err)
	}
	cleanOut := handlePostToolUse(rules, HookInput{
		ConversationID: convID,
		HookEventName:  "PostToolUse",
		Cwd:            workDir,
		ToolCall: ToolCall{
			Name: "edit_file",
			Args: map[string]any{"Path": cleanPath},
		},
	})
	if cleanOut.OverwriteResult != "" {
		t.Errorf("expected empty OverwriteResult for clean file, got %q", cleanOut.OverwriteResult)
	}

	cmdOut := handlePostToolUse(rules, HookInput{
		ConversationID: convID,
		HookEventName:  "PostToolUse",
		Cwd:            workDir,
		ToolCall: ToolCall{
			Name: "run_command",
			Args: map[string]any{"CommandLine": "go test ./..."},
		},
	})
	if cmdOut.OverwriteResult != "" {
		t.Errorf("run_command must not overwrite stdout, got %q", cmdOut.OverwriteResult)
	}
}

func TestStopContinuationActive(t *testing.T) {
	useTempStateDir(t)
	rules := testRules(t)
	workDir := t.TempDir()
	convID := "conv-stop-cont"

	target := filepath.Join(workDir, "service.go")
	if err := os.WriteFile(target, []byte("package demo\n"), 0o600); err != nil {
		t.Fatalf("write service.go: %v", err)
	}
	handlePostToolUse(rules, HookInput{
		ConversationID: convID,
		HookEventName:  "PostToolUse",
		Cwd:            workDir,
		ToolCall: ToolCall{
			Name: "write_file",
			Args: map[string]any{"Path": target},
		},
	})

	first := handleStop(rules, HookInput{
		ConversationID:     convID,
		HookEventName:      "Stop",
		Cwd:                workDir,
		ContinuationActive: false,
	})
	if first.Decision != "continue" {
		t.Fatalf("expected Decision=continue on first pass, got %q", first.Decision)
	}
	if first.Reason == "" {
		t.Fatalf("expected non-empty Reason on first pass")
	}

	second := handleStop(rules, HookInput{
		ConversationID:     convID,
		HookEventName:      "Stop",
		Cwd:                workDir,
		ContinuationActive: true,
	})
	if second.Decision != "" || second.Reason != "" {
		t.Fatalf("expected empty StopOutput on continuation, got %+v", second)
	}
	encoded, err := json.Marshal(second)
	if err != nil {
		t.Fatalf("marshal second StopOutput: %v", err)
	}
	if string(encoded) != "{}" {
		t.Fatalf("expected JSON {} on continuation, got %s", string(encoded))
	}
}

func TestGrokPreToolUseBlindEditAndShellBlock(t *testing.T) {
	useTempStateDir(t)
	rules := testRules(t)
	workDir := t.TempDir()
	sessionID := "sess-grok-pre"
	target := filepath.Join(workDir, "app.go")
	if err := os.WriteFile(target, []byte("package demo\n"), 0o600); err != nil {
		t.Fatalf("write app.go: %v", err)
	}

	denyRes, ok := dispatchGrokEvent(rules, GrokHookInput{
		SessionID:     sessionID,
		HookEventName: "pre_tool_use",
		WorkspaceRoot: workDir,
		ToolName:      "search_replace",
		ToolInput:     map[string]any{"file_path": target},
	}).(PreToolOutput)
	if !ok || denyRes.Decision != "deny" {
		t.Fatalf("expected deny on unread search_replace, got %+v", denyRes)
	}

	dispatchGrokEvent(rules, GrokHookInput{
		SessionID:      sessionID,
		HookEventSnake: "PostToolUse",
		Cwd:            workDir,
		ToolName:       "read_file",
		ResolvedPath:   target,
	})

	allowRes, ok := dispatchGrokEvent(rules, GrokHookInput{
		SessionID:     sessionID,
		HookEventName: "pre_tool_use",
		Cwd:           workDir,
		ToolName:      "search_replace",
		ToolInput:     map[string]any{"target_file": target},
	}).(PreToolOutput)
	if !ok || allowRes.Decision != "allow" {
		t.Fatalf("expected allow after read_file, got %+v", allowRes)
	}

	shellRes, ok := dispatchGrokEvent(rules, GrokHookInput{
		SessionID:     sessionID,
		HookEventName: "pre_tool_use",
		Cwd:           "/workspace/proj",
		ToolName:      "run_terminal_command",
		ToolInput:     map[string]any{"command": "echo 'package demo' > app.go"},
	}).(PreToolOutput)
	if !ok || shellRes.Decision != "deny" {
		t.Fatalf("expected deny on shell redirect to gated file, got %+v", shellRes)
	}
}

func TestGrokPostToolUseViolationAndKitesurfProof(t *testing.T) {
	useTempStateDir(t)
	rules := testRules(t)
	workDir := t.TempDir()
	sessionID := "sess-grok-post"
	convID := "grok-" + sessionID

	badPath := filepath.Join(workDir, "bad.go")
	badBody := "package demo\n" + strings.Repeat("/", 2) + " forbidden comment\n"
	if err := os.WriteFile(badPath, []byte(badBody), 0o600); err != nil {
		t.Fatalf("write bad.go: %v", err)
	}
	badRes, ok := dispatchGrokEvent(rules, GrokHookInput{
		SessionID:     sessionID,
		HookEventName: "post_tool_use",
		Cwd:           workDir,
		ToolName:      "write",
		ResolvedPath:  badPath,
	}).(GrokPostOutput)
	if !ok || badRes.Decision != "block" {
		t.Fatalf("expected GrokPostOutput block on violation, got %+v", badRes)
	}
	if !strings.Contains(badRes.Reason, "TB-17") {
		t.Errorf("expected TB-17 in block reason, got %q", badRes.Reason)
	}

	cleanPath := filepath.Join(workDir, "clean.go")
	if err := os.WriteFile(cleanPath, []byte("package demo\n"), 0o600); err != nil {
		t.Fatalf("write clean.go: %v", err)
	}
	cleanNorm, err := normalizePath(workDir, cleanPath)
	if err != nil {
		t.Fatalf("normalize clean.go: %v", err)
	}
	badNorm, err := normalizePath(workDir, badPath)
	if err != nil {
		t.Fatalf("normalize bad.go: %v", err)
	}
	dispatchGrokEvent(rules, GrokHookInput{
		SessionID:     sessionID,
		HookEventName: "post_tool_use",
		Cwd:           workDir,
		ToolName:      "write",
		ToolInput:     map[string]any{"path": cleanPath},
	})

	proofRes, ok := dispatchGrokEvent(rules, GrokHookInput{
		SessionID:     sessionID,
		HookEventName: "post_tool_use",
		Cwd:           workDir,
		ToolName:      "kitesurf__take_screenshot",
	}).(GrokPostOutput)
	if !ok || proofRes.Decision != "" {
		t.Fatalf("expected empty GrokPostOutput on kitesurf proof, got %+v", proofRes)
	}
	st := loadState(convID)
	if !st.Proof {
		t.Fatalf("expected Proof=true after kitesurf__take_screenshot")
	}
	if st.Dirty[cleanNorm] {
		t.Errorf("expected clean file %s cleared from dirty", cleanNorm)
	}
	if !st.Dirty[badNorm] {
		t.Errorf("expected violating file %s kept in dirty", badNorm)
	}
}

func TestGrokStopEndTurnVsShutdownAndActive(t *testing.T) {
	useTempStateDir(t)
	rules := testRules(t)
	workDir := t.TempDir()
	sessionID := "sess-grok-stop"

	target := filepath.Join(workDir, "svc.go")
	if err := os.WriteFile(target, []byte("package demo\n"), 0o600); err != nil {
		t.Fatalf("write svc.go: %v", err)
	}
	dispatchGrokEvent(rules, GrokHookInput{
		SessionID:     sessionID,
		HookEventName: "post_tool_use",
		Cwd:           workDir,
		ToolName:      "write",
		ResolvedPath:  target,
	})

	endTurn, ok := dispatchGrokEvent(rules, GrokHookInput{
		SessionID:     sessionID,
		HookEventName: "stop",
		Cwd:           workDir,
		Reason:        "end_turn",
	}).(StopOutput)
	if !ok || endTurn.Decision != "block" {
		t.Fatalf("expected Decision=block on end_turn, got %+v", endTurn)
	}
	if endTurn.Reason == "" {
		t.Fatalf("expected non-empty Reason on end_turn")
	}

	shutdown, ok := dispatchGrokEvent(rules, GrokHookInput{
		SessionID:     sessionID,
		HookEventName: "stop",
		Cwd:           workDir,
		Reason:        "shutdown",
	}).(StopOutput)
	if !ok {
		t.Fatalf("expected StopOutput on shutdown")
	}
	shutdownJSON, err := json.Marshal(shutdown)
	if err != nil {
		t.Fatalf("marshal shutdown StopOutput: %v", err)
	}
	if string(shutdownJSON) != "{}" {
		t.Fatalf("expected {} on shutdown, got %s", string(shutdownJSON))
	}

	active, ok := dispatchGrokEvent(rules, GrokHookInput{
		SessionID:      sessionID,
		HookEventName:  "stop",
		Cwd:            workDir,
		Reason:         "end_turn",
		StopHookActive: true,
	}).(StopOutput)
	if !ok {
		t.Fatalf("expected StopOutput on stopHookActive")
	}
	activeJSON, err := json.Marshal(active)
	if err != nil {
		t.Fatalf("marshal active StopOutput: %v", err)
	}
	if string(activeJSON) != "{}" {
		t.Fatalf("expected {} when stopHookActive=true, got %s", string(activeJSON))
	}
}
