package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/logx"
)

// AutomationSchedule represents a scheduled automation task (from schedule sidecar).
type AutomationSchedule struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Description       string   `json:"description,omitempty"`
	Status            string   `json:"status"` // READY, RUNNING, STOPPED, ERROR
	CronExpression    string   `json:"cronExpression,omitempty"`
	TimeZone          string   `json:"timeZone,omitempty"`
	Model             string   `json:"model,omitempty"`
	Prompt            string   `json:"prompt,omitempty"`
	LastRunAt         string   `json:"lastRunAt,omitempty"`
	NextRunAt         string   `json:"nextRunAt,omitempty"`
	LastError         string   `json:"lastError,omitempty"`
	StartTimeMs       string   `json:"startTimeMs,omitempty"`
	Enabled           bool     `json:"enabled"`
	Starting          bool     `json:"starting,omitempty"`
	ReuseConversation bool     `json:"reuseConversation,omitempty"`
	WorkspaceURI      string   `json:"workspaceUri,omitempty"`
	WorkspaceURIs     []string `json:"workspaceUris,omitempty"`
	ProjectID         string   `json:"projectId,omitempty"`
	ProjectName       string   `json:"projectName,omitempty"`
	AccessGrants      []string `json:"accessGrants,omitempty"`
}

// AutomationEvent represents a historical run of an automation.
type AutomationEvent struct {
	ID                 string `json:"id"`
	ScheduleID         string `json:"scheduleId"`
	SidecarID          string `json:"sidecarId,omitempty"`
	ConversationID     string `json:"conversationId,omitempty"`
	ConversationExists *bool  `json:"conversationExists,omitempty"`
	ConversationTitle  string `json:"conversationTitle,omitempty"`
	RunStatus          string `json:"runStatus,omitempty"` // ok, running, needs_input, failed
	Timestamp          string `json:"timestamp"`
	Status             string `json:"status"` // success, error, running
	Message            string `json:"message,omitempty"`
}

// AutomationsResponse is returned by GET /gateway/automations.
type AutomationsResponse struct {
	Automations []AutomationSchedule `json:"automations"`
	Events      []AutomationEvent    `json:"events"`
}

var cronTZPrefixRe = regexp.MustCompile(`^(?:CRON_TZ|TZ)=(\S+)\s+(.+)$`)

// flagsWithValue lists agentapi new-conversation flags that take a separate next-token value.
var scheduleFlagsWithValue = map[string]bool{
	"--model":     true,
	"-model":      true,
	"-m":          true,
	"--title":     true,
	"-title":      true,
	"--profile":   true,
	"--workspace": true,
	"-w":          true,
	"--project":   true,
}

type parsedScheduleArgs struct {
	preCronFlags      []string
	cronPattern       string
	timeZone          string
	postCronFlags     []string
	isAgentAPI        bool
	customCmdArgs     []string
	agentFlags        []string
	model             string
	prompt            string
	reuseConversation bool
}

// splitScheduleArgs parses schedule sidecar args, supporting:
//   - leading scheduler flags before cron (e.g. "--once")
//   - post-cron scheduler flags (e.g. Antigravity 2.38.0's "--reuse-conversation")
//   - "agentapi new-conversation [flags] [--] <prompt>"
//   - custom command schedules (preserving their command & arguments intact)
func splitScheduleArgs(args []string) parsedScheduleArgs {
	var out parsedScheduleArgs
	if len(args) == 0 {
		return out
	}

	idx := 0
	for idx < len(args)-1 {
		tok := strings.TrimSpace(args[idx])
		if strings.HasPrefix(tok, "-") {
			out.preCronFlags = append(out.preCronFlags, tok)
			if tok == "--reuse-conversation" {
				out.reuseConversation = true
			}
			idx++
			continue
		}
		break
	}

	out.cronPattern = strings.TrimSpace(args[idx])
	if m := cronTZPrefixRe.FindStringSubmatch(out.cronPattern); len(m) == 3 {
		out.timeZone = m[1]
	}
	idx++

	for idx < len(args) {
		tok := strings.TrimSpace(args[idx])
		if strings.HasPrefix(tok, "-") {
			out.postCronFlags = append(out.postCronFlags, tok)
			if tok == "--reuse-conversation" {
				out.reuseConversation = true
			}
			idx++
			continue
		}
		break
	}

	if idx >= len(args) {
		return out
	}

	if args[idx] == "agentapi" && idx+1 < len(args) && args[idx+1] == "new-conversation" {
		out.isAgentAPI = true
		flagStart := idx + 2
		if len(args) <= flagStart {
			return out
		}

		// Look for explicit "--" separator at index >= flagStart.
		sepIdx := -1
		for i := flagStart; i < len(args); i++ {
			if args[i] == "--" {
				sepIdx = i
				break
			}
		}
		if sepIdx != -1 {
			out.agentFlags = append(out.agentFlags, args[flagStart:sepIdx]...)
			if sepIdx+1 < len(args) {
				out.prompt = strings.Join(args[sepIdx+1:], " ")
			}
		} else {
			i := flagStart
			for i < len(args) {
				tok := args[i]
				if strings.HasPrefix(tok, "-") {
					if strings.Contains(tok, "=") {
						out.agentFlags = append(out.agentFlags, tok)
						i++
					} else if scheduleFlagsWithValue[tok] && i+1 < len(args) {
						out.agentFlags = append(out.agentFlags, tok, args[i+1])
						i += 2
					} else {
						out.agentFlags = append(out.agentFlags, tok)
						i++
					}
				} else {
					break
				}
			}
			if i < len(args) {
				out.prompt = strings.Join(args[i:], " ")
			}
		}

		// Extract --model / -model value from flags.
		for i := 0; i < len(out.agentFlags); i++ {
			f := out.agentFlags[i]
			if f == "--model" || f == "-model" || f == "-m" {
				if i+1 < len(out.agentFlags) {
					out.model = out.agentFlags[i+1]
					break
				}
			} else if strings.HasPrefix(f, "--model=") {
				out.model = strings.TrimPrefix(f, "--model=")
				break
			} else if strings.HasPrefix(f, "-model=") {
				out.model = strings.TrimPrefix(f, "-model=")
				break
			}
		}
		return out
	}

	// Custom command scheduled automation: preserve command and arguments verbatim.
	out.customCmdArgs = append(out.customCmdArgs, args[idx:]...)
	return out
}

// parseScheduleArgs mirrors Antigravity desktop's schedule sidecar arg parsing,
// tolerating leading "--once" and post-cron "--reuse-conversation" scheduler flags.
func parseScheduleArgs(args []string) (cronPattern, timeZone, model, prompt string, flags []string) {
	p := splitScheduleArgs(args)
	return p.cronPattern, p.timeZone, p.model, p.prompt, p.agentFlags
}

// buildScheduleArgs mirrors Antigravity desktop's schedule arg builder, preserving
// non-model flags, leading "--once", post-cron "--reuse-conversation", and custom commands.
func buildScheduleArgs(origArgs []string, cronPattern string, newModel *string, prompt string) []string {
	return buildScheduleArgsWithReuse(origArgs, cronPattern, newModel, prompt, nil)
}

func buildScheduleArgsWithReuse(origArgs []string, cronPattern string, newModel *string, prompt string, reuseConversation *bool) []string {
	parts := splitScheduleArgs(origArgs)

	preFlags := append([]string(nil), parts.preCronFlags...)
	postFlags := append([]string(nil), parts.postCronFlags...)
	if reuseConversation != nil {
		filterReuse := func(in []string) []string {
			out := make([]string, 0, len(in))
			for _, f := range in {
				if f != "--reuse-conversation" {
					out = append(out, f)
				}
			}
			return out
		}
		preFlags = filterReuse(preFlags)
		postFlags = filterReuse(postFlags)
		if *reuseConversation {
			postFlags = append([]string{"--reuse-conversation"}, postFlags...)
		}
	}

	// Preserve custom-command schedules verbatim without overwriting their arguments with agentapi flags/prompt.
	if len(origArgs) > 0 && !parts.isAgentAPI && len(parts.customCmdArgs) > 0 {
		out := make([]string, 0, len(preFlags)+1+len(postFlags)+len(parts.customCmdArgs))
		out = append(out, preFlags...)
		out = append(out, strings.TrimSpace(cronPattern))
		out = append(out, postFlags...)
		out = append(out, parts.customCmdArgs...)
		return out
	}

	origFlags := parts.agentFlags
	var updatedFlags []string
	if newModel != nil {
		trimmedModel := strings.TrimSpace(*newModel)
		modelReplaced := false
		for i := 0; i < len(origFlags); i++ {
			f := origFlags[i]
			if f == "--model" || f == "-model" || f == "-m" {
				if i+1 < len(origFlags) {
					i++
				}
				if trimmedModel != "" && !modelReplaced {
					updatedFlags = append(updatedFlags, "--model="+trimmedModel)
					modelReplaced = true
				}
				continue
			}
			if strings.HasPrefix(f, "--model=") || strings.HasPrefix(f, "-model=") {
				if trimmedModel != "" && !modelReplaced {
					updatedFlags = append(updatedFlags, "--model="+trimmedModel)
					modelReplaced = true
				}
				continue
			}
			updatedFlags = append(updatedFlags, f)
		}
		if trimmedModel != "" && !modelReplaced {
			updatedFlags = append(updatedFlags, "--model="+trimmedModel)
		}
	} else {
		updatedFlags = append(updatedFlags, origFlags...)
	}

	out := make([]string, 0, len(preFlags)+1+len(postFlags)+4+len(updatedFlags))
	out = append(out, preFlags...)
	out = append(out, strings.TrimSpace(cronPattern))
	out = append(out, postFlags...)
	out = append(out, "agentapi", "new-conversation")
	out = append(out, updatedFlags...)
	out = append(out, "--", strings.TrimSpace(prompt))
	return out
}

