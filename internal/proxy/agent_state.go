package proxy

import (
	"log/slog"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// upstreamAgentMessage represents a pending message received from StreamAgentStateUpdates.
type upstreamAgentMessage struct {
	ID               string          `json:"id"`
	Recipient        string          `json:"recipient"`
	Sender           string          `json:"sender"`
	Timestamp        interface{}     `json:"timestamp"`
	HideFromUser     bool            `json:"hideFromUser"`
	Content          string          `json:"content"`
	StepPayload      json.RawMessage `json:"stepPayload"`
	DeliveryStrategy interface{}     `json:"deliveryStrategy"`
	SourceMetadata   json.RawMessage `json:"sourceMetadata"`
	Payload          *struct {
		Case  string          `json:"case"`
		Value json.RawMessage `json:"value"`
	} `json:"payload"`
	Media []struct {
		MimeType   string `json:"mimeType"`
		Thumbnail  string `json:"thumbnail"`
		InlineData string `json:"inlineData"`
		URI        string `json:"uri"`
	} `json:"media,omitempty"`
	Images []struct {
		Base64Data string `json:"base64Data"`
		MimeType   string `json:"mimeType"`
	} `json:"images,omitempty"`
}

// upstreamAgentStateUpdate represents the envelope returned by StreamAgentStateUpdates.
type upstreamAgentStateUpdate struct {
	Update struct {
		ConversationID             string `json:"conversationId"`
		TrajectoryID               string `json:"trajectoryId"`
		Status                     string `json:"status"`
		PendingAgentMessagesUpdate *struct {
			Indices              []uint32               `json:"indices"`
			PendingAgentMessages []upstreamAgentMessage `json:"pendingAgentMessages"`
			TotalLength          uint32                 `json:"totalLength"`
		} `json:"pendingAgentMessagesUpdate"`
		PendingAgentMessages []upstreamAgentMessage `json:"pendingAgentMessages"`
		MainTrajectoryUpdate *struct {
			StepsUpdate *struct {
				Indices     []uint32 `json:"indices"`
				TotalLength uint32   `json:"totalLength"`
			} `json:"stepsUpdate"`
		} `json:"mainTrajectoryUpdate"`
		ContextWindowUsage *struct {
			EstimatedTokensUsed flexInt64 `json:"estimatedTokensUsed"`
			MaxContextTokens    flexInt64 `json:"maxContextTokens"`
		} `json:"contextWindowUsage"`
	} `json:"update"`
}

// pendingMessagesCacheEntry stores cached queued (WHEN_IDLE) and immediate (NEXT_INVOCATION)
// pending agent messages for a cascade.
type pendingMessagesCacheEntry struct {
	fetchedAt         time.Time
	messages          []QueuedMessageItem
	immediateMessages []QueuedMessageItem
}

const maxPendingCacheEntries = 512

type pendingFlightCall struct {
	done  chan struct{}
	items []QueuedMessageItem
	err   error
}

type pendingFlightGroup struct {
	mu    sync.Mutex
	calls map[string]*pendingFlightCall
}

func (g *pendingFlightGroup) forget(key string) {
	g.mu.Lock()
	if key == "" {
		g.calls = make(map[string]*pendingFlightCall)
	} else {
		delete(g.calls, key)
	}
	g.mu.Unlock()
}

func (g *pendingFlightGroup) do(key string, fn func() ([]QueuedMessageItem, error)) ([]QueuedMessageItem, error) {
	g.mu.Lock()
	if c, ok := g.calls[key]; ok {
		g.mu.Unlock()
		<-c.done
		return c.items, c.err
	}
	c := &pendingFlightCall{done: make(chan struct{})}
	g.calls[key] = c
	g.mu.Unlock()

	defer func() {
		g.mu.Lock()
		if g.calls[key] == c {
			delete(g.calls, key)
		}
		g.mu.Unlock()
		close(c.done)
	}()
	c.items, c.err = fn()
	return c.items, c.err
}

var (
	pendingCacheMu sync.RWMutex
	pendingCache   = make(map[string]*pendingMessagesCacheEntry)
	pendingTTL     = 2500 * time.Millisecond
	pendingFlights = &pendingFlightGroup{calls: make(map[string]*pendingFlightCall)}

	deletedMsgMu  sync.RWMutex
	deletedMsgMap = make(map[string]time.Time) // key: cascadeID + ":" + messageID -> deletedAt
	deletedMsgTTL = 5 * time.Second
)

// RecordDeletedMessage records a message ID as tombstoned for a cascade so it won't be re-emitted in streams/polls.
func RecordDeletedMessage(cascadeID, messageID string) {
	if messageID == "" {
		return
	}
	deletedMsgMu.Lock()
	defer deletedMsgMu.Unlock()
	now := time.Now()
	// Periodic cleanup of stale tombstones
	if len(deletedMsgMap) > 64 {
		for k, t := range deletedMsgMap {
			if now.Sub(t) > deletedMsgTTL {
				delete(deletedMsgMap, k)
			}
		}
	}
	deletedMsgMap[cascadeID+":"+messageID] = now
	deletedMsgMap[":"+messageID] = now
}

// IsMessageDeleted checks whether a message is currently tombstoned.
func IsMessageDeleted(cascadeID, messageID string) bool {
	if messageID == "" {
		return false
	}
	deletedMsgMu.RLock()
	defer deletedMsgMu.RUnlock()
	now := time.Now()
	if t, ok := deletedMsgMap[cascadeID+":"+messageID]; ok {
		if now.Sub(t) < deletedMsgTTL {
			return true
		}
	}
	if t, ok := deletedMsgMap[":"+messageID]; ok {
		if now.Sub(t) < deletedMsgTTL {
			return true
		}
	}
	return false
}

// RemoveDeletedMessageTombstone removes a tombstone when upstream rejects deletion.
func RemoveDeletedMessageTombstone(cascadeID, messageID string) {
	if messageID == "" {
		return
	}
	deletedMsgMu.Lock()
	defer deletedMsgMu.Unlock()
	delete(deletedMsgMap, cascadeID+":"+messageID)
	delete(deletedMsgMap, ":"+messageID)
}

// RemovePendingMessageFromCache immediately evicts a specific message from memory cache.
func RemovePendingMessageFromCache(cascadeID, messageID string) {
	if messageID == "" {
		return
	}
	pendingCacheMu.Lock()
	defer pendingCacheMu.Unlock()
	for cID, entry := range pendingCache {
		if cascadeID == "" || cID == cascadeID {
			if entry != nil && len(entry.messages) > 0 {
				filtered := make([]QueuedMessageItem, 0, len(entry.messages))
				for _, m := range entry.messages {
					if m.ID != messageID {
						filtered = append(filtered, m)
					}
				}
				entry.messages = filtered
			}
		}
	}
}

// filterTombstonedMessages filters out any messages that are currently tombstoned.
func filterTombstonedMessages(cascadeID string, items []QueuedMessageItem) []QueuedMessageItem {
	if len(items) == 0 {
		return items
	}
	filtered := make([]QueuedMessageItem, 0, len(items))
	for _, it := range items {
		if !IsMessageDeleted(cascadeID, it.ID) {
			filtered = append(filtered, it)
		}
	}
	return filtered
}

// ClearPendingMessagesCache clears the pending messages cache for a cascade, or all if empty.
func ClearPendingMessagesCache(cascadeID string) {
	pendingCacheMu.Lock()
	if cascadeID == "" {
		pendingCache = make(map[string]*pendingMessagesCacheEntry)
	} else {
		delete(pendingCache, cascadeID)
	}
	pendingCacheMu.Unlock()
	pendingFlights.forget(cascadeID)
}

// encodeConnectEnvelope wraps payload in a Connect streaming frame (1 byte flag + 4 bytes big-endian length).
func encodeConnectEnvelope(data []byte) []byte {
	buf := make([]byte, 5+len(data))
	buf[0] = 0 // Message flag
	binary.BigEndian.PutUint32(buf[1:5], uint32(len(data)))
	copy(buf[5:], data)
	return buf
}

const maxConnectEnvelopeBytes = 64 * 1024 * 1024

// readConnectEnvelope reads a single Connect streaming envelope.
func readConnectEnvelope(r io.Reader) (byte, []byte, error) {
	header := make([]byte, 5)
	if _, err := io.ReadFull(r, header); err != nil {
		return 0, nil, err
	}
	flag := header[0]
	length := binary.BigEndian.Uint32(header[1:5])
	if length > maxConnectEnvelopeBytes {
		return 0, nil, fmt.Errorf("connect envelope too large: %d bytes", length)
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, nil, err
	}
	return flag, body, nil
}

// isInternalAgentMessage determines whether an upstream pending message is an internal system/tool/subagent notification
// rather than a genuine user queued message.
func isInternalAgentMessage(hideFromUser bool, sender string, sourceMetadata json.RawMessage, content string) bool {
	if hideFromUser {
		return true
	}
	s := strings.ToLower(strings.TrimSpace(sender))
	if s != "" && s != "user" && s != "human" {
		if strings.Contains(s, "task-") ||
			strings.Contains(s, "subagent") ||
			strings.Contains(s, "system") ||
			strings.Contains(s, "cron") ||
			strings.Contains(s, "timer") ||
			strings.Contains(s, "tool") {
			return true
		}
	}
	if len(sourceMetadata) > 0 {
		trimmed := strings.TrimSpace(string(sourceMetadata))
		if trimmed != "" && trimmed != "{}" && trimmed != "null" {
			return true
		}
	}
	t := strings.TrimSpace(content)
	if IsInternalSystemMessage(t) ||
		strings.HasPrefix(t, "<SYSTEM_MESSAGE>") ||
		strings.Contains(t, "</SYSTEM_MESSAGE>") ||
		strings.HasPrefix(t, "The following is a <SYSTEM_MESSAGE>") ||
		strings.HasPrefix(t, "[Message] timestamp=") ||
		strings.HasPrefix(t, "Task id \"") ||
		strings.HasPrefix(t, "Task \"") ||
		strings.Contains(t, "was canceled with result:") ||
		strings.Contains(t, "completed with result:") ||
		strings.Contains(t, "Tool execution was canceled") {
		return true
	}
	return false
}

// isQueuedDeliveryStrategy checks whether a deliveryStrategy represents WHEN_IDLE or pending execution.
func isQueuedDeliveryStrategy(val interface{}) bool {
	if val == nil {
		return true // Default in upstream is WHEN_IDLE
	}
	switch v := val.(type) {
	case float64:
		// 0: UNSPECIFIED (treated as WHEN_IDLE), 2: WHEN_IDLE
		return int(v) == 2 || int(v) == 0
	case int:
		return v == 2 || v == 0
	case string:
		vUpper := strings.ToUpper(v)
		if strings.Contains(vUpper, "NEXT_INVOCATION") {
			return false
		}
		return true
	default:
		return true
	}
}

// parseAgentMessageTimestamp formats the timestamp into RFC3339 string.
func parseAgentMessageTimestamp(ts interface{}) string {
	if ts == nil {
		return time.Now().UTC().Format(time.RFC3339)
	}
	switch v := ts.(type) {
	case string:
		if v != "" {
			return v
		}
	case map[string]interface{}:
		if secVal, ok := v["seconds"]; ok {
			var sec int64
			switch s := secVal.(type) {
			case float64:
				sec = int64(s)
			case int64:
				sec = s
			}
			var nsec int64
			if nanoVal, ok := v["nanos"].(float64); ok {
				nsec = int64(nanoVal)
			}
			return time.Unix(sec, nsec).UTC().Format(time.RFC3339)
		}
	}
	return time.Now().UTC().Format(time.RFC3339)
}

// extractQueuedMessageText extracts the prompt text from an upstreamAgentMessage.
func extractQueuedMessageText(pam upstreamAgentMessage) string {
	text := strings.TrimSpace(pam.Content)
	if text != "" {
		return text
	}

	rawCandidates := make([]json.RawMessage, 0, 2)
	if pam.Payload != nil {
		if pam.Payload.Case == "content" && len(pam.Payload.Value) > 0 {
			var strContent string
			if err := json.Unmarshal(pam.Payload.Value, &strContent); err == nil && strings.TrimSpace(strContent) != "" {
				return strings.TrimSpace(strContent)
			}
		} else if pam.Payload.Case == "stepPayload" && len(pam.Payload.Value) > 0 {
			rawCandidates = append(rawCandidates, pam.Payload.Value)
		}
	}
	if len(pam.StepPayload) > 0 {
		rawCandidates = append(rawCandidates, pam.StepPayload)
	}

	for _, raw := range rawCandidates {
		trimmed := bytes.TrimSpace(raw)
		if len(trimmed) == 0 {
			continue
		}

		// 1. Try decoding as base64-encoded protobuf binary (only if it's a JSON string)
		if trimmed[0] == '"' {
			var b64Str string
			if err := json.Unmarshal(trimmed, &b64Str); err == nil && len(b64Str) > 0 {
				if protoBytes, err := base64.StdEncoding.DecodeString(b64Str); err == nil && len(protoBytes) > 0 {
					if t := extractTextFromProto(protoBytes, 0); t != "" {
						return t
					}
				}
			}
		}

		// 2. Try structured JSON schemas (Protobuf-ES Step schema & ProtoJSON UserInput schema) in a single pass
		type queuedInputItem struct {
			Text  string `json:"text"`
			Chunk *struct {
				Case  string `json:"case"`
				Value string `json:"value"`
			} `json:"chunk"`
			Item *struct {
				SlashCommand *struct {
					Info *struct {
						Name string `json:"name"`
					} `json:"info"`
				} `json:"slashCommand"`
			} `json:"item"`
		}
		var combined struct {
			Step struct {
				Case  string `json:"case"`
				Value struct {
					Items []queuedInputItem `json:"items"`
				} `json:"value"`
			} `json:"step"`
			UserInput struct {
				UserResponse string            `json:"userResponse"`
				Response     string            `json:"response"`
				Items        []queuedInputItem `json:"items"`
			} `json:"userInput"`
			Items []queuedInputItem `json:"items"`
		}
		if err := json.Unmarshal(raw, &combined); err == nil {
			if strings.TrimSpace(combined.UserInput.UserResponse) != "" {
				return strings.TrimSpace(combined.UserInput.UserResponse)
			}
			if strings.TrimSpace(combined.UserInput.Response) != "" {
				return strings.TrimSpace(combined.UserInput.Response)
			}

			appendQueuedItems := func(b *strings.Builder, items []queuedInputItem) {
				for _, it := range items {
					if it.Item != nil && it.Item.SlashCommand != nil && it.Item.SlashCommand.Info != nil {
						if name := strings.TrimPrefix(strings.TrimSpace(it.Item.SlashCommand.Info.Name), "/"); name != "" {
							b.WriteString("/")
							b.WriteString(name)
							continue
						}
					}
					if it.Text != "" {
						b.WriteString(it.Text)
					} else if it.Chunk != nil && it.Chunk.Value != "" {
						b.WriteString(it.Chunk.Value)
					}
				}
			}

			var b strings.Builder
			appendQueuedItems(&b, combined.Step.Value.Items)
			appendQueuedItems(&b, combined.UserInput.Items)
			appendQueuedItems(&b, combined.Items)
			if t := strings.TrimSpace(b.String()); t != "" {
				return t
			}
		}

		// Generic map traversal fallback
		var genericMap map[string]interface{}
		if err := json.Unmarshal(raw, &genericMap); err == nil {
			if t := findTextInGenericMap(genericMap); t != "" {
				return t
			}
		}
	}

	return ""
}

// findTextInGenericMap finds user input text from an arbitrary JSON map.
func findTextInGenericMap(m map[string]interface{}) string {
	if items, ok := m["items"].([]interface{}); ok {
		var b strings.Builder
		for _, it := range items {
			if itMap, ok := it.(map[string]interface{}); ok {
				if t, ok := itMap["text"].(string); ok && t != "" {
					b.WriteString(t)
				}
			}
		}
		if res := strings.TrimSpace(b.String()); res != "" {
			return res
		}
	}
	if userResp, ok := m["userResponse"].(string); ok && strings.TrimSpace(userResp) != "" {
		return strings.TrimSpace(userResp)
	}
	for _, v := range m {
		if subMap, ok := v.(map[string]interface{}); ok {
			if res := findTextInGenericMap(subMap); res != "" {
				return res
			}
		}
	}
	return ""
}

// extractTextFromProto extracts user input text from raw protobuf bytes (e.g. Step/UserInput).
func extractTextFromProto(data []byte, depth int) string {
	if depth > 6 {
		return ""
	}
	idx := 0
	for idx < len(data) {
		tag, n := binary.Uvarint(data[idx:])
		if n <= 0 {
			break
		}
		idx += n
		fieldNum := tag >> 3
		wireType := tag & 0x7
		if wireType == 2 {
			length, n := binary.Uvarint(data[idx:])
			if n <= 0 {
				break
			}
			idx += n
			if uint64(len(data)-idx) < length {
				break
			}
			val := data[idx : idx+int(length)]
			idx += int(length)

			// field 19 is user_input in Step
			if fieldNum == 19 {
				if t := extractTextFromProto(val, depth+1); t != "" {
					return t
				}
			}
			// field 2 of user_input is user_response
			if depth > 0 && fieldNum == 2 && utf8.Valid(val) && len(val) > 0 {
				s := string(val)
				if !strings.ContainsRune(s, 0) {
					return strings.TrimSpace(s)
				}
			}
			// field 3 of user_input is items, field 1 of item is text
			if depth > 0 && (fieldNum == 3 || fieldNum == 1) {
				if depth >= 2 && fieldNum == 1 && utf8.Valid(val) && len(val) > 0 {
					s := string(val)
					if !strings.ContainsRune(s, 0) {
						return strings.TrimSpace(s)
					}
				}
				if t := extractTextFromProto(val, depth+1); t != "" {
					return t
				}
			}
			if depth == 0 {
				if t := extractTextFromProto(val, depth+1); t != "" {
					return t
				}
			}
		} else if wireType == 0 {
			_, n := binary.Uvarint(data[idx:])
			if n <= 0 {
				break
			}
			idx += n
		} else if wireType == 1 {
			if len(data)-idx < 8 {
				break
			}
			idx += 8
		} else if wireType == 5 {
			if len(data)-idx < 4 {
				break
			}
			idx += 4
		} else {
			break
		}
	}
	return ""
}

// extractQueuedMessageMedia extracts base64 image data / thumbnails and image URLs from an upstreamAgentMessage.
func extractQueuedMessageMedia(pam upstreamAgentMessage) ([]string, []string) {
	var mediaList []string
	var imageURLs []string
	seenMedia := make(map[string]bool)
	seenURL := make(map[string]bool)

	addMedia := func(m string) {
		m = strings.TrimSpace(m)
		if m != "" && !seenMedia[m] {
			seenMedia[m] = true
			mediaList = append(mediaList, m)
		}
	}
	addImageURL := func(u string) {
		u = strings.TrimSpace(u)
		if u != "" && isImageMedia(u, "") && !seenURL[u] {
			seenURL[u] = true
			imageURLs = append(imageURLs, u)
		}
	}

	// 1. Direct fields on pam
	for _, m := range pam.Media {
		if m.Thumbnail != "" {
			addMedia(m.Thumbnail)
		} else if m.InlineData != "" {
			addMedia(m.InlineData)
		}
		if m.URI != "" {
			addImageURL(m.URI)
		}
	}
	for _, img := range pam.Images {
		if img.Base64Data != "" {
			addMedia(img.Base64Data)
		}
	}

	rawCandidates := make([]json.RawMessage, 0, 2)
	if pam.Payload != nil {
		if pam.Payload.Case == "stepPayload" && len(pam.Payload.Value) > 0 {
			rawCandidates = append(rawCandidates, pam.Payload.Value)
		} else if pam.Payload.Case == "userInput" && len(pam.Payload.Value) > 0 {
			rawCandidates = append(rawCandidates, pam.Payload.Value)
		} else if len(pam.Payload.Value) > 0 {
			rawCandidates = append(rawCandidates, pam.Payload.Value)
		}
	}
	if len(pam.StepPayload) > 0 {
		rawCandidates = append(rawCandidates, pam.StepPayload)
	}

	for _, raw := range rawCandidates {
		// Try structured JSON schemas
		var structured struct {
			Step struct {
				Case  string `json:"case"`
				Value struct {
					Media []struct {
						Thumbnail  string `json:"thumbnail"`
						InlineData string `json:"inlineData"`
						URI        string `json:"uri"`
						MimeType   string `json:"mimeType"`
					} `json:"media"`
					Images []struct {
						Base64Data string `json:"base64Data"`
					} `json:"images"`
				} `json:"value"`
			} `json:"step"`
			UserInput struct {
				Media []struct {
					Thumbnail  string `json:"thumbnail"`
					InlineData string `json:"inlineData"`
					URI        string `json:"uri"`
					MimeType   string `json:"mimeType"`
				} `json:"media"`
				Images []struct {
					Base64Data string `json:"base64Data"`
				} `json:"images"`
			} `json:"userInput"`
			Media []struct {
				Thumbnail  string `json:"thumbnail"`
				InlineData string `json:"inlineData"`
				URI        string `json:"uri"`
				MimeType   string `json:"mimeType"`
			} `json:"media"`
			Images []struct {
				Base64Data string `json:"base64Data"`
			} `json:"images"`
		}

		if err := json.Unmarshal(raw, &structured); err == nil {
			// Check Step.Value
			for _, m := range structured.Step.Value.Media {
				if m.Thumbnail != "" {
					addMedia(m.Thumbnail)
				} else if m.InlineData != "" && (m.MimeType == "" || strings.HasPrefix(strings.ToLower(strings.TrimSpace(m.MimeType)), "image/")) {
					addMedia(m.InlineData)
				}
				if m.URI != "" && isQueuedImageMedia(m.MimeType, m.URI) && (strings.HasPrefix(m.URI, "http://") || strings.HasPrefix(m.URI, "https://")) {
					addImageURL(m.URI)
				}
			}
			for _, img := range structured.Step.Value.Images {
				if img.Base64Data != "" {
					addMedia(img.Base64Data)
				}
			}
			// Check UserInput
			for _, m := range structured.UserInput.Media {
				if m.Thumbnail != "" {
					addMedia(m.Thumbnail)
				} else if m.InlineData != "" && (m.MimeType == "" || strings.HasPrefix(strings.ToLower(strings.TrimSpace(m.MimeType)), "image/")) {
					addMedia(m.InlineData)
				}
				if m.URI != "" && isQueuedImageMedia(m.MimeType, m.URI) && (strings.HasPrefix(m.URI, "http://") || strings.HasPrefix(m.URI, "https://")) {
					addImageURL(m.URI)
				}
			}
			for _, img := range structured.UserInput.Images {
				if img.Base64Data != "" {
					addMedia(img.Base64Data)
				}
			}
			// Check direct Media & Images
			for _, m := range structured.Media {
				if m.Thumbnail != "" {
					addMedia(m.Thumbnail)
				} else if m.InlineData != "" && (m.MimeType == "" || strings.HasPrefix(strings.ToLower(strings.TrimSpace(m.MimeType)), "image/")) {
					addMedia(m.InlineData)
				}
				if m.URI != "" && isQueuedImageMedia(m.MimeType, m.URI) && (strings.HasPrefix(m.URI, "http://") || strings.HasPrefix(m.URI, "https://")) {
					addImageURL(m.URI)
				}
			}
			for _, img := range structured.Images {
				if img.Base64Data != "" {
					addMedia(img.Base64Data)
				}
			}
		}

		// Generic recursive map fallback if nothing found yet
		if len(mediaList) == 0 && len(imageURLs) == 0 {
			var genericMap map[string]interface{}
			if err := json.Unmarshal(raw, &genericMap); err == nil {
				findMediaInGenericMap(genericMap, &mediaList, &imageURLs, seenMedia, seenURL)
			}
		}
	}

	return mediaList, imageURLs
}

func findMediaInGenericMap(m map[string]interface{}, mediaList *[]string, imageURLs *[]string, seenMedia map[string]bool, seenURL map[string]bool) {
	if mediaArr, ok := m["media"].([]interface{}); ok {
		for _, item := range mediaArr {
			if itemMap, ok := item.(map[string]interface{}); ok {
				mt, _ := itemMap["mimeType"].(string)
				if thumb, ok := itemMap["thumbnail"].(string); ok && thumb != "" && !seenMedia[thumb] {
					seenMedia[thumb] = true
					*mediaList = append(*mediaList, thumb)
				} else if inline, ok := itemMap["inlineData"].(string); ok && inline != "" && !seenMedia[inline] {
					if mt == "" || strings.HasPrefix(strings.ToLower(strings.TrimSpace(mt)), "image/") {
						seenMedia[inline] = true
						*mediaList = append(*mediaList, inline)
					}
				}
				if uri, ok := itemMap["uri"].(string); ok && uri != "" && isQueuedImageMedia(mt, uri) && !seenURL[uri] {
					seenURL[uri] = true
					*imageURLs = append(*imageURLs, uri)
				}
			}
		}
	}
	if imgArr, ok := m["images"].([]interface{}); ok {
		for _, item := range imgArr {
			if itemMap, ok := item.(map[string]interface{}); ok {
				if b64, ok := itemMap["base64Data"].(string); ok && b64 != "" && !seenMedia[b64] {
					seenMedia[b64] = true
					*mediaList = append(*mediaList, b64)
				}
			}
		}
	}
	for _, v := range m {
		if subMap, ok := v.(map[string]interface{}); ok {
			findMediaInGenericMap(subMap, mediaList, imageURLs, seenMedia, seenURL)
		}
	}
}

// parseAgentStatePendingMessages splits upstreamAgentStateUpdate pendingAgentMessages into
// WHEN_IDLE queued items (shown in the queue card) and NEXT_INVOCATION immediate items
// (rendered inline at the bottom of the conversation timeline until absorbed into trajectory steps).
func parseAgentStatePendingMessages(state *upstreamAgentStateUpdate) (queued []QueuedMessageItem, immediate []QueuedMessageItem) {
	if state == nil {
		return []QueuedMessageItem{}, nil
	}

	var rawList []upstreamAgentMessage
	if state.Update.PendingAgentMessagesUpdate != nil && len(state.Update.PendingAgentMessagesUpdate.PendingAgentMessages) > 0 {
		rawList = state.Update.PendingAgentMessagesUpdate.PendingAgentMessages
	} else if len(state.Update.PendingAgentMessages) > 0 {
		rawList = state.Update.PendingAgentMessages
	}

	queued = make([]QueuedMessageItem, 0, len(rawList))
	for _, pam := range rawList {
		if isInternalAgentMessage(pam.HideFromUser, pam.Sender, pam.SourceMetadata, pam.Content) {
			continue
		}
		isImm := isForceImmediateStrategyValue(pam.DeliveryStrategy)
		isQ := !isImm && isQueuedDeliveryStrategy(pam.DeliveryStrategy)
		if !isQ && !isImm {
			continue
		}
		text := extractQueuedMessageText(pam)
		media, imageUrls := extractQueuedMessageMedia(pam)
		if (text == "" && len(media) == 0 && len(imageUrls) == 0) || isInternalAgentMessage(false, "", nil, text) {
			continue
		}
		item := QueuedMessageItem{
			ID:              pam.ID,
			Text:            text,
			ClientMessageID: extractQueuedClientMessageID(pam),
			CreatedAt:       parseAgentMessageTimestamp(pam.Timestamp),
			Media:           media,
			ImageURLs:       imageUrls,
		}
		if isImm {
			immediate = append(immediate, item)
		} else {
			queued = append(queued, item)
		}
	}
	return queued, immediate
}

// parseAgentStateQueuedMessages parses QueuedMessageItem list from upstreamAgentStateUpdate.
func parseAgentStateQueuedMessages(state *upstreamAgentStateUpdate) []QueuedMessageItem {
	queued, _ := parseAgentStatePendingMessages(state)
	return queued
}

// fetchUpstreamPendingMessagesPair connects to StreamAgentStateUpdates and reads both queued (WHEN_IDLE)
// and pending immediate (NEXT_INVOCATION) messages from the initial agent state snapshot.
func (p *Proxy) fetchUpstreamPendingMessagesPair(cascadeID string, port int, token string) ([]QueuedMessageItem, []QueuedMessageItem, error) {
	if cascadeID == "" || port <= 0 {
		return []QueuedMessageItem{}, nil, nil
	}

	reqPayload := map[string]interface{}{
		"conversationId": cascadeID,
		"subscriberId":   fmt.Sprintf("gateway-probe-%s-%d", cascadeID, time.Now().UnixNano()),
		// Limit bounds to 0 to avoid transferring heavy trajectory history; only agent state & pending messages needed
		"initialStepsPageBounds":              map[string]int{"startIndex": 0, "endIndexExclusive": 0},
		"initialGeneratorMetadatasPageBounds": map[string]int{"startIndex": 0, "endIndexExclusive": 0},
		"initialExecutorMetadatasPageBounds":  map[string]int{"startIndex": 0, "endIndexExclusive": 0},
	}

	buf := GetSmallBuffer()

	// Reserve 5 bytes for Connect frame header
	var header [5]byte
	header[0] = 0
	buf.Write(header[:])

	if err := json.NewEncoder(buf).Encode(reqPayload); err != nil {
		PutSmallBuffer(buf)
		return nil, nil, err
	}
	payloadLen := buf.Len() - 5
	binary.BigEndian.PutUint32(buf.Bytes()[1:5], uint32(payloadLen))
	payload := append([]byte(nil), buf.Bytes()...)
	PutSmallBuffer(buf)

	url := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/StreamAgentStateUpdates", port)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, nil, err
	}

	httpReq.Header.Set("Content-Type", "application/connect+json")
	httpReq.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		httpReq.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.shortClient.Do(httpReq)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, nil, fmt.Errorf("StreamAgentStateUpdates returned %d: %s", resp.StatusCode, string(b))
	}

	flag, body, err := readConnectEnvelope(resp.Body)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to read Connect frame from StreamAgentStateUpdates: %w", err)
	}
	if flag != 0 {
		// Flag 2 indicates end of stream without data
		return []QueuedMessageItem{}, nil, nil
	}

	var state upstreamAgentStateUpdate
	if err := json.Unmarshal(body, &state); err != nil {
		return nil, nil, fmt.Errorf("failed to decode AgentStateUpdate: %w", err)
	}

	queued, immediate := parseAgentStatePendingMessages(&state)
	return queued, immediate, nil
}

