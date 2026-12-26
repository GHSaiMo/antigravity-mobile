package main

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	selfRestartHelperSubcommand = "__self-restart-helper"
	selfRestartHelperProbeMark  = "MGY_RESTART_HELPER_V1"
)

// selfRestartHelperConfig holds the parsed CLI arguments for the internal
// `mgy __self-restart-helper` process.
//
// Security invariant: there is intentionally NO flag to execute an arbitrary binary path.
// On fallback direct-spawn, the helper only ever re-executes os.Executable() (itself).
type selfRestartHelperConfig struct {
	Probe        bool
	WaitPID      int
	TaskName     string
	OnceTaskName string
	ReadyPath    string
	LogPath      string
	WorkDir      string
	GatewayArgs  []string
}

func containsUnsafeSelfRestartControl(s string) bool {
	for _, r := range s {
		if r == 0 || r == '\r' || r == '\n' {
			return true
		}
	}
	return false
}

// buildSelfRestartHelperArgs builds the argv slice (starting with selfRestartHelperSubcommand)
// for launching the native Go out-of-job restart helper.
func buildSelfRestartHelperArgs(cfg selfRestartHelperConfig) []string {
	if cfg.Probe {
		return []string{selfRestartHelperSubcommand, "--probe"}
	}
	args := []string{selfRestartHelperSubcommand}
	if cfg.WaitPID > 0 {
		args = append(args, "--wait-pid", strconv.Itoa(cfg.WaitPID))
	}
	if v := strings.TrimSpace(cfg.TaskName); v != "" {
		args = append(args, "--task", v)
	}
	if v := strings.TrimSpace(cfg.OnceTaskName); v != "" {
		args = append(args, "--once-task", v)
	}
	if v := strings.TrimSpace(cfg.ReadyPath); v != "" {
		args = append(args, "--ready", v)
	}
	if v := strings.TrimSpace(cfg.LogPath); v != "" {
		args = append(args, "--log", v)
	}
	if v := strings.TrimSpace(cfg.WorkDir); v != "" {
		args = append(args, "--workdir", v)
	}
	if len(cfg.GatewayArgs) > 0 {
		args = append(args, "--")
		args = append(args, cfg.GatewayArgs...)
	}
	return args
}

// parseSelfRestartHelperArgs parses arguments following `mgy __self-restart-helper`.
func parseSelfRestartHelperArgs(args []string) (selfRestartHelperConfig, error) {
	var cfg selfRestartHelperConfig
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			cfg.GatewayArgs = append([]string(nil), args[i+1:]...)
			break
		}
		if arg == "--probe" {
			cfg.Probe = true
			continue
		}
		needVal := func(flagName string) (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("missing value for %s", flagName)
			}
			i++
			val := args[i]
			if containsUnsafeSelfRestartControl(val) {
				return "", fmt.Errorf("invalid control character in %s", flagName)
			}
			return val, nil
		}
		switch arg {
		case "--wait-pid":
			val, err := needVal(arg)
			if err != nil {
				return cfg, err
			}
			pid, err := strconv.Atoi(strings.TrimSpace(val))
			if err != nil || pid < 0 {
				return cfg, fmt.Errorf("invalid --wait-pid %q", val)
			}
			cfg.WaitPID = pid
		case "--task":
			val, err := needVal(arg)
			if err != nil {
				return cfg, err
			}
			cfg.TaskName = strings.TrimSpace(val)
		case "--once-task":
			val, err := needVal(arg)
			if err != nil {
				return cfg, err
			}
			cfg.OnceTaskName = strings.TrimSpace(val)
		case "--ready":
			val, err := needVal(arg)
			if err != nil {
				return cfg, err
			}
			cfg.ReadyPath = strings.TrimSpace(val)
		case "--log":
			val, err := needVal(arg)
			if err != nil {
				return cfg, err
			}
			cfg.LogPath = strings.TrimSpace(val)
		case "--workdir":
			val, err := needVal(arg)
			if err != nil {
				return cfg, err
			}
			cfg.WorkDir = strings.TrimSpace(val)
		default:
			return cfg, fmt.Errorf("unknown self-restart helper flag %q", arg)
		}
	}
	return cfg, nil
}
