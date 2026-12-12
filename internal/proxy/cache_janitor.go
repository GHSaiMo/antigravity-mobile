package proxy

import (
	"log/slog"
	"time"
)

var memoryJanitorInterval = 60 * time.Second

// CacheSweepStats summarizes objects reclaimed by a single SweepIdleCaches pass.
type CacheSweepStats struct {
	TrajEvicted    int
	TrajTrimmed    int
	TrajRawCleared int
	ResumeEvicted  int
	ListEvicted    int
	PreviewEvicted int
}

// SweepIdleCaches runs one immediate idle-reclamation pass across the trajectory cache,
// stream resume baselines, enriched summary caches, and image preview cache.
func (p *Proxy) SweepIdleCaches(now time.Time) CacheSweepStats {
	if now.IsZero() {
		now = time.Now()
	}
	var stats CacheSweepStats
	stats.TrajEvicted, stats.TrajTrimmed, stats.TrajRawCleared = defaultTrajCache.SweepIdle(now)
	stats.PreviewEvicted = SweepMediaPreviewCache(now)
	SweepVoiceChatsCache(now)
	SweepManagedQueueMaps(now)

	sweepProxy := func(pr *Proxy) {
		if pr == nil {
			return
		}
		stats.ResumeEvicted += pr.streamResume.sweepExpired(now)
		stats.ListEvicted += pr.enrichedList.sweepExpired(now)
	}
	sweepProxy(p)
	if p != nil {
		p.siblingProxiesMu.RLock()
		siblings := append([]*Proxy(nil), p.siblingProxies...)
		p.siblingProxiesMu.RUnlock()
		for _, sib := range siblings {
			sweepProxy(sib)
		}
	}
	return stats
}

// StartMemoryJanitor periodically sweeps expired/idle in-memory caches until stop is closed.
func (p *Proxy) StartMemoryJanitor(stop <-chan struct{}) {
	interval := memoryJanitorInterval
	if interval <= 0 {
		interval = 60 * time.Second
	}
	safeGo("proxy.memoryJanitor", func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				stats := p.SweepIdleCaches(time.Now())
				if stats.TrajEvicted > 0 || stats.TrajTrimmed > 0 || stats.TrajRawCleared > 0 ||
					stats.ResumeEvicted > 0 || stats.PreviewEvicted > 0 {
					slog.Debug("[MemoryJanitor] swept idle caches",
						"traj_evicted", stats.TrajEvicted,
						"traj_trimmed", stats.TrajTrimmed,
						"traj_raw_cleared", stats.TrajRawCleared,
						"resume_evicted", stats.ResumeEvicted,
						"list_evicted", stats.ListEvicted,
						"preview_evicted", stats.PreviewEvicted,
					)
				}
			case <-stop:
				return
			}
		}
	})
}
