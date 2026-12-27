package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

const sampleWindowsTaskXML = `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <Triggers>
    <LogonTrigger><Enabled>true</Enabled></LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Actions Context="Author">
    <Exec>
      <Command>C:\Windows\System32\conhost.exe</Command>
      <Arguments>--headless "C:\Users\Alice\.local\bin\mgy.exe" run -qr=false</Arguments>
      <WorkingDirectory>C:\Users\Alice\.multigravity</WorkingDirectory>
    </Exec>
  </Actions>
</Task>`

func TestClassifyWindowsTaskHRESULT(t *testing.T) {
	cases := []struct {
		name  string
		hr    uint32
		scode uint32
		want  windowsTaskErrorKind
	}{
		{name: "zero", hr: 0, scode: 0, want: windowsTaskErrNone},
		{name: "direct_file_not_found", hr: 0x80070002, want: windowsTaskErrNotFound},
		{name: "direct_path_not_found", hr: 0x80070003, want: windowsTaskErrNotFound},
		{name: "direct_access_denied", hr: 0x80070005, want: windowsTaskErrAccessDenied},
		{name: "disp_exception_file_not_found", hr: 0x80020009, scode: 0x80070002, want: windowsTaskErrNotFound},
		{name: "disp_exception_path_not_found", hr: 0x80020009, scode: 0x80070003, want: windowsTaskErrNotFound},
		{name: "disp_exception_access_denied", hr: 0x80020009, scode: 0x80070005, want: windowsTaskErrAccessDenied},
		{name: "disp_exception_rpc_unavailable", hr: 0x80020009, scode: 0x800706BA, want: windowsTaskErrOther},
		{name: "class_not_registered", hr: 0x80040154, want: windowsTaskErrOther},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyWindowsTaskHRESULT(tc.hr, tc.scode); got != tc.want {
				t.Fatalf("classifyWindowsTaskHRESULT(0x%08x, 0x%08x) = %v, want %v", tc.hr, tc.scode, got, tc.want)
			}
		})
	}
}

func TestFormatWindowsTaskStateCode(t *testing.T) {
	cases := []struct {
		code        int
		wantState   string
		wantRunning bool
		wantOK      bool
	}{
		{0, "Unknown", false, true},
		{1, "Disabled", false, true},
		{2, "Queued", false, true},
		{3, "Ready", false, true},
		{4, "Running", true, true},
		{-1, "", false, false},
		{5, "", false, false},
	}
	for _, tc := range cases {
		st, run, ok := FormatWindowsTaskStateCode(tc.code)
		if st != tc.wantState || run != tc.wantRunning || ok != tc.wantOK {
			t.Fatalf("FormatWindowsTaskStateCode(%d) = (%q, %v, %v), want (%q, %v, %v)",
				tc.code, st, run, ok, tc.wantState, tc.wantRunning, tc.wantOK)
		}
	}
}

func TestIsWindowsTaskNotFound(t *testing.T) {
	positives := []string{
		"ERROR: The system cannot find the file specified.",
		"ERROR: The system cannot find the path specified.",
		"错误: 系统找不到指定的文件。",
		"错误: 系统找不到指定的路径。",
		"錯誤: 系統找不到指定的檔案。",
		"エラー: 指定されたファイルが見つかりません。",
		"오류: 지정된 파일을 찾을 수 없습니다.",
		"FEHLER: Das System kann die angegebene Datei nicht finden.",
		"ERREUR : Le fichier spécifié est introuvable.",
		"ERROR: El sistema no puede encontrar el archivo especificado.",
		"ОШИБКА: Не удается найти указанный файл.",
		"Invoke(GetTask): hr=0x80020009 scode=0x80070002",
		"Invoke(GetTask): hr=0x80020009 scode=0x80070003",
	}
	for _, s := range positives {
		if !IsWindowsTaskNotFound(s) {
			t.Fatalf("IsWindowsTaskNotFound(%q) = false, want true", s)
		}
	}

	negatives := []string{
		"",
		"ERROR: Access is denied.",
		"错误: 拒绝访问。",
		"context deadline exceeded",
		"fork/exec powershell.exe: Access is denied.",
		"0x80070005",
		"0x800706BA",
	}
	for _, s := range negatives {
		if IsWindowsTaskNotFound(s) {
			t.Fatalf("IsWindowsTaskNotFound(%q) = true, want false", s)
		}
	}
}

