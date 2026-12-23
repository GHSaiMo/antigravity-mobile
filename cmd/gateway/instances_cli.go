package main

import (
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
)

// cliInstancesData is the payload returned by `mgy instances --json`.
//
// It is a strictly local, read-only inventory: it never opens network connections, never reads
// admin_token or CSRF tokens, and never attaches to any upstream. That keeps it safe to run from
// any profile without weakening the per-profile fail-closed isolation.
type cliInstancesData struct {
	ObservedAt          string        `json:"observed_at"`
	ActiveProfile       string        `json:"active_profile"`
	GatewayProfilesRoot string        `json:"gateway_profiles_root"`
	ParaGravityRoot     string        `json:"paragravity_root"`
	Instances           []cliInstance `json:"instances"`
}

type cliInstance struct {
	Profile     string                 `json:"profile"` // "" for the default (primary) instance
	IsDefault   bool                   `json:"is_default"`
	Active      bool                   `json:"active"`  // targeted by this invocation's --profile / MGY_PROFILE
	Sources     []string               `json:"sources"` // "default" | "gateway" | "paragravity"
	Gateway     cliInstanceGateway     `json:"gateway"`
	Antigravity cliInstanceAntigravity `json:"antigravity"`
	// LauncherPath is the per-profile desktop launcher remote wake would open (macOS, named profiles
	// only): the profile's own MGY_DESKTOP_APP_PATH when it passes the strict checks, else the unique
	// bundle declaring MGYProfile=<profile>. "" when there is none.
	LauncherPath string   `json:"launcher_path"`
	Warnings     []string `json:"warnings"`
}

type cliInstanceGateway struct {
	DataDir       string `json:"data_dir"`
	Exists        bool   `json:"exists"`
	State         string `json:"state"` // "running" | "stopped"
	PID           int    `json:"pid"`
	Version       string `json:"version"`
	ListenHost    string `json:"listen_host"`
	ListenPort    int    `json:"listen_port"`    // live port while running, else 0
	PersistedPort int    `json:"persisted_port"` // <data_dir>/profile_port, 0 when absent
	DefaultPort   int    `json:"default_port"`   // deterministic default when nothing is persisted
}

type cliInstanceAntigravity struct {
	DataDir   string `json:"data_dir"`
	Source    string `json:"source"` // "env_file" | "paragravity" | "default" | "none"
	Exists    bool   `json:"exists"`
	State     string `json:"state"` // "running" | "stopped" | "unresolved"
	PID       int    `json:"pid"`
	LSVersion string `json:"ls_version"`
}

// Stable per-instance warning codes.
const (
	instWarnAGUnresolved = "antigravity_data_dir_unresolved"
	instWarnAGMissing    = "antigravity_data_dir_missing"
	// MGY_DESKTOP_APP_PATH in the profile's .env is set but strict mode would refuse it.
	instWarnLauncherRejected = "profile_launcher_rejected"
	// Several launchers declare this profile; remote wake stays disabled until one is chosen.
	instWarnLauncherAmbiguous = "profile_launcher_ambiguous"
)

type instancesDeps struct {
	stdout        io.Writer
	stderr        io.Writer
	now           func() time.Time
	activeProfile func() string
	probeLockHeld func(dataDir string) (held bool, exists bool)
	readRuntime   func(dataDir string) (*gatewayRuntimeMetadata, bool)
	probeDaemon   func(agDataDir string) inspector.DaemonDirStatus
	// Launcher lookup (nil discoverLaunchers disables it, as on non-macOS hosts).
	discoverLaunchers     func() map[string][]string
	checkExplicitLauncher func(path, profile string) inspector.ProfileLauncherResolution
}

func defaultInstancesDeps() instancesDeps {
	deps := instancesDeps{
		stdout:        os.Stdout,
		stderr:        os.Stderr,
		now:           time.Now,
		activeProfile: config.ActiveProfile,
		probeLockHeld: probeInstanceLockHeld,
		readRuntime:   readRuntimeMetadata,
		probeDaemon:   inspector.ProbeDaemonDir,
	}
	if inspector.ProfileLauncherDiscoverySupported() {
		deps.discoverLaunchers = inspector.DiscoverProfileLaunchers
		deps.checkExplicitLauncher = inspector.CheckExplicitProfileLauncher
	}
	return deps
}

func runInstancesCmd(args []string, opts globalCLIOptions) {
	if code := executeInstancesCmd(args, opts, defaultInstancesDeps()); code != 0 {
		os.Exit(code)
	}
}

