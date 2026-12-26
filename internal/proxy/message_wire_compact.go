package proxy

import (
	"strings"
	"unicode/utf8"
)

const (
	// defaultMobileWireBudgetBytes bounds a single REST / WebSocket messages frame so
	// 14k+ step sessions never approach mobile WebSocket / E2EE 16 MiB frame limits
	// or trigger 3-5x JSON decode RAM spikes (Jetsam OOM on iOS / OOM on Android).
	defaultMobileWireBudgetBytes = 4 * 1024 * 1024

	// Per-message ceilings chosen so normal conversations pass through untouched
	// with zero allocations while mega-turns (hundreds/thousands of steps inside
	// one "tools" capsule) remain compact and responsive.
	maxWireToolDetailsPerMessage    = 120
	maxWireToolNamesPerMessage      = 120
	maxWireThinkingBlocksPerMessage = 60
	maxWireThinkingStringBytes      = 32 * 1024
	maxWireThinkingDupBytes         = 8 * 1024
	maxWireThinkingBlockTextBytes   = 16 * 1024
	wireToolCompactOlderThreshold   = 40
	maxWireFullTailToolDetails      = 10
	maxWireOlderToolDetailBlobBytes = 512
)

// compactMessagesForMobileWire returns a deterministic, wire-safe slice of messages
// bounded per message and across the full frame without mutating the caller's slice
// or cached TrajectoryDetails. Normal sessions take a zero-allocation fast path.
func compactMessagesForMobileWire(msgs []CascadeMessageItem, maxFrameBytes int) []CascadeMessageItem {
	if len(msgs) == 0 {
		return msgs
	}
	if maxFrameBytes <= 0 {
		maxFrameBytes = defaultMobileWireBudgetBytes
	}

	needsCompact := false
	totalBytes := 0
	for i := range msgs {
		totalBytes += estimateMessageWireBytes(&msgs[i])
		if !needsCompact && messageNeedsWireCompaction(&msgs[i]) {
			needsCompact = true
		}
	}
	if !needsCompact && totalBytes <= maxFrameBytes {
		return msgs
	}

	out := make([]CascadeMessageItem, len(msgs))
	copy(out, msgs)

	// Stage 1: Per-message compaction (preserves ToolCount and recent/active/error fidelity).
	totalBytes = 0
	for i := range out {
		if messageNeedsWireCompaction(&out[i]) {
			out[i] = compactSingleMessageForWire(out[i])
		}
		totalBytes += estimateMessageWireBytes(&out[i])
	}
	if totalBytes <= maxFrameBytes {
		return out
	}

	// Stage 2a: Drop redundant inline base64 Media when remote ImageURLs already exist.
	for i := range out {
		if len(out[i].ImageURLs) > 0 && len(out[i].Media) > 0 {
			before := estimateMessageWireBytes(&out[i])
			out[i].Media = nil
			totalBytes -= before - estimateMessageWireBytes(&out[i])
			if totalBytes <= maxFrameBytes {
				return out
			}
		}
	}

	// Stage 2b: Drop duplicated flat Thinking when structured ThinkingBlocks are present.
	for i := range out {
		if len(out[i].ThinkingBlocks) > 0 && len(out[i].Thinking) > 0 {
			before := estimateMessageWireBytes(&out[i])
			out[i].Thinking = ""
			totalBytes -= before - estimateMessageWireBytes(&out[i])
			if totalBytes <= maxFrameBytes {
				return out
			}
		}
	}

	// Stage 2c: Progressively tighten tool/thinking payloads (older messages first, then tail).
	tightenPass := func(endIdx, maxTools, maxBlocks, maxBlockText, maxThink int, stripToolBlobs bool) bool {
		for i := 0; i < endIdx && i < len(out); i++ {
			m := &out[i]
			if len(m.ToolDetails) == 0 && len(m.ToolNames) == 0 && len(m.ThinkingBlocks) == 0 && len(m.Thinking) <= maxThink {
				continue
			}
			before := estimateMessageWireBytes(m)
			preserveToolCount(m)
			if len(m.ToolDetails) > maxTools {
				m.ToolDetails = selectPriorityAndTailToolDetails(m.ToolDetails, maxTools)
			}
			if stripToolBlobs && len(m.ToolDetails) > 0 {
				cloned := make([]ToolDetailItem, len(m.ToolDetails))
				copy(cloned, m.ToolDetails)
				for j := range cloned {
					if !isPriorityToolStatus(cloned[j].Status) {
						cloned[j].Output = ""
						cloned[j].Markdown = ""
					}
				}
				m.ToolDetails = cloned
			}
			if len(m.ToolNames) > maxTools {
				m.ToolNames = append([]string(nil), m.ToolNames[len(m.ToolNames)-maxTools:]...)
			}
			if len(m.ThinkingBlocks) > maxBlocks {
				m.ThinkingBlocks = append([]ThinkingBlockItem(nil), m.ThinkingBlocks[len(m.ThinkingBlocks)-maxBlocks:]...)
			}
			if len(m.ThinkingBlocks) > 0 && maxBlockText > 0 {
				clonedBlocks := make([]ThinkingBlockItem, len(m.ThinkingBlocks))
				copy(clonedBlocks, m.ThinkingBlocks)
				for j := range clonedBlocks {
					if len(clonedBlocks[j].Text) > maxBlockText {
						clonedBlocks[j].Text = truncateUTF8Head(clonedBlocks[j].Text, maxBlockText)
					}
				}
				m.ThinkingBlocks = clonedBlocks
			}
			if len(m.Thinking) > maxThink {
				m.Thinking = truncateUTF8Tail(m.Thinking, maxThink)
			}
			totalBytes -= before - estimateMessageWireBytes(m)
			if totalBytes <= maxFrameBytes {
				return true
			}
		}
		return totalBytes <= maxFrameBytes
	}

	olderEnd := len(out) - 2
	if olderEnd < 0 {
		olderEnd = 0
	}
	if olderEnd > 0 {
		if tightenPass(olderEnd, 24, 12, 2048, 4096, true) {
			return out
		}
		if tightenPass(olderEnd, 8, 4, 1024, 2048, true) {
			return out
		}
	}
	if tightenPass(len(out), 40, 20, 4096, 8192, true) {
		return out
	}
	if tightenPass(len(out), 16, 8, 2048, 4096, true) {
		return out
	}

	// Stage 2d: Defensive text/workflow/media cap when an extreme multi-hundred-message
	// range jump or single multi-MB agent reply still exceeds maxFrameBytes.
	for i := range out {
		if out[i].Workflow != nil {
			before := estimateMessageWireBytes(&out[i])
			wfCopy := *out[i].Workflow
			if len(wfCopy.Output) > 8*1024 {
				wfCopy.Output = truncateUTF8Tail(wfCopy.Output, 8*1024)
			}
			if len(wfCopy.ResultJSON) > 8*1024 {
				wfCopy.ResultJSON = truncateUTF8Head(wfCopy.ResultJSON, 8*1024)
			}
			if len(wfCopy.Script) > 8*1024 {
				wfCopy.Script = truncateUTF8Head(wfCopy.Script, 8*1024)
			}
			out[i].Workflow = &wfCopy
			totalBytes -= before - estimateMessageWireBytes(&out[i])
			if totalBytes <= maxFrameBytes {
				return out
			}
		}
	}

	// Cap oversized Text/Content progressively, reserving more space for the newest messages.
	for _, capBytes := range []int{256 * 1024, 64 * 1024, 16 * 1024, 4 * 1024} {
		for i := range out {
			limit := capBytes
			if i >= len(out)-2 && limit < 128*1024 {
				limit = 128 * 1024
			}
			if len(out[i].Text) <= limit && len(out[i].Content) <= limit {
				continue
			}
			before := estimateMessageWireBytes(&out[i])
			sameTextContent := out[i].Text == out[i].Content
			if len(out[i].Text) > limit {
				out[i].Text = truncateUTF8Head(out[i].Text, limit)
			}
			if sameTextContent {
				out[i].Content = out[i].Text
			} else if len(out[i].Content) > limit {
				out[i].Content = truncateUTF8Head(out[i].Content, limit)
			}
			totalBytes -= before - estimateMessageWireBytes(&out[i])
			if totalBytes <= maxFrameBytes {
				return out
			}
		}
	}

	return out
}

