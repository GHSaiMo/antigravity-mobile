//go:build !windows

package main

import (
	"fmt"
	"os"
)

func runSelfRestartHelperCmd(args []string) int {
	cfg, err := parseSelfRestartHelperArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "self-restart-helper: %v\n", err)
		return 1
	}
	if cfg.Probe {
		fmt.Fprintln(os.Stdout, selfRestartHelperProbeMark)
		return 0
	}
	fmt.Fprintln(os.Stderr, "self-restart-helper is only supported on Windows")
	return 1
}