// fetchUpstreamPendingMessages connects to StreamAgentStateUpdates and reads the initial agent state snapshot.
func (p *Proxy) fetchUpstreamPendingMessages(cascadeID string, port int, token string) ([]QueuedMessageItem, error) {
	queued, _, err := p.fetchUpstreamPendingMessagesPair(cascadeID, port, token)
	return queued, err
}

// PeekCachedPendingImmediateMessages returns cached NEXT_INVOCATION pending user messages without I/O.
func (p *Proxy) PeekCachedPendingImmediateMessages(cascadeID string) []QueuedMessageItem {
	if cascadeID == "" {
		return nil
	}
	pendingCacheMu.RLock()
	entry, ok := pendingCache[cascadeID]
	var out []QueuedMessageItem
	if ok && entry != nil && len(entry.immediateMessages) > 0 {
		out = append(out, entry.immediateMessages...)
	}
	pendingCacheMu.RUnlock()
	return out
}

// extractPendingImmediateFromTrajectory extracts NEXT_INVOCATION user messages embedded directly in
// GetCascadeTrajectory's pendingAgentMessages list.
func extractPendingImmediateFromTrajectory(rawResp *upstreamTrajectoryResp) []QueuedMessageItem {
	if rawResp == nil || len(rawResp.PendingAgentMessages) == 0 {
		return nil
	}
	var out []QueuedMessageItem
	for _, pam := range rawResp.PendingAgentMessages {
		if isInternalAgentMessage(pam.HideFromUser, pam.Sender, pam.SourceMetadata, pam.Content) {
			continue
		}
		if !isForceImmediateStrategyValue(pam.DeliveryStrategy) {
			continue
		}
		uMsg := upstreamAgentMessage{
			ID:               pam.ID,
			Sender:           pam.Sender,
			Timestamp:        pam.Timestamp,
			HideFromUser:     pam.HideFromUser,
			Content:          pam.Content,
			StepPayload:      pam.StepPayload,
			DeliveryStrategy: pam.DeliveryStrategy,
			SourceMetadata:   pam.SourceMetadata,
		}
		text := extractQueuedMessageText(uMsg)
		media, imageUrls := extractQueuedMessageMedia(uMsg)
		if (text == "" && len(media) == 0 && len(imageUrls) == 0) || isInternalAgentMessage(false, "", nil, text) {
			continue
		}
		out = append(out, QueuedMessageItem{
			ID:              pam.ID,
			Text:            text,
			ClientMessageID: extractQueuedClientMessageID(uMsg),
			CreatedAt:       parseAgentMessageTimestamp(pam.Timestamp),
			Media:           media,
			ImageURLs:       imageUrls,
		})
	}
	return out
}

