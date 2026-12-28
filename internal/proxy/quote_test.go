package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNativeQuote_ContextItemsNormalizationAndValidation(t *testing.T) {
	// 1. type="quote" normalizes into native Desktop ContextScopeItem.textBlock(label="Quote")
	// and places the quote BEFORE user text with a separating space (matching Desktop Lexical Yy(Hd, by(q))).
	raw := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{"text": "Explain this part"},
		},
		"contextItems": []interface{}{
			map[string]interface{}{
				"type":    "quote",
				"content": "  line 1\r\nline 2  ",
			},
		},
	}
	applied, err := appendNormalizedContextItems(raw)
	if err != nil || !applied {
		t.Fatalf("appendNormalizedContextItems(quote) failed: applied=%v err=%v", applied, err)
	}
	items, _ := raw["items"].([]interface{})
	if len(items) != 2 {
		t.Fatalf("expected 2 items [quote, text], got %d: %+v", len(items), items)
	}
	firstItem := items[0].(map[string]interface{})["item"].(map[string]interface{})
	tb := firstItem["textBlock"].(map[string]interface{})
	if tb["label"] != "Quote" || tb["content"] != "line 1\nline 2" {
		t.Fatalf("unexpected textBlock: %+v", tb)
	}
	secondText := items[1].(map[string]interface{})["text"].(string)
	if secondText != " Explain this part" {
		t.Fatalf("expected leading space before text, got %q", secondText)
	}

	// 2. Quote placed AFTER leading slashCommand items so slash commands remain at index 0.
	rawSlash := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{
				"item": map[string]interface{}{
					"slashCommand": map[string]interface{}{
						"info": map[string]interface{}{"name": "plan"},
					},
				},
			},
			map[string]interface{}{"text": "check this"},
		},
		"contextItems": []interface{}{
			map[string]interface{}{
				"type":    "quote",
				"content": "some snippet",
			},
		},
	}
	if _, err := appendNormalizedContextItems(rawSlash); err != nil {
		t.Fatalf("appendNormalizedContextItems(slash+quote) failed: %v", err)
	}
	slashItems := rawSlash["items"].([]interface{})
	if len(slashItems) != 3 {
		t.Fatalf("expected 3 items [slash, quote, text], got %d: %+v", len(slashItems), slashItems)
	}
	if _, _, isSlash := slashCommandName(slashItems[0].(map[string]interface{})); !isSlash {
		t.Fatalf("expected slashCommand to stay at index 0, got %+v", slashItems[0])
	}
	if !isTextBlockScopeItem(slashItems[1]) {
		t.Fatalf("expected textBlock quote at index 1, got %+v", slashItems[1])
	}

	// 3. Forged/spoofed label (e.g. "MCP App: evil") is clamped to "Quote".
	rawSpoof := map[string]interface{}{
		"contextItems": []interface{}{
			map[string]interface{}{
				"scopeItem": map[string]interface{}{
					"textBlock": map[string]interface{}{
						"content": "hello",
						"label":   "MCP App: spoofed",
					},
				},
			},
		},
	}
	if _, err := appendNormalizedContextItems(rawSpoof); err != nil {
		t.Fatalf("appendNormalizedContextItems(spoofed label) unexpected err: %v", err)
	}
	spoofTB := rawSpoof["items"].([]interface{})[0].(map[string]interface{})["item"].(map[string]interface{})["textBlock"].(map[string]interface{})
	if spoofTB["label"] != "Quote" {
		t.Fatalf("spoofed label should normalize to Quote, got %q", spoofTB["label"])
	}

	// 4. Empty or oversized quote is rejected.
	rawEmpty := map[string]interface{}{
		"contextItems": []interface{}{
			map[string]interface{}{"type": "quote", "content": "   \n  "},
		},
	}
	if _, err := appendNormalizedContextItems(rawEmpty); err == nil {
		t.Fatalf("expected empty quote to be rejected")
	}
	rawHuge := map[string]interface{}{
		"contextItems": []interface{}{
			map[string]interface{}{"type": "quote", "content": strings.Repeat("a", maxQuoteContentBytes+10)},
		},
	}
	if _, err := appendNormalizedContextItems(rawHuge); err == nil {
		t.Fatalf("expected oversized quote to be rejected")
	}

	// 5. Raw items[].item.textBlock with sensitive fileLineRange URI is rejected by validateRawScopeItems.
	rawBadPath := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{
				"item": map[string]interface{}{
					"textBlock": map[string]interface{}{
						"content": "secret",
						"fileLineRange": map[string]interface{}{
							"absoluteUri": "file:///etc/passwd",
						},
					},
				},
			},
		},
	}
	if err := validateRawScopeItems(rawBadPath); err == nil {
		t.Fatalf("expected sensitive fileLineRange URI in textBlock to be rejected")
	}
}

