package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/proxy"
)

const (
	adminSendEndpointPath = "/api/v1/admin/send"

	localSendMaxHop           = 1
	localSendDefaultTimeout   = 60
	localSendMaxTimeout       = 300
	localSendMaxBodyBytes     = 2 * 1024 * 1024
	localSendHopEnvVar        = "MGY_SEND_HOP"
	localSendSelfConvIDEnvVar = "ANTIGRAVITY_CONVERSATION_ID"

	headerLocalSendHop      = "X-Mgy-Send-Hop"
	headerLocalSendHopAlias = "MGY_SEND_HOP"
	headerLocalSendSenderID = "X-Mgy-Sender-Conversation-Id"
)

type adminSendRequest struct {
	ConversationID       string `json:"conversation_id"`
	Message              string `json:"message"`
	Mode                 string `json:"mode,omitempty"`
	SenderConversationID string `json:"sender_conversation_id,omitempty"`
	Hop                  int    `json:"hop,omitempty"`
}

type adminSendResponse struct {
	OK                   bool   `json:"ok"`
	ConversationID       string `json:"conversation_id"`
	Mode                 string `json:"mode"`
	DeliveryStrategy     int    `json:"delivery_strategy"`
	DeliveryStrategyName string `json:"delivery_strategy_name"`
	Delivery             string `json:"delivery"`
	TargetStatus         string `json:"target_status"`
	ClientMessageID      string `json:"client_message_id,omitempty"`
	MessageBytes         int    `json:"message_bytes"`
	Hop                  int    `json:"hop"`
}

type cliSendData struct {
	ConversationID       string          `json:"conversation_id"`
	Mode                 string          `json:"mode"`
	DeliveryStrategy     int             `json:"delivery_strategy"`
	DeliveryStrategyName string          `json:"delivery_strategy_name"`
	Delivery             string          `json:"delivery"`
	TargetStatus         string          `json:"target_status"`
	ClientMessageID      string          `json:"client_message_id,omitempty"`
	MessageBytes         int             `json:"message_bytes"`
	Hop                  int             `json:"hop"`
	Listen               cliStatusListen `json:"listen"`
}

