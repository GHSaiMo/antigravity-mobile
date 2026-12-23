package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// trajFlightGroup is a minimal singleflight keyed by cascade ID.
type trajFlightGroup struct {
	mu    sync.Mutex
	calls map[string]*trajFlightCall
}

type trajFlightCall struct {
	done chan struct{}
	data *upstreamTrajectoryResp
	err  error
}

var trajFlights = &trajFlightGroup{calls: make(map[string]*trajFlightCall)}

// forget detaches any in-flight call for key (both authoritative and watcher-tail flights)
// so later callers start a fresh upstream request. Callers already waiting on the old call still receive its result.
func (g *trajFlightGroup) forget(key string) {
	g.mu.Lock()
	delete(g.calls, key)
	delete(g.calls, watcherTailFlightPrefix+key)
	g.mu.Unlock()
}

func (g *trajFlightGroup) do(key string, fn func() (*upstreamTrajectoryResp, error)) (*upstreamTrajectoryResp, error) {
	return g.doCtx(context.Background(), key, func(context.Context) (*upstreamTrajectoryResp, error) {
		return fn()
	})
}

var (
	// maxRawTrajectoryCacheBytes bounds how large a raw GetCascadeTrajectory JSON payload
	// may be preserved verbatim in trajCache for zero-overhead desktop RPC replay.
	// Payloads larger than this threshold are decoded via streaming step-by-step JSON parsing
	// so multi-MB sessions never allocate a single contiguous raw JSON buffer.
	maxRawTrajectoryCacheBytes int64 = 2 * 1024 * 1024

	// maxUpstreamTrajectoryBytes is the safety ceiling for streaming a single local
	// language_server GetCascadeTrajectory response (overrideable via MGY_MAX_UPSTREAM_TRAJECTORY_BYTES).
	maxUpstreamTrajectoryBytes int64 = 512 * 1024 * 1024

	// trajFlightTimeout caps a shared singleflight upstream GetCascadeTrajectory fetch.
	// Detached from short caller deadlines (e.g. 500ms list probes) and generous enough
	// for 65-250 MiB / 4,000+ step trajectories on slower disks or CPUs.
	trajFlightTimeout = 45 * time.Second

	// errUpstreamTrajectoryTooLarge signals that GetCascadeTrajectory exceeded maxUpstreamTrajectoryBytes.
	errUpstreamTrajectoryTooLarge = errors.New("upstream trajectory response exceeds safety limit")
)

func effectiveMaxUpstreamTrajectoryBytes() int64 {
	if raw := strings.TrimSpace(os.Getenv("MGY_MAX_UPSTREAM_TRAJECTORY_BYTES")); raw != "" {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
			return n
		}
	}
	if maxUpstreamTrajectoryBytes > 0 {
		return maxUpstreamTrajectoryBytes
	}
	return 512 * 1024 * 1024
}

func formatByteLimit(limit int64) string {
	const mib = 1024 * 1024
	if limit >= mib && limit%mib == 0 {
		return fmt.Sprintf("%d MiB", limit/mib)
	}
	return fmt.Sprintf("%d bytes", limit)
}

type limitedCountingReader struct {
	r        io.Reader
	read     int64
	limit    int64
	exceeded bool
}

func (l *limitedCountingReader) Read(p []byte) (int, error) {
	if l.exceeded {
		return 0, errUpstreamTrajectoryTooLarge
	}
	if l.limit > 0 {
		rem := (l.limit + 1) - l.read
		if rem <= 0 {
			l.exceeded = true
			return 0, errUpstreamTrajectoryTooLarge
		}
		if int64(len(p)) > rem {
			p = p[:rem]
		}
	}
	n, err := l.r.Read(p)
	l.read += int64(n)
	if l.limit > 0 && l.read > l.limit {
		l.exceeded = true
		return n, errUpstreamTrajectoryTooLarge
	}
	return n, err
}