func executeInstancesCmd(args []string, opts globalCLIOptions, deps instancesDeps) int {
	if !opts.JSON && hasHelpArg(args) {
		printInstancesHelp(deps.stdout)
		return 0
	}
	fs := flag.NewFlagSet("instances", flag.ContinueOnError)
	if opts.JSON {
		fs.SetOutput(io.Discard)
	} else {
		fs.SetOutput(deps.stderr)
		fs.Usage = func() { printInstancesHelp(deps.stderr) }
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp && !opts.JSON {
			return 0
		}
		if opts.JSON {
			_ = writeCLIJSONError(deps.stdout, "instances", cliErrInvalidArgs, err.Error(), nil, nil)
		}
		return 1
	}
	if fs.NArg() > 0 {
		msg := fmt.Sprintf("unexpected arguments for instances: %s", strings.Join(fs.Args(), " "))
		if opts.JSON {
			_ = writeCLIJSONError(deps.stdout, "instances", cliErrInvalidArgs, msg, nil, nil)
		} else {
			_, _ = fmt.Fprintf(deps.stderr, "❌ %s\n", msg)
		}
		return 1
	}

	data := collectInstancesData(deps)
	if opts.JSON {
		if err := writeCLIJSONOK(deps.stdout, "instances", data); err != nil {
			return 1
		}
		return 0
	}
	printInstancesHuman(deps.stdout, data)
	return 0
}

func collectInstancesData(deps instancesDeps) cliInstancesData {
	now := time.Now
	if deps.now != nil {
		now = deps.now
	}
	active := ""
	if deps.activeProfile != nil {
		active = deps.activeProfile()
	}

	data := cliInstancesData{
		ObservedAt:          now().UTC().Format(time.RFC3339),
		ActiveProfile:       active,
		GatewayProfilesRoot: absCleanPath(config.GatewayProfilesRoot()),
		ParaGravityRoot:     absCleanPath(config.ParaGravityProfilesRoot()),
		Instances:           []cliInstance{},
	}

	data.Instances = append(data.Instances, collectInstance("", active, deps))

	gwSet := make(map[string]bool)
	for _, p := range config.ListGatewayProfiles() {
		gwSet[p] = true
	}
	pgSet := make(map[string]bool)
	for _, p := range config.ListParaGravityProfiles() {
		pgSet[p] = true
	}
	names := make([]string, 0, len(gwSet)+len(pgSet)+1)
	for p := range gwSet {
		names = append(names, p)
	}
	for p := range pgSet {
		if !gwSet[p] {
			names = append(names, p)
		}
	}
	// Always list the targeted profile, even before either side has created its directory.
	if active != "" && !gwSet[active] && !pgSet[active] {
		names = append(names, active)
	}
	sort.Strings(names)
	var launchers map[string][]string
	if deps.discoverLaunchers != nil && len(names) > 0 {
		launchers = deps.discoverLaunchers()
	}
	for _, p := range names {
		inst := collectInstance(p, active, deps)
		if deps.discoverLaunchers != nil {
			resolveInstanceLauncher(&inst, launchers, deps)
		}
		inst.Sources = []string{}
		if gwSet[p] {
			inst.Sources = append(inst.Sources, "gateway")
		}
		if pgSet[p] {
			inst.Sources = append(inst.Sources, "paragravity")
		}
		data.Instances = append(data.Instances, inst)
	}
	return data
}

// resolveInstanceLauncher fills launcher_path the way a strict gateway for that profile would choose
// its launch target, reading MGY_DESKTOP_APP_PATH from the profile's own .env (never from this process).
func resolveInstanceLauncher(inst *cliInstance, launchers map[string][]string, deps instancesDeps) {
	if inst.Profile == "" {
		return
	}
	explicit := ""
	if inst.Gateway.DataDir != "" {
		explicit = strings.Trim(config.ReadEnvFileValue(filepath.Join(inst.Gateway.DataDir, ".env"), "MGY_DESKTOP_APP_PATH", "MULTIGRAVITY_DESKTOP_APP_PATH"), `"'`)
	}
	var res inspector.ProfileLauncherResolution
	if explicit != "" && deps.checkExplicitLauncher != nil {
		res = deps.checkExplicitLauncher(explicit, inst.Profile)
		if res.Path == "" {
			inst.Warnings = append(inst.Warnings, instWarnLauncherRejected)
		}
	} else {
		res = inspector.PickProfileLauncher(launchers[inst.Profile])
		if res.Problem == inspector.LauncherProblemAmbiguous {
			inst.Warnings = append(inst.Warnings, instWarnLauncherAmbiguous)
		}
	}
	inst.LauncherPath = res.Path
}

