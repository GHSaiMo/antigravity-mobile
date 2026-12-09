package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/logx"
)

const cliJSONSchemaVersion = 1

// Stable error codes for the v1 CLI --json contract (see docs/cli_json_contract.md).
const (
	cliErrInvalidArgs       = "invalid_args"
	cliErrGatewayOffline    = "gateway_offline"
	cliErrUnauthorized      = "unauthorized"
	cliErrNotFound          = "not_found"
	cliErrConflict          = "conflict"
	cliErrTimeout           = "timeout"
	cliErrRateLimited       = "rate_limited"
	cliErrPackageManaged    = "package_managed"
	cliErrBinaryLocked      = "binary_locked"
	cliErrElevationRequired = "elevation_required"
	cliErrNetworkError      = "network_error"
	cliErrInternalError     = "internal_error"
)

// cliCapabilitiesV1 reports contract capabilities actually implemented in this binary.
// External callers probe this slice via `mgy version --json`.
var cliCapabilitiesV1 = []string{
	"envelope.v1",
	"version.v1",
	"status.v1",
	"stop.v1",
	"pair.v1",
	"devices.v1",
	"update.v1",
	"instances.v1",
}

type globalCLIOptions struct {
	JSON               bool
	DataDir            string
	Profile            string
	AntigravityDataDir string
	HostName           string
	Lang               string
}

type cliJSONEnvelope struct {
	SchemaVersion int           `json:"schema_version"`
	Command       string        `json:"command"`
	OK            bool          `json:"ok"`
	Data          any           `json:"data,omitempty"`
	Error         *cliJSONError `json:"error,omitempty"`
}

type cliJSONError struct {
	Code              string         `json:"code"`
	Message           string         `json:"message"`
	RetryAfterSeconds *int           `json:"retry_after_seconds"`
	Details           map[string]any `json:"details,omitempty"`
}