func TestParseWindowsSchtasksCSVState(t *testing.T) {
	cases := []struct {
		name        string
		raw         string
		wantState   string
		wantRunning bool
		wantOK      bool
	}{
		{name: "en_running", raw: `"\MultigravityGateway","N/A","Running"` + "\r\n", wantState: "Running", wantRunning: true, wantOK: true},
		{name: "en_ready", raw: `"\MultigravityGateway","N/A","Ready"` + "\n", wantState: "Ready", wantRunning: false, wantOK: true},
		{name: "zh_cn_running", raw: `"\MultigravityGateway","N/A","正在运行"` + "\r\n", wantState: "Running", wantRunning: true, wantOK: true},
		{name: "zh_cn_ready", raw: `"\MultigravityGateway","N/A","就绪"`, wantState: "Ready", wantRunning: false, wantOK: true},
		{name: "zh_cn_disabled", raw: `"\MultigravityGateway","N/A","已禁用"`, wantState: "Disabled", wantRunning: false, wantOK: true},
		{name: "zh_tw_queued", raw: `"\MultigravityGateway","N/A","已排入佇列"`, wantState: "Queued", wantRunning: false, wantOK: true},
		{name: "ja_running", raw: `"\MultigravityGateway","N/A","実行中"`, wantState: "Running", wantRunning: true, wantOK: true},
		{name: "multi_row_prefers_running", raw: "\"\\MultigravityGateway\",\"N/A\",\"Ready\"\r\n\"\\MultigravityGateway\",\"N/A\",\"Running\"\r\n", wantState: "Running", wantRunning: true, wantOK: true},
		{name: "error_output", raw: "ERROR: The system cannot find the file specified.", wantState: "", wantRunning: false, wantOK: false},
		{name: "empty", raw: "  \r\n", wantState: "", wantRunning: false, wantOK: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, run, ok := ParseWindowsSchtasksCSVState(tc.raw)
			if st != tc.wantState || run != tc.wantRunning || ok != tc.wantOK {
				t.Fatalf("ParseWindowsSchtasksCSVState(%q) = (%q, %v, %v), want (%q, %v, %v)",
					tc.raw, st, run, ok, tc.wantState, tc.wantRunning, tc.wantOK)
			}
		})
	}
}

func TestParseWindowsTasklistPIDs(t *testing.T) {
	raw := "\"mgy.exe\",\"1001\",\"Console\",\"1\",\"28,412 K\"\r\n" +
		"\"mgy.exe\",\"2002\",\"Console\",\"1\",\"29,100 K\"\r\n" +
		"\"other.exe\",\"3003\",\"Console\",\"1\",\"10,000 K\"\r\n"
	got := ParseWindowsTasklistPIDs(raw, 1001)
	if len(got) != 1 || got[0] != 2002 {
		t.Fatalf("ParseWindowsTasklistPIDs = %v, want [2002]", got)
	}
	if empty := ParseWindowsTasklistPIDs("INFO: No tasks are running which match the specified criteria.\r\n", 1001); len(empty) != 0 {
		t.Fatalf("expected empty pids for INFO message, got %v", empty)
	}
}