func readLocalSidecarJSON(sidecarsAnchor, localPath string) ([]byte, error) {
	if err := ensureNoSymlinkBelowAnchor(sidecarsAnchor, localPath); err != nil {
		return nil, err
	}
	anchorReal, ok := evalSymlinksExistingPrefixChecked(sidecarsAnchor)
	if !ok || anchorReal == "" {
		return nil, fmt.Errorf("invalid sidecars directory")
	}
	return readRegularFileLimitedNoFollowWithValidator(localPath, 1<<20, func(finalPath string) bool {
		return isPathWithinHome(anchorReal, finalPath)
	})
}

func isWindowsReservedBaseName(name string) bool {
	base := name
	if dot := strings.IndexByte(base, '.'); dot >= 0 {
		base = base[:dot]
	}
	switch strings.ToUpper(base) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	}
	return false
}

// isSafeSidecarID validates an automation/sidecar directory identifier.
// Allows ASCII [a-zA-Z0-9._-] as well as valid Unicode letters, decimal digits,
// and non-leading combining marks (e.g. CJK "schedule-保活" and macOS NFD filenames),
// while strictly blocking path traversal, separators, control/format/Bidi/whitespace
// characters, invalid UTF-8, oversized names (>128 runes or >255 UTF-8 bytes),
// leading/trailing dots, and Windows reserved device names.
func isSafeSidecarID(id string) bool {
	if id == "" || !utf8.ValidString(id) || len(id) > 255 || utf8.RuneCountInString(id) > 128 {
		return false
	}
	if id == "." || id == ".." || strings.Contains(id, "..") || strings.HasPrefix(id, ".") || strings.HasSuffix(id, ".") {
		return false
	}
	if isWindowsReservedBaseName(id) {
		return false
	}
	for i, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			continue
		}
		if r < 128 {
			return false
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		if i > 0 && (unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r)) {
			continue
		}
		return false
	}
	return true
}

// isSafeLogFilename validates a log filename within a sidecar logs directory.
// Remains strictly ASCII [a-zA-Z0-9._-] (<=128 bytes) and rejects traversal,
// leading/trailing dots, and Windows reserved device names.
func isSafeLogFilename(name string) bool {
	if name == "" || len(name) > 128 || name == "." || name == ".." || strings.Contains(name, "..") || strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") {
		return false
	}
	if isWindowsReservedBaseName(name) {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

// HandleGetAutomations serves GET /gateway/automations.
func (p *Proxy) HandleGetAutomations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
		return
	}

	// 1. First, load all local sidecar definitions and configurations from disk
	schedulesMap := readLocalSidecars()

	// 2. Query upstream language_server if available to enrich live runtime status
	port, token := p.ActiveUpstream()
	if p.insp != nil {
		if cur := p.insp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
			port = cur.Port
			token = cur.CSRFToken
		}
	}

	if port > 0 && p.mediumClient != nil {
		sidecarsURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetSidecars")
		req, reqErr := http.NewRequestWithContext(r.Context(), http.MethodPost, sidecarsURL, strings.NewReader("{}"))
		var res *http.Response
		var err error
		if reqErr == nil {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Connect-Protocol-Version", "1")
			if token != "" {
				req.Header.Set("x-codeium-csrf-token", token)
			}
			res, err = p.mediumClient.Do(req)
		}

		if reqErr == nil && err == nil {
			defer res.Body.Close()
			body, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
			var raw struct {
				Sidecars []struct {
					SidecarID   string `json:"sidecarId"`
					ID          string `json:"id"`
					Status      string `json:"status"`
					LastError   string `json:"lastError"`
					StartTimeMs string `json:"startTimeMs"`
					Config      struct {
						Builtin          string   `json:"builtin"`
						Args             []string `json:"args"`
						DisplayName      string   `json:"displayName"`
						Description      string   `json:"description"`
						RestartPolicy    string   `json:"restartPolicy"`
						AgentPermissions *struct {
							WorkspaceURIs []string `json:"workspaceUris"`
							AccessGrants  []string `json:"accessGrants"`
						} `json:"agentPermissions"`
					} `json:"config"`
					Builtin     string            `json:"builtin"`
					Name        string            `json:"name"`
					Description string            `json:"description"`
					Metadata    map[string]string `json:"metadata"`
					UserConfig  *struct {
						Enabled   *bool  `json:"enabled"`
						ProjectID string `json:"projectId"`
					} `json:"userConfig"`
				} `json:"sidecars"`
			}

			if json.Unmarshal(body, &raw) == nil {
				for _, sc := range raw.Sidecars {
					sid := sc.SidecarID
					if sid == "" {
						sid = sc.ID
					}
					if sid == "" || !isSafeSidecarID(sid) {
						continue
					}

					builtin := sc.Config.Builtin
					if builtin == "" {
						builtin = sc.Builtin
					}

					// Only consider schedule sidecars
					isSchedule := builtin == "schedule" ||
						strings.Contains(strings.ToLower(sid), "schedule") ||
						strings.Contains(strings.ToLower(sc.Name), "schedule") ||
						strings.Contains(strings.ToLower(sc.Config.DisplayName), "schedule")

					parsedArgs := splitScheduleArgs(sc.Config.Args)
					if !isSchedule && parsedArgs.isAgentAPI {
						isSchedule = true
					}

					if !isSchedule {
						continue
					}

					cron, tz, model, prompt := parsedArgs.cronPattern, parsedArgs.timeZone, parsedArgs.model, parsedArgs.prompt
					reuseConversation := parsedArgs.reuseConversation
					if cron == "" && sc.Metadata != nil {
						cron = sc.Metadata["cron"]
					}
					if prompt == "" && sc.Metadata != nil {
						prompt = sc.Metadata["prompt"]
					}

					name := sc.Config.DisplayName
					if name == "" {
						name = sc.Name
					}
					if name == "" {
						name = sid
					}

					desc := sc.Config.Description
					if desc == "" {
						desc = sc.Description
					}

					status := "READY"
					stUpper := strings.ToUpper(sc.Status)
					if strings.Contains(stUpper, "RUNNING") {
						status = "RUNNING"
					} else if strings.Contains(stUpper, "STOPPED") {
						status = "STOPPED"
					} else if strings.Contains(stUpper, "ERROR") {
						status = "ERROR"
					}

					enabled := status == "RUNNING" || status == "READY"
					projectID := ""
					if sc.UserConfig != nil {
						projectID = sc.UserConfig.ProjectID
						if sc.UserConfig.Enabled != nil {
							enabled = *sc.UserConfig.Enabled
							if !enabled {
								status = "STOPPED"
							}
						}
					}

					var wsURIs, grants []string
					var primaryWS string
					if sc.Config.AgentPermissions != nil {
						wsURIs = sc.Config.AgentPermissions.WorkspaceURIs
						grants = sc.Config.AgentPermissions.AccessGrants
						if len(wsURIs) > 0 {
							primaryWS = wsURIs[0]
						}
					}

					existing, found := schedulesMap[sid]
					if found {
						existing.Status = status
						existing.Enabled = enabled
						existing.ReuseConversation = reuseConversation
						existing.LastError = sc.LastError
						existing.StartTimeMs = sc.StartTimeMs
						if cron != "" {
							existing.CronExpression = cron
							existing.TimeZone = tz
						} else if tz != "" {
							existing.TimeZone = tz
						}
						if model != "" {
							existing.Model = model
						}
						if prompt != "" {
							existing.Prompt = prompt
						}
						if name != "" {
							existing.Name = name
						}
						if desc != "" {
							existing.Description = desc
						}
						if projectID != "" {
							existing.ProjectID = projectID
						}
						if primaryWS != "" {
							existing.WorkspaceURI = primaryWS
						}
						if len(wsURIs) > 0 {
							existing.WorkspaceURIs = wsURIs
						}
						if len(grants) > 0 {
							existing.AccessGrants = grants
						}
					} else {
						schedulesMap[sid] = &AutomationSchedule{
							ID:                sid,
							Name:              name,
							Description:       desc,
							Status:            status,
							CronExpression:    cron,
							TimeZone:          tz,
							Model:             model,
							Prompt:            prompt,
							LastError:         sc.LastError,
							StartTimeMs:       sc.StartTimeMs,
							Enabled:           enabled,
							ReuseConversation: reuseConversation,
							WorkspaceURI:      primaryWS,
							WorkspaceURIs:     wsURIs,
							ProjectID:         projectID,
							AccessGrants:      grants,
						}
					}
				}
			}
		}
	}

	// 3. Collect events (merging local disk files + upstream GetSidecarEvents RPC) and enrich LastRunAt / NextRunAt
	now := time.Now()
	reqLang := resolveRequestUILang(r)
	rpcEventsBySID := make(map[string][]sidecarEventWithTS, len(schedulesMap))
	if port > 0 && p != nil && p.mediumClient != nil && len(schedulesMap) > 0 {
		var rpcMu sync.Mutex
		var wg sync.WaitGroup
		sem := make(chan struct{}, 4)
		for sid, sc := range schedulesMap {
			sid := sid
			name := sc.Name
			wg.Add(1)
			safeGo("automations.fetchSidecarEvents", func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				evCtx, cancel := context.WithTimeout(r.Context(), 1500*time.Millisecond)
				defer cancel()
				evs := p.fetchUpstreamSidecarEventsForLang(evCtx, port, token, sid, name, 20, reqLang)
				if len(evs) > 0 {
					rpcMu.Lock()
					rpcEventsBySID[sid] = evs
					rpcMu.Unlock()
				}
			})
		}
		wg.Wait()
	}

	allEvents := make([]AutomationEvent, 0)
	// Only report NextRunAt when the schedule is enabled and healthy (Antigravity 2.41 parity:
	// automations that failed to start or have an active error must not display a misleading next run time).
	for sid, sc := range schedulesMap {
		hasStartupErr := strings.TrimSpace(sc.LastError) != "" ||
			strings.EqualFold(sc.Status, "ERROR") ||
			strings.EqualFold(sc.Status, "FAILED") ||
			strings.EqualFold(sc.Status, "STOPPED")
		if sc.Enabled && !hasStartupErr {
			sc.NextRunAt = p.resolveNextRunAt(sid, sc.CronExpression, now)
		} else {
			sc.NextRunAt = ""
		}

		// Merge local disk events with upstream GetSidecarEvents RPC results so mismatched data
		// directories or --reuse-conversation / alternate payload shapes never drop run history.
		diskEvents := p.readLocalSidecarEventRecordsForLang(sid, sc.Name, 20, reqLang)
		events := mergeSidecarEventRecords(diskEvents, rpcEventsBySID[sid], 20)
		latestTS := ""
		if len(events) > 0 {
			latestTS = events[0].Timestamp
			// Latest event timestamp is LastRunAt
			sc.LastRunAt = latestTS
			allEvents = append(allEvents, events...)
		}
		if starting, startedAt := isAutomationStarting(sid, latestTS, now); starting {
			sc.Starting = true
			allEvents = append(allEvents, AutomationEvent{
				ID:         fmt.Sprintf("starting-%s-%d", sid, startedAt.UnixMilli()),
				ScheduleID: sid,
				SidecarID:  sid,
				RunStatus:  "starting",
				Status:     "starting",
				Timestamp:  startedAt.In(time.Local).Format("2006-01-02 15:04:05"),
				Message:    "Starting",
			})
		}
	}

	// Sort newest-first while guaranteeing every automation keeps its most recent runs
	// instead of letting a high-frequency (e.g. hourly) schedule evict daily/weekly history.
	allEvents = capAutomationEventsFairly(allEvents, 60, 5, 200)
	p.annotateAutomationEventsConversationExists(r.Context(), port, token, allEvents)

	// Resolve friendly projectName for schedules bound to a user project (skipping sidecar shadow projects)
	var projectNameByID map[string]string
	needsProjectLookup := false
	for _, sc := range schedulesMap {
		if strings.TrimSpace(sc.ProjectID) != "" {
			needsProjectLookup = true
			break
		}
	}
	if needsProjectLookup && p != nil {
		if projects, err := p.GetProjects(); err == nil && len(projects) > 0 {
			projectNameByID = make(map[string]string, len(projects))
			for _, pr := range projects {
				if pr.ID != "" {
					display := strings.TrimSpace(pr.Alias)
					if display == "" {
						display = strings.TrimSpace(pr.Name)
					}
					if display != "" {
						projectNameByID[pr.ID] = display
					}
				}
			}
		}
	}

	// Convert schedulesMap to slice and sort
	automations := make([]AutomationSchedule, 0, len(schedulesMap))
	for _, sc := range schedulesMap {
		if sc.ProjectID != "" && projectNameByID != nil {
			if pn := projectNameByID[sc.ProjectID]; pn != "" && !strings.EqualFold(pn, sc.ID) && !strings.EqualFold(pn, sc.Name) {
				sc.ProjectName = pn
			}
		}
		automations = append(automations, *sc)
	}
	sort.Slice(automations, func(i, j int) bool {
		return automations[i].Name < automations[j].Name
	})

	resp := AutomationsResponse{
		Automations: automations,
		Events:      allEvents,
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// HandleManageAutomation serves POST /gateway/automations/manage.
func (p *Proxy) HandleManageAutomation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
		return
	}

	var req struct {
		SidecarID    string `json:"sidecarId"`
		SidecarIDAlt string `json:"sidecar_id"`
		Name         string `json:"name"`
		Action       string `json:"action"` // "start", "stop", "restart", "run_now"
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	if req.SidecarID == "" {
		if req.SidecarIDAlt != "" {
			req.SidecarID = req.SidecarIDAlt
		} else {
			req.SidecarID = req.Name
		}
	}
	req.SidecarID = strings.TrimSpace(req.SidecarID)
	if req.SidecarID == "" {
		writeJSONError(w, "sidecarId cannot be empty", http.StatusBadRequest)
		return
	}
	if !isSafeSidecarID(req.SidecarID) {
		writeJSONError(w, "invalid sidecarId", http.StatusBadRequest)
		return
	}

	// Normalize action to upstream SIDECAR_ACTION enum
	mappedAction := "SIDECAR_ACTION_UNSPECIFIED"
	actionLower := strings.ToLower(strings.TrimSpace(req.Action))
	switch actionLower {
	case "start", "enable", "sidecar_action_enable":
		mappedAction = "SIDECAR_ACTION_ENABLE"
	case "stop", "disable", "sidecar_action_disable":
		mappedAction = "SIDECAR_ACTION_DISABLE"
	case "restart", "sidecar_action_restart":
		mappedAction = "SIDECAR_ACTION_RESTART"
	case "run_now", "run", "trigger", "execute", "sidecar_action_run_now":
		mappedAction = "SIDECAR_ACTION_RUN_NOW"
	default:
		writeJSONError(w, "unsupported action: "+req.Action, http.StatusBadRequest)
		return
	}

	// Upstream ManageSidecar RPC call (let language_server own config.json when online)
	port, token := p.ActiveUpstream()
	if p.insp != nil {
		if cur := p.insp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
			port = cur.Port
			token = cur.CSRFToken
		}
	}

	if port > 0 && p.mediumClient != nil {
		manageURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/ManageSidecar")
		bodyBytes, _ := json.Marshal(map[string]interface{}{
			"sidecarId": req.SidecarID,
			"action":    mappedAction,
		})
		upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, manageURL, bytes.NewReader(bodyBytes))
		if err != nil {
			slog.Warn("[Automations] failed to build ManageSidecar request", "sidecarId", req.SidecarID, "err", logx.SanitizeDiagnosticLine(err.Error()))
			writeJSONError(w, "failed to build upstream manage request", http.StatusInternalServerError)
			return
		}
		upReq.Header.Set("Content-Type", "application/json")
		upReq.Header.Set("Connect-Protocol-Version", "1")
		if token != "" {
			upReq.Header.Set("x-codeium-csrf-token", token)
		}

		resp, err := p.mediumClient.Do(upReq)
		if err != nil {
			slog.Warn("[Automations] ManageSidecar upstream call failed", "sidecarId", req.SidecarID, "action", mappedAction, "err", logx.SanitizeDiagnosticLine(err.Error()))
			writeJSONError(w, "upstream manage request failed", http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
			annotateUpstreamErrorHeader(w.Header(), resp.StatusCode, respBody)
			msg := extractConnectErrorMessage(respBody, fmt.Sprintf("upstream error (HTTP %d)", resp.StatusCode))
			writeJSONError(w, fmt.Sprintf("upstream error (HTTP %d): %s", resp.StatusCode, msg), resp.StatusCode)
			return
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	} else {
		switch mappedAction {
		case "SIDECAR_ACTION_ENABLE":
			_ = updateLocalSidecarEnabled(req.SidecarID, true)
		case "SIDECAR_ACTION_DISABLE":
			_ = updateLocalSidecarEnabled(req.SidecarID, false)
		case "SIDECAR_ACTION_RUN_NOW", "SIDECAR_ACTION_RESTART":
			writeJSONError(w, "upstream language_server unavailable for "+actionLower, http.StatusServiceUnavailable)
			return
		}
	}

	if mappedAction == "SIDECAR_ACTION_RUN_NOW" {
		noteAutomationStarting(req.SidecarID)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":    "ok",
		"sidecarId": req.SidecarID,
		"action":    req.Action,
		"starting":  mappedAction == "SIDECAR_ACTION_RUN_NOW",
	})
}

