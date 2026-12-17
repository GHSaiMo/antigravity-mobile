package updater

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Overridable hooks for deterministic cross-platform unit testing.
var (
	containerEnvDetector       = detectContainerRuntime
	mountInfoReader            = readLinuxMountInfo
	forceContainerCheckForTest = false
)

func allowContainerSelfUpdate() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("MGY_ALLOW_CONTAINER_SELF_UPDATE"))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// detectContainerRuntime reports whether the current process is running inside a Linux
// container (Docker, Synology Container Manager, Podman, Kubernetes, LXC).
func detectContainerRuntime() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	for _, marker := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(marker); err == nil {
			return true
		}
	}
	if c := strings.ToLower(strings.TrimSpace(os.Getenv("container"))); c != "" {
		switch c {
		case "docker", "podman", "oci", "lxc", "lxc-libvirt", "containerd", "crio":
			return true
		}
	}
	if raw, err := os.ReadFile("/proc/1/cgroup"); err == nil && isContainerCgroupContent(string(raw)) {
		return true
	}
	return false
}

func isContainerCgroupContent(content string) bool {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ":", 3)
		if len(parts) < 3 {
			continue
		}
		cgPath := strings.ToLower(parts[2])
		for _, tok := range []string{"docker", "containerd", "kubepods", "podman", "libpod", "lxc", "crio"} {
			if strings.Contains(cgPath, tok) {
				return true
			}
		}
	}
	return false
}

func readLinuxMountInfo() string {
	if runtime.GOOS != "linux" {
		return ""
	}
	raw, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return ""
	}
	return string(raw)
}

type linuxMountInspection struct {
	SingleFileBindMount bool
	NoExec              bool
	MountPoint          string
}

// unescapeMountInfoPath decodes Linux /proc/self/mountinfo octal escapes (\040, \011, \012, \134).
func unescapeMountInfoPath(raw string) string {
	if !strings.Contains(raw, "\\") {
		return raw
	}
	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); i++ {
		if raw[i] == '\\' && i+3 < len(raw) &&
			raw[i+1] >= '0' && raw[i+1] <= '7' &&
			raw[i+2] >= '0' && raw[i+2] <= '7' &&
			raw[i+3] >= '0' && raw[i+3] <= '7' {
			val := (raw[i+1]-'0')*64 + (raw[i+2]-'0')*8 + (raw[i+3]-'0')
			b.WriteByte(val)
			i += 3
			continue
		}
		b.WriteByte(raw[i])
	}
	return b.String()
}

func mountOptionsContain(optsCSV, needle string) bool {
	for _, opt := range strings.Split(optsCSV, ",") {
		if strings.EqualFold(strings.TrimSpace(opt), needle) {
			return true
		}
	}
	return false
}

// inspectLinuxMountInfo parses Linux /proc/self/mountinfo to detect two conditions that
// prevent safe in-place self-update:
//  1. targetPath itself is a single-file bind-mount (rename over a mount point always fails with EBUSY).
//  2. targetDir resides on a filesystem mounted with "noexec" (self-check execution fails with EACCES).
func inspectLinuxMountInfo(mountInfoContent, targetPath, targetDir string) linuxMountInspection {
	if strings.TrimSpace(mountInfoContent) == "" {
		return linuxMountInspection{}
	}
	cleanTarget := filepath.ToSlash(filepath.Clean(strings.TrimSpace(targetPath)))
	cleanDir := filepath.ToSlash(filepath.Clean(strings.TrimSpace(targetDir)))

	bestLen := -1
	bestNoExec := false
	bestMountPoint := ""

	for _, line := range strings.Split(mountInfoContent, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		// Standard mountinfo format:
		// 0:id 1:parent 2:maj:min 3:root 4:mountPoint 5:mountOpts [6..:optional] - fsType source superOpts
		if len(fields) < 10 {
			continue
		}
		sepIdx := -1
		for i := 6; i < len(fields); i++ {
			if fields[i] == "-" {
				sepIdx = i
				break
			}
		}
		if sepIdx < 0 || sepIdx+3 >= len(fields) {
			continue
		}

		mp := filepath.ToSlash(filepath.Clean(unescapeMountInfoPath(fields[4])))
		if mp == "" {
			continue
		}
		if cleanTarget != "" && cleanTarget != "/" && mp == cleanTarget {
			return linuxMountInspection{
				SingleFileBindMount: true,
				MountPoint:          mp,
			}
		}

		if cleanDir == "" {
			continue
		}
		matchesDir := mp == "/" || cleanDir == mp || strings.HasPrefix(cleanDir, mp+"/")
		if !matchesDir {
			continue
		}
		// Prefer the deepest (longest) matching mount point; on equal length, later entries override earlier ones.
		if len(mp) >= bestLen {
			mountOpts := fields[5]
			superOpts := fields[sepIdx+3]
			bestLen = len(mp)
			bestMountPoint = mp
			bestNoExec = mountOptionsContain(mountOpts, "noexec") || mountOptionsContain(superOpts, "noexec")
		}
	}

	if bestNoExec {
		return linuxMountInspection{
			NoExec:     true,
			MountPoint: bestMountPoint,
		}
	}
	return linuxMountInspection{}
}
