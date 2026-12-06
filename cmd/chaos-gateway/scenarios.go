package main

import (
	"fmt"
	"math/rand"
	"strings"
	"time"
)

// ChaosProject represents a mocked workspace/project.
type ChaosProject struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Path         string `json:"path"`
	WorkspaceURI string `json:"workspaceUri"`
	GitBranch    string `json:"gitBranch,omitempty"`
}

// ChaosMessage represents a chat message in both /gateway/cascade/messages and /gateway/cascade/steps.
type ChaosMessage struct {
	ID               string           `json:"id"`
	Type             string           `json:"type"` // user, agent, tools, error
	Role             string           `json:"role"`
	Text             string           `json:"text"`
	Content          string           `json:"content"`
	StepIndex        int              `json:"stepIndex"`
	Timestamp        string           `json:"timestamp,omitempty"`
	Thinking         string           `json:"thinking,omitempty"`
	ThinkingDuration string           `json:"thinkingDuration,omitempty"`
	Model            string           `json:"model,omitempty"`
	ModelName        string           `json:"modelName,omitempty"`
	ToolCount        int              `json:"toolCount,omitempty"`
	ToolNames        []string         `json:"toolNames,omitempty"`
	ToolDetails      []map[string]any `json:"toolDetails,omitempty"`
}

// ChaosConversation represents a mocked cascade conversation.
type ChaosConversation struct {
	ID                 string           `json:"id"`
	Title              string           `json:"title"`
	WorkspaceURI       string           `json:"workspaceUri"`
	WorkspaceName      string           `json:"workspaceName"`
	Status             string           `json:"status"`
	ModelID            string           `json:"modelId"`
	ModelName          string           `json:"modelName"`
	StartedAt          string           `json:"startedAt"`
	LastModified       time.Time        `json:"-"`
	Unread             bool             `json:"unread"`
	Pinned             bool             `json:"pinned"`
	CanProceed         bool             `json:"canProceed"`
	HasError           bool             `json:"hasError"`
	ErrorMessage       string           `json:"errorMessage,omitempty"`
	PendingInteraction map[string]any   `json:"pendingInteraction,omitempty"`
	Messages           []ChaosMessage   `json:"messages"`
	RunningTasks       []map[string]any `json:"runningTasks,omitempty"`
	QueuedMessages     []map[string]any `json:"queuedMessages,omitempty"`
	Swarm              map[string]any   `json:"swarm,omitempty"`
	ActiveFocus        string           `json:"activeFocus,omitempty"`
	SlowDelayMs        int              `json:"-"` // Optional per-conversation delay for switch-race testing
	InjectEdgeNulls    bool             `json:"-"` // Inject sparse/edge fields for forward-compat tests
}

// FaultConfig controls runtime chaos/fault injection.
type FaultConfig struct {
	Scenario         string  `json:"scenario"`
	ErrorRate        float64 `json:"errorRate"`        // 0.0..1.0 HTTP 502/503/429 injection on data routes
	LatencyMs        int     `json:"latencyMs"`        // Base artificial latency on data routes
	JitterMs         int     `json:"jitterMs"`         // Random extra latency 0..JitterMs
	CorruptJSONRate  float64 `json:"corruptJsonRate"`  // 0.0..1.0 truncated/malformed JSON body
	WSDropIntervalMs int     `json:"wsDropIntervalMs"` // Force-close active WebSockets periodically (0 = disabled)
	WSBlackhole      bool    `json:"wsBlackhole"`      // Keep WS open with zero frames to test heartbeat watchdog
	StreamBurstHz    int     `json:"streamBurstHz"`    // Delta push rate for RUNNING conversations (0 = normal 4Hz)
	OutOfOrderDelta  bool    `json:"outOfOrderDelta"`  // Inject duplicate/stale rev frames into stream WS
	AuthExpireOnce   bool    `json:"authExpireOnce"`   // Next protected HTTP call returns 401 once
	SearchTorture    bool    `json:"searchTorture"`    // Return duplicate IDs, XSS strings, massive snippets
}