// HandleUpdateAutomation serves POST /gateway/automations/update.
// Updates title, description, cron expression, model, and/or prompt while preserving
// existing sidecar permissions, restart policy, and other flags.
func (p *Proxy) HandleUpdateAutomation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
		return
	}

	var req struct {
		SidecarID         string  `json:"sidecarId"`
		Name              *string `json:"name"`
		Description       *string `json:"description"`
		Cron              *string `json:"cron"`
		Model             *string `json:"model"`
		Prompt            *string `json:"prompt"`
		ProjectID         *string `json:"projectId"`
		ReuseConversation *bool   `json:"reuseConversation"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 512*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	sid := strings.TrimSpace(req.SidecarID)
	if !isSafeSidecarID(sid) {
		writeJSONError(w, "invalid sidecarId", http.StatusBadRequest)
		return
	}

	port, token := p.ActiveUpstream()
	if p.insp != nil {
		if cur := p.insp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
			port = cur.Port
			token = cur.CSRFToken
		}
	}

	hasConfigUpdate := req.Name != nil || req.Description != nil || req.Cron != nil || req.Model != nil || req.Prompt != nil || req.ReuseConversation != nil

	if hasConfigUpdate {
		// 1. Load existing sidecar config (prefer live GetSidecars to preserve all upstream proto fields)
		var cfgMap map[string]interface{}
		if port > 0 && p.mediumClient != nil {
			sidecarsURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetSidecars")
			if upReq, reqErr := http.NewRequestWithContext(r.Context(), http.MethodPost, sidecarsURL, strings.NewReader("{}")); reqErr == nil {
				upReq.Header.Set("Content-Type", "application/json")
				upReq.Header.Set("Connect-Protocol-Version", "1")
				if token != "" {
					upReq.Header.Set("x-codeium-csrf-token", token)
				}
				if res, err := p.mediumClient.Do(upReq); err == nil {
					defer res.Body.Close()
					if res.StatusCode == http.StatusOK {
						body, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
						var raw struct {
							Sidecars []struct {
								SidecarID string                 `json:"sidecarId"`
								ID        string                 `json:"id"`
								Config    map[string]interface{} `json:"config"`
							} `json:"sidecars"`
						}
						if json.Unmarshal(body, &raw) == nil {
							for _, sc := range raw.Sidecars {
								id := sc.SidecarID
								if id == "" {
									id = sc.ID
								}
								if id == sid && sc.Config != nil {
									cfgMap = sc.Config
									break
								}
							}
						}
					}
				}
			}
		}

		// Fallback to reading local sidecar.json
		var sidecarsAnchor, localPath string
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			sidecarsAnchor = filepath.Join(home, ".gemini", "config", "sidecars")
			localPath = filepath.Join(sidecarsAnchor, sid, "sidecar.json")
			if err := ensureNoSymlinkBelowAnchor(sidecarsAnchor, localPath); err != nil {
				slog.Warn("[Automations] rejected local automation path", "sidecarId", sid, "err", logx.SanitizeDiagnosticLine(err.Error()))
				writeJSONError(w, "invalid local automation path", http.StatusForbidden)
				return
			}
		}
		if cfgMap == nil && localPath != "" {
			if data, err := readLocalSidecarJSON(sidecarsAnchor, localPath); err == nil {
				var localMap map[string]interface{}
				if json.Unmarshal(data, &localMap) == nil {
					cfgMap = normalizeSidecarConfigToCamel(localMap)
				}
			}
		}
		if cfgMap == nil {
			writeJSONError(w, "automation not found: "+sid, http.StatusNotFound)
			return
		}

		// Extract current args slice
		var origArgs []string
		if rawArgs, ok := cfgMap["args"].([]interface{}); ok {
			for _, item := range rawArgs {
				if s, ok := item.(string); ok {
					origArgs = append(origArgs, s)
				}
			}
		}
		curParts := splitScheduleArgs(origArgs)
		curCron, curPrompt := curParts.cronPattern, curParts.prompt

		newCron := curCron
		if req.Cron != nil {
			newCron = strings.TrimSpace(*req.Cron)
		}
		newPrompt := curPrompt
		if req.Prompt != nil {
			newPrompt = strings.TrimSpace(*req.Prompt)
		}
		if newCron == "" {
			writeJSONError(w, "cron expression cannot be empty", http.StatusBadRequest)
			return
		}
		if req.Cron != nil {
			if err := validateAutomationCronExpr(newCron); err != nil {
				writeJSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
		} else if req.Model != nil || req.Prompt != nil || req.ReuseConversation != nil {
			// Guard against silently overwriting/corrupting an existing malformed schedule when saving other args fields.
			if err := validateAutomationCronExpr(newCron); err != nil {
				writeJSONError(w, "existing schedule has malformed cron expression; please fix cron before saving: "+err.Error(), http.StatusBadRequest)
				return
			}
		}
		isCustomCmd := len(origArgs) > 0 && !curParts.isAgentAPI && len(curParts.customCmdArgs) > 0
		if newPrompt == "" && !isCustomCmd {
			writeJSONError(w, "prompt cannot be empty", http.StatusBadRequest)
			return
		}

		if req.Name != nil {
			trimmedName := strings.TrimSpace(*req.Name)
			if trimmedName != "" {
				cfgMap["displayName"] = trimmedName
			}
		}
		if req.Description != nil {
			cfgMap["description"] = strings.TrimSpace(*req.Description)
		}
		if _, hasBuiltin := cfgMap["builtin"]; !hasBuiltin {
			cfgMap["builtin"] = "schedule"
		}
		if req.Cron != nil || req.Model != nil || req.Prompt != nil || req.ReuseConversation != nil {
			cfgMap["args"] = buildScheduleArgsWithReuse(origArgs, newCron, req.Model, newPrompt, req.ReuseConversation)
		}

		// 2. Persist via upstream ManageSidecar(SIDECAR_ACTION_UPDATE) when online
		if port > 0 && p.mediumClient != nil {
			manageURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/ManageSidecar")
			payload, _ := json.Marshal(map[string]interface{}{
				"sidecarId": sid,
				"action":    "SIDECAR_ACTION_UPDATE",
				"config":    cfgMap,
			})
			upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, manageURL, bytes.NewReader(payload))
			if err != nil {
				slog.Warn("[Automations] failed to build update request", "sidecarId", sid, "err", logx.SanitizeDiagnosticLine(err.Error()))
				writeJSONError(w, "failed to build upstream update request", http.StatusInternalServerError)
				return
			}
			upReq.Header.Set("Content-Type", "application/json")
			upReq.Header.Set("Connect-Protocol-Version", "1")
			if token != "" {
				upReq.Header.Set("x-codeium-csrf-token", token)
			}
			resp, err := p.mediumClient.Do(upReq)
			if err != nil {
				slog.Warn("[Automations] upstream update failed", "sidecarId", sid, "err", logx.SanitizeDiagnosticLine(err.Error()))
				writeJSONError(w, "upstream update failed", http.StatusBadGateway)
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
				annotateUpstreamErrorHeader(w.Header(), resp.StatusCode, respBody)
				msg := extractConnectErrorMessage(respBody, fmt.Sprintf("upstream error (HTTP %d)", resp.StatusCode))
				writeJSONError(w, fmt.Sprintf("upstream error (HTTP %d): %s", resp.StatusCode, msg), resp.StatusCode)
				return
			}
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		} else if localPath != "" {
			if sidecarsAnchor != "" {
				if err := ensureNoSymlinkBelowAnchor(sidecarsAnchor, localPath); err != nil {
					slog.Warn("[Automations] rejected local automation write path", "sidecarId", sid, "err", logx.SanitizeDiagnosticLine(err.Error()))
					writeJSONError(w, "invalid local automation path", http.StatusForbidden)
					return
				}
			}
			// Offline fallback: update sidecar.json in snake_case format atomically via CreateTemp + fsync.
			snakeMap := normalizeSidecarConfigToSnake(cfgMap)
			out, err := json.MarshalIndent(snakeMap, "", "  ")
			if err != nil {
				slog.Warn("[Automations] failed to marshal local sidecar.json", "sidecarId", sid, "err", logx.SanitizeDiagnosticLine(err.Error()))
				writeJSONError(w, "failed to encode automation configuration", http.StatusInternalServerError)
				return
			}
			if err := writeFileAtomicSync(localPath, append(out, '\n'), 0o600); err != nil {
				slog.Warn("[Automations] failed to write local sidecar.json", "sidecarId", sid, "err", logx.SanitizeDiagnosticLine(err.Error()))
				writeJSONError(w, "failed to save local automation configuration", http.StatusInternalServerError)
				return
			}
		}
	}

	// 3. Optional project binding update (mirrors Desktop setSidecarProject / SIDECAR_ACTION_SET_PROJECT)
	if req.ProjectID != nil {
		projID := strings.TrimSpace(*req.ProjectID)
		if port > 0 && p.mediumClient != nil {
			manageURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/ManageSidecar")
			payload, _ := json.Marshal(map[string]interface{}{
				"sidecarId": sid,
				"action":    "SIDECAR_ACTION_SET_PROJECT",
				"projectId": projID,
			})
			upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, manageURL, bytes.NewReader(payload))
			if err != nil {
				slog.Warn("[Automations] failed to build set-project request", "sidecarId", sid, "err", logx.SanitizeDiagnosticLine(err.Error()))
				writeJSONError(w, "failed to build upstream set project request", http.StatusInternalServerError)
				return
			}
			upReq.Header.Set("Content-Type", "application/json")
			upReq.Header.Set("Connect-Protocol-Version", "1")
			if token != "" {
				upReq.Header.Set("x-codeium-csrf-token", token)
			}
			resp, err := p.mediumClient.Do(upReq)
			if err != nil {
				slog.Warn("[Automations] upstream set project failed", "sidecarId", sid, "err", logx.SanitizeDiagnosticLine(err.Error()))
				writeJSONError(w, "upstream set project failed", http.StatusBadGateway)
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
				annotateUpstreamErrorHeader(w.Header(), resp.StatusCode, respBody)
				msg := extractConnectErrorMessage(respBody, fmt.Sprintf("upstream error (HTTP %d)", resp.StatusCode))
				writeJSONError(w, fmt.Sprintf("upstream error (HTTP %d): %s", resp.StatusCode, msg), resp.StatusCode)
				return
			}
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		} else {
			if err := updateLocalSidecarProject(sid, projID); err != nil {
				slog.Warn("[Automations] failed to update local projectId", "sidecarId", sid, "err", logx.SanitizeDiagnosticLine(err.Error()))
				writeJSONError(w, "failed to update local projectId", http.StatusInternalServerError)
				return
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":        true,
		"sidecarId": sid,
	})
}

func normalizeSidecarConfigToCamel(src map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(src))
	for k, v := range src {
		switch k {
		case "display_name":
			out["displayName"] = v
		case "restart_policy":
			out["restartPolicy"] = v
		case "agent_permissions":
			if pm, ok := v.(map[string]interface{}); ok {
				permOut := make(map[string]interface{}, len(pm))
				for pk, pv := range pm {
					switch pk {
					case "workspace_uris":
						permOut["workspaceUris"] = pv
					case "access_grants":
						permOut["accessGrants"] = pv
					default:
						permOut[pk] = pv
					}
				}
				out["agentPermissions"] = permOut
			} else {
				out["agentPermissions"] = v
			}
		default:
			out[k] = v
		}
	}
	return out
}

func normalizeSidecarConfigToSnake(src map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(src))
	for k, v := range src {
		switch k {
		case "displayName":
			out["display_name"] = v
		case "restartPolicy":
			out["restart_policy"] = v
		case "agentPermissions":
			if pm, ok := v.(map[string]interface{}); ok {
				permOut := make(map[string]interface{}, len(pm))
				for pk, pv := range pm {
					switch pk {
					case "workspaceUris":
						permOut["workspace_uris"] = pv
					case "accessGrants":
						permOut["access_grants"] = pv
					default:
						permOut[pk] = pv
					}
				}
				out["agent_permissions"] = permOut
			} else {
				out["agent_permissions"] = v
			}
		default:
			out[k] = v
		}
	}
	return out
}

// HandleGetAutomationLogs serves GET /gateway/automations/logs?sidecarId=<id>&tail=200&file=sidecar.log.
func (p *Proxy) HandleGetAutomationLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
		return
	}
	sid := strings.TrimSpace(r.URL.Query().Get("sidecarId"))
	if !isSafeSidecarID(sid) {
		writeJSONError(w, "invalid sidecarId", http.StatusBadRequest)
		return
	}

	tailLines := 200
	if rawTail := strings.TrimSpace(r.URL.Query().Get("tail")); rawTail != "" {
		if n, err := strconv.Atoi(rawTail); err == nil && n > 0 {
			if n > 1000 {
				n = 1000
			}
			tailLines = n
		}
	}

	reqFile := strings.TrimSpace(r.URL.Query().Get("file"))
	if reqFile == "" {
		reqFile = "sidecar.log"
	}
	if !isSafeLogFilename(reqFile) {
		writeJSONError(w, "invalid log filename", http.StatusBadRequest)
		return
	}

	logsDir := p.resolveAntigravitySubPath("sidecar_data", sid, "logs")
	agDir := matchingAntigravityAnchor(p.antigravityHomeCandidatesFresh(), logsDir)
	if logsDir == "" {
		writeJSONError(w, "cannot determine user home", http.StatusInternalServerError)
		return
	}
	if agDir == "" {
		writeJSONError(w, "access restricted", http.StatusForbidden)
		return
	}
	if err := ensureNoSymlinkBelowAnchor(agDir, logsDir); err != nil {
		writeJSONError(w, "access restricted", http.StatusForbidden)
		return
	}

	var files []string
	if entries, err := os.ReadDir(logsDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && e.Type()&os.ModeSymlink == 0 {
				files = append(files, e.Name())
			}
		}
		sort.Strings(files)
	}

	logPath := filepath.Join(logsDir, reqFile)
	if err := ensureNoSymlinkBelowAnchor(agDir, logPath); err != nil {
		writeJSONError(w, "access restricted", http.StatusForbidden)
		return
	}
	resolvedLogsDir, _ := filepath.EvalSymlinks(logsDir)
	if resolvedLogsDir == "" {
		resolvedLogsDir = filepath.Clean(logsDir)
	}
	content := ""
	truncated := false
	const maxLogTailBytes = 512 * 1024
	if tailStr, _, tailTrunc, err := readLogFileTailWithValidator(logPath, maxLogTailBytes, func(finalPath string) bool {
		return isPathUnderDirForOS(runtime.GOOS, finalPath, resolvedLogsDir) && IsSafeReadableFilePath(finalPath)
	}); err == nil {
		truncated = tailTrunc
		lines := strings.Split(strings.TrimRight(tailStr, "\n"), "\n")
		if len(lines) > tailLines {
			lines = lines[len(lines)-tailLines:]
			truncated = true
		}
		content = strings.Join(lines, "\n")
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"sidecarId": sid,
		"filename":  reqFile,
		"files":     files,
		"logs":      content,
		"truncated": truncated,
	})
}

// --- Helper Functions for Local Disk Reading & Synchronization ---

// readLocalSidecars scans ~/.gemini/config/sidecars/ for schedule sidecars.
func readLocalSidecars() map[string]*AutomationSchedule {
	result := make(map[string]*AutomationSchedule)

	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return result
	}

	configDir := filepath.Join(home, ".gemini", "config")
	sidecarsDir := filepath.Join(configDir, "sidecars")
	configJSONPath := filepath.Join(configDir, "config.json")

	// Read config.json to check enabled status & projectId
	enabledMap := make(map[string]bool)
	projectIDMap := make(map[string]string)
	if data, err := os.ReadFile(configJSONPath); err == nil {
		var cfg struct {
			Sidecars map[string]struct {
				Enabled   *bool  `json:"enabled"`
				ProjectID string `json:"projectId"`
			} `json:"sidecars"`
		}
		if json.Unmarshal(data, &cfg) == nil {
			for k, v := range cfg.Sidecars {
				if v.Enabled != nil {
					enabledMap[k] = *v.Enabled
				}
				if v.ProjectID != "" {
					projectIDMap[k] = v.ProjectID
				}
			}
		}
	}

	entries, err := os.ReadDir(sidecarsDir)
	if err != nil {
		return result
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		sid := entry.Name()
		if !isSafeSidecarID(sid) {
			continue
		}
		sidecarJSONPath := filepath.Join(sidecarsDir, sid, "sidecar.json")
		scBytes, err := readLocalSidecarJSON(sidecarsDir, sidecarJSONPath)
		if err != nil {
			continue
		}

		var sc struct {
			Builtin          string   `json:"builtin"`
			Args             []string `json:"args"`
			DisplayName      string   `json:"display_name"`
			DisplayNameAlt   string   `json:"displayName"`
			Description      string   `json:"description"`
			AgentPermissions *struct {
				WorkspaceURIs    []string `json:"workspace_uris"`
				WorkspaceURIsAlt []string `json:"workspaceUris"`
				AccessGrants     []string `json:"access_grants"`
				AccessGrantsAlt  []string `json:"accessGrants"`
			} `json:"agent_permissions"`
			AgentPermissionsAlt *struct {
				WorkspaceURIs []string `json:"workspaceUris"`
				AccessGrants  []string `json:"accessGrants"`
			} `json:"agentPermissions"`
		}
		if json.Unmarshal(scBytes, &sc) != nil {
			continue
		}

		parsedArgs := splitScheduleArgs(sc.Args)
		if sc.Builtin != "schedule" && !strings.Contains(strings.ToLower(sid), "schedule") {
			if !parsedArgs.isAgentAPI {
				continue
			}
		}

		cron, tz, model, prompt := parsedArgs.cronPattern, parsedArgs.timeZone, parsedArgs.model, parsedArgs.prompt
		reuseConversation := parsedArgs.reuseConversation

		name := sc.DisplayName
		if name == "" {
			name = sc.DisplayNameAlt
		}
		if name == "" {
			name = sid
		}

		enabled := true
		if en, ok := enabledMap[sid]; ok {
			enabled = en
		}

		status := "STOPPED"
		if enabled {
			status = "READY"
		}

		var wsURIs, grants []string
		if sc.AgentPermissions != nil {
			wsURIs = sc.AgentPermissions.WorkspaceURIs
			if len(wsURIs) == 0 {
				wsURIs = sc.AgentPermissions.WorkspaceURIsAlt
			}
			grants = sc.AgentPermissions.AccessGrants
			if len(grants) == 0 {
				grants = sc.AgentPermissions.AccessGrantsAlt
			}
		} else if sc.AgentPermissionsAlt != nil {
			wsURIs = sc.AgentPermissionsAlt.WorkspaceURIs
			grants = sc.AgentPermissionsAlt.AccessGrants
		}
		primaryWS := ""
		if len(wsURIs) > 0 {
			primaryWS = wsURIs[0]
		}

		result[sid] = &AutomationSchedule{
			ID:                sid,
			Name:              name,
			Description:       sc.Description,
			Status:            status,
			CronExpression:    cron,
			TimeZone:          tz,
			Model:             model,
			Prompt:            prompt,
			Enabled:           enabled,
			ReuseConversation: reuseConversation,
			WorkspaceURI:      primaryWS,
			WorkspaceURIs:     wsURIs,
			ProjectID:         projectIDMap[sid],
			AccessGrants:      grants,
		}
	}

	return result
}

type sidecarEventWithTS struct {
	event AutomationEvent
	tsMs  int64
}

func parseSidecarTimestampMs(raw json.RawMessage) int64 {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return 0
	}
	if strings.HasPrefix(trimmed, `"`) {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			if ms, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil && ms > 0 {
				return ms
			}
		}
		return 0
	}
	if ms, err := strconv.ParseInt(trimmed, 10, 64); err == nil && ms > 0 {
		return ms
	}
	if f, err := strconv.ParseFloat(trimmed, 64); err == nil && f > 0 {
		return int64(f)
	}
	return 0
}