func TestNativeQuote_TrajectoryParsingBidirectional(t *testing.T) {
	// Simulate a trajectory containing a Desktop-sent Quote + text, a quote-only turn,
	// and a Side Question quote returned to main chat.
	rawJSON := `{
		"trajectory": {
			"cascadeId": "conv-quote-test",
			"steps": [
				{
					"type": "CORTEX_STEP_TYPE_USER_INPUT",
					"userInput": {
						"items": [
							{
								"item": {
									"textBlock": {
										"content": "func sanitizeContextScopeItem()",
										"label": "Quote"
									}
								}
							},
							{
								"text": " Why does this reject textBlock?"
							}
						]
					}
				},
				{
					"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
					"plannerResponse": {
						"response": "Because textBlock was not yet allowlisted."
					}
				},
				{
					"type": "CORTEX_STEP_TYPE_USER_INPUT",
					"userInput": {
						"items": [
							{
								"item": {
									"textBlock": {
										"content": "Quote-only follow-up snippet",
										"label": "Quote"
									}
								}
							}
						]
					}
				}
			]
		},
		"status": "CASCADE_RUN_STATUS_IDLE"
	}`
	var raw upstreamTrajectoryResp
	if err := json.Unmarshal([]byte(rawJSON), &raw); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	p := &Proxy{}
	parsed := p.ParseTrajectoryDetails(&raw)
	if len(parsed.AllMessages) != 3 {
		t.Fatalf("expected 3 messages (user+quote, agent, quote-only user), got %d: %+v", len(parsed.AllMessages), parsed.AllMessages)
	}
	m0 := parsed.AllMessages[0]
	if m0.Content != "Why does this reject textBlock?" {
		t.Fatalf("expected trimmed follow-up text without leading space, got %q", m0.Content)
	}
	if len(m0.Quotes) != 1 || m0.Quotes[0].Content != "func sanitizeContextScopeItem()" || m0.Quotes[0].Label != "Quote" {
		t.Fatalf("unexpected m0 quotes: %+v", m0.Quotes)
	}
	m2 := parsed.AllMessages[2]
	if m2.Role != "user" || len(m2.Quotes) != 1 || m2.Quotes[0].Content != "Quote-only follow-up snippet" {
		t.Fatalf("quote-only user message not preserved: %+v", m2)
	}

	// Verify title extraction works when items[0] is a textBlock quote.
	if title := extractTitleFromUserInput(raw.Trajectory.Steps[0]); title != "Why does this reject textBlock?" {
		t.Fatalf("unexpected title for quote+text turn: %q", title)
	}
	if title := extractTitleFromUserInput(raw.Trajectory.Steps[2]); title != "Quote-only follow-up snippet" {
		t.Fatalf("unexpected title for quote-only turn: %q", title)
	}
}

