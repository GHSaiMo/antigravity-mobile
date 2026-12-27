package service

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var (
	// errWindowsTaskNotFound is an internal sentinel indicating that the Windows Scheduled Task
	// was definitively confirmed absent (e.g. COM 0x80070002/0x80070003 or unambiguous schtasks
	// not-found stderr), distinct from timeouts, access-denied, or generic execution failures.
	errWindowsTaskNotFound = errors.New("windows scheduled task not found")
)

const (
	winHResultFileNotFound uint32 = 0x80070002 // HRESULT_FROM_WIN32(ERROR_FILE_NOT_FOUND)
	winHResultPathNotFound uint32 = 0x80070003 // HRESULT_FROM_WIN32(ERROR_PATH_NOT_FOUND)
	winHResultAccessDenied uint32 = 0x80070005 // E_ACCESSDENIED
	winHResultDispEExcep   uint32 = 0x80020009 // DISP_E_EXCEPTION

	windowsRestartCheckTimeout  = 8 * time.Second
	windowsRestartStopTimeout   = 15 * time.Second
	windowsRestartStartTimeout  = 15 * time.Second
	windowsRestartPauseDuration = 300 * time.Millisecond
	windowsStopWaitTimeout      = 4 * time.Second
	windowsStopPollInterval     = 250 * time.Millisecond
)

type windowsTaskErrorKind int

const (
	windowsTaskErrNone windowsTaskErrorKind = iota
	windowsTaskErrNotFound
	windowsTaskErrAccessDenied
	windowsTaskErrOther
)

// classifyWindowsTaskHRESULT classifies Windows Task Scheduler COM HRESULT / EXCEPINFO scode
// pairs into NotFound (0x80070002 / 0x80070003), AccessDenied (0x80070005), or Other.
func classifyWindowsTaskHRESULT(hr, scode uint32) windowsTaskErrorKind {
	effective := hr
	if hr == winHResultDispEExcep && scode != 0 {
		effective = scode
	}
	switch effective {
	case winHResultFileNotFound, winHResultPathNotFound:
		return windowsTaskErrNotFound
	case winHResultAccessDenied:
		return windowsTaskErrAccessDenied
	}
	// Defensive: also check scode if caller passed a non-zero scode alongside another hr.
	switch scode {
	case winHResultFileNotFound, winHResultPathNotFound:
		return windowsTaskErrNotFound
	case winHResultAccessDenied:
		return windowsTaskErrAccessDenied
	}
	if hr == 0 && scode == 0 {
		return windowsTaskErrNone
	}
	return windowsTaskErrOther
}

// FormatWindowsTaskStateCode maps a Task Scheduler 2.0 TASK_STATE enum integer (0..4)
// into a canonical English state label and running flag.
func FormatWindowsTaskStateCode(code int) (state string, running bool, ok bool) {
	switch code {
	case 0:
		return "Unknown", false, true
	case 1:
		return "Disabled", false, true
	case 2:
		return "Queued", false, true
	case 3:
		return "Ready", false, true
	case 4:
		return "Running", true, true
	default:
		return "", false, false
	}
}