func extractConvAndPromptFromObj(raw json.RawMessage) (convID, prompt string) {
	if len(raw) == 0 {
		return "", ""
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil || len(obj) == 0 {
		return "", ""
	}
	readStr := func(keys ...string) string {
		for _, k := range keys {
			v, ok := obj[k]
			if !ok || len(v) == 0 {
				continue
			}
			var s string
			if json.Unmarshal(v, &s) == nil {
				if trimmed := strings.TrimSpace(s); trimmed != "" {
					return trimmed
				}
			}
		}
		return ""
	}
	convID = readStr("conversationId", "conversation_id", "cascadeId", "cascade_id")
	prompt = readStr("prompt", "message", "text")
	return convID, prompt
}

// extractSidecarEventPayload extracts (conversationId, prompt) from a sidecar event payload map,
// supporting standard newConversation events as well as --reuse-conversation / sendMessage /
// snake_case / future oneof payload shapes.
func extractSidecarEventPayload(payload map[string]json.RawMessage) (convID, prompt string) {
	if len(payload) == 0 {
		return "", ""
	}
	preferredKeys := []string{
		"newConversation", "new_conversation",
		"reuseConversation", "reuse_conversation",
		"continueConversation", "continue_conversation",
		"sendMessage", "send_message",
		"conversationMessage", "conversation_message",
		"appendMessage", "append_message",
		"conversation",
	}
	for _, k := range preferredKeys {
		if raw, ok := payload[k]; ok {
			c, p := extractConvAndPromptFromObj(raw)
			if convID == "" && c != "" {
				convID = c
			}
			if prompt == "" && p != "" {
				prompt = p
			}
			if convID != "" && prompt != "" {
				return convID, prompt
			}
		}
	}
	// Top-level payload fallback (e.g. flat {"conversationId":"...","prompt":"..."}).
	if rawPayload, err := json.Marshal(payload); err == nil {
		c, p := extractConvAndPromptFromObj(rawPayload)
		if convID == "" && c != "" {
			convID = c
		}
		if prompt == "" && p != "" {
			prompt = p
		}
		if convID != "" && prompt != "" {
			return convID, prompt
		}
	}
	// Deterministic fallback across any other nested object in payload.
	keys := make([]string, 0, len(payload))
	for k := range payload {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		c, p := extractConvAndPromptFromObj(payload[k])
		if convID == "" && c != "" {
			convID = c
		}
		if prompt == "" && p != "" {
			prompt = p
		}
		if convID != "" && prompt != "" {
			return convID, prompt
		}
	}
	return convID, prompt
}

func parseSidecarEventRecord(id, sidecarID, friendlyName string, fallbackTime time.Time, data []byte, resolvedLang string) (sidecarEventWithTS, bool) {
	var raw struct {
		TimestampMs    json.RawMessage            `json:"timestampMs"`
		TimestampMsAlt json.RawMessage            `json:"timestamp_ms"`
		Error          string                     `json:"error"`
		Payload        map[string]json.RawMessage `json:"payload"`
		ConversationID string                     `json:"conversationId"`
		ConvIDAlt      string                     `json:"conversation_id"`
	}
	if json.Unmarshal(data, &raw) != nil {
		return sidecarEventWithTS{}, false
	}

	tsMs := parseSidecarTimestampMs(raw.TimestampMs)
	if tsMs == 0 {
		tsMs = parseSidecarTimestampMs(raw.TimestampMsAlt)
	}
	tsStr := ""
	if tsMs > 0 {
		tsStr = time.UnixMilli(tsMs).In(time.Local).Format("2006-01-02 15:04:05")
	} else if !fallbackTime.IsZero() {
		tsMs = fallbackTime.UnixMilli()
		tsStr = fallbackTime.In(time.Local).Format("2006-01-02 15:04:05")
	}

	convID, prompt := extractSidecarEventPayload(raw.Payload)
	if convID == "" {
		convID = strings.TrimSpace(raw.ConversationID)
		if convID == "" {
			convID = strings.TrimSpace(raw.ConvIDAlt)
		}
	}

	status := "success"
	msg := i18n.CatFor(resolvedLang, "proxy.automations.automation_completed")
	if strings.TrimSpace(raw.Error) != "" {
		status = "error"
		msg = raw.Error
	} else if prompt != "" {
		msg = prompt
		if len([]rune(msg)) > 100 {
			msg = string([]rune(msg)[:97]) + "..."
		}
	}

	evID := strings.TrimSpace(id)
	if evID == "" {
		if convID != "" {
			evID = fmt.Sprintf("rpc-%s-%d-%s", sidecarID, tsMs, convID)
		} else {
			evID = fmt.Sprintf("rpc-%s-%d", sidecarID, tsMs)
		}
	}

	return sidecarEventWithTS{
		tsMs: tsMs,
		event: AutomationEvent{
			ID:             evID,
			ScheduleID:     friendlyName,
			SidecarID:      sidecarID,
			ConversationID: convID,
			Timestamp:      tsStr,
			Status:         status,
			Message:        msg,
		},
	}, true
}

// readLocalSidecarEvents scans sidecar_data/<sidecarID>/events/ under the resolved Antigravity data dir.
func readLocalSidecarEvents(sidecarID, displayName string, limit int) []AutomationEvent {
	return readLocalSidecarEventsForLang(sidecarID, displayName, limit, i18n.GetLang())
}

func readLocalSidecarEventsForLang(sidecarID, displayName string, limit int, lang string) []AutomationEvent {
	recs := readLocalSidecarEventRecordsForLang(sidecarID, displayName, limit, lang)
	out := make([]AutomationEvent, 0, len(recs))
	for _, r := range recs {
		out = append(out, r.event)
	}
	return out
}

func matchingAntigravityAnchor(candidates []string, target string) string {
	if target == "" {
		return ""
	}
	cleanTarget := filepath.Clean(target)
	for _, cand := range candidates {
		cand = strings.TrimSpace(cand)
		if cand == "" {
			continue
		}
		cleanCand := filepath.Clean(cand)
		if isPathUnderDirForOS(runtime.GOOS, cleanTarget, cleanCand) {
			return cleanCand
		}
	}
	return ""
}

const maxSidecarEventFileBytes = 256 * 1024

func readLocalSidecarEventRecordsForLang(sidecarID, displayName string, limit int, lang string) []sidecarEventWithTS {
	if !isSafeSidecarID(sidecarID) {
		return make([]sidecarEventWithTS, 0)
	}
	eventsDir := resolveAntigravitySubPath("sidecar_data", sidecarID, "events")
	anchor := matchingAntigravityAnchor(antigravityHomeCandidates(), eventsDir)
	if anchor == "" || ensureNoSymlinkBelowAnchor(anchor, eventsDir) != nil {
		return make([]sidecarEventWithTS, 0)
	}
	return readLocalSidecarEventRecordsInDirForLang(eventsDir, sidecarID, displayName, limit, lang)
}

func (p *Proxy) readLocalSidecarEventRecordsForLang(sidecarID, displayName string, limit int, lang string) []sidecarEventWithTS {
	if !isSafeSidecarID(sidecarID) {
		return make([]sidecarEventWithTS, 0)
	}
	eventsDir := p.resolveAntigravitySubPath("sidecar_data", sidecarID, "events")
	anchor := matchingAntigravityAnchor(p.antigravityHomeCandidatesFresh(), eventsDir)
	if anchor == "" || ensureNoSymlinkBelowAnchor(anchor, eventsDir) != nil {
		return make([]sidecarEventWithTS, 0)
	}
	return readLocalSidecarEventRecordsInDirForLang(eventsDir, sidecarID, displayName, limit, lang)
}

func readLocalSidecarEventRecordsInDirForLang(eventsDir, sidecarID, displayName string, limit int, lang string) []sidecarEventWithTS {
	resolvedLang := i18n.ResolveLang(lang)
	events := make([]sidecarEventWithTS, 0)
	if eventsDir == "" {
		return events
	}
	if fi, err := os.Lstat(eventsDir); err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return events
	}
	entries, err := os.ReadDir(eventsDir)
	if err != nil {
		return events
	}

	// Filter and sort entries by filename descending (filenames start with YYYYMMDD_HHMMSS)
	var jsonFiles []os.DirEntry
	for _, e := range entries {
		if !e.IsDir() && e.Type()&os.ModeSymlink == 0 && strings.HasSuffix(e.Name(), ".json") {
			jsonFiles = append(jsonFiles, e)
		}
	}

	sort.Slice(jsonFiles, func(i, j int) bool {
		return jsonFiles[i].Name() > jsonFiles[j].Name()
	})

	if limit > 0 && len(jsonFiles) > limit {
		jsonFiles = jsonFiles[:limit]
	}

	friendlyName := displayName
	if friendlyName == "" {
		friendlyName = sidecarID
	}

	resolvedEventsDir, err := filepath.EvalSymlinks(eventsDir)
	if err != nil || resolvedEventsDir == "" {
		resolvedEventsDir = filepath.Clean(eventsDir)
	}

	for _, f := range jsonFiles {
		filePath := filepath.Join(eventsDir, f.Name())
		data, err := readRegularFileLimitedNoFollowWithValidator(filePath, maxSidecarEventFileBytes, func(finalPath string) bool {
			return isPathUnderDirForOS(runtime.GOOS, finalPath, resolvedEventsDir)
		})
		if err != nil {
			continue
		}
		var fallbackTime time.Time
		if info, err := f.Info(); err == nil {
			fallbackTime = info.ModTime()
		}
		rec, ok := parseSidecarEventRecord(f.Name(), sidecarID, friendlyName, fallbackTime, data, resolvedLang)
		if !ok {
			continue
		}
		events = append(events, rec)
	}

	return events
}

