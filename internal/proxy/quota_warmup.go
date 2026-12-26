package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"antigravity-mobile/internal/cockpit"
)

const (
	warmupDefaultModelID   = "gemini-4-hydrogen-low"
	warmupDefaultModelEnum = "MODEL_PLACEHOLDER_M527"
	warmupPromptText       = "Reply OK only. Do not call any tools."
	warmupTotalTimeout     = 35 * time.Second
	warmupPollInterval     = 400 * time.Millisecond
	warmupCleanupGraceTTL  = 90 * time.Second
)

// non5hPoolModelEnums lists internal Flash/Flash-Lite placeholder enums that live outside
// the Gemini 5h shared quota pool and therefore fail to start the 5h countdown window.
var non5hPoolModelEnums = map[string]bool{
	"MODEL_PLACEHOLDER_M198": true, // gemini-3.5-flash-lite
	"MODEL_PLACEHOLDER_M50":  true, // gemini-3.1-flash-lite
	"MODEL_PLACEHOLDER_M18":  true, // gemini-3-flash
	"MODEL_PLACEHOLDER_M530": true, // internal flash alias
}

// MarkEphemeralWarmupCascade hides an in-flight quota-warmup cascade from conversation lists,
// stream deltas, and Watcher notifications until cleanup completes.
func (p *Proxy) MarkEphemeralWarmupCascade(cascadeID string) {
	if p == nil {
		return
	}
	id := strings.TrimSpace(cascadeID)
	if id == "" {
		return
	}
	p.ephemeralWarmupMu.Lock()
	if p.ephemeralWarmupIDs == nil {
		p.ephemeralWarmupIDs = make(map[string]time.Time)
	}
	// Far future expiry while in-flight; FinishEphemeralWarmupCascade tightens it to 90s.
	p.ephemeralWarmupIDs[id] = time.Now().Add(10 * time.Minute)
	p.ephemeralWarmupMu.Unlock()
}

// FinishEphemeralWarmupCascade sets a short post-delete grace TTL so lagging upstream
// summary polls never briefly surface the deleted temporary warmup session.
func (p *Proxy) FinishEphemeralWarmupCascade(cascadeID string) {
	if p == nil {
		return
	}
	id := strings.TrimSpace(cascadeID)
	if id == "" {
		return
	}
	now := time.Now()
	p.ephemeralWarmupMu.Lock()
	if p.ephemeralWarmupIDs == nil {
		p.ephemeralWarmupIDs = make(map[string]time.Time)
	}
	p.ephemeralWarmupIDs[id] = now.Add(warmupCleanupGraceTTL)
	for k, exp := range p.ephemeralWarmupIDs {
		if now.After(exp) {
			delete(p.ephemeralWarmupIDs, k)
		}
	}
	p.ephemeralWarmupMu.Unlock()
}

// IsEphemeralWarmupCascade reports whether cascadeID is a temporary quota-warmup session
// that must stay invisible to clients and Watcher push notifications.
func (p *Proxy) IsEphemeralWarmupCascade(cascadeID string) bool {
	if p == nil {
		return false
	}
	id := strings.TrimSpace(cascadeID)
	if id == "" {
		return false
	}
	p.ephemeralWarmupMu.RLock()
	exp, ok := p.ephemeralWarmupIDs[id]
	p.ephemeralWarmupMu.RUnlock()
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		p.ephemeralWarmupMu.Lock()
		if curExp, exists := p.ephemeralWarmupIDs[id]; exists && time.Now().After(curExp) {
			delete(p.ephemeralWarmupIDs, id)
		}
		p.ephemeralWarmupMu.Unlock()
		return false
	}
	return true
}

func (p *Proxy) resolveWarmupTargetModel(ctx context.Context, requestedModelID string) (modelID string, modelEnum string) {
	target := strings.TrimSpace(requestedModelID)
	if target == "" {
		target = warmupDefaultModelID
	}
	p.ensureLiveModels(ctx)
	isCLI := p.IsCLIUpstream()
	resolved := liveModels.resolveSendableModelForUpstream(target, isCLI)
	if resolved.Enum != "" && !non5hPoolModelEnums[resolved.Enum] {
		canon := strings.TrimSpace(resolved.CanonicalName)
		if canon == "" {
			canon = target
		}
		return canon, resolved.Enum
	}
	// Fallback explicitly to Gemini 4 Hydrogen (Low) / M527 so we never accidentally ping M198/M530.
	return warmupDefaultModelID, warmupDefaultModelEnum
}