func messageNeedsWireCompaction(m *CascadeMessageItem) bool {
	if len(m.ToolDetails) > maxWireToolDetailsPerMessage ||
		len(m.ToolNames) > maxWireToolNamesPerMessage ||
		len(m.ThinkingBlocks) > maxWireThinkingBlocksPerMessage ||
		len(m.Thinking) > maxWireThinkingStringBytes {
		return true
	}
	if len(m.ThinkingBlocks) > 0 && len(m.Thinking) > maxWireThinkingDupBytes {
		return true
	}
	for i := range m.ThinkingBlocks {
		if len(m.ThinkingBlocks[i].Text) > maxWireThinkingBlockTextBytes {
			return true
		}
	}
	if len(m.ToolDetails) > wireToolCompactOlderThreshold {
		cutoff := len(m.ToolDetails) - maxWireFullTailToolDetails
		for i := 0; i < cutoff; i++ {
			td := &m.ToolDetails[i]
			if isPriorityToolStatus(td.Status) {
				continue
			}
			if len(td.Output) > maxWireOlderToolDetailBlobBytes || len(td.Markdown) > maxWireOlderToolDetailBlobBytes {
				return true
			}
		}
	}
	return false
}

func compactSingleMessageForWire(m CascadeMessageItem) CascadeMessageItem {
	preserveToolCount(&m)

	if len(m.ToolDetails) > maxWireToolDetailsPerMessage {
		m.ToolDetails = selectPriorityAndTailToolDetails(m.ToolDetails, maxWireToolDetailsPerMessage)
	}
	if len(m.ToolDetails) > wireToolCompactOlderThreshold {
		cutoff := len(m.ToolDetails) - maxWireFullTailToolDetails
		var cloned []ToolDetailItem
		for i := 0; i < cutoff; i++ {
			td := &m.ToolDetails[i]
			if isPriorityToolStatus(td.Status) {
				continue
			}
			needOut := len(td.Output) > maxWireOlderToolDetailBlobBytes
			needMd := len(td.Markdown) > maxWireOlderToolDetailBlobBytes
			if !needOut && !needMd {
				continue
			}
			if cloned == nil {
				cloned = make([]ToolDetailItem, len(m.ToolDetails))
				copy(cloned, m.ToolDetails)
			}
			if needOut {
				cloned[i].Output = truncateUTF8Tail(cloned[i].Output, maxWireOlderToolDetailBlobBytes)
			}
			if needMd {
				cloned[i].Markdown = truncateUTF8Head(cloned[i].Markdown, maxWireOlderToolDetailBlobBytes)
			}
		}
		if cloned != nil {
			m.ToolDetails = cloned
		}
	}

	if len(m.ToolNames) > maxWireToolNamesPerMessage {
		m.ToolNames = append([]string(nil), m.ToolNames[len(m.ToolNames)-maxWireToolNamesPerMessage:]...)
	}

	if len(m.ThinkingBlocks) > maxWireThinkingBlocksPerMessage {
		m.ThinkingBlocks = append([]ThinkingBlockItem(nil), m.ThinkingBlocks[len(m.ThinkingBlocks)-maxWireThinkingBlocksPerMessage:]...)
	}
	if len(m.ThinkingBlocks) > 0 {
		var cloned []ThinkingBlockItem
		for i := range m.ThinkingBlocks {
			if len(m.ThinkingBlocks[i].Text) > maxWireThinkingBlockTextBytes {
				if cloned == nil {
					cloned = make([]ThinkingBlockItem, len(m.ThinkingBlocks))
					copy(cloned, m.ThinkingBlocks)
				}
				cloned[i].Text = truncateUTF8Head(cloned[i].Text, maxWireThinkingBlockTextBytes)
			}
		}
		if cloned != nil {
			m.ThinkingBlocks = cloned
		}
	}

	if len(m.ThinkingBlocks) > 0 && len(m.Thinking) > maxWireThinkingDupBytes {
		m.Thinking = truncateUTF8Tail(m.Thinking, maxWireThinkingDupBytes)
	} else if len(m.Thinking) > maxWireThinkingStringBytes {
		m.Thinking = truncateUTF8Tail(m.Thinking, maxWireThinkingStringBytes)
	}

	return m
}