// buildScenario constructs a full dataset for the named torture scenario.
func buildScenario(name string, seed int64) ([]ChaosProject, []*ChaosConversation, FaultConfig) {
	rng := rand.New(rand.NewSource(seed))
	now := time.Now().UTC()

	cfg := FaultConfig{
		Scenario: name,
	}

	switch name {
	case "empty_state":
		return []ChaosProject{}, []*ChaosConversation{}, cfg

	case "giant_scale":
		projects, convs := buildGiantScaleDataset(now, rng)
		return projects, convs, cfg

	case "stream_storm":
		projects, convs := buildBaselineDataset(now)
		convs[0].Status = "CASCADE_RUN_STATUS_RUNNING"
		convs[0].ActiveFocus = "High-frequency streaming delta stress burst"
		cfg.StreamBurstHz = 25
		cfg.OutOfOrderDelta = true
		return projects, convs, cfg

	case "network_chaos":
		projects, convs := buildBaselineDataset(now)
		convs[0].Status = "CASCADE_RUN_STATUS_RUNNING"
		cfg.ErrorRate = 0.25
		cfg.LatencyMs = 120
		cfg.JitterMs = 280
		cfg.CorruptJSONRate = 0.08
		cfg.WSDropIntervalMs = 3500
		return projects, convs, cfg

	case "ws_blackhole":
		projects, convs := buildBaselineDataset(now)
		cfg.WSBlackhole = true
		return projects, convs, cfg

	case "slow_switch_race":
		projects, convs := buildBaselineDataset(now)
		// Conversation A responds slowly (1200ms) while B responds instantly (0ms),
		// exposing stale-response race bugs if clients overwrite B's UI with A's delayed payload.
		convs[0].ID = "chaos-slow-a"
		convs[0].Title = "SLOW-A (1200ms delayed)"
		convs[0].SlowDelayMs = 1200
		convs[1].ID = "chaos-fast-b"
		convs[1].Title = "FAST-B (instant)"
		convs[1].SlowDelayMs = 0
		return projects, convs, cfg

	case "search_torture":
		projects, convs := buildGiantScaleDataset(now, rng)
		cfg.SearchTorture = true
		return projects, convs, cfg

	default:
		cfg.Scenario = "baseline"
		projects, convs := buildBaselineDataset(now)
		return projects, convs, cfg
	}
}

