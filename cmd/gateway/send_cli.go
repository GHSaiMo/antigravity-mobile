package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/proxy"
)

const (
	adminSendEndpointPath = "/api/v1/admin/send"

	localSendMaxHop              = 1
	localSendDefaultTimeout      = 60
	localSendMaxTimeout          = 300
	localSendMaxMessageBytes     = 2 * 1024 * 1024
	localSendMaxRequestBodyBytes = 4 * 1024 * 1024
	localSendMaxBodyBytes        = localSendMaxMessageBytes
	localSendRecursionWindow     = 3 * time.Minute
	localSendTargetBurstWindow   = 60 * time.Second
	localSendTargetBurstMax      = 12
	localSendGuardMaxEntries     = 1024
	localSendHopEnvVar           = "MGY_SEND_HOP"
	localSendSelfConvIDEnvVar    = "ANTIGRAVITY_CONVERSATION_ID"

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

type localSendInboundRecord struct {
	receivedAt time.Time
	fromConvID string
	hop        int
}

// localSendLoopGuard enforces server-side cross-session recursion tracking and per-target burst
// rate limiting in gateway memory, preventing A <-> B ping-pong or A -> B -> C fan-out loops even
// when Antigravity does not propagate MGY_SEND_HOP into the target conversation's shell environment.
type localSendLoopGuard struct {
	mu              sync.Mutex
	nowFn           func() time.Time
	recursionWindow time.Duration
	burstWindow     time.Duration
	burstMax        int
	recentInbound   map[string]localSendInboundRecord
	targetSends     map[string][]time.Time
}

func newLocalSendLoopGuard() *localSendLoopGuard {
	return &localSendLoopGuard{
		nowFn:           time.Now,
		recursionWindow: localSendRecursionWindow,
		burstWindow:     localSendTargetBurstWindow,
		burstMax:        localSendTargetBurstMax,
		recentInbound:   make(map[string]localSendInboundRecord),
		targetSends:     make(map[string][]time.Time),
	}
}

func (g *localSendLoopGuard) now() time.Time {
	if g != nil && g.nowFn != nil {
		return g.nowFn()
	}
	return time.Now()
}

func (g *localSendLoopGuard) checkInboundRecursion(senderID string) (int, localSendInboundRecord, bool) {
	if g == nil {
		return 0, localSendInboundRecord{}, false
	}
	key := strings.ToLower(strings.TrimSpace(senderID))
	if key == "" {
		return 0, localSendInboundRecord{}, false
	}
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	rec, ok := g.recentInbound[key]
	if !ok {
		return 0, localSendInboundRecord{}, false
	}
	if now.Sub(rec.receivedAt) > g.recursionWindow {
		delete(g.recentInbound, key)
		return 0, localSendInboundRecord{}, false
	}
	return rec.hop + 1, rec, true
}

func (g *localSendLoopGuard) checkTargetBurst(targetID string) (bool, int) {
	if g == nil || g.burstMax <= 0 || g.burstWindow <= 0 {
		return true, 0
	}
	key := strings.ToLower(strings.TrimSpace(targetID))
	if key == "" {
		return true, 0
	}
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	stamps := g.targetSends[key]
	valid := stamps[:0]
	for _, ts := range stamps {
		if now.Sub(ts) < g.burstWindow {
			valid = append(valid, ts)
		}
	}
	if len(valid) == 0 {
		delete(g.targetSends, key)
	} else {
		g.targetSends[key] = valid
	}
	if len(valid) >= g.burstMax {
		rem := g.burstWindow - now.Sub(valid[0])
		retrySec := int(math.Ceil(rem.Seconds()))
		if retrySec < 1 {
			retrySec = 1
		}
		return false, retrySec
	}
	return true, 0
}

func (g *localSendLoopGuard) recordDispatched(senderID, targetID string, hop int) {
	if g == nil {
		return
	}
	key := strings.ToLower(strings.TrimSpace(targetID))
	if key == "" {
		return
	}
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()

	if len(g.recentInbound) >= localSendGuardMaxEntries {
		var oldestKey string
		var oldestAt time.Time
		for k, rec := range g.recentInbound {
			if now.Sub(rec.receivedAt) > g.recursionWindow {
				delete(g.recentInbound, k)
				continue
			}
			if oldestKey == "" || rec.receivedAt.Before(oldestAt) {
				oldestKey = k
				oldestAt = rec.receivedAt
			}
		}
		if len(g.recentInbound) >= localSendGuardMaxEntries && oldestKey != "" {
			delete(g.recentInbound, oldestKey)
		}
	}
	g.recentInbound[key] = localSendInboundRecord{
		receivedAt: now,
		fromConvID: strings.TrimSpace(senderID),
		hop:        hop,
	}

	if len(g.targetSends) >= localSendGuardMaxEntries {
		for k, list := range g.targetSends {
			filtered := list[:0]
			for _, ts := range list {
				if now.Sub(ts) < g.burstWindow {
					filtered = append(filtered, ts)
				}
			}
			if len(filtered) == 0 {
				delete(g.targetSends, k)
			} else {
				g.targetSends[k] = filtered
			}
		}
	}
	stamps := g.targetSends[key]
	valid := stamps[:0]
	for _, ts := range stamps {
		if now.Sub(ts) < g.burstWindow {
			valid = append(valid, ts)
		}
	}
	g.targetSends[key] = append(valid, now)
}

func extractMaxHeaderHop(h http.Header) (int, error) {
	maxHop := 0
	for k, vals := range h {
		if !strings.EqualFold(k, headerLocalSendHop) && !strings.EqualFold(k, headerLocalSendHopAlias) {
			continue
		}
		for _, rawVal := range vals {
			for _, part := range strings.Split(rawVal, ",") {
				v, present, err := parseOptionalNonNegativeInt(part)
				if err != nil {
					return 0, fmt.Errorf("invalid %s header: %v", k, err)
				}
				if present && v > maxHop {
					maxHop = v
				}
			}
		}
	}
	return maxHop, nil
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

func dispatchLocalSendAcrossUpstreams(
	ctx context.Context,
	primary, cliProxy *proxy.Proxy,
	req proxy.LocalSendRequest,
) (*proxy.LocalSendResult, int, string, error) {
	if primary == nil && cliProxy == nil {
		return nil, http.StatusServiceUnavailable, cliErrGatewayOffline, fmt.Errorf("upstream proxy is unavailable")
	}
	if primary != nil && cliProxy != nil {
		primaryPort, _ := primary.ActiveUpstream()
		cliPort, _ := cliProxy.ActiveUpstream()
		if primaryPort > 0 && cliPort > 0 {
			// In -dual (Desktop + CLI) mode, probe ownership so CLI conversations never get
			// misrouted to Desktop (returning 404).
			if primary.ProbeLocalConversationExists(ctx, req.ConversationID) {
				return primary.SendLocalCascadeMessage(ctx, req)
			}
			if cliProxy.ProbeLocalConversationExists(ctx, req.ConversationID) {
				return cliProxy.SendLocalCascadeMessage(ctx, req)
			}
			// Neither probe succeeded (e.g. brand-new/unloaded session or brief probe timeout):
			// try Desktop first and fall back to CLI on 404 not_found.
			res, status, code, err := primary.SendLocalCascadeMessage(ctx, req)
			if err != nil && (status == http.StatusNotFound || code == cliErrNotFound) {
				return cliProxy.SendLocalCascadeMessage(ctx, req)
			}
			return res, status, code, err
		}
		if primaryPort > 0 {
			return primary.SendLocalCascadeMessage(ctx, req)
		}
		if cliPort > 0 {
			return cliProxy.SendLocalCascadeMessage(ctx, req)
		}
		// Neither currently reports an active port; allow ensureActiveUpstream on primary,
		// falling back to cliProxy if primary is offline or returns not_found.
		res, status, code, err := primary.SendLocalCascadeMessage(ctx, req)
		if err != nil && (status == http.StatusServiceUnavailable || status == http.StatusNotFound || code == "upstream_offline" || code == cliErrNotFound) {
			return cliProxy.SendLocalCascadeMessage(ctx, req)
		}
		return res, status, code, err
	}
	targetProxy := selectActiveLocalSendProxy(primary, cliProxy)
	return targetProxy.SendLocalCascadeMessage(ctx, req)
}

// newAdminSendHandler builds the 4-layer loopback-authenticated POST /api/v1/admin/send handler.
// It is never exposed to LAN, remote, proxied, or E2EE relay callers.
func newAdminSendHandler(primary *proxy.Proxy, cliProxy *proxy.Proxy) http.HandlerFunc {
	return newAdminSendHandlerWithGuard(primary, cliProxy, newLocalSendLoopGuard())
}

func newAdminSendHandlerWithGuard(primary *proxy.Proxy, cliProxy *proxy.Proxy, guard *localSendLoopGuard) http.HandlerFunc {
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

		// Bound request body read duration to protect against slowloris on loopback sockets.
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(30 * time.Second))

		// Validate all hop headers (including multi-value / comma-separated headers) before parsing body.
		headerHop, hdrErr := extractMaxHeaderHop(r.Header)
		if hdrErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok":      false,
				"error":   cliErrInvalidArgs,
				"message": hdrErr.Error(),
			})
			return
		}

		rawBody, readErr := io.ReadAll(io.LimitReader(r.Body, localSendMaxRequestBodyBytes+1))
		if readErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok":      false,
				"error":   cliErrInvalidArgs,
				"message": fmt.Sprintf("failed to read request body: %v", readErr),
			})
			return
		}
		if len(rawBody) > localSendMaxRequestBodyBytes {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
				"ok":      false,
				"error":   cliErrInvalidArgs,
				"reason":  "payload_too_large",
				"message": fmt.Sprintf("request body exceeds maximum allowed size (%d bytes)", localSendMaxRequestBodyBytes),
			})
			return
		}

		var req adminSendRequest
		if err := json.Unmarshal(rawBody, &req); err != nil {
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
		if len(req.Message) > localSendMaxMessageBytes {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
				"ok":      false,
				"error":   cliErrInvalidArgs,
				"reason":  "message_too_large",
				"message": fmt.Sprintf("message exceeds maximum allowed size (%d bytes)", localSendMaxMessageBytes),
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

		// Cross-session recursion guard: if senderID recently received a local_send message,
		// disallow outbound local_send (preventing A <-> B ping-pong or A -> B -> C fan-out).
		if inferredHop, prevRec, recursive := guard.checkInboundRecursion(senderID); recursive && inferredHop > localSendMaxHop {
			fromHint := "an external caller"
			if prevRec.fromConvID != "" {
				fromHint = fmt.Sprintf("conversation %q", prevRec.fromConvID)
			}
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok":      false,
				"error":   cliErrConflict,
				"reason":  "hop_limit_exceeded",
				"message": fmt.Sprintf("refusing cross-session recursive send: sender %q recently received a local_send from %s (effective hop %d exceeds max %d)", senderID, fromHint, inferredHop, localSendMaxHop),
			})
			return
		}

		// Per-target burst rate limit protects against tight-loop scripts without ANTIGRAVITY_CONVERSATION_ID.
		if allowed, retryAfter := guard.checkTargetBurst(cid); !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"ok":      false,
				"error":   cliErrRateLimited,
				"reason":  "target_rate_limited",
				"message": fmt.Sprintf("rate limit exceeded for conversation %q; retry after %ds", cid, retryAfter),
			})
			return
		}

		res, httpStatus, errCode, sendErr := dispatchLocalSendAcrossUpstreams(r.Context(), primary, cliProxy, proxy.LocalSendRequest{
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

		guard.recordDispatched(senderID, cid, effectiveHop)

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
				if len(pos) >= 1 {
					return res, fmt.Errorf("unknown flag: %s (if this is part of the message, insert \"--\" before it or use --stdin)", arg)
				}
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
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge:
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
                                   queue     : WHEN_IDLE (2); queues if active/unknown, wakes if idle
                                   interrupt : NEXT_INVOCATION (1); injects before next model turn
                                   auto      : direct when confirmed idle, fails safe to WHEN_IDLE otherwise
  --stdin                        Read message body from stdin instead of positional argument
  --port, -port <port>           Target a specific local gateway port
  --profile <name>               Target a named Multigravity profile
  --data-dir <dir>               Target a specific Multigravity data directory
  --timeout <seconds>            Request timeout in seconds (1..300, default: 60)
  --json                         Emit single-line JSON output (schema_version: 1)

Safety guardrails:
  - Loopback 4-layer admin control channel only (never exposed over LAN/Relay/E2EE)
  - Refuses self-send when ANTIGRAVITY_CONVERSATION_ID matches <conversation-id>
  - Enforces MGY_SEND_HOP <= 1 (same process tree) plus gateway cross-session recursion window & per-target rate limit
`)
}
