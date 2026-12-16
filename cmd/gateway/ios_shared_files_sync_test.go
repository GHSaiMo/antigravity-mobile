package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestIOSSharedExtensionFilesStayInSync guards the 4 mirrored Swift files shared
// between the main Multigravity target and its Widget / Live Activity / Share
// extensions (which use separate Xcode PBXFileSystemSynchronizedRootGroup roots).
// Updating one copy without mirroring the other would silently drift extension behavior.
func TestIOSSharedExtensionFilesStayInSync(t *testing.T) {
	pairs := [][2]string{
		{
			"ios/Multigravity/Models/QuotaWidgetShared.swift",
			"ios/ActivityExtension/QuotaWidgetShared.swift",
		},
		{
			"ios/Multigravity/Models/AgentLiveActivityIntents.swift",
			"ios/ActivityExtension/AgentLiveActivityIntents.swift",
		},
		{
			"ios/Multigravity/Models/AgentActivityAttributes.swift",
			"ios/ActivityExtension/AgentActivityAttributes.swift",
		},
		{
			"ios/Multigravity/Models/ShareExtensionHandoff.swift",
			"ios/ShareExtension/ShareExtensionHandoff.swift",
		},
	}

	repoRoot := filepath.Join("..", "..")
	for _, pair := range pairs {
		leftPath := filepath.Join(repoRoot, pair[0])
		rightPath := filepath.Join(repoRoot, pair[1])
		left, err := os.ReadFile(leftPath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) && os.Getenv("GITHUB_ACTIONS") != "true" {
				t.Skipf("skipping iOS shared extension sync check: %s not present in partial workspace (e.g. scripts/test-on-nas.sh)", leftPath)
			}
			t.Fatalf("read %s: %v", pair[0], err)
		}
		right, err := os.ReadFile(rightPath)
		if err != nil {
			t.Fatalf("read %s: %v", pair[1], err)
		}
		if !bytes.Equal(left, right) {
			t.Errorf("mirrored iOS extension file drifted:\n  app copy: %s (%d bytes)\n  ext copy: %s (%d bytes)\nkeep both copies byte-identical",
				pair[0], len(left), pair[1], len(right))
		}
	}
}
