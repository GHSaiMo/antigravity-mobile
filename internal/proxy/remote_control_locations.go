package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// RemoteControlLocationInfo represents a peer device reported by upstream Antigravity's
// SubscribeToRemoteControlLocations RPC (matching .exa.language_server_pb.RemoteControlLocation).
type RemoteControlLocationInfo struct {
	InstanceID     string
	DisplayName    string
	Status         string
	ConnectionType string
	HomeDirURI     string
}

// ParseRemoteControlQualifiedID parses Antigravity's Remote Control qualified identifier format
// `rc~<instanceId>~<rawId>` (aligned with upstream remotecontrol.ParseQualifiedID).
func ParseRemoteControlQualifiedID(id string) (instanceID, rawID string, ok bool) {
	if len(id) < 5 || !strings.HasPrefix(id, "rc~") {
		return "", "", false
	}
	inst, raw, found := strings.Cut(id[3:], "~")
	if !found || inst == "" || raw == "" || strings.HasPrefix(raw, "rc~") {
		return "", "", false
	}
	return inst, raw, true
}

// UnqualifyRemoteControlID strips the `rc~<instanceId>~` prefix from a Remote Control ID,
// returning the original string unchanged when it is not qualified.
func UnqualifyRemoteControlID(id string) string {
	if _, raw, ok := ParseRemoteControlQualifiedID(id); ok {
		return raw
	}
	return id
}

// RemoteControlHostForCascade returns the human-readable peer machine display name for a
// Remote Control cascade (e.g. "Googlebook"), or "" when cascadeID is local or the peer
// location has not been resolved yet.
func (p *Proxy) RemoteControlHostForCascade(cascadeID string) string {
	if p == nil || cascadeID == "" {
		return ""
	}
	instID, _, ok := ParseRemoteControlQualifiedID(cascadeID)
	if !ok {
		return ""
	}
	return p.summariesHub.RemoteControlHostDisplayName(instID)
}

// RemoteControlMetadataForCascade inspects cascadeID (and optional summary metadata) to
// determine whether it belongs to an Antigravity Remote Control peer machine and resolve
// its instanceId + displayName.
func (p *Proxy) RemoteControlMetadataForCascade(cascadeID string, summary map[string]interface{}) (isRC bool, instanceID, displayName string) {
	if p == nil || cascadeID == "" {
		return false, "", ""
	}
	if instID, _, ok := ParseRemoteControlQualifiedID(cascadeID); ok {
		return true, instID, p.summariesHub.RemoteControlHostDisplayName(instID)
	}
	if summary != nil {
		if tid, ok := summary["trajectoryId"].(string); ok {
			if instID, _, parsed := ParseRemoteControlQualifiedID(strings.TrimSpace(tid)); parsed {
				return true, instID, p.summariesHub.RemoteControlHostDisplayName(instID)
			}
		}
		if meta, ok := summary["trajectoryMetadata"].(map[string]interface{}); ok && meta != nil {
			if pid, ok := meta["projectId"].(string); ok {
				if instID, _, parsed := ParseRemoteControlQualifiedID(strings.TrimSpace(pid)); parsed {
					return true, instID, p.summariesHub.RemoteControlHostDisplayName(instID)
				}
			}
		}
	}
	if p.IsRemoteControlCascade(cascadeID) {
		return true, "", ""
	}
	return false, "", ""
}

func (h *reactiveSummariesHub) SetRemoteControlLocations(port int, gen uint64, locs []RemoteControlLocationInfo) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if (port > 0 && h.port != port) || (gen > 0 && h.runGen != gen) {
		return false
	}
	next := make(map[string]RemoteControlLocationInfo, len(locs))
	for _, loc := range locs {
		inst := strings.TrimSpace(loc.InstanceID)
		if inst == "" {
			continue
		}
		loc.InstanceID = inst
		loc.DisplayName = strings.TrimSpace(loc.DisplayName)
		loc.Status = strings.TrimSpace(loc.Status)
		loc.ConnectionType = strings.TrimSpace(loc.ConnectionType)
		loc.HomeDirURI = strings.TrimSpace(loc.HomeDirURI)
		next[inst] = loc
	}
	changed := len(next) != len(h.rcLocations)
	if !changed {
		for k, v := range next {
			prev, ok := h.rcLocations[k]
			if !ok || prev.DisplayName != v.DisplayName || prev.Status != v.Status {
				changed = true
				break
			}
		}
	}
	h.rcLocations = next
	return changed
}