// IsWindowsTaskNotFound reports whether schtasks/Task Scheduler output unambiguously indicates
// that the requested scheduled task does not exist (as opposed to access denied or timeouts).
func IsWindowsTaskNotFound(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == "" {
		return false
	}
	for _, needle := range []string{
		"0x80070002",
		"0x80070003",
		"cannot find the file specified",
		"cannot find the path specified",
		"找不到指定的文件",
		"找不到指定的路径",
		"找不到指定的檔案",
		"找不到指定的路徑",
		"指定されたファイルが見つかりません",
		"指定されたパスが見つかりません",
		"지정된 파일을 찾을 수 없습니다",
		"지정된 경로를 찾을 수 없습니다",
		"angegebene datei nicht finden",
		"angegebenen pfad nicht finden",
		"fichier spécifié est introuvable",
		"chemin d'accès spécifié est introuvable",
		"no puede encontrar el archivo especificado",
		"no puede encontrar la ruta especificada",
		"не удается найти указанный файл",
		"не удается найти указанный путь",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

// ParseWindowsSchtasksCSVState parses `schtasks.exe /query /tn <name> /fo csv /nh` output
// into a canonical English task state (English + localized Windows status strings).
func ParseWindowsSchtasksCSVState(raw string) (state string, running bool, ok bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false, false
	}
	r := csv.NewReader(strings.NewReader(trimmed))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	records, err := r.ReadAll()
	if err != nil {
		return "", false, false
	}
	bestState := ""
	bestRunning := false
	found := false
	for _, rec := range records {
		if len(rec) < 3 {
			continue
		}
		st, run, matched := normalizeWindowsTaskStateLabel(rec[2])
		if !matched {
			continue
		}
		if run {
			return st, true, true
		}
		if !found {
			bestState = st
			bestRunning = run
			found = true
		}
	}
	return bestState, bestRunning, found
}

func normalizeWindowsTaskStateLabel(raw string) (state string, running bool, ok bool) {
	token := strings.ToLower(strings.TrimSpace(raw))
	switch token {
	case "running", "正在运行", "正在執行", "実行中", "실행 중",
		"wird ausgeführt", "en cours d'exécution", "en ejecución", "выполняется":
		return "Running", true, true
	case "ready", "就绪", "就緒", "準備完了", "준비",
		"bereit", "prêt", "listo", "готово":
		return "Ready", false, true
	case "disabled", "已禁用", "已停用", "無効", "사용 안 함",
		"deaktiviert", "désactivé", "deshabilitado", "отключено":
		return "Disabled", false, true
	case "queued", "已排队", "已排入佇列", "キューに格納済み", "대기 중",
		"in warteschlange", "en file d'attente", "en cola", "в очереди":
		return "Queued", false, true
	case "unknown", "未知", "不明", "알 수 없음",
		"unbekannt", "inconnu", "desconocido", "неизвестно":
		return "Unknown", false, true
	default:
		return "", false, false
	}
}

// ParseWindowsTasklistPIDs extracts PIDs for mgy.exe (excluding selfPID) from
// `tasklist.exe /fi "IMAGENAME eq mgy.exe" /fo csv /nh` output.
func ParseWindowsTasklistPIDs(raw string, selfPID int) []int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	r := csv.NewReader(strings.NewReader(trimmed))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	records, err := r.ReadAll()
	if err != nil {
		return nil
	}
	var pids []int
	for _, rec := range records {
		if len(rec) < 2 {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(rec[0]), "mgy.exe") {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(rec[1]))
		if err == nil && pid > 0 && pid != selfPID {
			pids = append(pids, pid)
		}
	}
	return pids
}

func isContextErr(ctx context.Context, err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return true
	}
	if ctx != nil && ctx.Err() != nil {
		return true
	}
	return false
}

// computeWindowsRestartPhaseTimeout allocates an independent timeout budget for one phase
// of Restart so an earlier phase (pre-check or Stop) can never consume the entire caller
// deadline and starve the Start phase.
func computeWindowsRestartPhaseTimeout(ctx context.Context, maxBudget time.Duration, shareDivisor int) time.Duration {
	if maxBudget <= 0 {
		return 0
	}
	if ctx == nil {
		return maxBudget
	}
	dl, ok := ctx.Deadline()
	if !ok {
		return maxBudget
	}
	rem := time.Until(dl)
	if rem <= 0 {
		return 0
	}
	if shareDivisor <= 1 {
		if rem < maxBudget {
			return rem
		}
		return maxBudget
	}
	share := rem / time.Duration(shareDivisor)
	if share <= 0 {
		share = rem
	}
	if share < maxBudget {
		return share
	}
	return maxBudget
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		if ctx != nil {
			return ctx.Err()
		}
		return nil
	}
	if ctx == nil {
		time.Sleep(d)
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// waitWindowsTaskNotRunning polls queryState until the task leaves Running, maxWait elapses,
// or ctx expires. Only explicit context.Canceled aborts with an error; reaching the stop-phase
// deadline after /end already succeeded returns nil so Restart can proceed to Start.
func waitWindowsTaskNotRunning(ctx context.Context, maxWait, pollInterval time.Duration, queryState func(context.Context) (string, error)) error {
	if queryState == nil {
		return nil
	}
	if maxWait <= 0 {
		maxWait = windowsStopWaitTimeout
	}
	if pollInterval <= 0 {
		pollInterval = windowsStopPollInterval
	}
	deadline := time.Now().Add(maxWait)
	if ctx != nil {
		if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
			deadline = dl
		}
	}
	for time.Now().Before(deadline) {
		if ctx != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				return ctx.Err()
			}
			if ctx.Err() != nil {
				return nil
			}
		}
		state, err := queryState(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || (ctx != nil && errors.Is(ctx.Err(), context.Canceled)) {
				return context.Canceled
			}
			return nil
		}
		if !strings.EqualFold(state, "Running") {
			return nil
		}
		wait := pollInterval
		if rem := time.Until(deadline); rem < wait {
			if rem <= 0 {
				return nil
			}
			wait = rem
		}
		if err := sleepWithContext(ctx, wait); err != nil {
			if errors.Is(err, context.Canceled) {
				return err
			}
			return nil
		}
	}
	return nil
}