// AppendPendingImmediateUserMessages appends in-flight NEXT_INVOCATION user messages that have not yet
// landed in trajectory.steps to the tail of allMessages (matching Desktop's czd() inline rendering)
// without mutating the caller's underlying cached slice.
func (p *Proxy) AppendPendingImmediateUserMessages(cascadeID string, rawResp *upstreamTrajectoryResp, steps []TrajectoryStep, allMessages []CascadeMessageItem) []CascadeMessageItem {
	cachedImm := p.PeekCachedPendingImmediateMessages(cascadeID)
	trajImm := extractPendingImmediateFromTrajectory(rawResp)
	if len(cachedImm) == 0 && len(trajImm) == 0 {
		return allMessages
	}

	combined := make([]QueuedMessageItem, 0, len(cachedImm)+len(trajImm))
	seenID := make(map[string]bool, len(cachedImm)+len(trajImm))
	seenCID := make(map[string]bool, len(cachedImm)+len(trajImm))
	for _, src := range [][]QueuedMessageItem{cachedImm, trajImm} {
		for _, item := range src {
			if item.ID != "" && seenID[item.ID] {
				continue
			}
			cid := strings.TrimSpace(item.ClientMessageID)
			if cid != "" && seenCID[cid] {
				continue
			}
			if item.ID != "" {
				seenID[item.ID] = true
			}
			if cid != "" {
				seenCID[cid] = true
			}
			combined = append(combined, item)
		}
	}
	if len(combined) == 0 {
		return allMessages
	}

	// Build latest user step createdAt and recent user turns for deduplication (mirrors Desktop czd()).
	var latestUserStepTime time.Time
	knownCIDs := make(map[string]bool)
	recentNormTexts := make(map[string]bool)
	userTurnSeen := 0
	for i := len(allMessages) - 1; i >= 0; i-- {
		m := allMessages[i]
		if m.Type != "user" {
			continue
		}
		if cid := strings.TrimSpace(m.ClientMessageID); cid != "" {
			knownCIDs[cid] = true
		}
		if userTurnSeen < 4 {
			body, _ := splitAttachmentBlockFromText(m.Text)
			if norm := normalizeTextForComparison(body); norm != "" {
				recentNormTexts[norm] = true
			}
			if normFull := normalizeTextForComparison(m.Text); normFull != "" {
				recentNormTexts[normFull] = true
			}
			userTurnSeen++
		}
		if latestUserStepTime.IsZero() && m.Timestamp != "" {
			if parsed, err := time.Parse(time.RFC3339, m.Timestamp); err == nil {
				latestUserStepTime = parsed
			}
		}
	}
	for i := len(steps) - 1; i >= 0; i-- {
		s := steps[i]
		if s.Type != "CORTEX_STEP_TYPE_USER_INPUT" {
			continue
		}
		if s.UserInput != nil {
			if cid := strings.TrimSpace(s.UserInput.ResolvedClientMessageID()); cid != "" {
				knownCIDs[cid] = true
			}
		}
		if latestUserStepTime.IsZero() && s.Metadata.CreatedAt != "" {
			if parsed, err := time.Parse(time.RFC3339, s.Metadata.CreatedAt); err == nil {
				latestUserStepTime = parsed
			}
		}
	}

	var toAppend []CascadeMessageItem
	for idx, item := range combined {
		cid := strings.TrimSpace(item.ClientMessageID)
		if cid != "" && knownCIDs[cid] {
			continue
		}
		if !latestUserStepTime.IsZero() && item.CreatedAt != "" {
			if itemTime, err := time.Parse(time.RFC3339, item.CreatedAt); err == nil {
				if !itemTime.After(latestUserStepTime) {
					continue
				}
			}
		}
		body, _ := splitAttachmentBlockFromText(item.Text)
		norm := normalizeTextForComparison(body)
		if norm == "" {
			norm = normalizeTextForComparison(item.Text)
		}
		if cid == "" && norm != "" && recentNormTexts[norm] {
			continue
		}
		idSuffix := strings.TrimSpace(item.ID)
		if idSuffix == "" {
			idSuffix = cid
		}
		if idSuffix == "" {
			idSuffix = fmt.Sprintf("%d", idx)
		}
		toAppend = append(toAppend, CascadeMessageItem{
			ID:              "pending-imm-" + idSuffix,
			Type:            "user",
			Role:            "user",
			Text:            item.Text,
			Content:         item.Text,
			Media:           item.Media,
			ImageURLs:       item.ImageURLs,
			Timestamp:       item.CreatedAt,
			ClientMessageID: cid,
		})
	}
	if len(toAppend) == 0 {
		return allMessages
	}
	out := make([]CascadeMessageItem, 0, len(allMessages)+len(toAppend))
	out = append(out, allMessages...)
	out = append(out, toAppend...)
	return out
}

