package proxy

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/i18n"
)

type machineOrigin struct {
	mu                sync.Mutex
	cooldown, refill  time.Time
	tokens            float64
	sem               chan struct{}
	singleUntil       atomic.Int64
	languagesMu       sync.Mutex
	languages         map[string]bool
	expires           time.Time
	languagesGen      uint64
	languagesInFlight chan struct{}
}

type machineRequest struct {
	translationSnapshot
	proxy  *Proxy
	origin *machineOrigin
	target string
}

func (req machineRequest) wait(ctx context.Context) error {
	state := req.origin
	bypass := isAIAssistBypassRateLimit(ctx)
	for {
		if ctx.Err() != nil || !req.current(req.proxy) {
			return context.Canceled
		}
		state.mu.Lock()
		now := time.Now()
		if !bypass && now.Before(state.cooldown) {
			state.mu.Unlock()
			return errors.New("translation provider cooling down")
		}
		if bypass || !isFreeMachine(req.mode) {
			state.mu.Unlock()
			return nil
		}
		state.tokens = min(3, state.tokens+now.Sub(state.refill).Seconds()*2)
		state.refill = now
		if state.tokens >= 1 {
			state.tokens--
			state.mu.Unlock()
			return nil
		}
		delay := time.Duration((1 - state.tokens) * float64(time.Second) / 2)
		state.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
}

type machineStatus int

func (status machineStatus) Error() string {
	return fmt.Sprintf("translation provider HTTP %d", status)
}

type openAIHTTPError struct {
	statusCode          int
	snippet             string
	temperatureRejected bool
}

func (e *openAIHTTPError) Error() string {
	return fmt.Sprintf("OpenAI API HTTP %d: %s", e.statusCode, e.snippet)
}

func (state *machineOrigin) coolDown(until time.Time) {
	state.mu.Lock()
	defer state.mu.Unlock()
	if until.After(state.cooldown) {
		state.cooldown = until
	}
}

func (state *machineOrigin) clearCooldown() {
	state.mu.Lock()
	state.cooldown = time.Time{}
	state.mu.Unlock()
}

func (state *machineOrigin) reset() {
	state.clearCooldown()
	state.singleUntil.Store(0)
	state.languagesMu.Lock()
	state.languages = nil
	state.expires = time.Time{}
	state.languagesGen++
	state.languagesMu.Unlock()
}

func (p *Proxy) resetMachineOrigin(mode, baseURL, key string) {
	if p == nil {
		return
	}
	trMode := normalizeTranslateEngineMode(mode)
	if !isMachineMode(trMode) || isFreeMachine(trMode) {
		return
	}
	resolved := machineBaseURL(trMode, baseURL, key)
	if resolved == "" {
		return
	}
	originKey := normalizeAIAssistOriginKey(trMode, resolved)
	if originKey == "" {
		return
	}
	if raw, ok := p.machineOrigins.Load(originKey); ok {
		raw.(*machineOrigin).reset()
	}
}

func machineRetryDelay(value string, now time.Time) time.Duration {
	const limit = time.Hour
	value = strings.TrimSpace(value)
	if seconds, err := strconv.ParseUint(value, 10, 64); err == nil {
		if seconds == 0 {
			return time.Minute
		}
		return time.Duration(min(seconds, uint64(limit/time.Second))) * time.Second
	}
	if date, err := http.ParseTime(value); err == nil && date.After(now) {
		return min(date.Sub(now), limit)
	}
	return time.Minute
}

func (req machineRequest) send(ctx context.Context, endpoint string, payload any, result any) error {
	method, contentType := http.MethodPost, "application/json"
	var body []byte
	switch data := payload.(type) {
	case nil:
		method = http.MethodGet
	case url.Values:
		body = []byte(data.Encode())
		contentType = "application/x-www-form-urlencoded"
	default:
		var err error
		body, err = json.Marshal(data)
		if err != nil {
			return err
		}
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid translation endpoint")
	}
	if method != http.MethodGet {
		request.Header.Set("Content-Type", contentType)
	}
	switch req.mode {
	case engineDeepL:
		request.Header.Set("Authorization", "DeepL-Auth-Key "+req.key)
	case engineDeepLX, engineOpenAIMT:
		if req.key != "" {
			request.Header.Set("Authorization", "Bearer "+req.key)
		}
	}
	state := req.origin
	select {
	case state.sem <- struct{}{}:
		defer func() { <-state.sem }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := req.wait(ctx); err != nil {
		return err
	}
	resp, err := req.proxy.aiAssistHTTPClient().Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if detail := redactCustomAIAssistError(err, req.key); detail != "" {
			return fmt.Errorf("%s", detail)
		}
		return errors.New("translation request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 429 || (resp.StatusCode == 403 && isFreeMachine(req.mode)) || (resp.StatusCode == 456 && req.mode == engineDeepL) {
		now := time.Now()
		state.coolDown(now.Add(machineRetryDelay(resp.Header.Get("Retry-After"), now)))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if req.mode == engineOpenAIMT {
			errRaw, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
			snippet := truncateHTTPErrorSnippet(errRaw, req.key)
			return &openAIHTTPError{
				statusCode:          resp.StatusCode,
				snippet:             snippet,
				temperatureRejected: isOpenAITemperatureRejectionResponse(errRaw) || isOpenAITemperatureUnsupportedError(snippet),
			}
		}
		_, _ = io.CopyN(io.Discard, resp.Body, 4096)
		return machineStatus(resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil || json.Unmarshal(raw, result) != nil {
		return errors.New("invalid translation response")
	}
	if isAIAssistBypassRateLimit(ctx) {
		state.clearCooldown()
	}
	return nil
}

func (req machineRequest) checkLibre(ctx context.Context) error {
	state := req.origin
	bypass := isAIAssistBypassRateLimit(ctx)
	for {
		state.languagesMu.Lock()
		if !bypass && state.languages != nil && !time.Now().After(state.expires) {
			supported := state.languages[req.target]
			state.languagesMu.Unlock()
			if !supported {
				return mtUnsupportedLangError{provider: "LibreTranslate", lang: req.target}
			}
			return nil
		}
		if waitCh := state.languagesInFlight; waitCh != nil {
			state.languagesMu.Unlock()
			select {
			case <-waitCh:
				bypass = false
				continue
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		gen := state.languagesGen
		inFlight := make(chan struct{})
		state.languagesInFlight = inFlight
		state.languagesMu.Unlock()

		var languages []struct {
			Code    string
			Targets []string
		}
		var sendErr error
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					state.languagesMu.Lock()
					if state.languagesInFlight == inFlight {
						state.languagesInFlight = nil
					}
					close(inFlight)
					state.languagesMu.Unlock()
					panic(rec)
				}
			}()
			sendErr = req.send(ctx, req.base+"/languages", nil, &languages)
		}()

		var parsed map[string]bool
		if sendErr == nil {
			parsed = make(map[string]bool, len(languages))
			for _, language := range languages {
				if language.Targets == nil {
					parsed[language.Code] = true
				}
				for _, target := range language.Targets {
					parsed[target] = true
				}
			}
		}

		state.languagesMu.Lock()
		if state.languagesInFlight == inFlight {
			state.languagesInFlight = nil
		}
		close(inFlight)
		if sendErr != nil {
			state.languagesMu.Unlock()
			return sendErr
		}
		if state.languagesGen == gen {
			state.languages = parsed
			state.expires = time.Now().Add(15 * time.Minute)
		}
		supported := parsed[req.target]
		state.languagesMu.Unlock()
		if !supported {
			return mtUnsupportedLangError{provider: "LibreTranslate", lang: req.target}
		}
		return nil
	}
}

type translatedText struct{ Text string }

func (req machineRequest) batch(ctx context.Context, texts []string) ([]string, error) {
	out := make([]string, len(texts))
	switch req.mode {
	case engineBing:
		var rows []struct{ Translations []translatedText }
		err := req.send(ctx, "https://edge.microsoft.com/translate/translatetext?to="+req.target+"&isEnterpriseClient=false", texts, &rows)
		if err != nil {
			return nil, err
		}
		if len(rows) != len(texts) {
			return nil, errMachineCount
		}
		for idx, row := range rows {
			if len(row.Translations) > 0 {
				out[idx] = row.Translations[0].Text
			}
		}
	case engineGoogle:
		var rows []json.RawMessage
		err := req.send(ctx, "https://translate.googleapis.com/translate_a/t?client=gtx&sl=auto&tl="+req.target, url.Values{"q": texts}, &rows)
		if err != nil {
			return nil, err
		}
		if len(rows) != len(texts) {
			return nil, errMachineCount
		}
		for idx, row := range rows {
			row = bytes.TrimSpace(row)
			if len(row) == 0 {
				return nil, errInvalidTranslationResp
			}
			if row[0] == '[' {
				var pair []json.RawMessage
				if json.Unmarshal(row, &pair) != nil || len(pair) == 0 {
					return nil, errInvalidTranslationResp
				}
				row = bytes.TrimSpace(pair[0])
			}
			if len(row) == 0 || row[0] != '"' || json.Unmarshal(row, &out[idx]) != nil {
				return nil, errInvalidTranslationResp
			}
		}
	case engineDeepL:
		var response struct{ Translations []translatedText }
		payload := map[string]any{"text": texts, "target_lang": req.target, "tag_handling": "xml", "tag_handling_version": "v2", "ignore_tags": []string{"mgy"}}
		if err := req.send(ctx, req.base+"/v2/translate", payload, &response); err != nil {
			return nil, err
		}
		if len(response.Translations) != len(texts) {
			return nil, errMachineCount
		}
		for idx, row := range response.Translations {
			out[idx] = row.Text
		}
	case engineLibre:
		if err := req.checkLibre(ctx); err != nil {
			return nil, err
		}
		payload := map[string]any{"q": texts, "source": "auto", "target": req.target, "format": "text"}
		if req.key != "" {
			payload["api_key"] = req.key
		}
		var response struct{ TranslatedText []string }
		if err := req.send(ctx, req.base+"/translate", payload, &response); err != nil {
			return nil, err
		}
		if len(response.TranslatedText) != len(texts) {
			return nil, errMachineCount
		}
		return response.TranslatedText, nil
	case engineDeepLX:
		return req.deepLX(ctx, texts)
	case engineYoudao:
		return req.youdao(ctx, texts)
	case engineOpenAIMT:
		return req.openAIMTBatch(ctx, texts)
	}
	return out, nil
}

var (
	errMachineCount           = errors.New("translation response count mismatch")
	errInvalidTranslationResp = errors.New("invalid translation response")
	errYoudaoCredsRequired    = errors.New("Youdao Translate requires AppKey and AppSecret")
)

type mtUnsupportedLangError struct {
	provider string
	lang     string
}

func (e mtUnsupportedLangError) Error() string {
	return fmt.Sprintf("%s does not support %s", e.provider, e.lang)
}

type youdaoCodeError struct {
	code string
}

func (e youdaoCodeError) Error() string {
	switch e.code {
	case "101":
		return "Youdao API error 101: missing required parameters"
	case "102":
		return "Youdao API error 102: unsupported language"
	case "103":
		return "Youdao API error 103: input text too long"
	case "108":
		return "Youdao API HTTP 401: invalid AppKey (error 108)"
	case "110":
		return "Youdao API HTTP 403: text translation service not bound to this application (error 110)"
	case "202":
		return "Youdao API HTTP 401: signature verification failed — check AppKey and AppSecret (error 202)"
	case "206":
		return "Youdao API error 206: invalid timestamp — check system clock"
	case "207":
		return "Youdao API error 207: replay request rejected"
	case "401":
		return "Youdao API HTTP 403: insufficient account balance (error 401)"
	case "411", "412":
		return fmt.Sprintf("Youdao API HTTP 429: rate limit exceeded (error %s)", e.code)
	default:
		return fmt.Sprintf("Youdao API error %s", e.code)
	}
}

func (e youdaoCodeError) Localize(uiLang string) string {
	switch e.code {
	case "101":
		return i18n.CatFor(uiLang, "api.mt.youdao_101")
	case "102":
		return i18n.CatFor(uiLang, "api.mt.youdao_102")
	case "103":
		return i18n.CatFor(uiLang, "api.mt.youdao_103")
	case "108":
		return i18n.CatFor(uiLang, "api.mt.youdao_108")
	case "110":
		return i18n.CatFor(uiLang, "api.mt.youdao_110")
	case "202":
		return i18n.CatFor(uiLang, "api.mt.youdao_202")
	case "206":
		return i18n.CatFor(uiLang, "api.mt.youdao_206")
	case "207":
		return i18n.CatFor(uiLang, "api.mt.youdao_207")
	case "401":
		return i18n.CatFor(uiLang, "api.mt.youdao_401")
	case "411", "412":
		return i18n.CatKVFor(uiLang, "api.mt.youdao_411", "code", e.code)
	default:
		return i18n.CatKVFor(uiLang, "api.mt.youdao_generic", "code", e.code)
	}
}

func (req machineRequest) deepLX(ctx context.Context, texts []string) ([]string, error) {
	rows, err := req.deepLXBatch(ctx, texts)
	if err == machineStatus(503) && rows == nil && len(texts) > 1 {
		rows, err = req.splitDeepLX(ctx, texts)
	}
	if err == machineStatus(503) {
		req.origin.coolDown(time.Now().Add(30 * time.Second))
	}
	return rows, err
}

// 先探测两半，只有一半成功时才继续拆另一半，避免服务整体故障时逐条重试。
func (req machineRequest) splitDeepLX(ctx context.Context, texts []string) ([]string, error) {
	mid := len(texts) / 2
	left, leftErr := req.deepLXBatch(ctx, texts[:mid])
	if leftErr != nil && leftErr != machineStatus(503) {
		return nil, leftErr
	}
	right, rightErr := req.deepLXBatch(ctx, texts[mid:])
	if leftErr == machineStatus(503) && left == nil && rightErr == nil && mid > 1 {
		left, leftErr = req.splitDeepLX(ctx, texts[:mid])
	} else if rightErr == machineStatus(503) && right == nil && leftErr == nil && len(texts)-mid > 1 {
		right, rightErr = req.splitDeepLX(ctx, texts[mid:])
	}
	out := make([]string, len(texts))
	copy(out, left)
	copy(out[mid:], right)
	if rightErr != nil {
		return out, rightErr
	}
	return out, leftErr
}

func (req machineRequest) deepLXBatch(ctx context.Context, texts []string) ([]string, error) {
	endpoint := strings.TrimSuffix(req.base, "/translate") + "/translate"
	payload := func(text any) map[string]any {
		return map[string]any{"text": text, "source_lang": "auto", "target_lang": req.target}
	}
	if time.Now().UnixNano() >= req.origin.singleUntil.Load() {
		var response struct{ Data json.RawMessage }
		err := req.send(ctx, endpoint, payload(texts), &response)
		data := bytes.TrimSpace(response.Data)
		switch {
		case err != nil && err != machineStatus(400):
			return nil, err
		case len(data) > 0 && data[0] == '[':
			var rows []string
			if json.Unmarshal(data, &rows) != nil || len(rows) != len(texts) {
				return nil, errMachineCount
			}
			return rows, nil
		}
		req.origin.singleUntil.Store(time.Now().Add(30 * time.Minute).UnixNano())
	}
	out := make([]string, len(texts))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var group sync.WaitGroup
	var next atomic.Int32
	var firstErr error
	var once sync.Once
	for range min(3, len(texts)) {
		group.Go(func() {
			for ctx.Err() == nil {
				idx := int(next.Add(1)) - 1
				if idx >= len(texts) {
					return
				}
				var response struct{ Data string }
				err := req.send(ctx, endpoint, payload(texts[idx]), &response)
				if err != nil {
					once.Do(func() { firstErr = err; cancel() })
					return
				}
				out[idx] = response.Data
			}
		})
	}
	group.Wait()
	return out, firstErr
}

func youdaoTruncate(q string) string {
	runes := []rune(q)
	if len(runes) <= 20 {
		return q
	}
	return string(runes[:10]) + strconv.Itoa(len(runes)) + string(runes[len(runes)-10:])
}

func youdaoSignV3(appKey, input, salt, curtime, appSecret string) string {
	sum := sha256.Sum256([]byte(appKey + input + salt + curtime + appSecret))
	return hex.EncodeToString(sum[:])
}

func youdaoRandomSalt() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err == nil {
		return hex.EncodeToString(buf[:])
	}
	return strconv.FormatInt(time.Now().UnixNano(), 16)
}

func youdaoAPIError(code string) error {
	return youdaoCodeError{code: strings.TrimSpace(code)}
}

func (req machineRequest) youdao(ctx context.Context, texts []string) ([]string, error) {
	appKey, appSecret, ok := parseYoudaoCredentials(req.key)
	if !ok {
		return nil, errYoudaoCredsRequired
	}
	base := strings.TrimRight(strings.TrimSpace(req.base), "/")
	if strings.HasSuffix(strings.ToLower(base), "/v2/api") {
		return req.youdaoBatchV2(ctx, base, appKey, appSecret, texts)
	}
	endpoint := strings.TrimSuffix(base, "/api") + "/api"
	out := make([]string, len(texts))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var group sync.WaitGroup
	var next atomic.Int32
	var firstErr error
	var once sync.Once
	for range min(2, len(texts)) {
		group.Go(func() {
			for ctx.Err() == nil {
				idx := int(next.Add(1)) - 1
				if idx >= len(texts) {
					return
				}
				q := texts[idx]
				salt := youdaoRandomSalt()
				curtime := strconv.FormatInt(time.Now().Unix(), 10)
				form := url.Values{}
				form.Set("q", q)
				form.Set("from", "auto")
				form.Set("to", req.target)
				form.Set("appKey", appKey)
				form.Set("salt", salt)
				form.Set("signType", "v3")
				form.Set("curtime", curtime)
				form.Set("sign", youdaoSignV3(appKey, youdaoTruncate(q), salt, curtime, appSecret))

				var resp struct {
					ErrorCode   string   `json:"errorCode"`
					Translation []string `json:"translation"`
				}
				err := req.send(ctx, endpoint, form, &resp)
				if err != nil {
					once.Do(func() { firstErr = err; cancel() })
					return
				}
				if resp.ErrorCode != "0" {
					if resp.ErrorCode == "411" || resp.ErrorCode == "412" {
						req.origin.coolDown(time.Now().Add(30 * time.Second))
					}
					apiErr := youdaoAPIError(resp.ErrorCode)
					once.Do(func() { firstErr = apiErr; cancel() })
					return
				}
				if len(resp.Translation) == 0 {
					continue
				}
				out[idx] = strings.TrimSpace(strings.Join(resp.Translation, " "))
			}
		})
	}
	group.Wait()
	return out, firstErr
}

func (req machineRequest) youdaoBatchV2(ctx context.Context, endpoint, appKey, appSecret string, texts []string) ([]string, error) {
	salt := youdaoRandomSalt()
	curtime := strconv.FormatInt(time.Now().Unix(), 10)
	joined := strings.Join(texts, "")
	form := url.Values{}
	for _, q := range texts {
		form.Add("q", q)
	}
	form.Set("from", "auto")
	form.Set("to", req.target)
	form.Set("appKey", appKey)
	form.Set("salt", salt)
	form.Set("signType", "v3")
	form.Set("curtime", curtime)
	form.Set("sign", youdaoSignV3(appKey, youdaoTruncate(joined), salt, curtime, appSecret))

	var resp struct {
		ErrorCode        string `json:"errorCode"`
		TranslateResults []struct {
			Translation string `json:"translation"`
		} `json:"translateResults"`
	}
	if err := req.send(ctx, endpoint, form, &resp); err != nil {
		return nil, err
	}
	if resp.ErrorCode != "0" {
		if resp.ErrorCode == "411" || resp.ErrorCode == "412" {
			req.origin.coolDown(time.Now().Add(30 * time.Second))
		}
		return nil, youdaoAPIError(resp.ErrorCode)
	}
	if len(resp.TranslateResults) != len(texts) {
		return nil, errMachineCount
	}
	out := make([]string, len(texts))
	for i, row := range resp.TranslateResults {
		out[i] = strings.TrimSpace(row.Translation)
	}
	return out, nil
}

func buildOpenAIMTUserContent(text, targetLang, targetLangName, protocol string) string {
	if protocol == translationProtocolDirectMT {
		return text
	}
	langSpec := strings.TrimSpace(targetLangName)
	if langSpec == "" {
		langSpec = targetLang
	} else if targetLang != "" && !strings.EqualFold(langSpec, targetLang) {
		langSpec = fmt.Sprintf("%s (%s)", langSpec, targetLang)
	}
	if strings.Contains(text, "{") && machinePlainID.MatchString(text) {
		return fmt.Sprintf("Translate the following text into %s. Keep placeholder tokens like {0} verbatim. Output ONLY the translation:\n\n%s", langSpec, text)
	}
	return fmt.Sprintf("Translate the following text into %s. Output ONLY the translation:\n\n%s", langSpec, text)
}

func (req machineRequest) openAIMTBatch(ctx context.Context, texts []string) ([]string, error) {
	endpoint := resolveOpenAIChatCompletionsURL(req.base)
	proto := req.effectiveOpenAIMTProtocol(req.target)
	_, langName := normalizeTitleTargetLang(req.target, req.langName)
	isReasoning := isOpenAIReasoningFamily(req.model)
	fbKey := thinkingFallbackCacheKey(engineOpenAIMT, req.base, req.model)

	out := make([]string, len(texts))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var group sync.WaitGroup
	var next atomic.Int32
	var firstErr error
	var once sync.Once
	for range min(3, len(texts)) {
		group.Go(func() {
			for ctx.Err() == nil {
				idx := int(next.Add(1)) - 1
				if idx >= len(texts) {
					return
				}
				src := texts[idx]
				userContent := buildOpenAIMTUserContent(src, req.target, langName, proto)

				var parsed struct {
					Choices []struct {
						Message struct {
							Content json.RawMessage `json:"content"`
						} `json:"message"`
					} `json:"choices"`
				}
				var callErr error
				for attempt := 0; attempt < maxOpenAIChatFallbackAttempts; attempt++ {
					maxTokens := desiredAIAssistMaxTokens(src, isReasoning || shouldOmitOpenAITemperature(fbKey))
					payload := map[string]any{
						"model": req.model,
						"messages": []map[string]string{
							{"role": "user", "content": userContent},
						},
					}
					paramAttempt := applyOpenAIChatParams(payload, fbKey, req.base, req.model, maxTokens, 0.2)
					parsed.Choices = nil
					callErr = req.send(ctx, endpoint, payload, &parsed)
					if callErr != nil && attempt+1 < maxOpenAIChatFallbackAttempts {
						var httpErr *openAIHTTPError
						if errors.As(callErr, &httpErr) &&
							paramAttempt.handleRetry(httpErr.statusCode, httpErr.temperatureRejected) {
							continue
						}
					}
					break
				}
				if callErr != nil {
					once.Do(func() { firstErr = callErr; cancel() })
					return
				}
				if len(parsed.Choices) == 0 {
					continue
				}
				reply := stripOuterMarkdownFence(extractOpenAIMessageText(parsed.Choices[0].Message.Content))
				reply = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(reply)
				out[idx] = strings.TrimSpace(reply)
			}
		})
	}
	group.Wait()
	return out, firstErr
}

func (p *Proxy) translateMachine(ctx context.Context, snap translationSnapshot, lang string, texts []string) ([]string, error) {
	out := make([]string, len(texts))
	target, err := machineLanguage(snap.mode, lang)
	if err != nil {
		return out, err
	}
	snap.base = machineBaseURL(snap.mode, snap.base, snap.key)
	if snap.mode == engineDeepLX && snap.base == "" {
		return out, errors.New("DeepLX requires a Base URL")
	}
	if snap.mode == engineDeepL && snap.key == "" {
		return out, errors.New("DeepL requires an API key")
	}
	if snap.mode == engineYoudao {
		if _, _, ok := parseYoudaoCredentials(snap.key); !ok {
			return out, errors.New("Youdao Translate requires AppKey and AppSecret")
		}
	}
	if snap.mode == engineOpenAIMT && snap.base == "" {
		return out, errors.New("OpenAI-Compatible MT requires a Base URL")
	}
	if snap.mode == engineOpenAIMT && strings.TrimSpace(snap.model) == "" {
		return out, errors.New("OpenAI-Compatible MT requires a Model ID")
	}
	if err := p.validateAIAssistBaseURL(snap.base, "", "en"); err != nil {
		return out, err
	}
	key := normalizeAIAssistOriginKey(snap.mode, snap.base)
	limit := 3
	if isFreeMachine(snap.mode) || snap.mode == engineYoudao {
		if isFreeMachine(snap.mode) {
			key = snap.mode
		}
		limit = 2
	}
	state, _ := p.machineOrigins.LoadOrStore(key, &machineOrigin{sem: make(chan struct{}, limit)})
	req := machineRequest{snap, p, state.(*machineOrigin), target}
	asXML := snap.mode == engineDeepL
	maxUnits := 10000
	if snap.mode == engineDeepLX {
		maxUnits = 1500
	} else if snap.mode == engineOpenAIMT || snap.mode == engineYoudao {
		maxUnits = 4000
	}
	type machineLinePlan struct {
		line   machineLine
		chunks []machineBodyChunk
		failed bool
	}
	parts := make([][]machineLinePlan, len(texts))
	var bodies []string
	var offsets []int
	var splitErr error
	for idx, text := range texts {
		rawLines := protectMachineText(text, asXML)
		plans := make([]machineLinePlan, len(rawLines))
		for lineIdx, line := range rawLines {
			plan := machineLinePlan{line: line}
			if line.body != "" {
				chunks, ok := splitMachineBody(line.body, maxUnits, asXML)
				if !ok {
					plan.failed = true
					if splitErr == nil {
						splitErr = fmt.Errorf("%s input line exceeds %d-unit limit", snap.mode, maxUnits)
					}
				} else {
					plan.chunks = chunks
					for _, chunk := range chunks {
						if chunk.translate {
							bodies = append(bodies, chunk.text)
						}
					}
				}
			}
			plans[lineIdx] = plan
		}
		parts[idx] = plans
		offsets = append(offsets, len(bodies))
	}
	replies := make([]string, len(bodies))
	for start := 0; start < len(bodies); {
		end, units := start, 0
		for end < len(bodies) && end-start < 12 {
			units += utf16Units(bodies[end])
			if units > maxUnits {
				break
			}
			end++
		}
		if end == start {
			if err == nil {
				err = fmt.Errorf("%s input chunk exceeds %d-unit limit", snap.mode, maxUnits)
			}
			break
		}
		var rows []string
		rows, err = req.batch(ctx, bodies[start:end])
		copy(replies[start:end], rows)
		if err != nil {
			break
		}
		start = end
	}
	if !snap.current(p) || ctx.Err() != nil {
		return out, context.Canceled
	}
	pos := 0
	for idx, plans := range parts {
		var restored strings.Builder
		valid, changed := true, false
		for _, plan := range plans {
			if plan.failed {
				valid = false
				break
			}
			reply := ""
			if plan.line.body != "" {
				var joined strings.Builder
				missing := false
				for ci, chunk := range plan.chunks {
					if chunk.translate {
						seg := replies[pos]
						pos++
						trimmed := strings.TrimSpace(seg)
						if trimmed == "" {
							missing = true
						}
						joined.WriteString(trimmed)
					} else {
						joined.WriteString(chunk.text)
					}
					if ci+1 < len(plan.chunks) {
						joined.WriteString(chunk.joiner)
					}
				}
				if missing {
					valid = false
					break
				}
				reply = joined.String()
			}
			value, ok := plan.line.restore(reply, asXML)
			if !ok {
				valid = false
				break
			}
			if !strings.EqualFold(strings.TrimSpace(value), strings.TrimSpace(plan.line.original)) {
				changed = true
			}
			restored.WriteString(value)
		}
		pos = offsets[idx]
		if valid && changed {
			out[idx] = restored.String()
		}
	}
	if err == nil && splitErr != nil {
		err = splitErr
	}
	return out, err
}