func preserveToolCount(m *CascadeMessageItem) {
	if len(m.ToolDetails) > m.ToolCount {
		m.ToolCount = len(m.ToolDetails)
	}
	if len(m.ToolNames) > m.ToolCount {
		m.ToolCount = len(m.ToolNames)
	}
}

func isPriorityToolStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "running", "waiting", "error":
		return true
	default:
		return false
	}
}

// selectPriorityAndTailToolDetails keeps up to `limit` tool details in ascending chronological
// order: prioritizing up to limit/4 active/error items across the batch and filling the rest
// from the newest tail so live/recent progress is always visible.
func selectPriorityAndTailToolDetails(details []ToolDetailItem, limit int) []ToolDetailItem {
	if limit <= 0 {
		return nil
	}
	if len(details) <= limit {
		return details
	}
	keep := make([]bool, len(details))
	kept := 0
	maxPriority := limit / 4
	if maxPriority < 1 {
		maxPriority = 1
	}

	// Pass 1: retain newest active/error items first so failures aren't lost in long runs.
	for i := len(details) - 1; i >= 0 && kept < maxPriority; i-- {
		if isPriorityToolStatus(details[i].Status) {
			keep[i] = true
			kept++
		}
	}
	// Pass 2: fill remaining slots from the newest tail backwards.
	for i := len(details) - 1; i >= 0 && kept < limit; i-- {
		if !keep[i] {
			keep[i] = true
			kept++
		}
	}

	out := make([]ToolDetailItem, 0, kept)
	for i := range details {
		if keep[i] {
			out = append(out, details[i])
		}
	}
	return out
}

