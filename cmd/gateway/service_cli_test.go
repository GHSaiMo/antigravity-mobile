package main

import (
	"testing"
	"time"
)

func TestHasHelpArg(t *testing.T) {
	if !hasHelpArg([]string{"-h"}) || !hasHelpArg([]string{"--help"}) || !hasHelpArg([]string{"HELP"}) {
		t.Fatalf("expected help args to be recognized")
	}
	if hasHelpArg([]string{"-n", "50"}) {
		t.Fatalf("did not expect -n 50 to be treated as help")
	}
}

func TestNormalizeTopLevelCommandService(t *testing.T) {
	if got := normalizeTopLevelCommand("service"); got != "service" {
		t.Fatalf("normalizeTopLevelCommand(service) = %q, want service", got)
	}
}

func TestServiceActionTimeout(t *testing.T) {
	if got := serviceActionTimeout("start"); got != 20*time.Second {
		t.Fatalf("serviceActionTimeout(start) = %v, want 20s", got)
	}
	if got := serviceActionTimeout("stop"); got != 20*time.Second {
		t.Fatalf("serviceActionTimeout(stop) = %v, want 20s", got)
	}
	if got := serviceActionTimeout("restart"); got < 30*time.Second {
		t.Fatalf("serviceActionTimeout(restart) = %v, want >= 30s for independent stop/start phases", got)
	}
}