func buildBaselineDataset(now time.Time) ([]ChaosProject, []*ChaosConversation) {
	projects := []ChaosProject{
		{
			ID:           "proj-mgy",
			Name:         "antigravity-mobile",
			Path:         "/Users/chaos/Projects/antigravity-mobile",
			WorkspaceURI: "file:///Users/chaos/Projects/antigravity-mobile",
			GitBranch:    "main",
		},
		{
			ID:           "proj-core",
			Name:         "quantum-engine",
			Path:         "/Users/chaos/Projects/quantum-engine",
			WorkspaceURI: "file:///Users/chaos/Projects/quantum-engine",
			GitBranch:    "feat/chaos-harness",
		},
		{
			ID:           "proj-docs",
			Name:         "design-system",
			Path:         "/Users/chaos/Projects/design-system",
			WorkspaceURI: "file:///Users/chaos/Projects/design-system",
			GitBranch:    "release/v2",
		},
	}

	t0 := now.Add(-15 * time.Minute)
	conv1 := &ChaosConversation{
		ID:            "chaos-conv-1",
		Title:         "Refactor WebSocket Reconnect State Machine",
		WorkspaceURI:  projects[0].WorkspaceURI,
		WorkspaceName: projects[0].Name,
		Status:        "CASCADE_RUN_STATUS_IDLE",
		ModelID:       "gemini-4-neon-high",
		ModelName:     "Gemini 4 Neon (High)",
		StartedAt:     t0.Format(time.RFC3339),
		LastModified:  now.Add(-30 * time.Second),
		Pinned:        true,
		Messages: []ChaosMessage{
			{
				ID:        "m1-0",
				Type:      "user",
				Role:      "user",
				Text:      "Audit reconnect backoff and delta reassembly under packet drops.",
				Content:   "Audit reconnect backoff and delta reassembly under packet drops.",
				StepIndex: 0,
				Timestamp: t0.Format(time.RFC3339),
			},
			{
				ID:        "m1-1",
				Type:      "tools",
				Role:      "assistant",
				Text:      "Inspected StreamWebSocketClient and StreamDeltaReassembler",
				Content:   "Inspected StreamWebSocketClient and StreamDeltaReassembler",
				StepIndex: 1,
				Timestamp: t0.Add(15 * time.Second).Format(time.RFC3339),
				ToolCount: 3,
				ToolNames: []string{"read_file", "grep_search", "run_command"},
				ToolDetails: []map[string]any{
					{"name": "read_file", "summary": "Read StreamDeltaReassembler.kt", "status": "done"},
					{"name": "grep_search", "summary": "Search reconnect backoff timers", "status": "done"},
					{"name": "run_command", "summary": "go test ./internal/proxy/...", "status": "done"},
				},
			},
			{
				ID:               "m1-2",
				Type:             "agent",
				Role:             "assistant",
				Text:             "### Reconnect Audit Summary\n\nVerified exponential backoff with jitter: $t_n = \\min(t_{\\max}, t_0 \\cdot 2^n) + U(0, j)$.\n\n```go\nfunc nextBackoff(attempt int) time.Duration {\n\tbase := time.Second << min(attempt, 5)\n\treturn min(base, 30*time.Second)\n}\n```\n\n| Metric | Before | After |\n| :--- | :---: | :---: |\n| P99 Reconnect | 4.8s | 0.9s |\n| Stale Delta Drops | 12 | 0 |\n",
				Content:          "### Reconnect Audit Summary\n\nVerified exponential backoff with jitter: $t_n = \\min(t_{\\max}, t_0 \\cdot 2^n) + U(0, j)$.\n\n```go\nfunc nextBackoff(attempt int) time.Duration {\n\tbase := time.Second << min(attempt, 5)\n\treturn min(base, 30*time.Second)\n}\n```\n\n| Metric | Before | After |\n| :--- | :---: | :---: |\n| P99 Reconnect | 4.8s | 0.9s |\n| Stale Delta Drops | 12 | 0 |\n",
				StepIndex:        2,
				Timestamp:        t0.Add(45 * time.Second).Format(time.RFC3339),
				Thinking:         "Checking whether generation token invalidates late callbacks from dead sockets.",
				ThinkingDuration: "2.1s",
				Model:            "gemini-4-neon-high",
				ModelName:        "Gemini 4 Neon (High)",
			},
		},
	}

	conv2 := &ChaosConversation{
		ID:            "chaos-conv-approval",
		Title:         "Run Database Migration on Staging",
		WorkspaceURI:  projects[1].WorkspaceURI,
		WorkspaceName: projects[1].Name,
		Status:        "CASCADE_RUN_STATUS_WAITING_FOR_USER",
		ModelID:       "claude-opus-5-5-high",
		ModelName:     "Claude Opus 5.5 (High)",
		StartedAt:     now.Add(-40 * time.Minute).Format(time.RFC3339),
		LastModified:  now.Add(-2 * time.Minute),
		Unread:        true,
		PendingInteraction: map[string]any{
			"type":            "run_command",
			"stepIndex":       1,
			"title":           "Run shell command",
			"command":         "go test -race -count=1 ./internal/...",
			"cwd":             projects[1].Path,
			"defaultOptionId": "allow",
			"options": []map[string]any{
				{"id": "allow", "label": "Allow once", "style": "primary"},
				{"id": "deny", "label": "Reject", "style": "destructive"},
			},
		},
		Messages: []ChaosMessage{
			{
				ID:        "m2-0",
				Type:      "user",
				Role:      "user",
				Text:      "Run the race detector across all internal packages.",
				Content:   "Run the race detector across all internal packages.",
				StepIndex: 0,
				Timestamp: now.Add(-40 * time.Minute).Format(time.RFC3339),
			},
		},
	}

	conv3 := &ChaosConversation{
		ID:            "chaos-conv-running",
		Title:         "Streaming Performance Benchmark",
		WorkspaceURI:  projects[0].WorkspaceURI,
		WorkspaceName: projects[0].Name,
		Status:        "CASCADE_RUN_STATUS_RUNNING",
		ModelID:       "gemini-4-hydrogen-high",
		ModelName:     "Gemini 4 Hydrogen (High)",
		StartedAt:     now.Add(-5 * time.Minute).Format(time.RFC3339),
		LastModified:  now.Add(-5 * time.Second),
		ActiveFocus:   "Streaming benchmark tokens and checking frame pacing",
		Messages: []ChaosMessage{
			{
				ID:        "m3-0",
				Type:      "user",
				Role:      "user",
				Text:      "Stream a continuous diagnostic trace for frame pacing verification.",
				Content:   "Stream a continuous diagnostic trace for frame pacing verification.",
				StepIndex: 0,
				Timestamp: now.Add(-5 * time.Minute).Format(time.RFC3339),
			},
			{
				ID:        "m3-1",
				Type:      "agent",
				Role:      "assistant",
				Text:      "Streaming active diagnostic frames... tick 0",
				Content:   "Streaming active diagnostic frames... tick 0",
				StepIndex: 1,
				Timestamp: now.Add(-4 * time.Minute).Format(time.RFC3339),
				Model:     "gemini-4-hydrogen-high",
				ModelName: "Gemini 4 Hydrogen (High)",
			},
		},
	}

	conv4 := &ChaosConversation{
		ID:            "chaos-conv-error",
		Title:         "Upstream Timeout Recovery Probe",
		WorkspaceURI:  projects[2].WorkspaceURI,
		WorkspaceName: projects[2].Name,
		Status:        "CASCADE_RUN_STATUS_ERROR",
		HasError:      true,
		ErrorMessage:  "upstream language_server closed stream unexpectedly (EOF)",
		ModelID:       "gemini-4-carbon-medium",
		ModelName:     "Gemini 4 Carbon (Medium)",
		StartedAt:     now.Add(-2 * time.Hour).Format(time.RFC3339),
		LastModified:  now.Add(-10 * time.Minute),
		Messages: []ChaosMessage{
			{
				ID:        "m4-0",
				Type:      "user",
				Role:      "user",
				Text:      "Verify error card layout and retry controls.",
				Content:   "Verify error card layout and retry controls.",
				StepIndex: 0,
				Timestamp: now.Add(-2 * time.Hour).Format(time.RFC3339),
			},
			{
				ID:        "m4-1",
				Type:      "error",
				Role:      "assistant",
				Text:      "upstream language_server closed stream unexpectedly (EOF)",
				Content:   "upstream language_server closed stream unexpectedly (EOF)",
				StepIndex: 1,
				Timestamp: now.Add(-10 * time.Minute).Format(time.RFC3339),
			},
		},
	}

	conv5 := &ChaosConversation{
		ID:            "chaos-conv-chat",
		Title:         "Quick Scratchpad Pure Chat (无工作区)",
		WorkspaceURI:  "",
		WorkspaceName: "Chat",
		Status:        "CASCADE_RUN_STATUS_IDLE",
		ModelID:       "gemini-4-neon-medium",
		ModelName:     "Gemini 4 Neon (Medium)",
		StartedAt:     now.Add(-3 * time.Hour).Format(time.RFC3339),
		LastModified:  now.Add(-1 * time.Hour),
		Messages: []ChaosMessage{
			{
				ID:        "m5-0",
				Type:      "user",
				Role:      "user",
				Text:      "Pure chat without workspace URI.",
				Content:   "Pure chat without workspace URI.",
				StepIndex: 0,
				Timestamp: now.Add(-3 * time.Hour).Format(time.RFC3339),
			},
			{
				ID:        "m5-1",
				Type:      "agent",
				Role:      "assistant",
				Text:      "Confirmed! Pure chat renders cleanly without a project binding.",
				Content:   "Confirmed! Pure chat renders cleanly without a project binding.",
				StepIndex: 1,
				Timestamp: now.Add(-2*time.Hour - 59*time.Minute).Format(time.RFC3339),
				Model:     "gemini-4-neon-medium",
				ModelName: "Gemini 4 Neon (Medium)",
			},
		},
	}

	return projects, []*ChaosConversation{conv1, conv2, conv3, conv4, conv5}
}