// extractGlobalCLIFlags extracts --json, --data-dir, --profile, --antigravity-data-dir, --host-name,
// and --lang anywhere in args (up to "--") so that profile/data-dir/host overrides take effect before
// config.LoadDotEnv() and trailing flags such as `mgy clear <id> --json` work uniformly across all subcommands.
func extractGlobalCLIFlags(args []string) ([]string, globalCLIOptions, error) {
	var opts globalCLIOptions
	filtered := make([]string, 0, len(args))
	var parseErr error

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			filtered = append(filtered, args[i:]...)
			break
		}

		// --json / -json / --json=<bool> / -json=<bool>
		if arg == "--json" || arg == "-json" {
			opts.JSON = true
			continue
		}
		if strings.HasPrefix(arg, "--json=") || strings.HasPrefix(arg, "-json=") {
			rawVal := arg[strings.IndexByte(arg, '=')+1:]
			b, err := strconv.ParseBool(strings.TrimSpace(rawVal))
			if err != nil {
				opts.JSON = true
				if parseErr == nil {
					parseErr = fmt.Errorf("invalid boolean value for %s: %q", arg[:strings.IndexByte(arg, '=')], rawVal)
				}
				continue
			}
			opts.JSON = b
			continue
		}

		// --data-dir / -data-dir / --data-dir=<path> / -data-dir=<path>
		if arg == "--data-dir" || arg == "-data-dir" {
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" || strings.HasPrefix(args[i+1], "-") {
				if parseErr == nil {
					parseErr = fmt.Errorf("flag %s requires a directory path value", arg)
				}
				continue
			}
			opts.DataDir = strings.TrimSpace(args[i+1])
			i++
			continue
		}
		if strings.HasPrefix(arg, "--data-dir=") || strings.HasPrefix(arg, "-data-dir=") {
			rawVal := strings.TrimSpace(arg[strings.IndexByte(arg, '=')+1:])
			if rawVal == "" {
				if parseErr == nil {
					parseErr = fmt.Errorf("flag %s requires a non-empty directory path", arg[:strings.IndexByte(arg, '=')])
				}
				continue
			}
			opts.DataDir = rawVal
			continue
		}

		// --profile / -profile / --profile=<name> / -profile=<name>
		if arg == "--profile" || arg == "-profile" {
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" || strings.HasPrefix(args[i+1], "-") {
				if parseErr == nil {
					parseErr = fmt.Errorf("flag %s requires a profile name value", arg)
				}
				continue
			}
			opts.Profile = strings.TrimSpace(args[i+1])
			i++
			continue
		}
		if strings.HasPrefix(arg, "--profile=") || strings.HasPrefix(arg, "-profile=") {
			rawVal := strings.TrimSpace(arg[strings.IndexByte(arg, '=')+1:])
			if rawVal == "" {
				if parseErr == nil {
					parseErr = fmt.Errorf("flag %s requires a non-empty profile name", arg[:strings.IndexByte(arg, '=')])
				}
				continue
			}
			opts.Profile = rawVal
			continue
		}

		// --antigravity-data-dir / -antigravity-data-dir / --antigravity-data-dir=<path> / -antigravity-data-dir=<path>
		if arg == "--antigravity-data-dir" || arg == "-antigravity-data-dir" {
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" || strings.HasPrefix(args[i+1], "-") {
				if parseErr == nil {
					parseErr = fmt.Errorf("flag %s requires a directory path value", arg)
				}
				continue
			}
			opts.AntigravityDataDir = strings.TrimSpace(args[i+1])
			i++
			continue
		}
		if strings.HasPrefix(arg, "--antigravity-data-dir=") || strings.HasPrefix(arg, "-antigravity-data-dir=") {
			rawVal := strings.TrimSpace(arg[strings.IndexByte(arg, '=')+1:])
			if rawVal == "" {
				if parseErr == nil {
					parseErr = fmt.Errorf("flag %s requires a non-empty directory path", arg[:strings.IndexByte(arg, '=')])
				}
				continue
			}
			opts.AntigravityDataDir = rawVal
			continue
		}

		// --host-name / -host-name / --host-name=<name> / -host-name=<name>
		if arg == "--host-name" || arg == "-host-name" {
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" || strings.HasPrefix(args[i+1], "-") {
				if parseErr == nil {
					parseErr = fmt.Errorf("flag %s requires a display name value", arg)
				}
				continue
			}
			opts.HostName = strings.TrimSpace(args[i+1])
			i++
			continue
		}
		if strings.HasPrefix(arg, "--host-name=") || strings.HasPrefix(arg, "-host-name=") {
			rawVal := strings.TrimSpace(arg[strings.IndexByte(arg, '=')+1:])
			if rawVal == "" {
				if parseErr == nil {
					parseErr = fmt.Errorf("flag %s requires a non-empty display name", arg[:strings.IndexByte(arg, '=')])
				}
				continue
			}
			opts.HostName = rawVal
			continue
		}

		// --lang / -lang / --lang=<val> / -lang=<val>
		if arg == "--lang" || arg == "-lang" {
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" || strings.HasPrefix(args[i+1], "-") {
				if parseErr == nil {
					parseErr = fmt.Errorf("flag %s requires a language code value", arg)
				}
				continue
			}
			opts.Lang = strings.TrimSpace(args[i+1])
			i++
			continue
		} else if strings.HasPrefix(arg, "--lang=") {
			opts.Lang = strings.TrimSpace(strings.TrimPrefix(arg, "--lang="))
			continue
		} else if strings.HasPrefix(arg, "-lang=") {
			opts.Lang = strings.TrimSpace(strings.TrimPrefix(arg, "-lang="))
			continue
		}

		filtered = append(filtered, arg)
	}

	return filtered, opts, parseErr
}

// applyGlobalProfileOverride validates and activates --profile (or MGY_PROFILE / MULTIGRAVITY_PROFILE)
// before config.LoadDotEnv(), isolating MULTIGRAVITY_DATA_DIR into ~/.multigravity/profiles/<name>
// unless an explicit --data-dir or MULTIGRAVITY_DATA_DIR was provided.
// ParaGravity auto-detection runs after config.LoadDotEnv() via finalizeGlobalProfileOverrides()
// so explicit MGY_ANTIGRAVITY_DATA_DIR entries inside the profile's .env always take precedence.
func applyGlobalProfileOverride(cliProfile, explicitDataDir string) (string, error) {
	raw := strings.TrimSpace(cliProfile)
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("MGY_PROFILE"))
	}
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("MULTIGRAVITY_PROFILE"))
	}
	if raw == "" {
		return "", nil
	}
	profile, err := config.ValidateProfileName(raw)
	if err != nil {
		return "", err
	}
	if err := os.Setenv("MGY_PROFILE", profile); err != nil {
		return "", err
	}

	if strings.TrimSpace(explicitDataDir) == "" && strings.TrimSpace(os.Getenv("MULTIGRAVITY_DATA_DIR")) == "" {
		profileDir, err := config.GetProfileDataDir(profile)
		if err != nil {
			return "", err
		}
		if err := os.Setenv("MULTIGRAVITY_DATA_DIR", profileDir); err != nil {
			return "", err
		}
	}
	return profile, nil
}