// decodeUpstreamTrajectoryStreaming decodes a GetCascadeTrajectory JSON payload incrementally,
// streaming each element of trajectory.steps one TrajectoryStep at a time and compacting
// large inline images immediately. This avoids buffering 60-500 MiB of raw JSON in RAM
// while skipping huge unknown upstream fields without per-token heap allocations.
func decodeUpstreamTrajectoryStreaming(r io.Reader, out *upstreamTrajectoryResp) error {
	br := getJSONStreamReader(r)
	defer putJSONStreamReader(br)

	keyBuf := GetSmallBuffer()
	defer PutSmallBuffer(keyBuf)
	valBuf := GetLargeBuffer()
	defer PutLargeBuffer(valBuf)

	s := newJSONStreamScanner(br)
	b, err := s.nextNonSpace()
	if err != nil {
		return err
	}
	if b == 'n' {
		if err := s.scanLiteralRest("ull", nil); err != nil {
			return err
		}
		return s.expectEOF()
	}
	if b != '{' {
		return fmt.Errorf("expected top-level JSON object, got %q", b)
	}

	nb, err := s.nextNonSpace()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	if nb == '}' {
		return s.expectEOF()
	}

	const topDepth = 1
	for {
		if nb != '"' {
			return fmt.Errorf("expected JSON object key, got %q", nb)
		}
		rawKey, escKey, isEscaped, truncated, err := s.readObjectKey(keyBuf)
		if err != nil {
			return err
		}

		if truncated {
			if err := s.skipValue(topDepth); err != nil {
				return err
			}
		} else {
			matched := true
			if !isEscaped {
				switch string(rawKey) {
				case "status":
					err = s.decodeValue(valBuf, topDepth, &out.Status)
				case "numTotalSteps":
					err = s.decodeValue(valBuf, topDepth, &out.NumTotalSteps)
				case "pendingAgentMessages":
					err = s.decodeValue(valBuf, topDepth, &out.PendingAgentMessages)
				case "trajectory":
					err = decodeUpstreamTrajectoryBody(&s, keyBuf, valBuf, out, topDepth)
				default:
					matched = false
				}
			} else {
				switch escKey {
				case "status":
					err = s.decodeValue(valBuf, topDepth, &out.Status)
				case "numTotalSteps":
					err = s.decodeValue(valBuf, topDepth, &out.NumTotalSteps)
				case "pendingAgentMessages":
					err = s.decodeValue(valBuf, topDepth, &out.PendingAgentMessages)
				case "trajectory":
					err = decodeUpstreamTrajectoryBody(&s, keyBuf, valBuf, out, topDepth)
				default:
					matched = false
				}
			}
			if err != nil {
				return err
			}
			if !matched {
				keyStr := escKey
				if !isEscaped {
					keyStr = string(rawKey)
				}
				switch {
				case strings.EqualFold(keyStr, "status"):
					err = s.decodeValue(valBuf, topDepth, &out.Status)
				case strings.EqualFold(keyStr, "numTotalSteps"):
					err = s.decodeValue(valBuf, topDepth, &out.NumTotalSteps)
				case strings.EqualFold(keyStr, "pendingAgentMessages"):
					err = s.decodeValue(valBuf, topDepth, &out.PendingAgentMessages)
				case strings.EqualFold(keyStr, "trajectory"):
					err = decodeUpstreamTrajectoryBody(&s, keyBuf, valBuf, out, topDepth)
				default:
					err = s.skipValue(topDepth)
				}
				if err != nil {
					return err
				}
			}
		}

		sep, err := s.nextNonSpace()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return io.ErrUnexpectedEOF
			}
			return err
		}
		if sep == '}' {
			return s.expectEOF()
		}
		if sep != ',' {
			return fmt.Errorf("expected ',' or '}', got %q", sep)
		}
		nb, err = s.nextNonSpace()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return io.ErrUnexpectedEOF
			}
			return err
		}
	}
}