func isValidLocalSendConversationID(id string) bool {
	if len(id) == 0 || len(id) > 256 {
		return false
	}
	for _, r := range id {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func parseOptionalNonNegativeInt(raw string) (int, bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false, nil
	}
	v, err := strconv.Atoi(trimmed)
	if err != nil || v < 0 {
		return 0, true, fmt.Errorf("invalid non-negative integer %q", raw)
	}
	return v, true, nil
}

func selectActiveLocalSendProxy(primary, cliProxy *proxy.Proxy) *proxy.Proxy {
	if primary != nil {
		if port, _ := primary.ActiveUpstream(); port > 0 {
			return primary
		}
	}
	if cliProxy != nil {
		if port, _ := cliProxy.ActiveUpstream(); port > 0 {
			return cliProxy
		}
	}
	if primary != nil {
		return primary
	}
	return cliProxy
}

// newAdminSendHandler builds the 4-layer loopback-authenticated POST /api/v1/admin/send handler.
// It is never exposed to LAN, remote, proxied, or E2EE relay callers.
func newAdminSendHandler(primary *proxy.Proxy, cliProxy *proxy.Proxy) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{
				"ok":    false,
				"error": "method_not_allowed",
			})
			return
		}
		if status, code, msg := authorizeLocalAdminControl(r); status != http.StatusOK {
			writeJSON(w, status, map[string]any{
				"ok":      false,
				"error":   code,
				"message": msg,
			})
			return
		}

		// Validate hop headers before parsing body so forged/recursive calls fail fast.
		headerHop := 0
		for _, hdrName := range []string{headerLocalSendHop, headerLocalSendHopAlias} {
			rawHdr := strings.TrimSpace(r.Header.Get(hdrName))
			if rawHdr == "" {
				// Also check non-canonicalized header key for underscores (MGY_SEND_HOP).
				if vals := r.Header[hdrName]; len(vals) > 0 {
					rawHdr = strings.TrimSpace(vals[0])
				}
			}
			v, present, err := parseOptionalNonNegativeInt(rawHdr)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{
					"ok":      false,
					"error":   cliErrInvalidArgs,
					"message": fmt.Sprintf("invalid %s header: %v", hdrName, err),
				})
				return
			}
			if present && v > headerHop {
				headerHop = v
			}
		}

		var req adminSendRequest
		dec := json.NewDecoder(io.LimitReader(r.Body, localSendMaxBodyBytes+1))
		if err := dec.Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok":      false,
				"error":   cliErrInvalidArgs,
				"message": fmt.Sprintf("invalid JSON request body: %v", err),
			})
			return
		}
		if req.Hop < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok":      false,
				"error":   cliErrInvalidArgs,
				"message": "hop must be a non-negative integer",
			})
			return
		}

		effectiveHop := req.Hop
		if headerHop > effectiveHop {
			effectiveHop = headerHop
		}
		if effectiveHop == 0 {
			effectiveHop = 1
		}
		if effectiveHop > localSendMaxHop {
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok":      false,
				"error":   cliErrConflict,
				"reason":  "hop_limit_exceeded",
				"message": fmt.Sprintf("refusing recursive send: hop %d exceeds max allowed hop %d", effectiveHop, localSendMaxHop),
			})
			return
		}

		cid := strings.TrimSpace(req.ConversationID)
		if !isValidLocalSendConversationID(cid) {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok":      false,
				"error":   cliErrInvalidArgs,
				"message": "valid conversation_id is required",
			})
			return
		}
		if strings.TrimSpace(req.Message) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok":      false,
				"error":   cliErrInvalidArgs,
				"message": "non-empty message is required",
			})
			return
		}
		if len(req.Message) > localSendMaxBodyBytes {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
				"ok":      false,
				"error":   cliErrInvalidArgs,
				"message": "message exceeds maximum allowed size",
			})
			return
		}

		mode, err := proxy.NormalizeLocalSendMode(req.Mode)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok":      false,
				"error":   cliErrInvalidArgs,
				"message": err.Error(),
			})
			return
		}

		senderID := strings.TrimSpace(req.SenderConversationID)
		if senderID == "" {
			senderID = strings.TrimSpace(r.Header.Get(headerLocalSendSenderID))
		}
		if senderID != "" && strings.EqualFold(senderID, cid) {
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok":      false,
				"error":   cliErrConflict,
				"reason":  "self_send_forbidden",
				"message": fmt.Sprintf("refusing self-send to conversation %q", cid),
			})
			return
		}

		targetProxy := selectActiveLocalSendProxy(primary, cliProxy)
		if targetProxy == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"ok":      false,
				"error":   cliErrGatewayOffline,
				"message": "upstream proxy is unavailable",
			})
			return
		}

		res, httpStatus, errCode, sendErr := targetProxy.SendLocalCascadeMessage(r.Context(), proxy.LocalSendRequest{
			ConversationID: cid,
			Message:        req.Message,
			Mode:           mode,
		})
		if sendErr != nil {
			if errCode == "upstream_offline" {
				errCode = cliErrGatewayOffline
			}
			writeJSON(w, httpStatus, map[string]any{
				"ok":      false,
				"error":   errCode,
				"message": sendErr.Error(),
			})
			return
		}

		writeJSON(w, http.StatusOK, adminSendResponse{
			OK:                   true,
			ConversationID:       res.ConversationID,
			Mode:                 res.Mode,
			DeliveryStrategy:     res.DeliveryStrategy,
			DeliveryStrategyName: res.DeliveryStrategyName,
			Delivery:             res.Delivery,
			TargetStatus:         res.TargetStatus,
			ClientMessageID:      res.ClientMessageID,
			MessageBytes:         res.MessageBytes,
			Hop:                  effectiveHop,
		})
	}
}

type sendDeps struct {
	stdout         io.Writer
	stderr         io.Writer
	stdin          io.Reader
	getenv         func(string) string
	httpClient     *http.Client
	controlHost    func() string
	defaultPort    func() int
	getDataDir     func() string
	readRuntime    func(dataDir string) (*gatewayRuntimeMetadata, bool)
	readGatewayID  func(dataDir string) string
	probeLockHeld  func(dataDir string) (held bool, exists bool)
	isDefaultDir   func(dataDir string) bool
	readAdminToken func() string
}