// applyGlobalAntigravityDataDirOverride applies --antigravity-data-dir before config.LoadDotEnv(),
// normalizing ParaGravity profile roots or redirected HOME paths into the target Antigravity data dir
// and enabling fail-closed strict data-dir pinning unless explicitly disabled by env.
func applyGlobalAntigravityDataDirOverride(dir string) (string, error) {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return "", nil
	}
	if strings.ContainsAny(trimmed, "\r\n\x00") {
		return "", fmt.Errorf("invalid --antigravity-data-dir path: contains forbidden control characters")
	}
	expanded := expandHomePath(trimmed)
	if abs, err := filepath.Abs(expanded); err == nil {
		expanded = abs
	}
	resolved := config.NormalizeAntigravityDataDir(expanded)
	if err := os.Setenv("MGY_ANTIGRAVITY_DATA_DIR", resolved); err != nil {
		return "", err
	}
	if strings.TrimSpace(os.Getenv("MGY_STRICT_DATA_DIR")) == "" &&
		strings.TrimSpace(os.Getenv("MULTIGRAVITY_STRICT_DATA_DIR")) == "" {
		if err := os.Setenv("MGY_STRICT_DATA_DIR", "1"); err != nil {
			return "", err
		}
	}
	return resolved, nil
}

// applyGlobalHostNameOverride applies --host-name before config.LoadDotEnv() so it overrides
// both MGY_GATEWAY_NAME in .env and the default <Hostname> · <profile> display name.
func applyGlobalHostNameOverride(hostName string) (string, error) {
	trimmed := strings.TrimSpace(hostName)
	if trimmed == "" {
		return "", nil
	}
	if strings.ContainsAny(trimmed, "\r\n\x00") {
		return "", fmt.Errorf("invalid --host-name value: contains forbidden control characters")
	}
	if err := os.Setenv("MGY_GATEWAY_NAME", trimmed); err != nil {
		return "", err
	}
	return trimmed, nil
}

// finalizeGlobalProfileOverrides runs immediately after config.LoadDotEnv() to validate any
// profile declared inside .env and auto-bind ParaGravity's isolated Antigravity data directory
// only when neither CLI flags, shell env, nor the profile's .env specified MGY_ANTIGRAVITY_DATA_DIR.
func finalizeGlobalProfileOverrides() error {
	raw := strings.TrimSpace(os.Getenv("MGY_PROFILE"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("MULTIGRAVITY_PROFILE"))
	}
	if raw == "" {
		return nil
	}
	profile, err := config.ValidateProfileName(raw)
	if err != nil {
		return err
	}
	if strings.TrimSpace(os.Getenv("MGY_PROFILE")) != profile {
		if err := os.Setenv("MGY_PROFILE", profile); err != nil {
			return err
		}
	}
	if config.ExplicitAntigravityDataDir() == "" {
		if agDir := config.ResolveParaGravityAntigravityDataDir(profile); agDir != "" {
			if err := os.Setenv("MGY_ANTIGRAVITY_DATA_DIR", agDir); err != nil {
				return err
			}
		}
	}
	return nil
}

// applyGlobalDataDirOverride applies --data-dir before config.LoadDotEnv() so .env,
// admin_token, auth_store.json, and log paths all resolve inside the requested directory.
func applyGlobalDataDirOverride(dataDir string) (string, error) {
	trimmed := strings.TrimSpace(dataDir)
	if trimmed == "" {
		return "", nil
	}
	expanded := expandHomePath(trimmed)
	if abs, err := filepath.Abs(expanded); err == nil {
		expanded = abs
	}
	expanded = filepath.Clean(expanded)
	if err := os.Setenv("MULTIGRAVITY_DATA_DIR", expanded); err != nil {
		return "", err
	}
	return expanded, nil
}