// RunQuotaWarmup executes one lightweight, zero-residue 5h quota warmup cycle against
// the local Antigravity language server:
//  1. StartCascade (workspace-free ephemeral session, immediately hidden from lists & Watcher)
//  2. SendUserCascadeMessage with gemini-4-hydrogen-low (MODEL_PLACEHOLDER_M527)
//  3. Poll GetCascadeTrajectory until IDLE/terminal (or timeout)
//  4. Guaranteed defer DeleteCascadeTrajectory cleanup with retries
func (p *Proxy) RunQuotaWarmup(ctx context.Context, requestedModelID string) (cockpit.QuotaWarmupExecResult, error) {
	if p == nil {
		return cockpit.QuotaWarmupExecResult{}, cockpit.ErrQuotaWarmupUnavailable
	}
	port, _ := p.ActiveUpstream()
	if port == 0 {
		return cockpit.QuotaWarmupExecResult{}, cockpit.ErrQuotaWarmupUnavailable
	}

	startedAt := time.Now()
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, warmupTotalTimeout)
	defer cancel()

	modelID, modelEnum := p.resolveWarmupTargetModel(runCtx, requestedModelID)
	res := cockpit.QuotaWarmupExecResult{
		ModelID:   modelID,
		ModelEnum: modelEnum,
	}

	// 1. Start an empty, workspace-free ephemeral cascade.
	// Mirrors HandleCreateCascade's outside-of-project payload so Antigravity 2.43+
	// never rejects an unspecified CortexTrajectorySource (HTTP 400) or attaches a workspace.
	startPayload := map[string]interface{}{
		"source":        "CORTEX_TRAJECTORY_SOURCE_CASCADE_CLIENT",
		"workspaceUris": []string{},
		"projectEnvConfig": map[string]interface{}{
			"projectId":                 "outside-of-project",
			"defaultProjectEnvironment": map[string]interface{}{},
		},
	}
	if modelEnum != "" {
		startPayload["requestedModel"] = modelEnum
	}
	startRaw, startCode, startErr := p.callUpstreamRPC(runCtx, "StartCascade", startPayload)
	if startErr != nil {
		res.DurationMs = time.Since(startedAt).Milliseconds()
		return res, fmt.Errorf("StartCascade failed: %w", startErr)
	}
	if startCode != http.StatusOK {
		res.DurationMs = time.Since(startedAt).Milliseconds()
		return res, fmt.Errorf("StartCascade returned HTTP %d: %s", startCode, strings.TrimSpace(string(startRaw)))
	}
	var startRes struct {
		CascadeID string `json:"cascadeId"`
	}
	if err := json.Unmarshal(startRaw, &startRes); err != nil || strings.TrimSpace(startRes.CascadeID) == "" {
		res.DurationMs = time.Since(startedAt).Milliseconds()
		return res, fmt.Errorf("StartCascade returned empty cascadeId")
	}
	cascadeID := strings.TrimSpace(startRes.CascadeID)
	p.MarkEphemeralWarmupCascade(cascadeID)

	// Guaranteed best-effort cleanup even on error, cancellation, or timeout.
	cleanup := func(cancelFirst bool) bool {
		defer p.FinishEphemeralWarmupCascade(cascadeID)
		if cancelFirst {
			cancelCtx, cancelFn := context.WithTimeout(context.Background(), 3*time.Second)
			_, _, _ = p.callUpstreamRPC(cancelCtx, "CancelCascadeInvocation", map[string]interface{}{
				"cascadeId": cascadeID,
			})
			cancelFn()
		}
		delOK := false
		for attempt := 0; attempt < 3; attempt++ {
			delCtx, delCancel := context.WithTimeout(context.Background(), 6*time.Second)
			delBody, delCode, delErr := p.callUpstreamRPC(delCtx, "DeleteCascadeTrajectory", map[string]interface{}{
				"cascadeId": cascadeID,
			})
			delCancel()
			if delErr == nil && (delCode == http.StatusOK || delCode == http.StatusNotFound) {
				delOK = true
				break
			}
			if delErr == nil && delCode >= 500 && cascadeIDRe.MatchString(cascadeID) && isBrainDirNotEmptyDeleteError(delBody, cascadeID) {
				if brainDir := p.resolveAntigravitySubPath("brain", cascadeID); brainDir != "" {
					_ = os.RemoveAll(brainDir)
				}
			}
			if attempt < 2 {
				time.Sleep(300 * time.Millisecond)
			}
		}
		RecordDeletedCascade(cascadeID)
		ClearTrajectoryCache(cascadeID)
		p.summariesHub.DeleteEntry(cascadeID)
		p.invalidateAllTrajectories()
		if delOK && cascadeIDRe.MatchString(cascadeID) {
			for _, agDir := range p.antigravityHomeCandidatesFresh() {
				_ = os.Remove(filepath.Join(agDir, "annotations", cascadeID+".pbtxt"))
				convDir := filepath.Join(agDir, "conversations")
				_ = os.Remove(filepath.Join(convDir, cascadeID+".db"))
				_ = os.Remove(filepath.Join(convDir, cascadeID+".db-wal"))
				_ = os.Remove(filepath.Join(convDir, cascadeID+".db-shm"))
				_ = os.RemoveAll(filepath.Join(agDir, "brain", cascadeID))
			}
		}
		if !delOK {
			slog.Warn("[QuotaWarmup] failed to delete temporary warmup cascade", "cascadeId", shortCascadeID(cascadeID))
		}
		return delOK
	}

	// 2. Send minimal prompt pinned to Gemini 4 Hydrogen (Low) / M527.
	cfgObj := applyModelToCascadeConfigForMode(nil, modelEnum, modelID, false)
	if cfgObj != nil {
		cfgObj = stripPermissionFieldsFromCascadeConfig(cfgObj)
	}
	msgMap := map[string]interface{}{
		"cascadeId": cascadeID,
		"items": []interface{}{
			map[string]interface{}{"text": warmupPromptText},
		},
	}
	if cfgObj != nil {
		msgMap["cascadeConfig"] = cfgObj
		applyOrchestratorAgentSpec(msgMap, cfgObj)
	} else {
		clearOrchestratorAgentSpec(msgMap)
	}

	sendRaw, sendCode, sendErr := p.callUpstreamRPCLong(runCtx, "SendUserCascadeMessage", msgMap)
	if sendErr != nil {
		res.CleanupOK = cleanup(true)
		res.DurationMs = time.Since(startedAt).Milliseconds()
		return res, fmt.Errorf("SendUserCascadeMessage failed: %w", sendErr)
	}
	if sendCode != http.StatusOK {
		res.CleanupOK = cleanup(false)
		res.DurationMs = time.Since(startedAt).Milliseconds()
		return res, fmt.Errorf("SendUserCascadeMessage returned HTTP %d: %s", sendCode, strings.TrimSpace(string(sendRaw)))
	}

	// 3. Poll GetCascadeTrajectory until the single lightweight turn reaches IDLE/terminal.
	pollErr := p.waitForWarmupCascadeIdle(runCtx, cascadeID)

	// 4. Delete temporary cascade immediately so desktop and mobile stay clean (0 residue).
	res.CleanupOK = cleanup(pollErr != nil)
	res.DurationMs = time.Since(startedAt).Milliseconds()
	if pollErr != nil {
		return res, pollErr
	}
	return res, nil
}