func defaultSendDeps() sendDeps {
	return sendDeps{
		stdout:         os.Stdout,
		stderr:         os.Stderr,
		stdin:          os.Stdin,
		getenv:         os.Getenv,
		controlHost:    localControlHost,
		defaultPort:    defaultPort,
		getDataDir:     config.GetDataDir,
		readRuntime:    readRuntimeMetadata,
		readGatewayID:  readLocalGatewayIDReadOnly,
		probeLockHeld:  probeInstanceLockHeld,
		isDefaultDir:   isDefaultGatewayDataDir,
		readAdminToken: readLocalAdminTokenReadOnly,
	}
}

type parsedSendArgs struct {
	conversationID string
	message        string
	useStdin       bool
	mode           string
	port           int
	portExplicit   bool
	timeoutSec     int
	help           bool
}

// parseSendArgs parses `mgy send` flags before or after positional arguments (up to `--`)
// so both `mgy send --mode interrupt <id> "hi"` and `mgy send <id> "hi" --mode interrupt` work.
func parseSendArgs(args []string, defPort int) (parsedSendArgs, error) {
	res := parsedSendArgs{
		mode:       proxy.LocalSendModeQueue,
		port:       defPort,
		timeoutSec: localSendDefaultTimeout,
	}
	var pos []string
	flagsDone := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !flagsDone && arg == "--" {
			flagsDone = true
			continue
		}
		if !flagsDone && strings.HasPrefix(arg, "-") && arg != "-" {
			switch {
			case arg == "-h" || arg == "--help" || arg == "-help":
				res.help = true
				return res, nil
			case arg == "--stdin" || arg == "-stdin":
				res.useStdin = true
				continue
			case strings.HasPrefix(arg, "--stdin=") || strings.HasPrefix(arg, "-stdin="):
				rawVal := arg[strings.IndexByte(arg, '=')+1:]
				b, err := strconv.ParseBool(strings.TrimSpace(rawVal))
				if err != nil {
					return res, fmt.Errorf("invalid boolean value %q for --stdin", rawVal)
				}
				res.useStdin = b
				continue
			case arg == "--mode" || arg == "-mode":
				if i+1 >= len(args) {
					return res, fmt.Errorf("%s requires a value (queue, interrupt, or auto)", arg)
				}
				i++
				res.mode = args[i]
				continue
			case strings.HasPrefix(arg, "--mode=") || strings.HasPrefix(arg, "-mode="):
				res.mode = arg[strings.IndexByte(arg, '=')+1:]
				continue
			case arg == "--port" || arg == "-port":
				if i+1 >= len(args) {
					return res, fmt.Errorf("%s requires a port number", arg)
				}
				i++
				p, err := strconv.Atoi(strings.TrimSpace(args[i]))
				if err != nil || p < 1 || p > 65535 {
					return res, fmt.Errorf("invalid port %q (expected 1..65535)", args[i])
				}
				res.port = p
				res.portExplicit = true
				continue
			case strings.HasPrefix(arg, "--port=") || strings.HasPrefix(arg, "-port="):
				rawVal := strings.TrimSpace(arg[strings.IndexByte(arg, '=')+1:])
				p, err := strconv.Atoi(rawVal)
				if err != nil || p < 1 || p > 65535 {
					return res, fmt.Errorf("invalid port %q (expected 1..65535)", rawVal)
				}
				res.port = p
				res.portExplicit = true
				continue
			case arg == "--timeout" || arg == "-timeout":
				if i+1 >= len(args) {
					return res, fmt.Errorf("%s requires seconds (1..%d)", arg, localSendMaxTimeout)
				}
				i++
				sec, err := strconv.Atoi(strings.TrimSpace(args[i]))
				if err != nil || sec < 1 || sec > localSendMaxTimeout {
					return res, fmt.Errorf("invalid timeout %q (expected 1..%d)", args[i], localSendMaxTimeout)
				}
				res.timeoutSec = sec
				continue
			case strings.HasPrefix(arg, "--timeout=") || strings.HasPrefix(arg, "-timeout="):
				rawVal := strings.TrimSpace(arg[strings.IndexByte(arg, '=')+1:])
				sec, err := strconv.Atoi(rawVal)
				if err != nil || sec < 1 || sec > localSendMaxTimeout {
					return res, fmt.Errorf("invalid timeout %q (expected 1..%d)", rawVal, localSendMaxTimeout)
				}
				res.timeoutSec = sec
				continue
			default:
				return res, fmt.Errorf("unknown flag: %s", arg)
			}
		}
		pos = append(pos, arg)
	}

	mode, err := proxy.NormalizeLocalSendMode(res.mode)
	if err != nil {
		return res, err
	}
	res.mode = mode

	if len(pos) == 0 {
		return res, fmt.Errorf("conversation-id is required (usage: mgy send <conversation-id> <message> | --stdin)")
	}
	res.conversationID = strings.TrimSpace(pos[0])
	if !isValidLocalSendConversationID(res.conversationID) {
		return res, fmt.Errorf("invalid conversation-id %q", pos[0])
	}

	if res.useStdin {
		if len(pos) > 1 {
			return res, fmt.Errorf("cannot specify both positional <message> and --stdin")
		}
	} else {
		if len(pos) < 2 {
			return res, fmt.Errorf("message is required (pass <message> or --stdin)")
		}
		res.message = strings.Join(pos[1:], " ")
	}
	return res, nil
}