// PeekCachedPendingMessages returns cached queued messages immediately without blocking on upstream RPC.
func (p *Proxy) PeekCachedPendingMessages(cascadeID string) ([]QueuedMessageItem, bool) {
	if cascadeID == "" {
		return nil, false
	}
	pendingCacheMu.RLock()
	entry, ok := pendingCache[cascadeID]
	if ok && entry != nil {
		cached := filterTombstonedMessages(cascadeID, entry.messages)
		pendingCacheMu.RUnlock()
		return cached, true
	}
	pendingCacheMu.RUnlock()
	return nil, false
}

// peekCachedPendingMessages returns currently cached queued messages for cascadeID without triggering network I/O.
func (p *Proxy) peekCachedPendingMessages(cascadeID string) ([]QueuedMessageItem, bool) {
	if cascadeID == "" {
		return nil, false
	}
	pendingCacheMu.RLock()
	entry, ok := pendingCache[cascadeID]
	if ok && entry != nil && (time.Since(entry.fetchedAt) < 2*time.Minute || (p != nil && p.agentStateHub.IsLive(cascadeID))) {
		cached := filterTombstonedMessages(cascadeID, entry.messages)
		pendingCacheMu.RUnlock()
		return cached, true
	}
	pendingCacheMu.RUnlock()
	return nil, false
}

