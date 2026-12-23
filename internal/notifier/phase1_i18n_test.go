package notifier

import (
	"strings"
	"testing"

	"antigravity-mobile/internal/i18n"
)

func TestPhase1_RedactionAndRoutingFixes(t *testing.T) {
	// 1. redactForwardedPushPayload must NOT misclassify antigravity_auto_compact as Approval
	ac := redactForwardedPushPayload(PushPayload{
		Title:    "Secret Workspace · Auto-Compact",
		Body:     "Sensitive prompt content",
		Category: "antigravity_auto_compact",
	})
	acTitle, acBody := ac.Localize(i18n.LangEn)
	if strings.Contains(acTitle, "Approval") || strings.Contains(acBody, "Sensitive prompt") {
		t.Fatalf("antigravity_auto_compact redacted improperly: title=%q body=%q", acTitle, acBody)
	}

	// 2. redactForwardedPushPayload preserves CI success vs failure identity without leaking secret body
	ciOK := redactForwardedPushPayload(PushPayload{
		Title:    "org/secret-repo passed",
		Body:     "Secret commit message",
		Category: "antigravity_complete",
		Meta:     &PushMeta{EventType: "ci_complete", ActionLabel: "ci"},
	})
	ciOKTitle, ciOKBody := ciOK.Localize(i18n.LangEn)
	if strings.Contains(ciOKBody, "Secret commit") || strings.Contains(ciOKTitle, "secret-repo") {
		t.Fatalf("ci_complete leaked sensitive info: title=%q body=%q", ciOKTitle, ciOKBody)
	}
	ciFail := redactForwardedPushPayload(PushPayload{
		Title:    "org/secret-repo failed",
		Body:     "Secret error trace",
		Category: "antigravity_error",
		Meta:     &PushMeta{EventType: "ci_failed", ActionLabel: "ci"},
	})
	ciFailTitle, ciFailBody := ciFail.Localize(i18n.LangEn)
	if ciFailTitle == ciOKTitle || strings.Contains(ciFailBody, "Secret error") {
		t.Fatalf("ci_failed redaction broken: fail=(%q,%q) ok=(%q,%q)", ciFailTitle, ciFailBody, ciOKTitle, ciOKBody)
	}

	// 3. eventGroupForCategory maps antigravity_auto_compact cleanly
	if got := eventGroupForCategory("antigravity_auto_compact"); got != "complete" {
		t.Fatalf("eventGroupForCategory(antigravity_auto_compact) = %q, want complete", got)
	}

	// 4. resolveAlertSound respects SoundError for antigravity_stall
	target := APNsAlertTarget{SoundError: "chime", SoundComplete: "glass"}
	if got := resolveAlertSound(target, PushPayload{Category: "antigravity_stall"}); got != "chime.caf" {
		t.Fatalf("resolveAlertSound(antigravity_stall) = %q, want chime.caf", got)
	}

	// 5. Hebrew quotes (zero «/») & Arabic/Hebrew singular 1 minute fixes
	heBody := msgBodyAutoCompactThresholdFor(i18n.LangHe, 80, "160K")
	if strings.Contains(heBody, "«") || strings.Contains(heBody, "»") {
		t.Fatalf("Hebrew auto-compact body contains French guillemets: %q", heBody)
	}
	arStall1 := msgBodyStallAlertFor(i18n.LangAr, 1)
	if !strings.Contains(arStall1, "دقيقة") || strings.Contains(arStall1, "دقائق") {
		t.Fatalf("Arabic singular 1 min stall body wrong: %q", arStall1)
	}
	heStall1 := msgBodyStallAlertFor(i18n.LangHe, 1)
	if !strings.Contains(heStall1, "דקה") || strings.Contains(heStall1, "דקות") {
		t.Fatalf("Hebrew singular 1 min stall body wrong: %q", heStall1)
	}
	arIdle1 := msgBodyAutoCompactIdleFor(i18n.LangAr, "120K", 1)
	if !strings.Contains(arIdle1, "دقيقة") || strings.Contains(arIdle1, "دقائق") {
		t.Fatalf("Arabic singular 1 min idle body wrong: %q", arIdle1)
	}
	heIdle1 := msgBodyAutoCompactIdleFor(i18n.LangHe, "120K", 1)
	if !strings.Contains(heIdle1, "דקה") || strings.Contains(heIdle1, "דקות") {
		t.Fatalf("Hebrew singular 1 min idle body wrong: %q", heIdle1)
	}
}