func runSendCmd(args []string, opts globalCLIOptions) {
	if code := executeSendCmd(args, opts, defaultSendDeps()); code != 0 {
		os.Exit(code)
	}
}

func executeSendCmd(args []string, opts globalCLIOptions, deps sendDeps) int {
	if deps.stdout == nil {
		deps.stdout = os.Stdout
	}
	if deps.stderr == nil {
		deps.stderr = os.Stderr
	}
	if deps.stdin == nil {
		deps.stdin = os.Stdin
	}
	if deps.getenv == nil {
		deps.getenv = os.Getenv
	}
	defPort := 58900
	if deps.defaultPort != nil {
		defPort = deps.defaultPort()
	}

	parsed, parseErr := parseSendArgs(args, defPort)
	if parseErr != nil {
		return emitSendError(opts, deps, cliErrInvalidArgs, parseErr.Error(), nil, nil)
	}
	if parsed.help {
		if opts.JSON {
			return emitSendError(opts, deps, cliErrInvalidArgs, "--help cannot be combined with --json", nil, nil)
		}
		printSendHelp(deps.stdout)
		return 0
	}

	message := parsed.message
	if parsed.useStdin {
		rawBytes, err := io.ReadAll(io.LimitReader(deps.stdin, localSendMaxBodyBytes+1))
		if err != nil {
			return emitSendError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("failed to read message from stdin: %v", err), nil, nil)
		}
		if len(rawBytes) > localSendMaxBodyBytes {
			return emitSendError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("stdin message exceeds %d bytes limit", localSendMaxBodyBytes), nil, nil)
		}
		message = strings.TrimRight(string(rawBytes), "\r\n")
	}
	if strings.TrimSpace(message) == "" {
		return emitSendError(opts, deps, cliErrInvalidArgs, "message cannot be empty", nil, nil)
	}
	if len(message) > localSendMaxBodyBytes {
		return emitSendError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("message exceeds %d bytes limit", localSendMaxBodyBytes), nil, nil)
	}

	// Guardrail 1: Refuse self-send when invoked inside the target Antigravity conversation.
	senderID := strings.TrimSpace(deps.getenv(localSendSelfConvIDEnvVar))
	if senderID != "" && strings.EqualFold(senderID, parsed.conversationID) {
		return emitSendError(opts, deps, cliErrConflict,
			fmt.Sprintf("refusing self-send: target %q matches %s", parsed.conversationID, localSendSelfConvIDEnvVar),
			nil, map[string]any{"reason": "self_send_forbidden", "conversation_id": parsed.conversationID})
	}

	// Guardrail 2: Enforce strict hop limit (hop <= 1) to prevent cross-session ping-pong loops.
	currentHop, _, hopErr := parseOptionalNonNegativeInt(deps.getenv(localSendHopEnvVar))
	if hopErr != nil {
		return emitSendError(opts, deps, cliErrInvalidArgs,
			fmt.Sprintf("invalid %s environment value: %v", localSendHopEnvVar, hopErr),
			nil, nil)
	}
	nextHop := currentHop + 1
	if nextHop > localSendMaxHop {
		return emitSendError(opts, deps, cliErrConflict,
			fmt.Sprintf("refusing recursive send: %s=%d would produce hop %d (max allowed: %d)", localSendHopEnvVar, currentHop, nextHop, localSendMaxHop),
			nil, map[string]any{"reason": "hop_limit_exceeded", "current_hop": currentHop, "max_hop": localSendMaxHop})
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(parsed.timeoutSec)*time.Second)
	defer cancel()

	probeClient := deps.httpClient
	if probeClient == nil {
		probeClient = newLocalStatusHTTPClient(2500 * time.Millisecond)
	}

	disc := discoverLocalGateway(ctx, parsed.port, parsed.portExplicit, localDiscoveryDeps{
		httpClient:    probeClient,
		controlHost:   deps.controlHost,
		getDataDir:    deps.getDataDir,
		readRuntime:   deps.readRuntime,
		readGatewayID: deps.readGatewayID,
		probeLockHeld: deps.probeLockHeld,
		isDefaultDir:  deps.isDefaultDir,
	})

	if disc.InterfaceOnlyLive {
		return emitSendError(opts, deps, cliErrConflict,
			fmt.Sprintf("gateway is running on non-loopback address %s:%d without a loopback control listener", disc.Listen.Host, disc.Listen.Port),
			nil, map[string]any{"listen": disc.Listen})
	}
	if disc.Probe.Target == nil {
		if disc.Probe.ProfileMismatch {
			return emitSendError(opts, deps, cliErrConflict,
				fmt.Sprintf("port %d is running a different Multigravity profile/instance", disc.Probe.MismatchPort),
				nil, map[string]any{"port": disc.Probe.MismatchPort})
		}
		if disc.Probe.ForeignProcess {
			return emitSendError(opts, deps, cliErrConflict,
				fmt.Sprintf("port %d is occupied by a non-Multigravity process", disc.Probe.ForeignPort),
				nil, map[string]any{"port": disc.Probe.ForeignPort})
		}
		return emitSendError(opts, deps, cliErrGatewayOffline,
			fmt.Sprintf("local Multigravity gateway is not running on %s", disc.Listen.ProbeURL),
			nil, map[string]any{"listen": disc.Listen})
	}
	if !disc.Probe.SupportsLocalSend {
		return emitSendError(opts, deps, cliErrConflict,
			"running gateway version does not advertise local_send capability; upgrade and restart gateway first",
			nil, map[string]any{"running_version": disc.Probe.Version, "listen": disc.Listen})
	}

	adminTok := ""
	if deps.readAdminToken != nil {
		adminTok = strings.TrimSpace(deps.readAdminToken())
	}
	if adminTok == "" {
		return emitSendError(opts, deps, cliErrUnauthorized,
			"missing local admin_token; ensure the gateway has been initialized for this profile/data-dir",
			nil, nil)
	}

	sendClient := deps.httpClient
	if sendClient == nil {
		sendClient = newWaitHTTPClient(nil, time.Duration(parsed.timeoutSec)*time.Second)
	}

	reqBody, err := json.Marshal(adminSendRequest{
		ConversationID:       parsed.conversationID,
		Message:              message,
		Mode:                 parsed.mode,
		SenderConversationID: senderID,
		Hop:                  nextHop,
	})
	if err != nil {
		return emitSendError(opts, deps, cliErrInternalError, fmt.Sprintf("failed to encode request: %v", err), nil, nil)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, disc.Listen.ProbeURL+adminSendEndpointPath, bytes.NewReader(reqBody))
	if err != nil {
		return emitSendError(opts, deps, cliErrInternalError, fmt.Sprintf("failed to construct request: %v", err), nil, nil)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+adminTok)
	httpReq.Header.Set(headerLocalSendHop, strconv.Itoa(nextHop))
	if senderID != "" {
		httpReq.Header.Set(headerLocalSendSenderID, senderID)
	}

	resp, err := sendClient.Do(httpReq)
	if err != nil {
		code := cliErrNetworkError
		if errors.Is(err, context.DeadlineExceeded) || os.IsTimeout(err) {
			code = cliErrTimeout
		}
		return emitSendError(opts, deps, code, fmt.Sprintf("failed to contact local gateway: %v", err), nil, map[string]any{"listen": disc.Listen})
	}
	defer resp.Body.Close()

	respRaw, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if resp.StatusCode != http.StatusOK {
		var errPayload struct {
			Error   string `json:"error"`
			Reason  string `json:"reason"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(respRaw, &errPayload)
		msg := strings.TrimSpace(errPayload.Message)
		if msg == "" {
			msg = fmt.Sprintf("gateway returned HTTP %d", resp.StatusCode)
		}
		details := map[string]any{"http_status": resp.StatusCode}
		if errPayload.Reason != "" {
			details["reason"] = errPayload.Reason
		}
		var retryAfter *int
		cliCode := mapAdminSendHTTPErrorCode(resp.StatusCode, errPayload.Error)
		if resp.StatusCode == http.StatusTooManyRequests {
			ra := parseRetryAfterSeconds(resp.Header.Get("Retry-After"), 60)
			retryAfter = &ra
		}
		return emitSendError(opts, deps, cliCode, msg, retryAfter, details)
	}

	var apiResp adminSendResponse
	if err := json.Unmarshal(respRaw, &apiResp); err != nil || !apiResp.OK {
		return emitSendError(opts, deps, cliErrInternalError, "invalid response from local gateway send endpoint", nil, nil)
	}

	out := cliSendData{
		ConversationID:       apiResp.ConversationID,
		Mode:                 apiResp.Mode,
		DeliveryStrategy:     apiResp.DeliveryStrategy,
		DeliveryStrategyName: apiResp.DeliveryStrategyName,
		Delivery:             apiResp.Delivery,
		TargetStatus:         apiResp.TargetStatus,
		ClientMessageID:      apiResp.ClientMessageID,
		MessageBytes:         apiResp.MessageBytes,
		Hop:                  apiResp.Hop,
		Listen:               disc.Listen,
	}

	if opts.JSON {
		if err := writeCLIJSONOK(deps.stdout, "send", out); err != nil {
			return 1
		}
		return 0
	}

	statusNote := out.TargetStatus
	if statusNote == "" {
		statusNote = "UNKNOWN"
	}
	_, _ = fmt.Fprintf(deps.stdout,
		"✅ Sent message to %s (mode=%s, strategy=%s, delivery=%s, target_status=%s, hop=%d, bytes=%d)\n",
		out.ConversationID, out.Mode, out.DeliveryStrategyName, out.Delivery, statusNote, out.Hop, out.MessageBytes,
	)
	return 0
}

func mapAdminSendHTTPErrorCode(status int, serverCode string) string {
	switch serverCode {
	case cliErrInvalidArgs, cliErrGatewayOffline, cliErrUnauthorized, cliErrNotFound, cliErrConflict, cliErrTimeout, cliErrRateLimited, cliErrNetworkError, cliErrInternalError:
		return serverCode
	}
	switch status {
	case http.StatusBadRequest:
		return cliErrInvalidArgs
	case http.StatusUnauthorized, http.StatusForbidden:
		return cliErrUnauthorized
	case http.StatusNotFound:
		return cliErrNotFound
	case http.StatusConflict:
		return cliErrConflict
	case http.StatusTooManyRequests:
		return cliErrRateLimited
	case http.StatusServiceUnavailable:
		return cliErrGatewayOffline
	case http.StatusGatewayTimeout:
		return cliErrTimeout
	case http.StatusBadGateway:
		return cliErrNetworkError
	default:
		return cliErrInternalError
	}
}

func emitSendError(opts globalCLIOptions, deps sendDeps, code, message string, retryAfter *int, details map[string]any) int {
	if opts.JSON {
		_ = writeCLIJSONError(deps.stdout, "send", code, message, retryAfter, details)
		return 1
	}
	_, _ = fmt.Fprintf(deps.stderr, "❌ %s\n", message)
	return 1
}

func printSendHelp(w io.Writer) {
	_, _ = fmt.Fprint(w, `Usage:
  mgy send <conversation-id> <message> [flags]
  mgy send <conversation-id> --stdin [flags]

Send a message to another local Antigravity conversation via the authenticated loopback gateway.

Flags:
  --mode <queue|interrupt|auto>  Delivery strategy (default: queue)
                                   queue     : WHEN_IDLE (2); queues if busy, wakes if idle
                                   interrupt : NEXT_INVOCATION (1); injects before next model turn
                                   auto      : direct delivery when idle, WHEN_IDLE when busy
  --stdin                        Read message body from stdin instead of positional argument
  --port, -port <port>           Target a specific local gateway port
  --profile <name>               Target a named Multigravity profile
  --timeout <seconds>            Request timeout in seconds (1..300, default: 60)
  --json                         Emit single-line JSON output (schema_version: 1)

Safety guardrails:
  - Loopback 4-layer admin control channel only (never exposed over LAN/Relay/E2EE)
  - Refuses self-send when ANTIGRAVITY_CONVERSATION_ID matches <conversation-id>
  - Enforces MGY_SEND_HOP <= 1 to prevent cross-session recursive loops
`)
}