func decodeTrajectoryStepsArray(s *jsonStreamScanner, valBuf *bytes.Buffer, steps *[]TrajectoryStep, capHint int, baseDepth int) error {
	b, err := s.nextNonSpace()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	if b == 'n' {
		if err := s.scanLiteralRest("ull", nil); err != nil {
			return err
		}
		*steps = nil
		return nil
	}
	if b != '[' {
		return fmt.Errorf("expected steps JSON array, got %q", b)
	}
	if baseDepth >= maxJSONStreamDepth {
		return errJSONStreamMaxDepth
	}
	elemDepth := baseDepth + 1

	first, err := s.nextNonSpace()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	if first == ']' {
		*steps = make([]TrajectoryStep, 0)
		return nil
	}
	if err := s.br.UnreadByte(); err != nil {
		return err
	}

	// 重复出现 "steps" 键时按 encoding/json 语义覆盖而非拼接。
	if capHint > 4096 {
		capHint = 4096
	}
	if capHint > 0 {
		*steps = make([]TrajectoryStep, 0, capHint)
	} else {
		*steps = nil
	}

	for {
		var step TrajectoryStep
		if err := s.decodeValue(valBuf, elemDepth, &step); err != nil {
			return err
		}
		compactTrajectoryStepMedia(&step)
		*steps = append(*steps, step)

		sep, err := s.nextNonSpace()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return io.ErrUnexpectedEOF
			}
			return err
		}
		if sep == ']' {
			return nil
		}
		if sep != ',' {
			return fmt.Errorf("expected ',' or ']' for steps, got %q", sep)
		}
	}
}

func decodeUpstreamTrajectoryBody(s *jsonStreamScanner, keyBuf *bytes.Buffer, valBuf *bytes.Buffer, out *upstreamTrajectoryResp, baseDepth int) error {
	b, err := s.nextNonSpace()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	if b == 'n' {
		return s.scanLiteralRest("ull", nil)
	}
	if b != '{' {
		return fmt.Errorf("expected trajectory JSON object, got %q", b)
	}
	if baseDepth >= maxJSONStreamDepth {
		return errJSONStreamMaxDepth
	}
	bodyDepth := baseDepth + 1

	nb, err := s.nextNonSpace()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	if nb == '}' {
		return nil
	}

	decodeFoldedField := func(k string) error {
		switch {
		case strings.EqualFold(k, "trajectoryId"):
			return s.decodeValue(valBuf, bodyDepth, &out.Trajectory.TrajectoryID)
		case strings.EqualFold(k, "cascadeId"):
			return s.decodeValue(valBuf, bodyDepth, &out.Trajectory.CascadeID)
		case strings.EqualFold(k, "trajectoryType"):
			return s.decodeValue(valBuf, bodyDepth, &out.Trajectory.TrajectoryType)
		case strings.EqualFold(k, "workspaceUris"):
			return s.decodeValue(valBuf, bodyDepth, &out.Trajectory.WorkspaceUris)
		case strings.EqualFold(k, "parentReferences"):
			return s.decodeValue(valBuf, bodyDepth, &out.Trajectory.ParentReferences)
		case strings.EqualFold(k, "annotations"):
			return s.decodeValue(valBuf, bodyDepth, &out.Trajectory.Annotations)
		case strings.EqualFold(k, "summary"):
			return s.decodeValue(valBuf, bodyDepth, &out.Trajectory.Summary)
		case strings.EqualFold(k, "metadata"):
			return s.decodeValue(valBuf, bodyDepth, &out.Trajectory.Metadata)
		case strings.EqualFold(k, "executorMetadatas"):
			return s.decodeValue(valBuf, bodyDepth, &out.Trajectory.ExecutorMetadatas)
		case strings.EqualFold(k, "steps"):
			return decodeTrajectoryStepsArray(s, valBuf, &out.Trajectory.Steps, out.NumTotalSteps, bodyDepth)
		default:
			return s.skipValue(bodyDepth)
		}
	}

	for {
		if nb != '"' {
			return fmt.Errorf("expected trajectory object key, got %q", nb)
		}
		rawKey, escKey, isEscaped, truncated, err := s.readObjectKey(keyBuf)
		if err != nil {
			return err
		}

		if truncated {
			err = s.skipValue(bodyDepth)
		} else if !isEscaped {
			switch string(rawKey) {
			case "trajectoryId":
				err = s.decodeValue(valBuf, bodyDepth, &out.Trajectory.TrajectoryID)
			case "cascadeId":
				err = s.decodeValue(valBuf, bodyDepth, &out.Trajectory.CascadeID)
			case "trajectoryType":
				err = s.decodeValue(valBuf, bodyDepth, &out.Trajectory.TrajectoryType)
			case "workspaceUris":
				err = s.decodeValue(valBuf, bodyDepth, &out.Trajectory.WorkspaceUris)
			case "parentReferences":
				err = s.decodeValue(valBuf, bodyDepth, &out.Trajectory.ParentReferences)
			case "annotations":
				err = s.decodeValue(valBuf, bodyDepth, &out.Trajectory.Annotations)
			case "summary":
				err = s.decodeValue(valBuf, bodyDepth, &out.Trajectory.Summary)
			case "metadata":
				err = s.decodeValue(valBuf, bodyDepth, &out.Trajectory.Metadata)
			case "executorMetadatas":
				err = s.decodeValue(valBuf, bodyDepth, &out.Trajectory.ExecutorMetadatas)
			case "steps":
				err = decodeTrajectoryStepsArray(s, valBuf, &out.Trajectory.Steps, out.NumTotalSteps, bodyDepth)
			default:
				err = decodeFoldedField(string(rawKey))
			}
		} else {
			err = decodeFoldedField(escKey)
		}
		if err != nil {
			return err
		}

		sep, err := s.nextNonSpace()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return io.ErrUnexpectedEOF
			}
			return err
		}
		if sep == '}' {
			return nil
		}
		if sep != ',' {
			return fmt.Errorf("expected ',' or '}' for trajectory, got %q", sep)
		}
		nb, err = s.nextNonSpace()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return io.ErrUnexpectedEOF
			}
			return err
		}
	}
}