func newTestWindowsOps() *windowsServiceOps {
	return &windowsServiceOps{
		taskName:   DefaultWindowsTaskName,
		configPath: `\` + DefaultWindowsTaskName,
		logPath:    `C:\Users\Alice\.multigravity\logs\service.log`,
		queryTaskXML: func(ctx context.Context) ([]byte, error) {
			return []byte(sampleWindowsTaskXML), nil
		},
		queryTaskState: func(ctx context.Context) (string, error) {
			return "Ready", nil
		},
		runScheduledTask:    func(ctx context.Context) error { return nil },
		endScheduledTask:    func(ctx context.Context) error { return nil },
		deleteScheduledTask: func(ctx context.Context) error { return nil },
		hasHKCURun:          func() (bool, string) { return false, "" },
		loadUserSpec:        func() (WindowsUserServiceSpec, error) { return WindowsUserServiceSpec{}, errors.New("no spec") },
		deleteHKCURun:       func() (bool, error) { return false, nil },
		removeUserSpec:      func() error { return nil },
		startDetachedUser:   func(ctx context.Context) error { return nil },
		stopDetachedUser:    func(ctx context.Context) error { return nil },
		findOtherPID:        func(ctx context.Context) int { return 0 },
		restartPause:        5 * time.Millisecond,
		stopWaitTimeout:     80 * time.Millisecond,
		stopPollInterval:    10 * time.Millisecond,
	}
}

func TestWindowsServiceOps_ErrorClassificationDoesNotSwallowTimeoutAsNotInstalled(t *testing.T) {
	ctx := context.Background()

	t.Run("deadline_exceeded_propagates_never_not_installed", func(t *testing.T) {
		ops := newTestWindowsOps()
		ops.queryTaskXML = func(ctx context.Context) ([]byte, error) {
			return nil, fmt.Errorf("query scheduled task XML: %w", context.DeadlineExceeded)
		}

		for name, fn := range map[string]func() error{
			"Start":   func() error { return ops.Start(ctx) },
			"Stop":    func() error { return ops.Stop(ctx) },
			"Restart": func() error { return ops.Restart(ctx) },
			"Status":  func() error { _, err := ops.Status(ctx); return err },
			"Uninstall": func() error {
				removed, err := ops.Uninstall(ctx)
				if removed {
					t.Fatalf("Uninstall reported removed=true on timeout")
				}
				return err
			},
		} {
			err := fn()
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("%s err = %v, want context.DeadlineExceeded", name, err)
			}
			if errors.Is(err, ErrNotInstalled) {
				t.Fatalf("%s erroneously swallowed timeout as ErrNotInstalled: %v", name, err)
			}
		}
	})

	t.Run("generic_exec_error_propagates_never_not_installed", func(t *testing.T) {
		rpcErr := errors.New("RPC server unavailable (0x800706BA)")
		ops := newTestWindowsOps()
		ops.queryTaskXML = func(ctx context.Context) ([]byte, error) {
			return nil, rpcErr
		}

		for name, fn := range map[string]func() error{
			"Start":     func() error { return ops.Start(ctx) },
			"Stop":      func() error { return ops.Stop(ctx) },
			"Restart":   func() error { return ops.Restart(ctx) },
			"Status":    func() error { _, err := ops.Status(ctx); return err },
			"Uninstall": func() error { _, err := ops.Uninstall(ctx); return err },
		} {
			err := fn()
			if !errors.Is(err, rpcErr) {
				t.Fatalf("%s err = %v, want %v", name, err, rpcErr)
			}
			if errors.Is(err, ErrNotInstalled) {
				t.Fatalf("%s erroneously swallowed exec error as ErrNotInstalled: %v", name, err)
			}
		}
	})

	t.Run("access_denied_maps_to_elevation_required", func(t *testing.T) {
		ops := newTestWindowsOps()
		ops.queryTaskXML = func(ctx context.Context) ([]byte, error) {
			return nil, fmt.Errorf("%w: COM 0x80070005", ErrElevationRequired)
		}

		for name, fn := range map[string]func() error{
			"Start":     func() error { return ops.Start(ctx) },
			"Stop":      func() error { return ops.Stop(ctx) },
			"Restart":   func() error { return ops.Restart(ctx) },
			"Status":    func() error { _, err := ops.Status(ctx); return err },
			"Uninstall": func() error { _, err := ops.Uninstall(ctx); return err },
		} {
			err := fn()
			if !errors.Is(err, ErrElevationRequired) {
				t.Fatalf("%s err = %v, want ErrElevationRequired", name, err)
			}
		}
	})

	t.Run("confirmed_not_found_without_hkcu_returns_not_installed", func(t *testing.T) {
		ops := newTestWindowsOps()
		ops.queryTaskXML = func(ctx context.Context) ([]byte, error) {
			return nil, errWindowsTaskNotFound
		}

		if err := ops.Start(ctx); !errors.Is(err, ErrNotInstalled) {
			t.Fatalf("Start err = %v, want ErrNotInstalled", err)
		}
		if err := ops.Stop(ctx); !errors.Is(err, ErrNotInstalled) {
			t.Fatalf("Stop err = %v, want ErrNotInstalled", err)
		}
		if err := ops.Restart(ctx); !errors.Is(err, ErrNotInstalled) {
			t.Fatalf("Restart err = %v, want ErrNotInstalled", err)
		}
		st, err := ops.Status(ctx)
		if err != nil || st.Installed || st.State != "not installed" {
			t.Fatalf("Status = (%+v, %v), want not installed with nil err", st, err)
		}
		removed, err := ops.Uninstall(ctx)
		if err != nil || removed {
			t.Fatalf("Uninstall = (%v, %v), want (false, nil)", removed, err)
		}
	})

	t.Run("confirmed_not_found_with_hkcu_uses_hkcu_fallback", func(t *testing.T) {
		ops := newTestWindowsOps()
		ops.queryTaskXML = func(ctx context.Context) ([]byte, error) {
			return nil, errWindowsTaskNotFound
		}
		ops.hasHKCURun = func() (bool, string) { return true, `"C:\mgy.exe" run -qr=false` }
		var backend string
		ops.onBackend = func(b string) { backend = b }
		started := false
		ops.startDetachedUser = func(ctx context.Context) error { started = true; return nil }

		if err := ops.Start(ctx); err != nil {
			t.Fatalf("Start with HKCU fallback failed: %v", err)
		}
		if !started || backend != WindowsBackendHKCURun {
			t.Fatalf("expected HKCU fallback start, started=%v backend=%q", started, backend)
		}
	})
}

func TestWindowsServiceOps_StatusReportsRunningUnknownAndTimeoutAccurately(t *testing.T) {
	t.Run("running_task_reports_running_and_pid", func(t *testing.T) {
		ops := newTestWindowsOps()
		ops.queryTaskState = func(ctx context.Context) (string, error) { return "Running", nil }
		ops.findOtherPID = func(ctx context.Context) int { return 4321 }

		st, err := ops.Status(context.Background())
		if err != nil {
			t.Fatalf("Status: %v", err)
		}
		if !st.Installed || !st.Running || st.State != "Running" || st.PID != 4321 {
			t.Fatalf("unexpected running Status: %+v", st)
		}
		if !strings.Contains(st.Detail, "InteractiveToken") || !strings.Contains(st.Detail, "LeastPrivilege") {
			t.Fatalf("unexpected Detail: %q", st.Detail)
		}
	})

	t.Run("state_query_non_context_error_reports_unknown_not_ready", func(t *testing.T) {
		ops := newTestWindowsOps()
		ops.queryTaskState = func(ctx context.Context) (string, error) {
			return "", errors.New("COM activation failed")
		}

		st, err := ops.Status(context.Background())
		if err != nil {
			t.Fatalf("Status: %v", err)
		}
		if !st.Installed || st.Running || st.State != "Unknown" {
			t.Fatalf("expected Installed=true Running=false State=Unknown, got %+v", st)
		}
	})

	t.Run("state_query_timeout_propagates_error", func(t *testing.T) {
		ops := newTestWindowsOps()
		ops.queryTaskState = func(ctx context.Context) (string, error) {
			return "", context.DeadlineExceeded
		}

		_, err := ops.Status(context.Background())
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Status err = %v, want context.DeadlineExceeded", err)
		}
	})
}

func TestWindowsServiceOps_RestartIndependentTimeouts(t *testing.T) {
	t.Run("slow_stop_wait_cannot_starve_start_phase", func(t *testing.T) {
		ops := newTestWindowsOps()
		ops.restartCheckTimeout = 150 * time.Millisecond
		ops.restartStopTimeout = 300 * time.Millisecond
		ops.restartStartTimeout = 300 * time.Millisecond
		ops.restartPause = 5 * time.Millisecond
		// Make stopWaitTimeout longer than stopCtx budget so wait loop rides stopCtx to its deadline.
		ops.stopWaitTimeout = 2 * time.Second
		ops.stopPollInterval = 15 * time.Millisecond

		var stopDeadline, startDeadline time.Time
		var startCtxErr error
		var startRemaining time.Duration
		startCalled := false

		ops.endScheduledTask = func(ctx context.Context) error {
			stopDeadline, _ = ctx.Deadline()
			return nil
		}
		// Keep returning Running so waitWindowsTaskNotRunning consumes the full stopCtx budget.
		ops.queryTaskState = func(ctx context.Context) (string, error) {
			return "Running", nil
		}
		ops.runScheduledTask = func(ctx context.Context) error {
			startCalled = true
			startCtxErr = ctx.Err()
			startDeadline, _ = ctx.Deadline()
			startRemaining = time.Until(startDeadline)
			return nil
		}

		parentCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		parentDeadline, _ := parentCtx.Deadline()

		if err := ops.Restart(parentCtx); err != nil {
			t.Fatalf("Restart failed: %v", err)
		}
		if !startCalled {
			t.Fatalf("expected Start phase to run even after Stop wait exhausted stopCtx")
		}
		if startCtxErr != nil {
			t.Fatalf("startCtx was already expired: %v", startCtxErr)
		}
		if startRemaining <= 20*time.Millisecond {
			t.Fatalf("startCtx had too little remaining budget: %v", startRemaining)
		}
		if !stopDeadline.Before(parentDeadline.Add(-100 * time.Millisecond)) {
			t.Fatalf("stopDeadline (%v) was not bounded independently of parentDeadline (%v)", stopDeadline, parentDeadline)
		}
	})

	t.Run("stop_command_timeout_fails_with_deadline_exceeded_not_not_installed", func(t *testing.T) {
		ops := newTestWindowsOps()
		ops.restartCheckTimeout = 100 * time.Millisecond
		ops.restartStopTimeout = 80 * time.Millisecond
		ops.restartStartTimeout = 200 * time.Millisecond

		startCalled := false
		ops.endScheduledTask = func(ctx context.Context) error {
			<-ctx.Done()
			return fmt.Errorf("schtasks /end failed: %w", ctx.Err())
		}
		ops.runScheduledTask = func(ctx context.Context) error {
			startCalled = true
			return nil
		}

		parentCtx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		defer cancel()

		begin := time.Now()
		err := ops.Restart(parentCtx)
		elapsed := time.Since(begin)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Restart err = %v, want context.DeadlineExceeded", err)
		}
		if errors.Is(err, ErrNotInstalled) {
			t.Fatalf("Restart misclassified stop timeout as ErrNotInstalled: %v", err)
		}
		if startCalled {
			t.Fatalf("Start should not run when Stop command itself timed out")
		}
		if elapsed > 500*time.Millisecond {
			t.Fatalf("Stop timeout took %v, expected independent stop budget (~80ms)", elapsed)
		}
	})

	t.Run("expired_parent_context_returns_deadline_exceeded", func(t *testing.T) {
		ops := newTestWindowsOps()
		expiredCtx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()

		err := ops.Restart(expiredCtx)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Restart(expiredCtx) = %v, want context.DeadlineExceeded", err)
		}
		if errors.Is(err, ErrNotInstalled) {
			t.Fatalf("Restart(expiredCtx) returned ErrNotInstalled")
		}
	})

	t.Run("parent_cancel_aborts_before_start", func(t *testing.T) {
		ops := newTestWindowsOps()
		ops.stopWaitTimeout = 2 * time.Second
		ops.stopPollInterval = 15 * time.Millisecond
		parentCtx, cancel := context.WithCancel(context.Background())

		startCalled := false
		ops.queryTaskState = func(ctx context.Context) (string, error) {
			cancel()
			return "Running", nil
		}
		ops.runScheduledTask = func(ctx context.Context) error {
			startCalled = true
			return nil
		}

		err := ops.Restart(parentCtx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Restart(canceled) = %v, want context.Canceled", err)
		}
		if startCalled {
			t.Fatalf("Start must not run after parent cancellation")
		}
	})

	t.Run("hkcu_run_restart_uses_independent_stop_and_start_budgets", func(t *testing.T) {
		ops := newTestWindowsOps()
		ops.queryTaskXML = func(ctx context.Context) ([]byte, error) {
			return nil, errWindowsTaskNotFound
		}
		ops.hasHKCURun = func() (bool, string) { return true, `"C:\mgy.exe" run -qr=false` }

		var stopCalled, startCalled bool
		var stopDL, startDL time.Time
		ops.stopDetachedUser = func(ctx context.Context) error {
			stopCalled = true
			stopDL, _ = ctx.Deadline()
			return nil
		}
		ops.startDetachedUser = func(ctx context.Context) error {
			startCalled = true
			startDL, _ = ctx.Deadline()
			return nil
		}

		parentCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := ops.Restart(parentCtx); err != nil {
			t.Fatalf("HKCU Restart failed: %v", err)
		}
		if !stopCalled || !startCalled {
			t.Fatalf("expected both stop and start to run (stop=%v start=%v)", stopCalled, startCalled)
		}
		if !stopDL.Before(startDL) {
			t.Fatalf("expected stop deadline (%v) to precede start deadline (%v)", stopDL, startDL)
		}
	})
}

func TestComputeWindowsRestartPhaseTimeout(t *testing.T) {
	if got := computeWindowsRestartPhaseTimeout(context.Background(), 15*time.Second, 2); got != 15*time.Second {
		t.Fatalf("no-deadline budget = %v, want 15s", got)
	}

	ctx35, cancel35 := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel35()
	if got := computeWindowsRestartPhaseTimeout(ctx35, 15*time.Second, 2); got != 15*time.Second {
		t.Fatalf("35s ctx stop budget = %v, want 15s", got)
	}

	ctx20, cancel20 := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel20()
	got20 := computeWindowsRestartPhaseTimeout(ctx20, 15*time.Second, 2)
	if got20 < 9*time.Second || got20 > 10*time.Second+50*time.Millisecond {
		t.Fatalf("20s ctx stop budget = %v, want ~10s", got20)
	}

	expired, cancelExp := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExp()
	if got := computeWindowsRestartPhaseTimeout(expired, 15*time.Second, 2); got != 0 {
		t.Fatalf("expired ctx budget = %v, want 0", got)
	}
}