// silenceLogsForJSON suppresses stdlib log and log/slog output in --json mode so stdout
// remains strictly a single-line UTF-8 JSON envelope with zero logging noise.
func silenceLogsForJSON() {
	logx.Init(io.Discard)
	log.SetOutput(io.Discard)
}

// writeCLIJSON writes a single compact UTF-8 JSON line terminated by '\n' to w.
func writeCLIJSON(w io.Writer, env cliJSONEnvelope) error {
	raw, err := json.Marshal(env)
	if err != nil {
		// Fall back to a static minimal error envelope so callers always receive valid JSON.
		fallback := `{"schema_version":1,"command":"unknown","ok":false,"error":{"code":"internal_error","message":"failed to encode json response","retry_after_seconds":null}}` + "\n"
		_, _ = io.WriteString(w, fallback)
		return err
	}
	raw = append(raw, '\n')
	_, err = w.Write(raw)
	return err
}

func writeCLIJSONOK(w io.Writer, command string, data any) error {
	return writeCLIJSON(w, cliJSONEnvelope{
		SchemaVersion: cliJSONSchemaVersion,
		Command:       command,
		OK:            true,
		Data:          data,
	})
}

func writeCLIJSONError(w io.Writer, command, code, message string, retryAfterSec *int, details map[string]any) error {
	if strings.TrimSpace(command) == "" {
		command = "mgy"
	}
	if strings.TrimSpace(code) == "" {
		code = cliErrInternalError
	}
	return writeCLIJSON(w, cliJSONEnvelope{
		SchemaVersion: cliJSONSchemaVersion,
		Command:       command,
		OK:            false,
		Error: &cliJSONError{
			Code:              code,
			Message:           message,
			RetryAfterSeconds: retryAfterSec,
			Details:           details,
		},
	})
}

func cliJSONCapabilities() []string {
	out := make([]string, len(cliCapabilitiesV1))
	copy(out, cliCapabilitiesV1)
	return out
}

func supportsJSONCommand(args []string) bool {
	if len(args) == 0 {
		return false
	}
	cmd := normalizeTopLevelCommand(args[0])
	switch cmd {
	case "version", "status", "stop", "pair", "list", "clear", "update", "upgrade", "instances":
		return true
	case "service", "daemon":
		if len(args) < 2 {
			return false
		}
		sub := strings.ToLower(strings.TrimSpace(args[1]))
		return sub == "uninstall" || sub == "remove" || sub == "disable"
	default:
		return false
	}
}

func inferCommandName(args []string) string {
	var pos []string
	for _, arg := range args {
		trimmed := strings.TrimSpace(arg)
		if trimmed == "" || strings.HasPrefix(trimmed, "-") {
			continue
		}
		pos = append(pos, trimmed)
		if len(pos) >= 2 {
			break
		}
	}
	if len(pos) == 0 {
		return "mgy"
	}
	cmd := normalizeTopLevelCommand(pos[0])
	if cmd == "upgrade" {
		return "update"
	}
	if (cmd == "service" || cmd == "daemon") && len(pos) >= 2 {
		sub := strings.ToLower(pos[1])
		if sub == "uninstall" || sub == "remove" || sub == "disable" {
			return "service uninstall"
		}
	}
	return cmd
}

// unsupportedJSONCommandError resolves the command name and error message when --json is
// passed to a subcommand (or gateway startup flag) that does not implement v1 JSON output.
func unsupportedJSONCommandError(rawArg string) (command, message string) {
	cmd := normalizeTopLevelCommand(rawArg)
	switch cmd {
	case "url", "web", "cockpit", "cloudflare", "cf", "lan", "service", "daemon", "help", "run", "hub", "node":
		return cmd, fmt.Sprintf("command %q does not support --json in this version (check capabilities via mgy version --json)", cmd)
	}
	if strings.HasPrefix(rawArg, "-") {
		return "run", `command "run" does not support --json (check capabilities via mgy version --json)`
	}
	return cmd, fmt.Sprintf("unknown subcommand: %s", rawArg)
}

func absCleanPath(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return ""
	}
	expanded := expandHomePath(trimmed)
	if abs, err := filepath.Abs(expanded); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(expanded)
}