// fetchUpstreamSidecarEventsForLang queries upstream LanguageServerService/GetSidecarEvents
// so mobile clients still see automation run history when local disk paths differ from the
// running language_server or disk writes lag behind RPC state.
func (p *Proxy) fetchUpstreamSidecarEventsForLang(ctx context.Context, port int, token, sidecarID, displayName string, limit int, lang string) []sidecarEventWithTS {
	if p == nil || p.mediumClient == nil || port <= 0 || strings.TrimSpace(sidecarID) == "" {
		return nil
	}
	payload, err := json.Marshal(map[string]string{"sidecarId": sidecarID})
	if err != nil {
		return nil
	}
	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetSidecarEvents")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	res, err := p.mediumClient.Do(req)
	if err != nil || res == nil {
		return nil
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 4*1024*1024))
	if err != nil || len(body) == 0 {
		return nil
	}
	var env struct {
		Events []json.RawMessage `json:"events"`
	}
	if json.Unmarshal(body, &env) != nil || len(env.Events) == 0 {
		return nil
	}

	resolvedLang := i18n.ResolveLang(lang)
	friendlyName := displayName
	if friendlyName == "" {
		friendlyName = sidecarID
	}
	records := make([]sidecarEventWithTS, 0, len(env.Events))
	for _, rawEv := range env.Events {
		rec, ok := parseSidecarEventRecord("", sidecarID, friendlyName, time.Time{}, rawEv, resolvedLang)
		if ok {
			records = append(records, rec)
		}
	}
	// Upstream GetSidecarEvents returns events in ascending chronological order; sort newest-first.
	sort.SliceStable(records, func(i, j int) bool {
		if records[i].tsMs != records[j].tsMs {
			return records[i].tsMs > records[j].tsMs
		}
		return records[i].event.Timestamp > records[j].event.Timestamp
	})
	if limit > 0 && len(records) > limit {
		records = records[:limit]
	}
	return records
}

