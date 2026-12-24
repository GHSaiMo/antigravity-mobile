package cockpit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestBugsCockpit_ArchiveConversationTokensNoConcurrentMapRace(t *testing.T) {
	t.Setenv("MGY_DISABLE_PRICING_SYNC", "1")
	t.Setenv("MGY_DISABLE_FX_SYNC", "1")

	tempHome := t.TempDir()
	cockpitDir := filepath.Join(tempHome, ".cockpit_tools")
	if err := os.MkdirAll(cockpitDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", tempHome)
	t.Setenv("USERPROFILE", tempHome)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)
	t.Setenv("COCKPIT_DATA_DIR", "")

	convID := "conv-race-map-1"
	logDir := filepath.Join(tempHome, ".gemini", "antigravity", "brain", convID, ".system_generated", "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	transcriptPath := filepath.Join(logDir, "transcript.jsonl")
	logLine := `{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-20T10:00:00Z","input_tokens":500,"output_tokens":100,"callId":"call-race-1","chatModel":{"model":"MODEL_PLACEHOLDER_M532"}}` + "\n"
	if err := os.WriteFile(transcriptPath, []byte(logLine), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(transcriptPath)
	if err != nil {
		t.Fatal(err)
	}

	ledgerPath := filepath.Join(cockpitDir, "token_history_ledger.json")

	for iter := 0; iter < 80; iter++ {
		// Seed a current-version ledger entry whose Size/ModTimeNano match the transcript on disk
		// and whose Days/Models map contains a "default" entry. GetTokenHistory skips reparsing
		// (no conversation .db) and mutates sess.Days / day.Models in sanitizeLedgerDefaultEntriesWithResolved
		// under historyMu while ArchiveConversationTokens inspects existing.Days / day.Models.
		days := make(map[string]DailyTokenRecord, 32)
		for d := 1; d <= 20; d++ {
			dk := "2026-12-" + string([]byte{byte('0' + d/10), byte('0' + d%10)})
			days[dk] = DailyTokenRecord{
				Date:    dk,
				Total:   600,
				Input:   500,
				Output:  100,
				Steps:   1,
				CostUSD: 0.002,
				Models: map[string]int64{
					"default":               300,
					"Gemini 4 Neon (High)": 300,
				},
				ModelDetails: map[string]*ModelTokenBreakdown{
					"default": {
						Model:  "default",
						Total:  300,
						Input:  250,
						Output: 50,
						Steps:  1,
					},
					"Gemini 4 Neon (High)": {
						Model:  "Gemini 4 Neon (High)",
						Total:  300,
						Input:  250,
						Output: 50,
						Steps:  1,
					},
				},
			}
		}
		seed := &tokenHistoryLedger{
			Version: currentTokenHistoryLedgerVersion,
			Sessions: map[string]ledgerSession{
				"desktop:" + convID: {
					Source:      "desktop",
					Size:        st.Size(),
					ModTimeNano: st.ModTime().UnixNano(),
					Days:        days,
				},
			},
		}

		historyMu.Lock()
		cachedLedger = seed
		cachedLedgerPath = ledgerPath
		cachedHistoryResp = nil
		historyMu.Unlock()

		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(5)
		go func() {
			defer wg.Done()
			<-start
			_, _ = GetTokenHistory(true)
		}()
		for g := 0; g < 4; g++ {
			go func() {
				defer wg.Done()
				<-start
				for k := 0; k < 5; k++ {
					ArchiveConversationTokens(convID)
				}
			}()
		}
		close(start)
		wg.Wait()
	}
}

func TestBugsCockpit_BuildUpdatedLegacyAuthStatus_NullJSONNoPanic(t *testing.T) {
	name := "Alice"
	acc := &CockpitAccountDetail{
		Email: "alice@example.com",
		Name:  &name,
		Token: CockpitTokenData{AccessToken: "ya29.test-token"},
	}

	got, err := buildUpdatedLegacyAuthStatus("null", acc, []byte("proto-payload"))
	if err != nil {
		t.Fatalf("buildUpdatedLegacyAuthStatus(null) unexpected error: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(got), &parsed); err != nil {
		t.Fatalf("invalid JSON returned: %v (%q)", err, got)
	}
	if parsed["email"] != "alice@example.com" {
		t.Errorf("email = %v, want alice@example.com", parsed["email"])
	}
	if parsed["name"] != "Alice" {
		t.Errorf("name = %v, want Alice", parsed["name"])
	}
	if parsed["apiKey"] != "ya29.test-token" {
		t.Errorf("apiKey = %v, want ya29.test-token", parsed["apiKey"])
	}
	if parsed["userStatusProtoBinaryBase64"] == "" || parsed["userStatusProtoBinaryBase64"] == nil {
		t.Errorf("expected userStatusProtoBinaryBase64 to be populated")
	}
}