func buildGiantScaleDataset(now time.Time, rng *rand.Rand) ([]ChaosProject, []*ChaosConversation) {
	projects := make([]ChaosProject, 0, 12)
	for i := 0; i < 12; i++ {
		name := fmt.Sprintf("workspace-%02d-stress-repo", i+1)
		if i == 0 {
			name = "antigravity-mobile-torture"
		} else if i == 11 {
			name = "超长中文工作区名称_日本語テスト_한국어_Türkçe_TiếngViệt_Português_🚀"
		}
		p := fmt.Sprintf("/Users/chaos/Projects/%s", name)
		projects = append(projects, ChaosProject{
			ID:           fmt.Sprintf("proj-giant-%02d", i+1),
			Name:         name,
			Path:         p,
			WorkspaceURI: "file://" + p,
			GitBranch:    "main",
		})
	}

	convs := make([]*ChaosConversation, 0, 260)

	// 1. Mega Torture Conversation: 160 messages + 110KB torture markdown/KaTeX/HTML/RTL/Emoji payload
	megaMsgs := make([]ChaosMessage, 0, 162)
	megaStart := now.Add(-6 * time.Hour)
	for turn := 0; turn < 79; turn++ {
		tsU := megaStart.Add(time.Duration(turn*2) * time.Minute).Format(time.RFC3339)
		tsA := megaStart.Add(time.Duration(turn*2+1) * time.Minute).Format(time.RFC3339)
		megaMsgs = append(megaMsgs, ChaosMessage{
			ID:        fmt.Sprintf("giant-u-%d", turn),
			Type:      "user",
			Role:      "user",
			Text:      fmt.Sprintf("Turn #%d: Stress render check with `inline_code_%d` and unicode 🚀👨‍👩‍👧‍👦 العربية עברית 中文 日本語", turn+1, turn),
			Content:   fmt.Sprintf("Turn #%d: Stress render check with `inline_code_%d` and unicode 🚀👨‍👩‍👧‍👦 العربية עברית 中文 日本語", turn+1, turn),
			StepIndex: turn * 2,
			Timestamp: tsU,
		})
		reply := fmt.Sprintf(
			"#### Response Turn %d\n\nFormula: $\\sum_{k=1}^{%d} \\frac{1}{k^2} = \\frac{\\pi^2}{6}$.\n\n```swift\nstruct Stress_%d: Sendable { let value = %d }\n```\n",
			turn+1, turn+10, turn, turn*42,
		)
		megaMsgs = append(megaMsgs, ChaosMessage{
			ID:        fmt.Sprintf("giant-a-%d", turn),
			Type:      "agent",
			Role:      "assistant",
			Text:      reply,
			Content:   reply,
			StepIndex: turn*2 + 1,
			Timestamp: tsA,
			Model:     "gemini-4-neon-xhigh",
			ModelName: "Gemini 4 Neon (XHigh)",
		})
	}
	tortureBody := buildTortureMarkdownPayload()
	megaMsgs = append(megaMsgs, ChaosMessage{
		ID:        "giant-torture-user",
		Type:      "user",
		Role:      "user",
		Text:      "Render the 110KB kitchen-sink torture payload (XSS probes, broken tags, 50 KaTeX formulas, 80-row table, 400-char URL, RTL/CJK/ZWJ).",
		Content:   "Render the 110KB kitchen-sink torture payload (XSS probes, broken tags, 50 KaTeX formulas, 80-row table, 400-char URL, RTL/CJK/ZWJ).",
		StepIndex: len(megaMsgs),
		Timestamp: now.Add(-2 * time.Minute).Format(time.RFC3339),
	})
	megaMsgs = append(megaMsgs, ChaosMessage{
		ID:               "giant-torture-agent",
		Type:             "agent",
		Role:             "assistant",
		Text:             tortureBody,
		Content:          tortureBody,
		StepIndex:        len(megaMsgs),
		Timestamp:        now.Add(-1 * time.Minute).Format(time.RFC3339),
		Thinking:         strings.Repeat("Deep reasoning token block verifying scrollable thinking collapse without ANR. ", 40),
		ThinkingDuration: "18.4s",
		Model:            "gemini-4-neon-xhigh",
		ModelName:        "Gemini 4 Neon (XHigh)",
	})

	convs = append(convs, &ChaosConversation{
		ID:            "chaos-giant-1",
		Title:         "🔥 110KB Torture Markdown + 160 Turns + KaTeX + RTL + XSS Probes",
		WorkspaceURI:  projects[0].WorkspaceURI,
		WorkspaceName: projects[0].Name,
		Status:        "CASCADE_RUN_STATUS_IDLE",
		ModelID:       "gemini-4-neon-xhigh",
		ModelName:     "Gemini 4 Neon (XHigh)",
		StartedAt:     megaStart.Format(time.RFC3339),
		LastModified:  now.Add(-10 * time.Second),
		Pinned:        true,
		Messages:      megaMsgs,
	})

	// 2. Sparse / Edge-Nulls / Unknown-Status Conversation
	convs = append(convs, &ChaosConversation{
		ID:              "chaos-edge-nulls",
		Title:           "", // Intentionally blank title
		WorkspaceURI:    "",
		WorkspaceName:   "",
		Status:          "CASCADE_RUN_STATUS_FUTURE_UNKNOWN_999",
		ModelID:         "model-future-unknown-v9",
		ModelName:       "",
		StartedAt:       "not-a-valid-timestamp",
		LastModified:    now.Add(-20 * time.Second),
		InjectEdgeNulls: true,
		Messages: []ChaosMessage{
			{
				ID:        "edge-0",
				Type:      "user",
				Role:      "user",
				Text:      "",
				Content:   "",
				StepIndex: 0,
			},
			{
				ID:        "edge-1",
				Type:      "agent",
				Role:      "assistant",
				Text:      "<script>window.__mgyChaosXSS=true;</script><img src=x onerror=\"window.__mgyChaosXSS=true\"> [bad](javascript:window.__mgyChaosXSS=true) ```unclosed_fence\nline without closing",
				Content:   "<script>window.__mgyChaosXSS=true;</script><img src=x onerror=\"window.__mgyChaosXSS=true\"> [bad](javascript:window.__mgyChaosXSS=true) ```unclosed_fence\nline without closing",
				StepIndex: 1,
			},
		},
	})

	// 3. 258 additional conversations across 12 workspaces for list scroll/search stress
	statuses := []string{
		"CASCADE_RUN_STATUS_IDLE",
		"CASCADE_RUN_STATUS_IDLE",
		"CASCADE_RUN_STATUS_IDLE",
		"CASCADE_RUN_STATUS_RUNNING",
		"CASCADE_RUN_STATUS_WAITING_FOR_USER",
		"CASCADE_RUN_STATUS_ERROR",
	}
	for i := 0; i < 258; i++ {
		p := projects[i%len(projects)]
		st := statuses[rng.Intn(len(statuses))]
		cid := fmt.Sprintf("chaos-bulk-%03d", i+1)
		title := fmt.Sprintf("Stress Session #%03d — %s [edge:%s]", i+1, p.Name, []string{"中文测试", "日本語", "한국어", "العربية", "🚀✨", "a/b/c?x=1&y=2"}[i%6])
		if i%37 == 0 {
			title = strings.Repeat("超长标题截断测试LongTitleWithoutSpaces", 6)
		}
		modTime := now.Add(-time.Duration(i+1) * time.Minute)
		c := &ChaosConversation{
			ID:            cid,
			Title:         title,
			WorkspaceURI:  p.WorkspaceURI,
			WorkspaceName: p.Name,
			Status:        st,
			ModelID:       "gemini-4-neon-high",
			ModelName:     "Gemini 4 Neon (High)",
			StartedAt:     modTime.Add(-10 * time.Minute).Format(time.RFC3339),
			LastModified:  modTime,
			Unread:        i%5 == 0,
			HasError:      st == "CASCADE_RUN_STATUS_ERROR",
			Messages: []ChaosMessage{
				{
					ID:        cid + "-u0",
					Type:      "user",
					Role:      "user",
					Text:      fmt.Sprintf("Bulk prompt %d in %s", i+1, p.Name),
					Content:   fmt.Sprintf("Bulk prompt %d in %s", i+1, p.Name),
					StepIndex: 0,
					Timestamp: modTime.Add(-5 * time.Minute).Format(time.RFC3339),
				},
				{
					ID:        cid + "-a1",
					Type:      "agent",
					Role:      "assistant",
					Text:      fmt.Sprintf("Bulk response %d with inline code `fn_%d()` and math $x_%d^2 + y_%d^2 = r^2$.", i+1, i, i, i),
					Content:   fmt.Sprintf("Bulk response %d with inline code `fn_%d()` and math $x_%d^2 + y_%d^2 = r^2$.", i+1, i, i, i),
					StepIndex: 1,
					Timestamp: modTime.Format(time.RFC3339),
					Model:     "gemini-4-neon-high",
					ModelName: "Gemini 4 Neon (High)",
				},
			},
		}
		if st == "CASCADE_RUN_STATUS_ERROR" {
			c.ErrorMessage = "Synthetic chaos error #" + fmt.Sprint(i+1)
		}
		convs = append(convs, c)
	}

	return projects, convs
}