// GetCachedOrFetchPendingMessages returns cached queued messages if fresh, or queries upstream language_server.
func (p *Proxy) GetCachedOrFetchPendingMessages(cascadeID string, port int, token string) []QueuedMessageItem {
	if cascadeID == "" || port <= 0 {
		return []QueuedMessageItem{}
	}

	pendingCacheMu.RLock()
	entry, ok := pendingCache[cascadeID]
	if ok && (time.Since(entry.fetchedAt) < pendingTTL || p.agentStateHub.IsLive(cascadeID)) {
		cached := filterTombstonedMessages(cascadeID, entry.messages)
		pendingCacheMu.RUnlock()
		return cached
	}
	pendingCacheMu.RUnlock()

	items, err := pendingFlights.do(cascadeID, func() ([]QueuedMessageItem, error) {
		res, imm, fetchErr := p.fetchUpstreamPendingMessagesPair(cascadeID, port, token)
		if fetchErr == nil {
			now := time.Now()
			pendingCacheMu.Lock()
			if len(pendingCache) >= maxPendingCacheEntries {
				for k, v := range pendingCache {
					if now.Sub(v.fetchedAt) >= pendingTTL {
						delete(pendingCache, k)
					}
				}
				if len(pendingCache) >= maxPendingCacheEntries {
					for k := range pendingCache {
						delete(pendingCache, k)
						break
					}
				}
			}
			pendingCache[cascadeID] = &pendingMessagesCacheEntry{
				fetchedAt:         now,
				messages:          res,
				immediateMessages: imm,
			}
			pendingCacheMu.Unlock()
		}
		return res, fetchErr
	})
	if err != nil {
		// Return stale cache if available upon error
		pendingCacheMu.RLock()
		if entry != nil {
			cached := filterTombstonedMessages(cascadeID, entry.messages)
			pendingCacheMu.RUnlock()
			return cached
		}
		pendingCacheMu.RUnlock()
		return []QueuedMessageItem{}
	}

	return filterTombstonedMessages(cascadeID, items)
}