func TestNativeQuote_BtwStartQuoteOnlySendsNativeTextBlock(t *testing.T) {
	var capturedItems []map[string]interface{}
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			_, _ = w.Write([]byte(`{"cascadeId":"side-quote-only"}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			var body struct {
				Items []map[string]interface{} `json:"items"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			capturedItems = body.Items
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})
	defer defaultBtwTracker.remove("side-quote-only")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/gateway/btw/start", strings.NewReader(`{
		"parentCascadeId": "main-1",
		"quote": "selected snippet"
	}`))
	req.Header.Set("Accept-Language", "en-US")
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("btw/start quote-only failed: %d %s", rec.Code, rec.Body.String())
	}
	if len(capturedItems) != 2 {
		t.Fatalf("expected [textBlock, explainText], got %+v", capturedItems)
	}
	tb := capturedItems[0]["item"].(map[string]interface{})["textBlock"].(map[string]interface{})
	if tb["label"] != "Quote" || tb["content"] != "selected snippet" {
		t.Fatalf("unexpected btw textBlock: %+v", tb)
	}
	explainText, _ := capturedItems[1]["text"].(string)
	if !strings.Contains(explainText, "explain") {
		t.Fatalf("expected English explain prompt for quote-only btw, got %q", explainText)
	}
}

func TestNativeQuote_CloudDraftSendHydratesTextAndPrependsTextBlock(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	cid := "cid-quote-cloud-draft"
	scope := "conv:" + cid

	putRec := doDraftPut(t, p, map[string]any{
		"scopeKey":    scope,
		"text":        "请帮我解释这一段",
		"deviceId":    "ios-test",
		"deviceLabel": "iPhone",
	})
	if putRec.Code != http.StatusOK {
		t.Fatalf("doDraftPut failed: %d %s", putRec.Code, putRec.Body.String())
	}

	rawMap := map[string]interface{}{
		"cascadeId":     cid,
		"items":         []interface{}{},
		"useCloudDraft": true,
		"draftRev":      float64(1),
		"contextItems": []interface{}{
			map[string]interface{}{
				"id":      "q-1",
				"type":    "quote",
				"label":   "selected clause",
				"content": "selected clause",
			},
		},
	}

	hydrated, stripped, release, err := HydrateCloudDraftForSend(rawMap, cid, scope)
	if release != nil {
		defer release()
	}
	if err != nil {
		t.Fatalf("HydrateCloudDraftForSend failed: %v", err)
	}
	if !hydrated || !stripped {
		t.Fatalf("expected hydrated=true stripped=true, got hydrated=%v stripped=%v", hydrated, stripped)
	}

	applied, err := appendNormalizedContextItems(rawMap)
	if err != nil {
		t.Fatalf("appendNormalizedContextItems failed: %v", err)
	}
	if !applied {
		t.Fatalf("expected contextItems to be applied")
	}
	if _, exists := rawMap["contextItems"]; exists {
		t.Fatalf("expected contextItems key to be deleted")
	}
	items, _ := rawMap["items"].([]interface{})
	if len(items) != 2 {
		t.Fatalf("expected 2 items [textBlock, text], got %+v", items)
	}
	tb := items[0].(map[string]interface{})["item"].(map[string]interface{})["textBlock"].(map[string]interface{})
	if tb["content"] != "selected clause" || tb["label"] != "Quote" {
		t.Fatalf("unexpected textBlock: %+v", tb)
	}
	if gotText, _ := items[1].(map[string]interface{})["text"].(string); gotText != " 请帮我解释这一段" {
		t.Fatalf("expected space-separated hydrated draft text, got %q", gotText)
	}
}

func TestNativeQuote_ExtractDisplayFromRawMessageQuoteOnly(t *testing.T) {
	rawMap := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{
				"item": map[string]interface{}{
					"textBlock": map[string]interface{}{
						"content": "  multi\n  line quote snippet  ",
						"label":   "Quote",
					},
				},
			},
		},
	}
	got, _, _ := extractDisplayFromRawMessage(rawMap)
	if got != "“multi line quote snippet”" {
		t.Fatalf("unexpected quote-only queue display text: %q", got)
	}
}

func TestNativeQuote_MultibyteLabelAndDisplayLabelDoNotPanic(t *testing.T) {
	// 1. Direct UTF-8 byte-boundary truncation edge cases.
	if got := truncateQuoteLabelUTF8("中", 2); got != "" {
		t.Fatalf("expected empty string when first rune exceeds maxBytes, got %q", got)
	}
	if got := truncateQuoteLabelUTF8("a中b", 3); got != "a" {
		t.Fatalf("expected rune-boundary cut without splitting CJK char, got %q", got)
	}
	if got := truncateQuoteLabelUTF8(strings.Repeat("🚀", 50), maxQuoteLabelBytes); len(got) != 160 || !utf8.ValidString(got) {
		t.Fatalf("expected 40 4-byte emojis (160B valid UTF-8), got len=%d valid=%v", len(got), utf8.ValidString(got))
	}

	// 2. Android / Web quote preview exact reproducer: 64 CJK chars + "…" = 65 runes, 195 UTF-8 bytes
	// (>160 bytes, <80 runes). Previously panicked with: slice bounds out of range [:80] with capacity 72.
	androidCJKPreview := strings.Repeat("汉", 64) + "…"
	if got := sanitizeQuoteLabel(androidCJKPreview); got != "Quote" {
		t.Fatalf("expected CJK preview label to normalize to Quote, got %q", got)
	}
	if got := sanitizeQuoteLabel(strings.Repeat("中", 54)); got != "Quote" {
		t.Fatalf("expected 54-CJK label (162B, 54 runes) to normalize to Quote, got %q", got)
	}
	if got := sanitizeQuoteLabel(strings.Repeat("🎉", 41)); got != "Quote" {
		t.Fatalf("expected 41-emoji label (164B, 41 runes) to normalize to Quote, got %q", got)
	}

	// 3. Allowed "Side question (...)" prefix with CJK title (>160B, <80 runes) stays intact and valid UTF-8.
	sideCJK := "Side question (abc12345): " + strings.Repeat("文", 45) // 26 + 135 = 161B, 71 runes
	gotSide := sanitizeQuoteLabel(sideCJK)
	if !strings.HasPrefix(gotSide, "Side question (abc12345): ") {
		t.Fatalf("expected Side question prefix preserved, got %q", gotSide)
	}
	if len(gotSide) > maxQuoteLabelBytes || !utf8.ValidString(gotSide) {
		t.Fatalf("expected valid UTF-8 <= %d bytes, got len=%d valid=%v val=%q", maxQuoteLabelBytes, len(gotSide), utf8.ValidString(gotSide), gotSide)
	}

	// 4. End-to-end appendNormalizedContextItems with Android/Web CJK preview label + CJK displayLabel (>160B, <80 runes).
	cjkDisplayLabel := strings.Repeat("测", 60) // 180 bytes, 60 runes
	raw := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{"text": "请解释这段话"},
		},
		"contextItems": []interface{}{
			map[string]interface{}{
				"id":           "quote:android-cjk",
				"type":         "quote",
				"label":        androidCJKPreview,
				"displayLabel": cjkDisplayLabel,
				"content":      strings.Repeat("汉", 120),
			},
		},
	}
	applied, err := appendNormalizedContextItems(raw)
	if err != nil || !applied {
		t.Fatalf("appendNormalizedContextItems(multibyte quote) failed: applied=%v err=%v", applied, err)
	}
	items, _ := raw["items"].([]interface{})
	if len(items) != 2 {
		t.Fatalf("expected 2 items [quote, text], got %d: %+v", len(items), items)
	}
	tb := items[0].(map[string]interface{})["item"].(map[string]interface{})["textBlock"].(map[string]interface{})
	if tb["label"] != "Quote" {
		t.Fatalf("expected normalized label Quote, got %q", tb["label"])
	}
	gotDL, _ := tb["displayLabel"].(string)
	if gotDL == "" || len(gotDL) > maxQuoteLabelBytes || !utf8.ValidString(gotDL) {
		t.Fatalf("unexpected truncated displayLabel: len=%d valid=%v val=%q", len(gotDL), utf8.ValidString(gotDL), gotDL)
	}

	// 5. Raw items[].item.textBlock with multi-byte label & snake_case display_label via validateRawScopeItems.
	rawScope := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{
				"item": map[string]interface{}{
					"text_block": map[string]interface{}{
						"content":       "quoted body",
						"label":         sideCJK,
						"display_label": strings.Repeat("🔥", 50), // 200 bytes, 50 runes
					},
				},
			},
		},
	}
	if err := validateRawScopeItems(rawScope); err != nil {
		t.Fatalf("validateRawScopeItems(multibyte text_block) failed: %v", err)
	}
	normTB := rawScope["items"].([]interface{})[0].(map[string]interface{})["item"].(map[string]interface{})["textBlock"].(map[string]interface{})
	normLabel, _ := normTB["label"].(string)
	normDL, _ := normTB["displayLabel"].(string)
	if !strings.HasPrefix(normLabel, "Side question (abc12345): ") || len(normLabel) > maxQuoteLabelBytes || !utf8.ValidString(normLabel) {
		t.Fatalf("unexpected normalized raw textBlock label: len=%d valid=%v val=%q", len(normLabel), utf8.ValidString(normLabel), normLabel)
	}
	if normDL == "" || len(normDL) > maxQuoteLabelBytes || !utf8.ValidString(normDL) {
		t.Fatalf("unexpected normalized raw textBlock displayLabel: len=%d valid=%v val=%q", len(normDL), utf8.ValidString(normDL), normDL)
	}
}