func mergeSidecarEventRecords(diskEvents, rpcEvents []sidecarEventWithTS, limit int) []AutomationEvent {
	merged := make([]sidecarEventWithTS, 0, len(diskEvents)+len(rpcEvents))
	merged = append(merged, diskEvents...)

	findMatch := func(cand sidecarEventWithTS) int {
		for i := range merged {
			cur := merged[i]
			if cand.tsMs > 0 && cur.tsMs == cand.tsMs {
				if cand.event.ConversationID == cur.event.ConversationID ||
					cand.event.ConversationID == "" ||
					cur.event.ConversationID == "" {
					return i
				}
			}
			if cand.tsMs == 0 && cur.tsMs == 0 &&
				cand.event.Timestamp == cur.event.Timestamp &&
				cand.event.ConversationID == cur.event.ConversationID &&
				cand.event.Message == cur.event.Message {
				return i
			}
		}
		return -1
	}

	for _, rpcRec := range rpcEvents {
		if idx := findMatch(rpcRec); idx >= 0 {
			if merged[idx].event.ConversationID == "" && rpcRec.event.ConversationID != "" {
				merged[idx].event.ConversationID = rpcRec.event.ConversationID
			}
			if merged[idx].event.Status != "error" && rpcRec.event.Status == "error" {
				merged[idx].event.Status = rpcRec.event.Status
				merged[idx].event.Message = rpcRec.event.Message
			}
			continue
		}
		merged = append(merged, rpcRec)
	}

	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].tsMs != merged[j].tsMs {
			return merged[i].tsMs > merged[j].tsMs
		}
		if merged[i].event.Timestamp != merged[j].event.Timestamp {
			return merged[i].event.Timestamp > merged[j].event.Timestamp
		}
		return merged[i].event.ID > merged[j].event.ID
	})
	if limit > 0 && len(merged) > limit {
		merged = merged[:limit]
	}
	out := make([]AutomationEvent, 0, len(merged))
	for _, r := range merged {
		out = append(out, r.event)
	}
	return out
}