func buildTortureMarkdownPayload() string {
	var b strings.Builder
	b.Grow(120 * 1024)

	b.WriteString("# Multigravity 110KB Torture Payload\n\n")
	b.WriteString("> [!WARNING]\n> Contains adversarial Markdown, XSS probes, KaTeX bursts, RTL scripts, ZWJ emoji, and unbroken URLs.\n\n")

	// XSS & HTML sanitization probes
	b.WriteString("## 1. Sanitization Probes\n")
	b.WriteString("<script>window.__mgyChaosXSS = 'script';</script>\n")
	b.WriteString("<img src=\"x\" onerror=\"window.__mgyChaosXSS='img'\">\n")
	b.WriteString("<svg onload=\"window.__mgyChaosXSS='svg'\"></svg>\n")
	b.WriteString("[Click XSS](javascript:window.__mgyChaosXSS='href')\n\n")

	// Unbroken 420-char URL & CJK/RTL/ZWJ mix
	b.WriteString("## 2. Text Wrapping & BiDi Stress\n")
	b.WriteString("https://example.invalid/" + strings.Repeat("segment_without_spaces_", 18) + "end\n\n")
	b.WriteString("BiDi Mix: مرحبا بالعالم שלום עולם 中文混排 日本語テスト 한국어 🚀👨‍👩‍👧‍👦🏳️‍🌈👩🏽‍💻\n\n")

	// 50 KaTeX formulas (inline + display + intentionally malformed TeX)
	b.WriteString("## 3. KaTeX Formula Burst\n")
	for i := 1; i <= 45; i++ {
		fmt.Fprintf(&b, "- Eq %d: $\\int_0^\\infty e^{-%d x^2}\\,dx = \\frac{\\sqrt{\\pi}}{2\\sqrt{%d}}$ and $\\mathbf{A}_{%d} \\otimes \\mathbf{B}_{%d}$\n", i, i, i, i, i)
	}
	b.WriteString("$$\n\\begin{bmatrix} 1 & 2 & 3 \\\\ 4 & 5 & 6 \\\\ 7 & 8 & 9 \\end{bmatrix} \\cdot \\vec{x} = \\lambda \\vec{x}\n$$\n")
	b.WriteString("Malformed TeX probe: $\\frac{1}{\\broken_macro{unclosed$ and $$\\left( 1 + 2 $$\n\n")

	// 80-row wide Markdown table
	b.WriteString("## 4. Wide 80-Row Table\n")
	b.WriteString("| Row | Endpoint | Latency P50 | Latency P99 | Status | Notes |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
	for i := 1; i <= 80; i++ {
		fmt.Fprintf(&b, "| %02d | `/gateway/cascade/messages?turn=%d` | %dms | %dms | `OK` | Wide cell stress payload with `code_%d` and **bold** |\n", i, i, i*2, i*7, i)
	}
	b.WriteString("\n")

	// Multiple large syntax-highlighted code blocks to reach ~110KB
	b.WriteString("## 5. Large Code Blocks\n")
	for block := 1; block <= 14; block++ {
		fmt.Fprintf(&b, "```go\n// Torture code block #%d\npackage stress_%d\n\n", block, block)
		for line := 1; line <= 95; line++ {
			fmt.Fprintf(&b, "func Handler_%d_%d(ctx context.Context, payload []byte) (int, error) { return len(payload) + %d, nil }\n", block, line, block*line)
		}
		b.WriteString("```\n\n")
	}

	// Intentionally unclosed bold/italic/code at tail
	b.WriteString("## 6. Malformed Tail\n**unclosed bold _unclosed italic `unclosed inline\n")
	return b.String()
}
