package hub

import "testing"

func TestIsHubSummarySubagent_FiltersHiddenAndOneShotCLI(t *testing.T) {
	cases := []struct {
		name string
		sum  map[string]any
		want bool
	}{
		{
			name: "normal conversation",
			sum:  map[string]any{"summary": "Hello"},
			want: false,
		},
		{
			name: "interactive CLI conversation stays visible",
			sum: map[string]any{
				"source": "CORTEX_TRAJECTORY_SOURCE_CLI",
				"trajectoryMetadata": map[string]any{
					"interactionMode": "INTERACTION_MODE_INTERACTIVE",
				},
			},
			want: false,
		},
		{
			name: "hideFromConversationList",
			sum: map[string]any{
				"trajectoryMetadata": map[string]any{
					"sourceMetadata": map[string]any{"hideFromConversationList": true},
				},
			},
			want: true,
		},
		{
			name: "CLI_INVOCATION_MODE_PRINT",
			sum: map[string]any{
				"source": "CORTEX_TRAJECTORY_SOURCE_CLI",
				"trajectoryMetadata": map[string]any{
					"sourceMetadata": map[string]any{"cliInvocationMode": "CLI_INVOCATION_MODE_PRINT"},
				},
			},
			want: true,
		},
		{
			name: "CLI_INVOCATION_MODE_STREAM_JSON",
			sum: map[string]any{
				"source": "CORTEX_TRAJECTORY_SOURCE_CLI",
				"trajectoryMetadata": map[string]any{
					"sourceMetadata": map[string]any{"cliInvocationMode": "CLI_INVOCATION_MODE_STREAM_JSON"},
				},
			},
			want: true,
		},
		{
			name: "CLI non-interactive",
			sum: map[string]any{
				"source": "CORTEX_TRAJECTORY_SOURCE_CLI",
				"trajectoryMetadata": map[string]any{
					"interactionMode": "INTERACTION_MODE_NON_INTERACTIVE",
				},
			},
			want: true,
		},
		{
			name: "side question stays visible",
			sum: map[string]any{
				"isSideQuestion": true,
				"trajectoryMetadata": map[string]any{
					"sourceMetadata": map[string]any{"hideFromConversationList": true},
				},
			},
			want: false,
		},
		{
			name: "standalone fork stays visible even with inherited parent and script",
			sum: map[string]any{
				"forkParentConversationId": "orig-parent",
				"parentConversationId":     "orig-parent",
				"nestingDepth":             float64(1),
				"trajectoryMetadata": map[string]any{
					"parentConversationId": "orig-parent",
					"agentScript":          map[string]any{"name": "helper"},
				},
			},
			want: false,
		},
		{
			name: "promoted branch with negative forkStepIndex stays visible",
			sum: map[string]any{
				"branchParentId": "parent-1234",
				"forkStepIndex":  float64(-1),
				"trajectoryMetadata": map[string]any{
					"parentConversationId": "parent-1234",
				},
			},
			want: false,
		},
		{
			name: "mainAgent script stays visible",
			sum: map[string]any{
				"trajectoryMetadata": map[string]any{
					"agentScript": map[string]any{"name": "default-main", "mainAgent": true},
				},
			},
			want: false,
		},
		{
			name: "top-level custom agentScript without boolean flags stays visible",
			sum: map[string]any{
				"trajectoryMetadata": map[string]any{
					"rootConversationId": "conv-custom-1",
					"interactionMode":    "INTERACTION_MODE_INTERACTIVE",
					"agentScript":        map[string]any{"name": "exp"},
				},
			},
			want: false,
		},
		{
			name: "subagent script with mainAgent=true and subagent=true stays hidden",
			sum: map[string]any{
				"trajectoryMetadata": map[string]any{
					"agentScript": map[string]any{"name": "helper", "mainAgent": true, "subagent": true},
				},
			},
			want: true,
		},
		{
			name: "hidden agentScript stays hidden",
			sum: map[string]any{
				"trajectoryMetadata": map[string]any{
					"agentScript": map[string]any{"name": "internal", "hidden": true},
				},
			},
			want: true,
		},
		{
			name: "interactivelyResumed CLI session stays visible",
			sum: map[string]any{
				"source": "CORTEX_TRAJECTORY_SOURCE_CLI",
				"annotations": map[string]any{
					"interactivelyResumed": true,
				},
				"trajectoryMetadata": map[string]any{
					"interactionMode": "INTERACTION_MODE_NON_INTERACTIVE",
					"sourceMetadata": map[string]any{
						"cliInvocationMode":        "CLI_INVOCATION_MODE_PRINT",
						"hideFromConversationList": true,
					},
				},
			},
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isHubSummarySubagent(tc.sum); got != tc.want {
				t.Fatalf("isHubSummarySubagent(%s) = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}

func TestSanitizeHubVisibleSummaryForClients_StripsNonSubagentAgentScript(t *testing.T) {
	sum := map[string]any{
		"summary": "Custom Agent Chat",
		"trajectoryMetadata": map[string]any{
			"projectId":   "proj-custom",
			"agentScript": map[string]any{"name": "exp"},
		},
	}
	sanitizeHubVisibleSummaryForClients(sum)
	meta := sum["trajectoryMetadata"].(map[string]any)
	if _, exists := meta["agentScript"]; exists {
		t.Fatalf("expected bare non-subagent agentScript to be stripped, got %+v", meta)
	}
	if meta["projectId"] != "proj-custom" {
		t.Fatalf("expected projectId preserved, got %+v", meta)
	}
}