func (g *trajFlightGroup) doCtx(ctx context.Context, key string, fn func(context.Context) (*upstreamTrajectoryResp, error)) (*upstreamTrajectoryResp, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	g.mu.Lock()
	c, ok := g.calls[key]
	if !ok {
		c = &trajFlightCall{done: make(chan struct{})}
		g.calls[key] = c
		safeGo("trajFlights.do", func() {
			upCtx, cancel := context.WithTimeout(context.Background(), trajFlightTimeout)
			completed := false
			defer func() {
				cancel()
				if !completed {
					c.err = errFlightPanicked
				}
				g.mu.Lock()
				if g.calls[key] == c {
					delete(g.calls, key)
				}
				g.mu.Unlock()
				close(c.done)
			}()
			c.data, c.err = fn(upCtx)
			completed = true
		})
	}
	g.mu.Unlock()

	if ctx == nil {
		<-c.done
		return c.data, c.err
	}
	select {
	case <-c.done:
		return c.data, c.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func isCloudTrajectoryUnimplementedErr(statusCode int, body []byte) bool {
	if statusCode == http.StatusNotImplemented {
		return true
	}
	return bytes.Contains(body, []byte(`"unimplemented"`)) &&
		(bytes.Contains(body, []byte("cloudproxy")) || bytes.Contains(body, []byte("GetConversation")))
}

type upstreamConversationMetadataResp struct {
	Metadata *struct {
		CreatedAt     string   `json:"createdAt"`
		WorkspaceUris []string `json:"workspaceUris"`
		ProjectID     string   `json:"projectId"`
	} `json:"metadata"`
	NumSteps     int    `json:"numSteps"`
	TrajectoryID string `json:"trajectoryId"`
}

func (p *Proxy) fetchUpstreamConversationMetadata(
	ctx context.Context,
	cascadeID string,
	port int,
	token string,
) (*upstreamConversationMetadataResp, error) {
	if port <= 0 || cascadeID == "" {
		return nil, fmt.Errorf("missing port or cascadeId")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	payload, _ := json.Marshal(map[string]string{"conversationId": cascadeID})
	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetConversationMetadata")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, err := p.trajectoryHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		msg := fmt.Sprintf("GetConversationMetadata returned %d: %s", resp.StatusCode, string(b))
		if isUpstreamNotFoundResponse(resp.StatusCode, b) {
			return nil, &upstreamNotFoundError{msg: msg}
		}
		return nil, errors.New(msg)
	}
	var out upstreamConversationMetadataResp
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1024*1024)).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}