// normalizeTextForComparison strips all whitespace, newlines, zero-width chars, and control chars, lowercasing for fuzzy-safe comparison.
func normalizeTextForComparison(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r == '\u200b' || r == '\ufeff' || r == '\u3000' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// EvictMatchingPendingMessagesFromCache removes pending messages matching ID or normalized text from cache.
func EvictMatchingPendingMessagesFromCache(cascadeID, messageID, text string) {
	normText := normalizeTextForComparison(text)
	if messageID == "" && normText == "" {
		return
	}
	pendingCacheMu.Lock()
	defer pendingCacheMu.Unlock()
	for cID, entry := range pendingCache {
		if cascadeID == "" || cID == cascadeID {
			if entry != nil && len(entry.messages) > 0 {
				filtered := make([]QueuedMessageItem, 0, len(entry.messages))
				for _, m := range entry.messages {
					matchID := messageID != "" && m.ID == messageID
					matchText := normText != "" && normalizeTextForComparison(m.Text) == normText
					if !matchID && !matchText {
						filtered = append(filtered, m)
					}
				}
				entry.messages = filtered
			}
		}
	}
}

// FilterQueuedMessagesAgainstTrajectory filters out queued messages that have already
// been incorporated into the trajectory's user steps or conversation messages.
func (p *Proxy) FilterQueuedMessagesAgainstTrajectory(cascadeID string, queued []QueuedMessageItem, steps []TrajectoryStep, allMessages []CascadeMessageItem) []QueuedMessageItem {
	if len(queued) == 0 {
		return queued
	}

	type userTurnInfo struct {
		ID              string
		Text            string
		NormText        string
		ClientMessageID string
		HasMedia        bool
		CreatedAt       time.Time
	}

	var userTurns []userTurnInfo
	for _, msg := range allMessages {
		if msg.Type == "user" {
			userTurns = append(userTurns, userTurnInfo{
				ID:              msg.ID,
				Text:            msg.Text,
				NormText:        normalizeTextForComparison(msg.Text),
				ClientMessageID: strings.TrimSpace(msg.ClientMessageID),
				HasMedia:        len(msg.Media) > 0 || len(msg.ImageURLs) > 0,
			})
		}
	}

	if len(steps) > 0 {
		for idx, s := range steps {
			if s.Type == "CORTEX_STEP_TYPE_USER_INPUT" {
				text := ""
				hasMedia := false
				clientMsgID := ""
				if s.UserInput != nil {
					text = s.UserInput.UserResponse
					if text == "" && len(s.UserInput.Items) > 0 {
						text = s.UserInput.Items[0].Text
					}
					hasMedia = len(s.UserInput.Media) > 0 || len(s.UserInput.Images) > 0
					clientMsgID = strings.TrimSpace(s.UserInput.ResolvedClientMessageID())
				}
				stepID := fmt.Sprintf("step-%d", idx)
				var t time.Time
				if s.Metadata.CreatedAt != "" {
					t, _ = time.Parse(time.RFC3339, s.Metadata.CreatedAt)
				}
				found := false
				for i := range userTurns {
					if userTurns[i].ID == stepID {
						userTurns[i].CreatedAt = t
						if userTurns[i].Text == "" && text != "" {
							userTurns[i].Text = text
							userTurns[i].NormText = normalizeTextForComparison(text)
						}
						if userTurns[i].ClientMessageID == "" && clientMsgID != "" {
							userTurns[i].ClientMessageID = clientMsgID
						}
						if hasMedia {
							userTurns[i].HasMedia = true
						}
						found = true
						break
					}
				}
				if !found && (strings.TrimSpace(text) != "" || hasMedia) {
					userTurns = append(userTurns, userTurnInfo{
						ID:              stepID,
						Text:            text,
						NormText:        normalizeTextForComparison(text),
						ClientMessageID: clientMsgID,
						HasMedia:        hasMedia,
						CreatedAt:       t,
					})
				}
			}
		}
	}

	filtered := make([]QueuedMessageItem, 0, len(queued))
	for _, qm := range queued {
		qmBody, _ := splitAttachmentBlockFromText(qm.Text)
		normQm := normalizeTextForComparison(qmBody)
		if normQm == "" {
			normQm = normalizeTextForComparison(qm.Text)
		}
		qmCID := strings.TrimSpace(qm.ClientMessageID)
		qmHasMedia := len(qm.Media) > 0 || len(qm.ImageURLs) > 0
		var qmTime time.Time
		if qm.CreatedAt != "" {
			qmTime, _ = time.Parse(time.RFC3339, qm.CreatedAt)
		}

		isEntered := false
		var matchedID string

		// Iterate backwards from the latest user turn
		for i := len(userTurns) - 1; i >= 0; i-- {
			u := userTurns[i]
			uTrim := strings.TrimSpace(u.Text)
			isMergedTurn := strings.HasPrefix(uTrim, "[1] ") && strings.Contains(uTrim, "\n\n[2] ")

			if qmCID != "" && u.ClientMessageID != "" {
				if qmCID == u.ClientMessageID {
					isEntered = true
					matchedID = u.ID
					break
				}
				// Merged dispatches receive a brand-new dispatch clientMessageId; do NOT skip them
				// when checking whether a constituent queued item has already entered the conversation.
				if !isMergedTurn {
					continue
				}
			}

			// If both timestamps are available, ensure user step was not created significantly before qm
			if !qmTime.IsZero() && !u.CreatedAt.IsZero() && u.CreatedAt.Before(qmTime.Add(-2*time.Second)) {
				continue
			}

			if normQm != "" {
				if normQm == u.NormText {
					isEntered = true
					matchedID = u.ID
					break
				}
				if isMergedTurn && utf8.RuneCountInString(normQm) >= 4 && strings.Contains(u.NormText, normQm) {
					isEntered = true
					matchedID = u.ID
					break
				}
				// Substring match only for sufficiently long messages (>= 15 runes) to prevent short commands
				// like "继续", "重试", "好" from accidentally matching longer prior conversation turns.
				runeQm := utf8.RuneCountInString(normQm)
				runeU := utf8.RuneCountInString(u.NormText)
				if runeQm >= 15 && runeU >= 15 {
					ratio := float64(runeQm) / float64(runeU)
					if ratio >= 0.7 && ratio <= 1.3 {
						if strings.Contains(u.NormText, normQm) || strings.Contains(normQm, u.NormText) {
							isEntered = true
							matchedID = u.ID
							break
						}
					}
				}
			} else if qmHasMedia && u.HasMedia {
				isEntered = true
				matchedID = u.ID
				break
			}
		}

		if isEntered {
			slog.Info("[Proxy] Queued message has already entered conversation; dropping from queue", "queuedId", qm.ID, "textLen", len(qm.Text), "matchedId", matchedID)
			RecordDeletedMessage(cascadeID, qm.ID)
			RemovePendingMessageFromCache(cascadeID, qm.ID)
			EvictMatchingPendingMessagesFromCache(cascadeID, qm.ID, qm.Text)
		} else {
			filtered = append(filtered, qm)
		}
	}

	return filtered
}

