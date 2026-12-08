package proxy

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// HandleGeminiApiKey bridges Antigravity 2.38.0+ BYOK Gemini API key status and management
// (`GetGeminiApiKeyStatus` / `SetGeminiApiKey`) for gateway API consumers.
//
// Security invariant: raw API keys are forwarded straight to the local language server
// and are NEVER logged, cached, or echoed back in HTTP responses.
func (p *Proxy) HandleGeminiApiKey(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	switch r.Method {
	case http.MethodGet:
		if known, present := p.hasUpstreamLSRPC("GetGeminiApiKeyStatus"); known && !present {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"supported":   false,
				"unsupported": true,
			})
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "GetGeminiApiKeyStatus", map[string]interface{}{})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status == http.StatusNotFound || status == http.StatusNotImplemented {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"supported":   false,
				"unsupported": true,
			})
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, strings.TrimSpace(string(body))))
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)

	case http.MethodPost:
		if known, present := p.hasUpstreamLSRPC("SetGeminiApiKey"); known && !present {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":          false,
				"unsupported": true,
			})
			return
		}
		var req struct {
			APIKey      *string `json:"apiKey"`
			APIKeySnake *string `json:"api_key"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, "无效的请求体")
			return
		}
		var apiKey string
		switch {
		case req.APIKey != nil:
			apiKey = strings.TrimSpace(*req.APIKey)
		case req.APIKeySnake != nil:
			apiKey = strings.TrimSpace(*req.APIKeySnake)
		default:
			writeRPCError(w, http.StatusBadRequest, "缺少 apiKey 字段（传空字符串可清除已保存密钥）")
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "SetGeminiApiKey", map[string]interface{}{
			"apiKey": apiKey,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status == http.StatusNotFound || status == http.StatusNotImplemented {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":          false,
				"unsupported": true,
			})
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, strings.TrimSpace(string(body))))
			return
		}

		resp := map[string]interface{}{
			"ok":              true,
			"restartRequired": true,
		}
		if stBody, stCode, stErr := p.callUpstreamRPC(ctx, "GetGeminiApiKeyStatus", map[string]interface{}{}); stErr == nil && stCode == http.StatusOK {
			var parsed map[string]interface{}
			if json.Unmarshal(stBody, &parsed) == nil && parsed != nil {
				resp["status"] = parsed
			}
		}
		writeJSONStatus(w, http.StatusOK, resp)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}