// windowsServiceOps encapsulates the platform-independent orchestration for Windows service
// Start/Stop/Restart/Status/Uninstall so error classification and independent Restart timeout
// budgets are fully unit-tested on all operating systems.
type windowsServiceOps struct {
	taskName            string
	configPath          string
	logPath             string
	onBackend           func(string)
	queryTaskXML        func(ctx context.Context) ([]byte, error)
	queryTaskState      func(ctx context.Context) (string, error)
	runScheduledTask    func(ctx context.Context) error
	endScheduledTask    func(ctx context.Context) error
	deleteScheduledTask func(ctx context.Context) error
	hasHKCURun          func() (bool, string)
	loadUserSpec        func() (WindowsUserServiceSpec, error)
	deleteHKCURun       func() (bool, error)
	removeUserSpec      func() error
	startDetachedUser   func(ctx context.Context) error
	stopDetachedUser    func(ctx context.Context) error
	findOtherPID        func(ctx context.Context) int

	restartCheckTimeout time.Duration
	restartStopTimeout  time.Duration
	restartStartTimeout time.Duration
	restartPause        time.Duration
	stopWaitTimeout     time.Duration
	stopPollInterval    time.Duration
}

func (o *windowsServiceOps) setBackend(b string) {
	if o.onBackend != nil {
		o.onBackend(b)
	}
}

func (o *windowsServiceOps) checkTimeoutMax() time.Duration {
	if o.restartCheckTimeout > 0 {
		return o.restartCheckTimeout
	}
	return windowsRestartCheckTimeout
}

func (o *windowsServiceOps) stopTimeoutMax() time.Duration {
	if o.restartStopTimeout > 0 {
		return o.restartStopTimeout
	}
	return windowsRestartStopTimeout
}

func (o *windowsServiceOps) startTimeoutMax() time.Duration {
	if o.restartStartTimeout > 0 {
		return o.restartStartTimeout
	}
	return windowsRestartStartTimeout
}

func (o *windowsServiceOps) pauseDuration() time.Duration {
	if o.restartPause > 0 {
		return o.restartPause
	}
	return windowsRestartPauseDuration
}

func (o *windowsServiceOps) stopScheduledTask(ctx context.Context) error {
	if err := o.endScheduledTask(ctx); err != nil {
		return err
	}
	return waitWindowsTaskNotRunning(ctx, o.stopWaitTimeout, o.stopPollInterval, o.queryTaskState)
}

func (o *windowsServiceOps) Start(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("start service %s: %w", o.taskName, err)
	}
	_, err := o.queryTaskXML(ctx)
	if err == nil {
		o.setBackend(WindowsBackendTaskScheduler)
		return o.runScheduledTask(ctx)
	}
	if errors.Is(err, ErrElevationRequired) {
		return fmt.Errorf("%w: existing elevated scheduled task cannot be started without Administrator rights", ErrElevationRequired)
	}
	if !errors.Is(err, errWindowsTaskNotFound) {
		return fmt.Errorf("query scheduled task %s failed: %w", o.taskName, err)
	}
	if ok, _ := o.hasHKCURun(); ok {
		o.setBackend(WindowsBackendHKCURun)
		return o.startDetachedUser(ctx)
	}
	return ErrNotInstalled
}

