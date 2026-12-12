package service

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// LinuxUnitPath returns ~/.config/systemd/user/mgy.service.
func LinuxUnitPath(homeDir string) string {
	return filepath.Join(homeDir, ".config", "systemd", "user", DefaultLinuxUnit)
}

func quoteSystemdArg(s string) string {
	// Escape backslashes, double quotes, and systemd specifiers (%) safely.
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`)
	escaped := r.Replace(s)
	if escaped == "" || strings.ContainsAny(escaped, " \t'\"\\$") {
		return `"` + escaped + `"`
	}
	return escaped
}

func quoteSystemdExecArg(s string) string {
	// ExecStart= performs $VAR / ${VAR} environment expansion even inside double quotes;
	// double '$' -> '$$' so literal dollar signs in paths or arguments are preserved.
	// Also quote ';' so standalone semicolons are never parsed as systemd command separators.
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`, `$`, `$$`)
	escaped := r.Replace(s)
	if escaped == "" || strings.ContainsAny(escaped, " \t'\"\\$;") {
		return `"` + escaped + `"`
	}
	return escaped
}

func escapeSystemdValue(s string) string {
	return strings.ReplaceAll(s, "%", "%%")
}

// escapeSystemdWorkingDir formats WorkingDirectory= safely without outer quotes (systemd's
// config_parse_working_directory does not unquote "..."), escaping '%' -> '%%' and appending
// '/' if a trailing '\' would otherwise trigger systemd line-continuation into ExecStart=.
func escapeSystemdWorkingDir(s string) string {
	escaped := escapeSystemdValue(s)
	if strings.HasSuffix(escaped, `\`) {
		escaped += "/"
	}
	return escaped
}

// RenderLinuxUnit generates a systemd --user service unit for mgy.
func RenderLinuxUnit(cfg InstallConfig, homeDir string) (string, error) {
	norm, err := NormalizeInstallConfig(cfg)
	if err != nil {
		return "", err
	}
	// Pass -log-file directly to mgy so service.log uses the built-in 10 MiB rotating
	// writer (0600) instead of growing unboundedly via systemd StandardOutput=append:.
	// Stdout/stderr go to journald so `journalctl --user -u mgy.service` also works.
	args, err := BuildServiceArgs(norm, true)
	if err != nil {
		return "", err
	}

	tokens := make([]string, 0, 1+len(args))
	tokens = append(tokens, quoteSystemdExecArg(norm.BinaryPath))
	for _, a := range args {
		tokens = append(tokens, quoteSystemdExecArg(a))
	}

	pathParts := []string{"/usr/local/bin", "/usr/bin", "/bin"}
	if trimmedHome := strings.TrimSpace(homeDir); trimmedHome != "" {
		posixHome := strings.ReplaceAll(trimmedHome, `\`, "/")
		pathParts = append([]string{path.Join(posixHome, ".local", "bin")}, pathParts...)
	}

	unit := fmt.Sprintf(`[Unit]
Description=Multigravity (mgy) Gateway Service
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=%s
ExecStart=%s
Restart=always
RestartSec=5
Environment=%s
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=default.target
`,
		escapeSystemdWorkingDir(norm.DataDir),
		strings.Join(tokens, " "),
		quoteSystemdArg("PATH="+strings.Join(pathParts, ":")),
	)

	return unit, nil
}
