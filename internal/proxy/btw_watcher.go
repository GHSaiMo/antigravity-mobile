package proxy

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
)

const (
	activeSideQuestionWatchTTL    = 90 * time.Second
	maxActiveSideQuestionWatchIDs = 64
)

type watchedSideQuestion struct {
	observedAt      time.Time
	isRemoteControl bool
}

// NoteActiveSideQuestion records a /btw side-question cascade that is actively running or was
// just discovered (via Multigravity /gateway/btw/* or parent annotations.sideQuestionCascadeIds).
// While present, local summaries reconcile at a faster cadence and Remote Control /btw branches
// are surfaced to Watcher for direct trajectory polling.
func (p *Proxy) NoteActiveSideQuestion(cascadeID string) {
	if p == nil {
		return
	}
	id := strings.TrimSpace(cascadeID)
	if id == "" || IsCascadeDeletedOrEvicted(id) {
		return
	}
	_, _, isRC := ParseRemoteControlQualifiedID(id)
	if !isRC {
		isRC = p.IsRemoteControlCascade(id)
	}
	now := time.Now()
	p.activeSideQuestionMu.Lock()
	if p.activeSideQuestionMap == nil {
		p.activeSideQuestionMap = make(map[string]watchedSideQuestion)
	}
	if len(p.activeSideQuestionMap) >= maxActiveSideQuestionWatchIDs {
		for k, v := range p.activeSideQuestionMap {
			if now.Sub(v.observedAt) > activeSideQuestionWatchTTL {
				delete(p.activeSideQuestionMap, k)
			}
		}
		if len(p.activeSideQuestionMap) >= maxActiveSideQuestionWatchIDs {
			var oldestKey string
			var oldestAt time.Time
			for k, v := range p.activeSideQuestionMap {
				if oldestKey == "" || v.observedAt.Before(oldestAt) {
					oldestKey = k
					oldestAt = v.observedAt
				}
			}
			if oldestKey != "" {
				delete(p.activeSideQuestionMap, oldestKey)
			}
		}
	}
	p.activeSideQuestionMap[id] = watchedSideQuestion{
		observedAt:      now,
		isRemoteControl: isRC,
	}
	p.activeSideQuestionMu.Unlock()
}

// ClearActiveSideQuestion stops elevated tracking for a /btw side question once it has reached
// a terminal idle state or been promoted/deleted.
func (p *Proxy) ClearActiveSideQuestion(cascadeID string) {
	if p == nil {
		return
	}
	id := strings.TrimSpace(cascadeID)
	if id == "" {
		return
	}
	p.activeSideQuestionMu.Lock()
	delete(p.activeSideQuestionMap, id)
	p.activeSideQuestionMu.Unlock()
}

// HasActiveLocalSideQuestions reports whether any non-Remote-Control /btw side question is
// currently within its active watch window, allowing fast GetAllCascadeTrajectories reconciliation
// despite upstream JetboxSubscribeToSummaries omitting SIDE_QUESTION entries.
func (p *Proxy) HasActiveLocalSideQuestions(now time.Time) bool {
	if p == nil {
		return false
	}
	if now.IsZero() {
		now = time.Now()
	}
	p.activeSideQuestionMu.Lock()
	defer p.activeSideQuestionMu.Unlock()
	for id, entry := range p.activeSideQuestionMap {
		if now.Sub(entry.observedAt) > activeSideQuestionWatchTTL || IsCascadeDeletedOrEvicted(id) {
			delete(p.activeSideQuestionMap, id)
			continue
		}
		if !entry.isRemoteControl {
			return true
		}
	}
	return false
}

// SnapshotActiveRemoteSideQuestions returns active Remote Control /btw side-question IDs observed
// from parent annotations.sideQuestionCascadeIds so Watcher can poll their trajectories directly.
func (p *Proxy) SnapshotActiveRemoteSideQuestions(now time.Time) []string {
	if p == nil || !includeRemoteControlSummariesEnabled() {
		return nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	p.activeSideQuestionMu.Lock()
	defer p.activeSideQuestionMu.Unlock()
	var out []string
	for id, entry := range p.activeSideQuestionMap {
		if now.Sub(entry.observedAt) > activeSideQuestionWatchTTL || IsCascadeDeletedOrEvicted(id) {
			delete(p.activeSideQuestionMap, id)
			continue
		}
		if entry.isRemoteControl {
			out = append(out, id)
		}
	}
	return out
}

func (p *Proxy) resetActiveSideQuestionsForTest() {
	if p == nil {
		return
	}
	p.activeSideQuestionMu.Lock()
	clear(p.activeSideQuestionMap)
	p.activeSideQuestionMu.Unlock()
}

func extractSideQuestionIDsFromRawSummary(raw json.RawMessage) []string {
	if len(raw) == 0 || !bytes.Contains(raw, []byte("sideQuestionCascadeIds")) {
		return nil
	}
	var probe struct {
		Annotations struct {
			SideQuestionCascadeIDs []string `json:"sideQuestionCascadeIds"`
		} `json:"annotations"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil || len(probe.Annotations.SideQuestionCascadeIDs) == 0 {
		return nil
	}
	out := make([]string, 0, len(probe.Annotations.SideQuestionCascadeIDs))
	for _, id := range probe.Annotations.SideQuestionCascadeIDs {
		if clean := strings.TrimSpace(id); clean != "" {
			out = append(out, clean)
		}
	}
	return out
}