func (h *reactiveSummariesHub) RemoteControlHostDisplayName(instanceID string) string {
	instanceID = strings.TrimSpace(instanceID)
	if instanceID == "" {
		return ""
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rcLocations == nil {
		return ""
	}
	return h.rcLocations[instanceID].DisplayName
}

func (h *reactiveSummariesHub) runRemoteControlLocations(ctx context.Context, p *Proxy, expectedPort int, gen uint64) {
	if expectedPort <= 0 || p == nil {
		return
	}
	backoff := reactiveRetryBaseDelay.Load()
	for {
		if ctx.Err() != nil {
			return
		}
		port, token := p.ActiveUpstream()
		if port <= 0 || port != expectedPort {
			return
		}
		attemptStart := time.Now()
		framesRead, outcome := h.streamRemoteControlLocationsOnce(ctx, p, port, token, gen)
		if ctx.Err() != nil {
			return
		}
		if outcome == remoteStreamPermanentError {
			return
		}
		if framesRead > 0 || time.Since(attemptStart) >= remoteStreamHealthyMinDuration.Load() {
			backoff = reactiveRetryBaseDelay.Load()
		} else {
			backoff *= 2
			if maxDelay := reactiveRetryMaxDelay.Load(); backoff > maxDelay {
				backoff = maxDelay
			}
		}
		if !sleepContext(ctx, backoff) {
			return
		}
	}
}

func (h *reactiveSummariesHub) streamRemoteControlLocationsOnce(ctx context.Context, p *Proxy, port int, token string, gen uint64) (frames int, outcome remoteStreamOutcome) {
	reqBytes := encodeConnectEnvelope([]byte("{}"))
	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/SubscribeToRemoteControlLocations")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBytes))
	if err != nil {
		return 0, remoteStreamRetry
	}
	req.Header.Set("Content-Type", "application/connect+json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	client := p.streamingHTTPClient()
	if client == nil {
		return 0, remoteStreamPermanentError
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, remoteStreamRetry
	}
	defer resp.Body.Close()

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		drainResponseBody(resp.Body)
		perm, precond := classifyRemoteBackendHTTPError(resp.StatusCode, body)
		if precond {
			return 0, remoteStreamPrecondition
		}
		if perm {
			return 0, remoteStreamPermanentError
		}
		return 0, remoteStreamRetry
	}
	if !strings.Contains(ct, "application/connect") {
		drainResponseBody(resp.Body)
		return 0, remoteStreamPermanentError
	}

	for {
		flag, body, err := readConnectEnvelope(resp.Body)
		if err != nil {
			return frames, remoteStreamRetry
		}
		if flag != 0 {
			if isPermanentRemoteBackendError(body) {
				return frames, remoteStreamPermanentError
			}
			if isPreconditionRemoteBackendError(body) {
				return frames, remoteStreamPrecondition
			}
			return frames, remoteStreamRetry
		}

		var env struct {
			Locations []struct {
				InstanceID     string `json:"instanceId"`
				DisplayName    string `json:"displayName"`
				Status         string `json:"status"`
				ConnectionType string `json:"connectionType"`
				HomeDirURI     string `json:"homeDirUri"`
			} `json:"locations"`
		}
		if err := json.Unmarshal(body, &env); err != nil {
			continue
		}
		frames++

		locs := make([]RemoteControlLocationInfo, 0, len(env.Locations))
		namedCount := 0
		for _, rawLoc := range env.Locations {
			inst := strings.TrimSpace(rawLoc.InstanceID)
			if inst == "" {
				continue
			}
			dn := strings.TrimSpace(rawLoc.DisplayName)
			if dn != "" {
				namedCount++
			}
			locs = append(locs, RemoteControlLocationInfo{
				InstanceID:     inst,
				DisplayName:    dn,
				Status:         strings.TrimSpace(rawLoc.Status),
				ConnectionType: strings.TrimSpace(rawLoc.ConnectionType),
				HomeDirURI:     strings.TrimSpace(rawLoc.HomeDirURI),
			})
		}

		if h.SetRemoteControlLocations(port, gen, locs) {
			slog.Info("[RemoteControl] 📍 Synced peer locations",
				"total", len(locs),
				"named", namedCount,
			)
			p.enrichedList.bumpPerIDGen()
			p.invalidateEnrichedListCache()
			p.events.requestCheck()
		}
	}
}