// capAutomationEventsFairly sorts events newest-first and retains at least minPerSidecar recent
// runs per automation before filling the remaining global budget (up to maxCap), preventing
// high-frequency schedules from evicting daily/weekly automation runs.
func capAutomationEventsFairly(events []AutomationEvent, globalCap, minPerSidecar, maxCap int) []AutomationEvent {
	if len(events) == 0 {
		return events
	}
	sort.SliceStable(events, func(i, j int) bool {
		return events[i].Timestamp > events[j].Timestamp
	})

	sidecarKey := func(ev AutomationEvent) string {
		if s := strings.TrimSpace(ev.SidecarID); s != "" {
			return s
		}
		return strings.TrimSpace(ev.ScheduleID)
	}

	distinctSidecars := make(map[string]struct{})
	for _, ev := range events {
		distinctSidecars[sidecarKey(ev)] = struct{}{}
	}
	effectiveCap := globalCap
	if floorTotal := len(distinctSidecars) * minPerSidecar; floorTotal > effectiveCap {
		effectiveCap = floorTotal
	}
	if maxCap > 0 && effectiveCap > maxCap {
		effectiveCap = maxCap
	}
	if effectiveCap <= 0 || len(events) <= effectiveCap {
		return events
	}

	perCount := make(map[string]int, len(distinctSidecars))
	selected := make([]AutomationEvent, 0, effectiveCap)
	overflow := make([]AutomationEvent, 0, len(events))

	for _, ev := range events {
		k := sidecarKey(ev)
		if ev.Status == "starting" || perCount[k] < minPerSidecar {
			selected = append(selected, ev)
			if ev.Status != "starting" {
				perCount[k]++
			}
		} else {
			overflow = append(overflow, ev)
		}
	}
	if len(selected) > effectiveCap {
		selected = selected[:effectiveCap]
	} else {
		for _, ev := range overflow {
			if len(selected) >= effectiveCap {
				break
			}
			selected = append(selected, ev)
		}
	}
	sort.SliceStable(selected, func(i, j int) bool {
		return selected[i].Timestamp > selected[j].Timestamp
	})
	return selected
}

// annotateAutomationEventsConversationExists populates ConversationExists on each event that
// references a conversationId so clients can warn instead of opening a deleted ("void") session.
func (p *Proxy) annotateAutomationEventsConversationExists(ctx context.Context, port int, token string, events []AutomationEvent) {
	hasConvID := false
	for i := range events {
		if strings.TrimSpace(events[i].ConversationID) != "" {
			hasConvID = true
			break
		}
	}
	if !hasConvID {
		return
	}

	loadedConvDirs := loadExistingDiskConvDirs(p.antigravityHomeCandidates())
	hasDiskConvDir := len(loadedConvDirs) > 0

	var idx *allTrajectoriesParsed
	if port > 0 && p != nil && p.mediumClient != nil {
		checkCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		idx, _ = p.fetchAllTrajectoriesIndex(checkCtx, port, token)
		cancel()
	}

	upstreamMatchesDisk := false
	if idx != nil && hasDiskConvDir {
		for id := range idx.sigByID {
			if diskConvDirsContain(loadedConvDirs, id) {
				upstreamMatchesDisk = true
				break
			}
		}
	}

	now := time.Now()
	for i := range events {
		// Default runStatus based on recorded event status
		if events[i].Status == "error" {
			events[i].RunStatus = "failed"
		} else if events[i].RunStatus == "" {
			events[i].RunStatus = "ok"
		}

		cid := strings.TrimSpace(events[i].ConversationID)
		if cid == "" {
			continue
		}

		// Enrich live conversation title & run status (matching Desktop qzd)
		if idx != nil {
			if live, ok := idx.liveByID[cid]; ok {
				if t := strings.TrimSpace(live.Title); t != "" {
					events[i].ConversationTitle = t
				}
				if events[i].Status != "error" {
					switch {
					case live.WaitingSteps > 0:
						events[i].RunStatus = "needs_input"
					case live.Status == "CASCADE_RUN_STATUS_RUNNING" ||
						live.Status == "CASCADE_RUN_STATUS_BUSY" ||
						live.Status == "CASCADE_RUN_STATUS_CANCELING":
						events[i].RunStatus = "running"
					case live.Status == "CASCADE_RUN_STATUS_ERROR":
						events[i].RunStatus = "failed"
					default:
						events[i].RunStatus = "ok"
					}
				}
			}
		}

		// 1. Explicitly deleted via gateway tombstone.
		if IsDeletedCascade(cid) {
			exists := false
			events[i].ConversationExists = &exists
			continue
		}

		// 2. Persisted conversation file (.db / .pb) still exists on disk.
		if hasDiskConvDir {
			if diskConvDirsContain(loadedConvDirs, cid) {
				exists := true
				events[i].ConversationExists = &exists
				continue
			}
			if existsNow, hitDir := hasBackingConversationInAnyDir(loadedConvDirs, cid); existsNow {
				invalidateCachedDiskConvIDs(hitDir)
				exists := true
				events[i].ConversationExists = &exists
				continue
			}
		}

		// 3. Cross-check live upstream trajectories snapshot when available.
		if idx != nil {
			live, inUpstream := idx.liveByID[cid]
			if !inUpstream {
				_, inUpstream = idx.sigByID[cid]
			}
			if !inUpstream {
				exists := false
				events[i].ConversationExists = &exists
				continue
			}

			// Present in upstream memory but absent from disk. Keep true if disk isn't
			// authoritative for this upstream (unless brain/<id> delete residue exists), or if the
			// session is actively running, empty draft, or within the grace window.
			diskAuthoritative := hasDiskConvDir && upstreamMatchesDisk
			if hasDiskConvDir && !upstreamMatchesDisk {
				for _, d := range loadedConvDirs {
					if _, err := os.Stat(filepath.Join(d.agDir, "brain", cid)); err == nil {
						diskAuthoritative = true
						break
					}
				}
			}
			if !diskAuthoritative || live.Status == "CASCADE_RUN_STATUS_RUNNING" || live.StepCount <= 0 {
				exists := true
				events[i].ConversationExists = &exists
				continue
			}
			if evTime, err := time.ParseInLocation("2006-01-02 15:04:05", events[i].Timestamp, time.Local); err == nil {
				if now.Sub(evTime) < deletedZombieGracePeriod {
					exists := true
					events[i].ConversationExists = &exists
					continue
				}
			}
			exists := false
			events[i].ConversationExists = &exists
			continue
		}

		// 4. Upstream unavailable: fall back to local conversations directory when present.
		if hasDiskConvDir {
			exists := false
			events[i].ConversationExists = &exists
		}
	}
}

var nextRunRegex = regexp.MustCompile(`\(at\s+(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})\s+UTC\)`)

// resolveNextRunAt returns the formatted local next-run timestamp for an enabled schedule.
// It matches Antigravity desktop's semantics by computing the next future cron slot directly
// from cronExpr (avoiding past nominal slots emitted in sidecar.log during jitter windows or
// stale log entries after editing a schedule). If cronExpr cannot be parsed, it falls back
// to sidecar.log only when the logged timestamp is still in the future.
func resolveNextRunAt(sidecarID, cronExpr string, now time.Time) string {
	if !isSafeSidecarID(sidecarID) {
		return resolveNextRunAtFromLogPath("", cronExpr, now)
	}
	return resolveNextRunAtFromLogPath(resolveAntigravitySubPath("sidecar_data", sidecarID, "logs", "sidecar.log"), cronExpr, now)
}

func (p *Proxy) resolveNextRunAt(sidecarID, cronExpr string, now time.Time) string {
	if !isSafeSidecarID(sidecarID) {
		return resolveNextRunAtFromLogPath("", cronExpr, now)
	}
	return resolveNextRunAtFromLogPath(p.resolveAntigravitySubPath("sidecar_data", sidecarID, "logs", "sidecar.log"), cronExpr, now)
}

func resolveNextRunAtFromLogPath(logPath, cronExpr string, now time.Time) string {
	if next, ok := computeNextRunFromCron(cronExpr, now); ok {
		return next.In(time.Local).Format("2006-01-02 15:04:05")
	}
	if t, ok := extractNextRunFromLogPathTime(logPath); ok && t.After(now) {
		return t.In(time.Local).Format("2006-01-02 15:04:05")
	}
	return ""
}

// extractNextRunFromLog searches ~/.gemini/antigravity/sidecar_data/<sidecarID>/logs/sidecar.log
// for the latest "Next execution scheduled ... (at YYYY-MM-DD HH:MM:SS UTC)" line in the current run.
func extractNextRunFromLog(sidecarID string) string {
	if t, ok := extractNextRunFromLogTime(sidecarID); ok {
		return t.In(time.Local).Format("2006-01-02 15:04:05")
	}
	return ""
}