func (o *windowsServiceOps) Stop(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("stop service %s: %w", o.taskName, err)
	}
	_, err := o.queryTaskXML(ctx)
	if err == nil {
		o.setBackend(WindowsBackendTaskScheduler)
		return o.stopScheduledTask(ctx)
	}
	if errors.Is(err, ErrElevationRequired) {
		return fmt.Errorf("%w: existing elevated scheduled task cannot be stopped without Administrator rights", ErrElevationRequired)
	}
	if !errors.Is(err, errWindowsTaskNotFound) {
		return fmt.Errorf("query scheduled task %s failed: %w", o.taskName, err)
	}
	if ok, _ := o.hasHKCURun(); ok {
		o.setBackend(WindowsBackendHKCURun)
		return o.stopDetachedUser(ctx)
	}
	return ErrNotInstalled
}

func (o *windowsServiceOps) Restart(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("restart service %s: %w", o.taskName, err)
	}

	checkTimeout := computeWindowsRestartPhaseTimeout(ctx, o.checkTimeoutMax(), 4)
	checkCtx, cancelCheck := context.WithTimeout(ctx, checkTimeout)
	_, taskErr := o.queryTaskXML(checkCtx)
	cancelCheck()

	if errors.Is(taskErr, ErrElevationRequired) {
		return fmt.Errorf("%w: existing elevated scheduled task cannot be restarted without Administrator rights", ErrElevationRequired)
	}
	if taskErr != nil && !errors.Is(taskErr, errWindowsTaskNotFound) {
		return fmt.Errorf("query scheduled task %s failed: %w", o.taskName, taskErr)
	}

	if taskErr == nil {
		o.setBackend(WindowsBackendTaskScheduler)

		stopTimeout := computeWindowsRestartPhaseTimeout(ctx, o.stopTimeoutMax(), 2)
		stopCtx, cancelStop := context.WithTimeout(ctx, stopTimeout)
		stopErr := o.stopScheduledTask(stopCtx)
		cancelStop()
		if stopErr != nil {
			return fmt.Errorf("stop service %s before restart: %w", o.taskName, stopErr)
		}

		if err := sleepWithContext(ctx, o.pauseDuration()); err != nil {
			return fmt.Errorf("restart service %s interrupted before start: %w", o.taskName, err)
		}

		startTimeout := computeWindowsRestartPhaseTimeout(ctx, o.startTimeoutMax(), 1)
		startCtx, cancelStart := context.WithTimeout(ctx, startTimeout)
		defer cancelStart()
		return o.runScheduledTask(startCtx)
	}

	if ok, _ := o.hasHKCURun(); ok {
		o.setBackend(WindowsBackendHKCURun)

		stopTimeout := computeWindowsRestartPhaseTimeout(ctx, o.stopTimeoutMax(), 2)
		stopCtx, cancelStop := context.WithTimeout(ctx, stopTimeout)
		stopErr := o.stopDetachedUser(stopCtx)
		cancelStop()
		if stopErr != nil {
			return fmt.Errorf("stop service %s before restart: %w", o.taskName, stopErr)
		}

		if err := sleepWithContext(ctx, o.pauseDuration()); err != nil {
			return fmt.Errorf("restart service %s interrupted before start: %w", o.taskName, err)
		}

		startTimeout := computeWindowsRestartPhaseTimeout(ctx, o.startTimeoutMax(), 1)
		startCtx, cancelStart := context.WithTimeout(ctx, startTimeout)
		defer cancelStart()
		return o.startDetachedUser(startCtx)
	}

	return ErrNotInstalled
}

