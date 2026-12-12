package service

import (
	"strings"
	"testing"
)

func TestRenderLinuxUnit_QuotesSemicolonAndTrailingBackslashWorkingDir(t *testing.T) {
	// 1. Trailing backslash in WorkingDirectory must NOT wrap in double quotes (systemd does not
	// unquote WorkingDirectory=), and must append '/' so trailing '\' cannot trigger line continuation.
	unit, err := RenderLinuxUnit(InstallConfig{
		BinaryPath: "/opt/mgy;evil/bin/mgy",
		DataDir:    `/tmp/mgy-data-trailing\`,
		Port:       58900,
	}, "/home/tester")
	if err != nil {
		t.Fatalf("RenderLinuxUnit: %v", err)
	}
	if !strings.Contains(unit, "WorkingDirectory=/tmp/mgy-data-trailing\\/\n") {
		t.Fatalf("WorkingDirectory with trailing backslash must be unquoted and slash-terminated:\n%s", unit)
	}
	if strings.Contains(unit, `WorkingDirectory="`) {
		t.Fatalf("WorkingDirectory must never be double-quoted (fails systemd-analyze verify):\n%s", unit)
	}
	// Semicolon in ExecStart argument must be quoted.
	if !strings.Contains(unit, `ExecStart="/opt/mgy;evil/bin/mgy"`) {
		t.Fatalf("ExecStart binary path with semicolon not safely quoted:\n%s", unit)
	}

	// 2. Spaces and '%' in WorkingDirectory stay unquoted with '%' doubled to '%%'.
	unitSpaces, err := RenderLinuxUnit(InstallConfig{
		BinaryPath: "/usr/local/bin/mgy",
		DataDir:    "/tmp/mgy data 100%",
		Port:       58900,
	}, "/home/tester")
	if err != nil {
		t.Fatalf("RenderLinuxUnit(spaces): %v", err)
	}
	if !strings.Contains(unitSpaces, "WorkingDirectory=/tmp/mgy data 100%%\n") {
		t.Fatalf("WorkingDirectory with spaces/percent formatted incorrectly:\n%s", unitSpaces)
	}
}

func TestIsWindowsTaskAccessDenied(t *testing.T) {
	positives := []string{
		"ACCESS_DENIED",
		"ERROR: Access is denied.",
		"Exception HRESULT: 0x80070005 (E_ACCESSDENIED)",
		"错误: 拒绝访问。",
		"錯誤: 存取被拒。",
		"エラー: アクセスが拒否されました。",
		"오류: 액세스가 거부되었습니다.",
		"FEHLER: Zugriff verweigert",
		"ERREUR : Accès refusé.",
		"ERROR: Acceso denegado.",
		"ОШИБКА: Отказано в доступе.",
	}
	for _, sample := range positives {
		if !IsWindowsTaskAccessDenied(sample) {
			t.Fatalf("IsWindowsTaskAccessDenied(%q) = false, want true", sample)
		}
	}

	negatives := []string{
		"",
		"NOT_FOUND",
		"ERROR: The system cannot find the file specified.",
		"Ready",
	}
	for _, sample := range negatives {
		if IsWindowsTaskAccessDenied(sample) {
			t.Fatalf("IsWindowsTaskAccessDenied(%q) = true, want false", sample)
		}
	}
}
