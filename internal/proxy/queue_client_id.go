package proxy

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"regexp"
	"strings"
)

// 排队消息的客户端标识。
//
// Antigravity 2.30+ 原生支持 SendUserCascadeMessage 请求体中的 clientMessageId 字段，
// 并会将其回写到排队条目（stepPayload 内部的 user_input.client_message_id）。
// 网关仅写入官方原生 clientMessageId，不再向 user_input.tags 注入 mgy-client: 私有标签；
// 读取侧仍保留对历史队列条目中旧标签的只读兼容解析。

const clientTagPrefix = "mgy-client:"

var clientMessageIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// applyClientMessageID sets the native clientMessageId field (Antigravity 2.30+) on an outgoing
// SendUserCascadeMessage body. Invalid ids are ignored.
func applyClientMessageID(rawMap map[string]interface{}, clientMsgID string) bool {
	clientMsgID = strings.TrimSpace(clientMsgID)
	if !clientMessageIDRe.MatchString(clientMsgID) {
		return false
	}
	if existing, ok := rawMap["clientMessageId"].(string); ok && existing == clientMsgID {
		return false
	}
	rawMap["clientMessageId"] = clientMsgID
	return true
}

// stepPayloadBytes returns the decoded protobuf bytes of a pending message's stepPayload, or nil.
func stepPayloadBytes(pam upstreamAgentMessage) []byte {
	candidates := make([]json.RawMessage, 0, 2)
	if pam.Payload != nil && pam.Payload.Case == "stepPayload" && len(pam.Payload.Value) > 0 {
		candidates = append(candidates, pam.Payload.Value)
	}
	if len(pam.StepPayload) > 0 {
		candidates = append(candidates, pam.StepPayload)
	}
	for _, raw := range candidates {
		var b64 string
		if err := json.Unmarshal(raw, &b64); err != nil || b64 == "" {
			continue
		}
		if data, err := base64.StdEncoding.DecodeString(b64); err == nil && len(data) > 0 {
			return data
		}
	}
	return nil
}

// protoFields iterates the length-delimited fields of a protobuf message, skipping scalar fields.
func protoFields(data []byte, fn func(field uint64, val []byte) bool) {
	idx := 0
	for idx < len(data) {
		tag, n := binary.Uvarint(data[idx:])
		if n <= 0 {
			return
		}
		idx += n
		field, wire := tag>>3, tag&0x7
		switch wire {
		case 0:
			_, n := binary.Uvarint(data[idx:])
			if n <= 0 {
				return
			}
			idx += n
		case 1:
			idx += 8
		case 5:
			idx += 4
		case 2:
			length, n := binary.Uvarint(data[idx:])
			if n <= 0 || uint64(len(data)-idx-n) < length {
				return
			}
			idx += n
			val := data[idx : idx+int(length)]
			idx += int(length)
			if !fn(field, val) {
				return
			}
		default:
			return
		}
	}
}

// extractQueuedClientMessageID reads the mgy-client tag from a pending message (step.user_input.tags),
// or returns "" when the message was not sent through the gateway.
func extractQueuedClientMessageID(pam upstreamAgentMessage) string {
	data := stepPayloadBytes(pam)
	if len(data) == 0 {
		return ""
	}
	found := ""
	protoFields(data, func(field uint64, val []byte) bool {
		if field != 19 { // Step.user_input
			return true
		}
		protoFields(val, func(f uint64, v []byte) bool {
			if f == 19 { // UserInput.client_message_id (Antigravity 2.30+)
				if id := strings.TrimSpace(string(v)); clientMessageIDRe.MatchString(id) {
					found = id
					return false
				}
			}
			if f == 16 { // UserInput.tags
				if s := string(v); strings.HasPrefix(s, clientTagPrefix) {
					if id := strings.TrimPrefix(s, clientTagPrefix); clientMessageIDRe.MatchString(id) {
						found = id
						return false
					}
				}
			}
			return true
		})
		return found == ""
	})
	return found
}
