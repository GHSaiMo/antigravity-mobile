package proxy

import "testing"

func TestResolveSessionGroupingMetadata(t *testing.T) {
	cases := []struct {
		name        string
		summary     map[string]interface{}
		wsURIs      []string
		isCloud     bool
		isScheduled bool
		wantRepo    string
		wantEnvKind string
		wantEnvName string
	}{
		{
			name:        "local repo",
			wsURIs:      []string{"file:///workspace/demo-repo"},
			wantRepo:    "demo-repo",
			wantEnvKind: "local",
			wantEnvName: "Local",
		},
		{
			name:        "worktree collapses repo name and marks worktree env",
			wsURIs:      []string{"file:///workspace/demo-repo_worktrees/feat-grouping"},
			wantRepo:    "demo-repo",
			wantEnvKind: "worktree",
			wantEnvName: "Worktree",
		},
		{
			name:        "dot worktrees directory also marks worktree env",
			wsURIs:      []string{"file:///workspace/demo-repo/.worktrees/feat-dot"},
			wantRepo:    "demo-repo",
			wantEnvKind: "worktree",
			wantEnvName: "Worktree",
		},
		{
			name:        "cloud pure chat skips sandbox home repo",
			wsURIs:      []string{"file:///home/antigravity"},
			isCloud:     true,
			wantRepo:    "",
			wantEnvKind: "cloud",
			wantEnvName: "Cloud",
		},
		{
			name:        "remote ssh workspace extracts host",
			wsURIs:      []string{"ssh://dev@prod-box/srv/app-api"},
			wantRepo:    "app-api",
			wantEnvKind: "remote",
			wantEnvName: "prod-box",
		},
		{
			name:        "scheduled task without repo",
			isScheduled: true,
			wantRepo:    "",
			wantEnvKind: "scheduled",
			wantEnvName: "Scheduled",
		},
		{
			name: "custom environmentId from trajectoryMetadata",
			summary: map[string]interface{}{
				"trajectoryMetadata": map[string]interface{}{
					"environmentId": "staging-gpu",
				},
			},
			wantRepo:    "",
			wantEnvKind: "custom",
			wantEnvName: "staging-gpu",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotRepo, gotKind, gotName := resolveSessionGroupingMetadata(tc.summary, tc.wsURIs, tc.isCloud, tc.isScheduled)
			if gotRepo != tc.wantRepo || gotKind != tc.wantEnvKind || gotName != tc.wantEnvName {
				t.Fatalf("got (%q, %q, %q), want (%q, %q, %q)",
					gotRepo, gotKind, gotName, tc.wantRepo, tc.wantEnvKind, tc.wantEnvName)
			}
		})
	}
}