func (o *windowsServiceOps) Status(ctx context.Context) (Status, error) {
	st := Status{
		Backend:    WindowsBackendTaskScheduler,
		Name:       o.taskName,
		ConfigPath: o.configPath,
		LogPath:    o.logPath,
		State:      "not installed",
	}

	if err := ctx.Err(); err != nil {
		return Status{}, fmt.Errorf("query scheduled task %s status: %w", o.taskName, err)
	}

	rawXML, err := o.queryTaskXML(ctx)
	if errors.Is(err, ErrElevationRequired) {
		return Status{}, fmt.Errorf("%w: existing elevated scheduled task cannot be inspected without Administrator rights", ErrElevationRequired)
	}
	if err != nil && !errors.Is(err, errWindowsTaskNotFound) {
		return Status{}, fmt.Errorf("query scheduled task %s failed: %w", o.taskName, err)
	}
	if err == nil {
		o.setBackend(WindowsBackendTaskScheduler)
		st.Installed = true
		st.State = "Unknown"

		if meta, pErr := ParseWindowsTaskXMLMetadata(rawXML); pErr == nil {
			st.BinaryPath = meta.Command
			st.Session0DesktopBlocked = IsWindowsNonHeadlessS4UTask(meta)
			var parts []string
			if meta.LogonType != "" {
				parts = append(parts, meta.LogonType)
			}
			if meta.RunLevel != "" {
				parts = append(parts, meta.RunLevel)
			}
			switch {
			case meta.HasBootTrigger && meta.HasLogonTrigger:
				parts = append(parts, "Boot+Logon")
			case meta.HasBootTrigger:
				parts = append(parts, "Boot")
			case meta.HasLogonTrigger:
				parts = append(parts, "Logon")
			}
			st.Detail = strings.Join(parts, " · ")
		}

		state, stateErr := o.queryTaskState(ctx)
		if stateErr != nil {
			if isContextErr(ctx, stateErr) {
				return Status{}, fmt.Errorf("query scheduled task %s state: %w", o.taskName, stateErr)
			}
		} else if state != "" {
			st.State = state
			st.Running = strings.EqualFold(state, "Running")
		}

		if st.Running && o.findOtherPID != nil {
			st.PID = o.findOtherPID(ctx)
		}
		return st, nil
	}

	if ok, cmdLine := o.hasHKCURun(); ok {
		o.setBackend(WindowsBackendHKCURun)
		st.Backend = WindowsBackendHKCURun
		st.ConfigPath = DefaultWindowsRunRegKey + `\` + o.taskName
		st.Installed = true
		st.State = "Ready"
		st.Detail = "CurrentUser · Zero-Admin · AtLogOn (headless)"

		if o.loadUserSpec != nil {
			if spec, sErr := o.loadUserSpec(); sErr == nil {
				if spec.BinaryPath != "" {
					st.BinaryPath = spec.BinaryPath
				}
				if spec.LogPath != "" {
					st.LogPath = spec.LogPath
				}
			} else if cmdLine != "" {
				st.BinaryPath = cmdLine
			}
		} else if cmdLine != "" {
			st.BinaryPath = cmdLine
		}

		if o.findOtherPID != nil {
			if pid := o.findOtherPID(ctx); pid > 0 {
				st.Running = true
				st.PID = pid
				st.State = "Running"
			}
		}
		return st, nil
	}

	return st, nil
}

func (o *windowsServiceOps) Uninstall(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, fmt.Errorf("uninstall service %s: %w", o.taskName, err)
	}
	_, taskErr := o.queryTaskXML(ctx)
	if errors.Is(taskErr, ErrElevationRequired) {
		return false, fmt.Errorf("%w: existing elevated scheduled task cannot be uninstalled without Administrator rights", ErrElevationRequired)
	}
	if taskErr != nil && !errors.Is(taskErr, errWindowsTaskNotFound) {
		return false, fmt.Errorf("query scheduled task %s failed: %w", o.taskName, taskErr)
	}

	hasTask := taskErr == nil
	hasHKCU, _ := o.hasHKCURun()
	hasSpec := false
	if o.loadUserSpec != nil {
		if _, specErr := o.loadUserSpec(); specErr == nil {
			hasSpec = true
		}
	}

	if !hasTask && !hasHKCU && !hasSpec {
		return false, nil
	}

	removedAny := false
	if hasHKCU || hasSpec {
		o.setBackend(WindowsBackendHKCURun)
		if !hasTask && o.stopDetachedUser != nil {
			_ = o.stopDetachedUser(ctx)
		}
		if o.deleteHKCURun != nil {
			deleted, err := o.deleteHKCURun()
			if err != nil {
				return false, fmt.Errorf("remove HKCU Run entry failed: %w", err)
			}
			if deleted {
				removedAny = true
			}
		}
		if o.removeUserSpec != nil {
			if err := o.removeUserSpec(); err == nil && hasSpec {
				removedAny = true
			}
		}
	}

	if hasTask {
		o.setBackend(WindowsBackendTaskScheduler)
		if o.endScheduledTask != nil {
			_ = o.endScheduledTask(ctx)
		}
		_ = sleepWithContext(ctx, o.pauseDuration())
		if err := o.deleteScheduledTask(ctx); err != nil {
			return removedAny, err
		}
		removedAny = true
	}
	return removedAny, nil
}