func extractNextRunFromLogTime(sidecarID string) (time.Time, bool) {
	if !isSafeSidecarID(sidecarID) {
		return time.Time{}, false
	}
	return extractNextRunFromLogPathTime(resolveAntigravitySubPath("sidecar_data", sidecarID, "logs", "sidecar.log"))
}

func extractNextRunFromLogPathTime(logPath string) (time.Time, bool) {
	if logPath == "" {
		return time.Time{}, false
	}
	tailStr, _, _, err := readLogFileTail(logPath, 128*1024)
	if err != nil || tailStr == "" {
		return time.Time{}, false
	}

	lines := strings.Split(tailStr, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		if strings.Contains(line, "Next execution scheduled") {
			matches := nextRunRegex.FindStringSubmatch(line)
			if len(matches) > 1 {
				if t, err := time.Parse("2006-01-02 15:04:05", matches[1]); err == nil {
					return t, true
				}
			}
		}
		// Stop at the start banner of the current sidecar launch so stale schedules
		// from previous launches / previous cron expressions are never reused.
		if strings.HasPrefix(line, "=== sidecar ") && strings.Contains(line, " started at ") {
			break
		}
	}
	return time.Time{}, false
}

var cronMonthNames = map[string]int{
	"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4, "MAY": 5, "JUN": 6,
	"JUL": 7, "AUG": 8, "SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12,
}

var cronDowNames = map[string]int{
	"SUN": 0, "MON": 1, "TUE": 2, "WED": 3, "THU": 4, "FRI": 5, "SAT": 6,
}

// validateAutomationCronExpr rejects flag-like (leading '-') and syntactically invalid cron
// expressions before writing schedule args so splitScheduleArgs never misparses them as CLI flags.
func validateAutomationCronExpr(cronExpr string) error {
	expr := strings.TrimSpace(cronExpr)
	if expr == "" {
		return fmt.Errorf("cron expression cannot be empty")
	}
	if strings.HasPrefix(expr, "-") {
		return fmt.Errorf("invalid cron expression: must not start with '-'")
	}
	if strings.ContainsAny(expr, "\r\n\x00") {
		return fmt.Errorf("invalid cron expression: contains control characters")
	}
	if _, ok := computeNextRunFromCron(expr, time.Now()); !ok {
		return fmt.Errorf("invalid cron expression: %q", expr)
	}
	return nil
}

// computeNextRunFromCron computes the next future execution time strictly after now
// for a standard 5-field cron expression (with optional CRON_TZ=/TZ= prefix or @descriptors),
// matching robfig/cron / Antigravity desktop semantics.
func computeNextRunFromCron(cronExpr string, now time.Time) (time.Time, bool) {
	expr := strings.TrimSpace(cronExpr)
	if expr == "" {
		return time.Time{}, false
	}

	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	if m := cronTZPrefixRe.FindStringSubmatch(expr); len(m) == 3 {
		tzLoc, err := time.LoadLocation(m[1])
		if err != nil {
			return time.Time{}, false
		}
		loc = tzLoc
		expr = strings.TrimSpace(m[2])
	}

	if strings.HasPrefix(expr, "@") {
		lower := strings.ToLower(expr)
		switch {
		case lower == "@yearly" || lower == "@annually":
			expr = "0 0 1 1 *"
		case lower == "@monthly":
			expr = "0 0 1 * *"
		case lower == "@weekly":
			expr = "0 0 * * 0"
		case lower == "@daily" || lower == "@midnight":
			expr = "0 0 * * *"
		case lower == "@hourly":
			expr = "0 * * * *"
		case strings.HasPrefix(lower, "@every "):
			durStr := strings.TrimSpace(expr[len("@every "):])
			d, err := time.ParseDuration(durStr)
			if err != nil || d <= 0 {
				return time.Time{}, false
			}
			return now.In(loc).Add(d).Truncate(time.Second), true
		default:
			return time.Time{}, false
		}
	}

	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return time.Time{}, false
	}

	minMask, _, ok := parseCronField(fields[0], 0, 59, nil, false)
	if !ok {
		return time.Time{}, false
	}
	hourMask, _, ok := parseCronField(fields[1], 0, 23, nil, false)
	if !ok {
		return time.Time{}, false
	}
	domMask, domWild, ok := parseCronField(fields[2], 1, 31, nil, false)
	if !ok {
		return time.Time{}, false
	}
	monthMask, _, ok := parseCronField(fields[3], 1, 12, cronMonthNames, false)
	if !ok {
		return time.Time{}, false
	}
	dowMask, dowWild, ok := parseCronField(fields[4], 0, 6, cronDowNames, true)
	if !ok {
		return time.Time{}, false
	}

	// Start at the next whole minute strictly after now in the schedule's location.
	base := now.In(loc)
	t := time.Date(base.Year(), base.Month(), base.Day(), base.Hour(), base.Minute(), 0, 0, loc).Add(time.Minute)
	yearLimit := t.Year() + 5

	for {
		if t.Year() > yearLimit {
			return time.Time{}, false
		}
		if (monthMask & (1 << uint(t.Month()))) == 0 {
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, loc)
			continue
		}
		if !cronDayMatches(t, domMask, domWild, dowMask, dowWild) {
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, loc)
			continue
		}
		if (hourMask & (1 << uint(t.Hour()))) == 0 {
			t = t.Add(time.Duration(60-t.Minute()) * time.Minute)
			continue
		}
		if (minMask & (1 << uint(t.Minute()))) == 0 {
			t = t.Add(time.Minute)
			continue
		}
		return t, true
	}
}

func cronDayMatches(t time.Time, domMask uint64, domWild bool, dowMask uint64, dowWild bool) bool {
	domOK := (domMask & (1 << uint(t.Day()))) != 0
	dowOK := (dowMask & (1 << uint(t.Weekday()))) != 0
	if !domWild && !dowWild {
		return domOK || dowOK
	}
	return domOK && dowOK
}

// parseCronField parses a single cron field into a bitmask.
// isWildcard is true when any sub-expression uses '*' or '?' (matching robfig/cron starBit).
func parseCronField(field string, minVal, maxVal int, names map[string]int, allowSevenAsZero bool) (mask uint64, isWildcard bool, ok bool) {
	if field == "" {
		return 0, false, false
	}
	maxParse := maxVal
	if allowSevenAsZero && maxParse < 7 {
		maxParse = 7
	}

	parts := strings.Split(field, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return 0, false, false
		}
		rangePart := part
		step := 1
		if slashIdx := strings.IndexByte(part, '/'); slashIdx >= 0 {
			if strings.IndexByte(part[slashIdx+1:], '/') >= 0 {
				return 0, false, false
			}
			s, err := strconv.Atoi(part[slashIdx+1:])
			if err != nil || s <= 0 {
				return 0, false, false
			}
			step = s
			rangePart = part[:slashIdx]
		}

		var start, end int
		switch {
		case rangePart == "*" || rangePart == "?":
			isWildcard = true
			start = minVal
			end = maxVal
		case strings.Contains(rangePart, "-"):
			bounds := strings.Split(rangePart, "-")
			if len(bounds) != 2 {
				return 0, false, false
			}
			s, ok1 := parseCronValue(bounds[0], minVal, maxParse, names)
			e, ok2 := parseCronValue(bounds[1], minVal, maxParse, names)
			if !ok1 || !ok2 || s > e {
				return 0, false, false
			}
			start, end = s, e
		default:
			v, ok1 := parseCronValue(rangePart, minVal, maxParse, names)
			if !ok1 {
				return 0, false, false
			}
			start = v
			if strings.Contains(part, "/") {
				end = maxVal
				if allowSevenAsZero && start == 7 {
					start = 0
				}
			} else {
				end = v
			}
		}

		for v := start; v <= end; v += step {
			bit := v
			if allowSevenAsZero && bit == 7 {
				bit = 0
			}
			if bit < minVal || bit > maxVal {
				return 0, false, false
			}
			mask |= 1 << uint(bit)
		}
	}
	return mask, isWildcard, mask != 0
}

func parseCronValue(raw string, minVal, maxVal int, names map[string]int) (int, bool) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if s == "" {
		return 0, false
	}
	if names != nil {
		if v, ok := names[s]; ok {
			return v, true
		}
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < minVal || v > maxVal {
		return 0, false
	}
	return v, true
}

// updateLocalSidecarEnabled updates the enabled state of a sidecar in ~/.gemini/config/config.json.
func updateLocalSidecarEnabled(sidecarID string, enabled bool) error {
	return mutateLocalGeminiConfig(false, func(root map[string]interface{}) (bool, error) {
		sidecars, ok := root["sidecars"].(map[string]interface{})
		if !ok {
			sidecars = make(map[string]interface{})
			root["sidecars"] = sidecars
		}

		scRaw, ok := sidecars[sidecarID]
		if ok {
			if scMap, ok := scRaw.(map[string]interface{}); ok {
				scMap["enabled"] = enabled
			}
		} else {
			sidecars[sidecarID] = map[string]interface{}{
				"enabled": enabled,
			}
		}
		return true, nil
	})
}

// updateLocalSidecarProject updates the bound projectId of a sidecar in ~/.gemini/config/config.json.
func updateLocalSidecarProject(sidecarID, projectID string) error {
	return mutateLocalGeminiConfig(true, func(root map[string]interface{}) (bool, error) {
		sidecars, ok := root["sidecars"].(map[string]interface{})
		if !ok {
			sidecars = make(map[string]interface{})
			root["sidecars"] = sidecars
		}

		scMap, ok := sidecars[sidecarID].(map[string]interface{})
		if !ok {
			scMap = make(map[string]interface{})
			sidecars[sidecarID] = scMap
		}
		if projectID == "" {
			delete(scMap, "projectId")
		} else {
			scMap["projectId"] = projectID
		}
		return true, nil
	})
}