func collectInstance(profile, active string, deps instancesDeps) cliInstance {
	inst := cliInstance{
		Profile:   profile,
		IsDefault: profile == "",
		Active:    profile == active,
		Sources:   []string{"default"},
		Warnings:  []string{},
	}

	// Gateway side.
	gwDir := defaultGatewayDataDirPath()
	inst.Gateway.DefaultPort = 58900
	if profile != "" {
		if dir, err := config.GetProfileDataDir(profile); err == nil {
			gwDir = absCleanPath(dir)
		} else {
			gwDir = ""
		}
		inst.Gateway.DefaultPort = profileDefaultPort(profile)
		inst.Gateway.PersistedPort = config.ReadPersistedProfilePort(gwDir)
	}
	inst.Gateway.DataDir = gwDir
	inst.Gateway.State = "stopped"
	if gwDir != "" {
		if fi, err := os.Stat(gwDir); err == nil && fi.IsDir() {
			inst.Gateway.Exists = true
			held := false
			if deps.probeLockHeld != nil {
				held, _ = deps.probeLockHeld(gwDir)
			}
			if held {
				inst.Gateway.State = "running"
				if deps.readRuntime != nil {
					if meta, ok := deps.readRuntime(gwDir); ok && meta != nil {
						inst.Gateway.PID = meta.PID
						inst.Gateway.Version = strings.TrimSpace(meta.Version)
						inst.Gateway.ListenHost = strings.TrimSpace(meta.ListenHost)
						inst.Gateway.ListenPort = meta.ListenPort
					}
				}
			}
		}
	}

	// Antigravity side: the same precedence the gateway itself applies at startup for this instance
	// (profile .env first, then ParaGravity auto-binding), evaluated from files only so the result
	// does not depend on which profile this invocation happens to run under.
	agDir, source := "", "none"
	if gwDir != "" {
		if v := config.ReadEnvFileValue(filepath.Join(gwDir, ".env"), "MGY_ANTIGRAVITY_DATA_DIR", "MULTIGRAVITY_ANTIGRAVITY_DATA_DIR"); v != "" {
			agDir, source = filepath.Clean(expandHomePath(v)), "env_file"
		}
	}
	if agDir == "" {
		if profile != "" {
			if d := config.ResolveParaGravityAntigravityDataDir(profile); d != "" {
				agDir, source = d, "paragravity"
			}
		} else if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			agDir, source = filepath.Join(home, ".gemini", "antigravity"), "default"
		}
	}
	inst.Antigravity.Source = source
	if agDir == "" {
		inst.Antigravity.State = "unresolved"
		inst.Warnings = append(inst.Warnings, instWarnAGUnresolved)
		return inst
	}
	inst.Antigravity.DataDir = absCleanPath(agDir)
	inst.Antigravity.State = "stopped"
	if fi, err := os.Stat(inst.Antigravity.DataDir); err == nil && fi.IsDir() {
		inst.Antigravity.Exists = true
		if deps.probeDaemon != nil {
			if st := deps.probeDaemon(inst.Antigravity.DataDir); st.Running {
				inst.Antigravity.State = "running"
				inst.Antigravity.PID = st.PID
				inst.Antigravity.LSVersion = st.LSVersion
			}
		}
	} else if profile != "" || source == "env_file" {
		inst.Warnings = append(inst.Warnings, instWarnAGMissing)
	}
	return inst
}

func printInstancesHelp(w io.Writer) {
	_, _ = fmt.Fprint(w, i18n.Cat("gateway.instances_cli.usage_mgy_instances_json_list_every"))
}

func instancesStateLabel(state string) string {
	switch state {
	case "running":
		return i18n.Cat("gateway.instances_cli.running")
	case "unresolved":
		return i18n.Cat("gateway.instances_cli.unbound")
	default:
		return i18n.Cat("gateway.instances_cli.stopped")
	}
}

func instancesPortText(g cliInstanceGateway) string {
	if g.State == "running" && g.ListenPort > 0 {
		host := strings.Trim(strings.TrimSpace(g.ListenHost), "[]")
		if host == "" {
			return ":" + strconv.Itoa(g.ListenPort)
		}
		return net.JoinHostPort(host, strconv.Itoa(g.ListenPort))
	}
	if g.PersistedPort > 0 {
		return "(" + strconv.Itoa(g.PersistedPort) + ")"
	}
	return "(" + strconv.Itoa(g.DefaultPort) + ")"
}

func printInstancesHuman(w io.Writer, d cliInstancesData) {
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, i18n.Cat("gateway.instances_cli.multigravity_mgy_local_instances"))
	_, _ = fmt.Fprintln(w, "--------------------------------------------------")
	for _, inst := range d.Instances {
		marker := " "
		if inst.Active {
			marker = "*"
		}
		name := inst.Profile
		if inst.IsDefault {
			name = "(default)"
		}
		_, _ = fmt.Fprintf(w, "%s %-16s gateway %-14s %-22s antigravity %s\n",
			marker, name,
			instancesStateLabel(inst.Gateway.State), instancesPortText(inst.Gateway),
			instancesStateLabel(inst.Antigravity.State),
		)
		if inst.Antigravity.DataDir != "" {
			_, _ = fmt.Fprintf(w, "    %s [%s]\n", inst.Antigravity.DataDir, inst.Antigravity.Source)
		}
		if inst.LauncherPath != "" {
			_, _ = fmt.Fprintf(w, "    launcher: %s\n", inst.LauncherPath)
		}
		for _, warn := range inst.Warnings {
			_, _ = fmt.Fprintf(w, "    ⚠️  %s\n", warn)
		}
	}
	_, _ = fmt.Fprintln(w, "--------------------------------------------------")
	_, _ = fmt.Fprintln(w)
}