// fetchCloudTrajectoryFallback synthesizes an upstreamTrajectoryResp for cloud conversations
// where upstream cloudproxy returns 501 Unimplemented on GetCascadeTrajectory, using
// GetConversationMetadata + GetCascadeTrajectorySteps + summary/stream state instead.
func (p *Proxy) fetchCloudTrajectoryFallback(
	ctx context.Context,
	cascadeID string,
	port int,
	token string,
	maxBytes int64,
	rawCacheLimit int64,
	gen uint64,
) (*upstreamTrajectoryResp, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
		Stage:   "loading_trajectory",
		Percent: 28,
	})

	meta, _ := p.fetchUpstreamConversationMetadata(ctx, cascadeID, port, token)
	steps, err := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, 0, port, token, maxBytes, "")
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		fbSteps, fbErr := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, 0, port, token, maxBytes, "CLIENT_TRAJECTORY_VERBOSITY_PROD_UI")
		if fbErr != nil {
			return nil, err
		}
		steps = fbSteps
	}

	var data upstreamTrajectoryResp
	data.Trajectory.CascadeID = cascadeID
	data.Trajectory.TrajectoryID = cascadeID
	data.Trajectory.Steps = steps
	data.NumTotalSteps = len(steps)

	if meta != nil {
		if meta.TrajectoryID != "" {
			data.Trajectory.TrajectoryID = meta.TrajectoryID
		}
		if meta.NumSteps > data.NumTotalSteps {
			data.NumTotalSteps = meta.NumSteps
		}
		if meta.Metadata != nil {
			if len(meta.Metadata.WorkspaceUris) > 0 {
				data.Trajectory.WorkspaceUris = meta.Metadata.WorkspaceUris
			}
			if meta.Metadata.ProjectID != "" {
				data.Trajectory.Metadata = &struct {
					ParentConversationID string                 `json:"parentConversationId"`
					ProjectID            string                 `json:"projectId,omitempty"`
					SourceMetadata       map[string]interface{} `json:"sourceMetadata,omitempty"`
					SubagentSpec         *struct {
						TypeName string `json:"typeName"`
						Role     string `json:"role"`
					} `json:"subagentSpec"`
				}{
					ProjectID: meta.Metadata.ProjectID,
				}
			}
		}
	}

	// Hydrate status, title, annotations, trajectoryType, forkParentConversationId, and workspace URIs from cached summary when available.
	if rawSummary := p.LookupSummaryRaw(cascadeID); len(rawSummary) > 0 {
		var s struct {
			Summary                  string `json:"summary"`
			Status                   string `json:"status"`
			TrajectoryType           string `json:"trajectoryType"`
			ForkParentConversationID string `json:"forkParentConversationId"`
			Annotations              *struct {
				Title            string `json:"title"`
				LastUserViewTime string `json:"lastUserViewTime"`
				PlanExecute      bool   `json:"planExecute"`
			} `json:"annotations"`
			Workspaces []struct {
				WorkspaceFolderAbsoluteUri string `json:"workspaceFolderAbsoluteUri"`
			} `json:"workspaces"`
			TrajectoryMetadata *struct {
				WorkspaceUris  []string `json:"workspaceUris"`
				ProjectID      string   `json:"projectId"`
				TrajectoryType string   `json:"trajectoryType"`
			} `json:"trajectoryMetadata"`
		}
		if json.Unmarshal(rawSummary, &s) == nil {
			if s.Status != "" {
				data.Status = s.Status
			}
			if s.Summary != "" {
				data.Trajectory.Summary = s.Summary
			}
			if data.Trajectory.TrajectoryType == "" {
				if tt := strings.TrimSpace(s.TrajectoryType); tt != "" {
					data.Trajectory.TrajectoryType = tt
				} else if s.TrajectoryMetadata != nil && strings.TrimSpace(s.TrajectoryMetadata.TrajectoryType) != "" {
					data.Trajectory.TrajectoryType = strings.TrimSpace(s.TrajectoryMetadata.TrajectoryType)
				}
			}
			if len(data.Trajectory.ParentReferences) == 0 {
				if fp := strings.TrimSpace(s.ForkParentConversationID); fp != "" && fp != cascadeID {
					data.Trajectory.ParentReferences = []TrajectoryParentReference{{
						ConversationID: fp,
						StepIndex:      -1,
						ReferenceType:  "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK",
					}}
				}
			}
			if s.Annotations != nil && (s.Annotations.Title != "" || s.Annotations.LastUserViewTime != "" || s.Annotations.PlanExecute) {
				data.Trajectory.Annotations = &struct {
					Title                  string            `json:"title"`
					LastUserViewTime       string            `json:"lastUserViewTime"`
					PlanExecute            bool              `json:"planExecute,omitempty"`
					SideQuestionCascadeIDs []string          `json:"sideQuestionCascadeIds,omitempty"`
					SideQuestionTitles     map[string]string `json:"sideQuestionTitles,omitempty"`
				}{
					Title:            s.Annotations.Title,
					LastUserViewTime: s.Annotations.LastUserViewTime,
					PlanExecute:      s.Annotations.PlanExecute,
				}
				if data.Trajectory.Summary == "" && s.Annotations.Title != "" {
					data.Trajectory.Summary = s.Annotations.Title
				}
			}
			if len(data.Trajectory.WorkspaceUris) == 0 {
				if s.TrajectoryMetadata != nil && len(s.TrajectoryMetadata.WorkspaceUris) > 0 {
					data.Trajectory.WorkspaceUris = s.TrajectoryMetadata.WorkspaceUris
				} else if len(s.Workspaces) > 0 {
					for _, w := range s.Workspaces {
						if w.WorkspaceFolderAbsoluteUri != "" {
							data.Trajectory.WorkspaceUris = append(data.Trajectory.WorkspaceUris, w.WorkspaceFolderAbsoluteUri)
						}
					}
				}
			}
			if data.Trajectory.Metadata == nil && s.TrajectoryMetadata != nil && s.TrajectoryMetadata.ProjectID != "" {
				data.Trajectory.Metadata = &struct {
					ParentConversationID string                 `json:"parentConversationId"`
					ProjectID            string                 `json:"projectId,omitempty"`
					SourceMetadata       map[string]interface{} `json:"sourceMetadata,omitempty"`
					SubagentSpec         *struct {
						TypeName string `json:"typeName"`
						Role     string `json:"role"`
					} `json:"subagentSpec"`
				}{
					ProjectID: s.TrajectoryMetadata.ProjectID,
				}
			}
		}
	}

	if liveSt := p.agentStateHub.LiveStatus(cascadeID); liveSt != "" {
		data.Status = liveSt
	}
	if data.Status == "" {
		// Infer RUNNING when steps clearly show an active waiting interaction or in-flight step
		// so cloud fallback doesn't drop active PendingInteraction before the summary cache warms.
		inferred := "CASCADE_RUN_STATUS_IDLE"
		for i := len(data.Trajectory.Steps) - 1; i >= 0; i-- {
			st := data.Trajectory.Steps[i]
			if st.Status == "CORTEX_STEP_STATUS_WAITING" && st.RequestedInteraction != nil {
				inferred = "CASCADE_RUN_STATUS_RUNNING"
				break
			}
			if st.Status == "CORTEX_STEP_STATUS_RUNNING" || st.Status == "CORTEX_STEP_STATUS_GENERATING" || st.Status == "CORTEX_STEP_STATUS_PENDING" {
				inferred = "CASCADE_RUN_STATUS_RUNNING"
				break
			}
		}
		data.Status = inferred
	}

	defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
		Stage:         "loading_trajectory",
		Percent:       56,
		LoadedSteps:   len(data.Trajectory.Steps),
		ExpectedSteps: data.NumTotalSteps,
	})

	cacheComplete := true
	if data.NumTotalSteps > len(data.Trajectory.Steps) {
		_, tailErr := p.fetchRemainingTrajectorySteps(ctx, cascadeID, port, token, &data, maxBytes)
		if tailErr != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			slog.Warn("[Proxy] Failed to page remaining cloud trajectory steps; returning partial snapshot without caching",
				"cascadeId", shortCascadeID(cascadeID),
				"gotSteps", len(data.Trajectory.Steps),
				"numTotalSteps", data.NumTotalSteps,
				"err", tailErr)
			cacheComplete = false
		} else if data.NumTotalSteps > len(data.Trajectory.Steps) {
			cacheComplete = false
		}
	}

	var preservedRaw []byte
	if cacheComplete {
		if enc, encErr := json.Marshal(&data); encErr == nil && int64(len(enc)) <= rawCacheLimit {
			preservedRaw = enc
		}
		stepHashes := computeStepHashesIncremental(data.Trajectory.Steps, nil, 0)
		stepLightHashes := computeStepLightHashesIncremental(data.Trajectory.Steps, nil, 0)
		defaultTrajCache.trajCacheMu.Lock()
		if defaultTrajCache.cascadeGenLocked(cascadeID) == gen {
			var prevParseCache *stepParseCache
			if prev, ok := defaultTrajCache.trajCache[cascadeID]; ok && prev != nil {
				prevParseCache = prev.parseCache
			}
			now := time.Now()
			entry := &trajectoryCacheEntry{
				fetchedAt:          now,
				lastFullFetchedAt:  now,
				port:               port,
				data:               &data,
				rawJSON:            preservedRaw,
				dirtyFromIdx:       trajDirtyClean,
				expectedTotalSteps: len(data.Trajectory.Steps),
				stepHashes:         stepHashes,
				stepLightHashes:    stepLightHashes,
				parseCache:         prevParseCache,
			}
			entry.touch(now)
			entry.estimatedBytes = estimateTrajectoryEntryBytes(entry)
			defaultTrajCache.trajCache[cascadeID] = entry
			defaultTrajCache.evictTrajCacheLockedKeep(cascadeID)
		}
		defaultTrajCache.trajCacheMu.Unlock()
	}

	wasEvicted := ClearExternallyEvictedCascade(cascadeID)
	p.noteLiveCascadeObserved(cascadeID, port, wasEvicted, &data)
	return &data, nil
}

