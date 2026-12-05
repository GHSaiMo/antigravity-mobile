package notifier

import (
	"testing"
	"time"

	"antigravity-mobile/internal/proxy"
)

func TestDismissedProceedSuppressesApprovalKeyAndLiveActivityState(t *testing.T) {
	details := &proxy.TrajectoryDetails{
		CascadeID:        "44444444-4444-4444-4444-444444444444",
		Title:            "Supply Strategy Procurement",
		Status:           "CASCADE_RUN_STATUS_IDLE",
		TotalSteps:       122,
		CanProceed:       true,
		ProceedDismissed: false,
	}

	if got := approvalKeyForDetails(details); got != "proceed:122" {
		t.Fatalf("expected active proceed approval key 'proceed:122', got %q", got)
	}
	stateActive := BuildContentStateForLang(details, time.Now(), "en")
	if !stateActive.HasPendingAction || stateActive.Status != "WAITING_APPROVAL" {
		t.Fatalf("expected WAITING_APPROVAL when proceed not dismissed, got status=%s hasPending=%v", stateActive.Status, stateActive.HasPendingAction)
	}

	details.ProceedDismissed = true
	if got := approvalKeyForDetails(details); got != "" {
		t.Fatalf("expected dismissed proceed approval key to be empty, got %q", got)
	}
	stateDismissed := BuildContentStateForLang(details, time.Now(), "en")
	if stateDismissed.HasPendingAction || stateDismissed.Status != "COMPLETED" {
		t.Fatalf("expected COMPLETED without pending action once proceed dismissed, got status=%s hasPending=%v", stateDismissed.Status, stateDismissed.HasPendingAction)
	}
	redactedDismissed := BuildRedactedContentStateForLang(details, time.Now(), "en")
	if redactedDismissed.HasPendingAction || redactedDismissed.Status != "COMPLETED" {
		t.Fatalf("expected redacted state COMPLETED without pending action once proceed dismissed, got status=%s hasPending=%v", redactedDismissed.Status, redactedDismissed.HasPendingAction)
	}
}

func TestDismissedInteractionAndErrorSuppressNotifierAndLiveActivity(t *testing.T) {
	pi := &proxy.PendingInteraction{Type: "run_command", StepIndex: 12, Target: "rm -rf /tmp/x"}
	details := &proxy.TrajectoryDetails{
		CascadeID:            "55555555-5555-5555-5555-555555555555",
		Title:                "Dismissed Interaction Task",
		Status:               "CASCADE_RUN_STATUS_IDLE",
		TotalSteps:           15,
		PendingInteraction:   pi,
		InteractionDismissed: true,
	}

	if hasActiveInteraction(details) {
		t.Fatal("expected hasActiveInteraction=false when InteractionDismissed=true")
	}
	if got := approvalKeyForDetails(details); got != "" {
		t.Fatalf("expected empty approval key for dismissed interaction, got %q", got)
	}
	st := BuildContentStateForLang(details, time.Now(), "en")
	if st.HasPendingAction || st.Status != "COMPLETED" {
		t.Fatalf("expected COMPLETED without pending action for dismissed interaction, got status=%s hasPending=%v", st.Status, st.HasPendingAction)
	}
	rst := BuildRedactedContentStateForLang(details, time.Now(), "en")
	if rst.HasPendingAction || rst.Status != "COMPLETED" {
		t.Fatalf("expected redacted COMPLETED without pending action for dismissed interaction, got status=%s hasPending=%v", rst.Status, rst.HasPendingAction)
	}

	errDetails := &proxy.TrajectoryDetails{
		CascadeID:      "66666666-6666-6666-6666-666666666666",
		Title:          "Dismissed Error Task",
		Status:         "CASCADE_RUN_STATUS_ERROR",
		TotalSteps:     20,
		HasError:       true,
		ErrorDismissed: true,
	}
	if hasActiveError(errDetails) {
		t.Fatal("expected hasActiveError=false when ErrorDismissed=true")
	}
	errSt := BuildContentStateForLang(errDetails, time.Now(), "en")
	if errSt.Status == "FAILED" {
		t.Fatalf("expected dismissed error not to surface as FAILED, got %s", errSt.Status)
	}
	errRst := BuildRedactedContentStateForLang(errDetails, time.Now(), "en")
	if errRst.Status == "FAILED" {
		t.Fatalf("expected redacted dismissed error not to surface as FAILED, got %s", errRst.Status)
	}
}