func (p *Proxy) waitForWarmupCascadeIdle(ctx context.Context, cascadeID string) error {
	ticker := time.NewTicker(warmupPollInterval)
	defer ticker.Stop()

	sawRunningOrSteps := false
	for pollCount := 0; ; pollCount++ {
		if pollCount > 0 {
			select {
			case <-ctx.Done():
				return fmt.Errorf("warmup timed out waiting for idle: %w", ctx.Err())
			case <-ticker.C:
			}
		}
		raw, code, err := p.callUpstreamRPC(ctx, "GetCascadeTrajectory", map[string]interface{}{
			"cascadeId": cascadeID,
		})
		if err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("warmup canceled while polling: %w", ctx.Err())
			}
			continue
		}
		if code != http.StatusOK {
			continue
		}
		var traj struct {
			Status     string `json:"status"`
			Trajectory struct {
				Steps []json.RawMessage `json:"steps"`
			} `json:"trajectory"`
			Steps []json.RawMessage `json:"steps"`
		}
		if json.Unmarshal(raw, &traj) != nil {
			continue
		}
		stepCount := len(traj.Trajectory.Steps)
		if stepCount == 0 {
			stepCount = len(traj.Steps)
		}
		st := strings.ToUpper(strings.TrimSpace(traj.Status))
		if st == "CASCADE_RUN_STATUS_RUNNING" || st == "CASCADE_RUN_STATUS_BUSY" || stepCount >= 2 {
			sawRunningOrSteps = true
		}
		switch st {
		case "CASCADE_RUN_STATUS_IDLE":
			if sawRunningOrSteps || pollCount >= 2 {
				return nil
			}
		case "CASCADE_RUN_STATUS_ERROR", "CASCADE_RUN_STATUS_CANCELED", "CASCADE_RUN_STATUS_CANCELLED":
			return fmt.Errorf("warmup cascade ended with status %s", st)
		}
	}
}