func isUpstreamTrajectorySubagent(data *upstreamTrajectoryResp) bool {
	if data == nil || data.Trajectory.Metadata == nil {
		return false
	}
	if strings.TrimSpace(data.Trajectory.Metadata.ParentConversationID) != "" {
		return true
	}
	return data.Trajectory.Metadata.SubagentSpec != nil
}

// noteLiveCascadeObserved self-heals conversation list state when a direct upstream
// GetCascadeTrajectory (200 OK) confirms a cascade is alive (for example when opening a
// brand-new Desktop session from an iOS Dynamic Island / notification deep link):
//   - If the fetched trajectory carries a newer annotations.title, patches summariesHub in-place.
//   - If the cascade was under an external eviction guard (or its hub title changed), forces
//     immediate list reconciliation and publishes an updated delta to sidebars.
//   - If summariesHub is live yet missing this non-subagent cascade, triggers a rate-limited
//     full reconcile against GetAllCascadeTrajectories so returning to the task list displays it.
func (p *Proxy) noteLiveCascadeObserved(cascadeID string, port int, wasEvicted bool, data *upstreamTrajectoryResp) {
	if p == nil || cascadeID == "" || IsDeletedCascade(cascadeID) {
		return
	}
	titlePatched := false
	if data != nil && data.Trajectory.Annotations != nil {
		if t := strings.TrimSpace(data.Trajectory.Annotations.Title); t != "" && t != "未命名会话" {
			setCachedCascadeTitle(cascadeID, t)
			if p.summariesHub.PatchEntryTitle(port, cascadeID, t) {
				titlePatched = true
			}
		}
	}
	if wasEvicted || titlePatched {
		p.invalidateAllTrajectories()
		p.notifyEnrichedListChanged()
		return
	}
	if p.summariesHub.IsLive() && len(p.summariesHub.LookupRaw(cascadeID)) == 0 && !isUpstreamTrajectorySubagent(data) {
		now := time.Now()
		shouldReconcile := false
		s := &p.allTrajectories
		s.mu.Lock()
		if s.liveHealCooldownAt == nil {
			s.liveHealCooldownAt = make(map[string]time.Time)
		}
		if last, ok := s.liveHealCooldownAt[cascadeID]; !ok || now.Sub(last) >= 5*time.Second {
			if len(s.liveHealCooldownAt) > 256 {
				for k, ts := range s.liveHealCooldownAt {
					if now.Sub(ts) >= 30*time.Second {
						delete(s.liveHealCooldownAt, k)
					}
				}
			}
			s.liveHealCooldownAt[cascadeID] = now
			shouldReconcile = true
		}
		s.mu.Unlock()
		if shouldReconcile {
			p.invalidateAllTrajectories()
		}
	}
}