func estimateMessagesWireBytes(msgs []CascadeMessageItem) int {
	total := 64
	for i := range msgs {
		total += estimateMessageWireBytes(&msgs[i])
	}
	return total
}

func estimateMessageWireBytes(m *CascadeMessageItem) int {
	if m == nil {
		return 0
	}
	n := 256 + len(m.ID) + len(m.Type) + len(m.Role) + len(m.Text) + len(m.Content) +
		len(m.Thinking) + len(m.ThinkingDuration) + len(m.FocusText) + len(m.StartedAt) +
		len(m.Timestamp) + len(m.Model) + len(m.ModelName)
	for _, tn := range m.ToolNames {
		n += len(tn) + 4
	}
	for i := range m.ToolDetails {
		td := &m.ToolDetails[i]
		n += 160 + len(td.Name) + len(td.Summary) + len(td.Status) + len(td.Duration) +
			len(td.Kind) + len(td.Prefix) + len(td.Title) + len(td.FileURI) + len(td.FileName) +
			len(td.Command) + len(td.Cwd) + len(td.Output) + len(td.Markdown) + len(td.ErrorText)
	}
	for i := range m.ThinkingBlocks {
		tb := &m.ThinkingBlocks[i]
		n += 72 + len(tb.Text) + len(tb.Duration) + len(tb.Status)
	}
	for _, md := range m.Media {
		n += len(md) + 4
	}
	for _, u := range m.ImageURLs {
		n += len(u) + 4
	}
	for i := range m.Artifacts {
		n += 64 + len(m.Artifacts[i].URI) + len(m.Artifacts[i].Title) + len(m.Artifacts[i].Summary)
	}
	for i := range m.Quotes {
		n += 48 + len(m.Quotes[i].Content) + len(m.Quotes[i].Label) + len(m.Quotes[i].DisplayLabel)
	}
	if m.Workflow != nil {
		n += 256 + len(m.Workflow.Description) + len(m.Workflow.Script) +
			len(m.Workflow.Output) + len(m.Workflow.ResultJSON) + len(m.Workflow.Error)
		for _, lg := range m.Workflow.Logs {
			n += len(lg) + 4
		}
		for i := range m.Workflow.Phases {
			n += 64 + len(m.Workflow.Phases[i].Name)
			for _, lg := range m.Workflow.Phases[i].Logs {
				n += len(lg) + 4
			}
		}
	}
	if m.VoiceChat != nil {
		n += 128 + len(m.VoiceChat.Summary)
		for _, pt := range m.VoiceChat.SummaryPoints {
			n += len(pt) + 4
		}
		for i := range m.VoiceChat.Lines {
			n += 48 + len(m.VoiceChat.Lines[i].Text)
		}
	}
	if m.StepPlan != nil {
		n += 96 + len(m.StepPlan.Items)*64
	}
	if m.Subagent != nil {
		n += 192 + len(m.Subagent.Prompt) + len(m.Subagent.Title)
	}
	return n
}

func truncateUTF8Head(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	const ellipsis = "…"
	if maxBytes <= len(ellipsis) {
		return ellipsis[:maxBytes]
	}
	cut := maxBytes - len(ellipsis)
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + ellipsis
}

func truncateUTF8Tail(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	const prefix = "…\n"
	if maxBytes <= len(prefix) {
		return prefix[:maxBytes]
	}
	start := len(s) - (maxBytes - len(prefix))
	if start < 0 {
		start = 0
	}
	for start < len(s) && !utf8.RuneStart(s[start]) {
		start++
	}
	return prefix + s[start:]
}
