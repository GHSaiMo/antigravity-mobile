package inspector

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
)

// Profile launcher contract (macOS).
//
// In strict profile mode the gateway must never `open -a` the primary Antigravity.app or a profile's
// runtime copy directly: both carry Google's bundle identifier and would start without the profile's
// isolated HOME. The only bundle it may open is a per-profile launcher, i.e. an .app that starts the
// profile through its own launcher (for example `pgrav launch <profile>`) and declares which profile
// it serves with a string key in its Info.plist:
//
//	<key>MGYProfile</key>
//	<string>work</string>
//
// The key is defined by mgy and is independent of any particular launcher tool.
const (
	// GoogleAntigravityBundleID is the bundle identifier of the primary Antigravity app (and of any
	// copy of it). Strict profile mode refuses to launch a bundle with this identifier.
	GoogleAntigravityBundleID = "com.google.antigravity"
	// ProfileLauncherPlistKey is the Info.plist key a per-profile launcher uses to declare its profile.
	ProfileLauncherPlistKey = "MGYProfile"

	maxInfoPlistBytes = 1 << 20
)

// Why a strict-mode launch target was refused. Log and local CLI use only; remote clients only ever
// see LaunchReasonProfileIsolated.
const (
	LauncherProblemNone             = ""
	LauncherProblemNoProfile        = "no_active_profile"
	LauncherProblemNotFound         = "not_found"
	LauncherProblemAmbiguous        = "ambiguous"
	LauncherProblemNotAppBundle     = "not_app_bundle"
	LauncherProblemUnreadable       = "unreadable_bundle"
	LauncherProblemPrimaryBundle    = "primary_antigravity_bundle"
	LauncherProblemProfileMismatch  = "profile_mismatch"
	LauncherProblemUnsupportedOnOS  = "unsupported_os"
	launcherProblemExplicitNotFound = "explicit_path_not_found"
)

// ProfileLauncherResolution is the outcome of resolving the desktop bundle strict profile mode may open.
type ProfileLauncherResolution struct {
	// Path is the resolved bundle path, or "" when remote desktop launch must stay disabled.
	Path string
	// Explicit is true when the target came from MGY_DESKTOP_APP_PATH rather than auto-discovery.
	Explicit bool
	// Problem explains an empty Path (one of the LauncherProblem* codes).
	Problem string
	// Candidates lists every matching launcher when Problem is LauncherProblemAmbiguous.
	Candidates []string
}

// appBundleInfo holds the Info.plist fields the launcher contract relies on.
type appBundleInfo struct {
	BundleID        string
	HasProfile      bool // MGYProfile key present
	ProfileIsString bool // ...and its value is a <string>
	Profile         string
}

// Test seams.
var (
	profileLauncherSearchDirs = defaultProfileLauncherSearchDirs
	plistBinaryToXML          = defaultPlistBinaryToXML
	profileLauncherGOOS       = runtime.GOOS
)

// defaultProfileLauncherSearchDirs returns the directories scanned for launchers, in a fixed order.
func defaultProfileLauncherSearchDirs() []string {
	dirs := make([]string, 0, 2)
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	return append(dirs, "/Applications")
}

func defaultPlistBinaryToXML(data []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// Convert from stdin so the bytes we checked are exactly the bytes we parse.
	cmd := exec.CommandContext(ctx, "/usr/bin/plutil", "-convert", "xml1", "-o", "-", "-")
	cmd.Stdin = bytes.NewReader(data)
	return cmd.Output()
}

// ResolveStrictDesktopLaunchTarget resolves the only desktop target a strict-mode gateway
// (--profile / MGY_PROFILE / MGY_STRICT_DATA_DIR) may launch.
//
// On macOS:
//   - an explicit MGY_DESKTOP_APP_PATH must be an .app bundle whose CFBundleIdentifier can be read and is
//     not com.google.antigravity; if it declares MGYProfile, that must equal the active profile. An
//     explicit path that fails these checks disables remote launch; it never falls back to discovery.
//   - otherwise the launcher is discovered by ResolveProfileLauncher for the active profile.
//
// On other systems the existing rule is kept: remote launch is allowed only with an explicit path.
func expandStrictDesktopPathTilde(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if p == "~" {
				return home
			}
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

func ResolveStrictDesktopLaunchTarget() ProfileLauncherResolution {
	explicit := strings.Trim(strings.TrimSpace(config.GetDesktopAppPath()), `"'`)
	if profileLauncherGOOS != "darwin" {
		if explicit == "" || strings.ContainsAny(explicit, "\r\n\x00") {
			return ProfileLauncherResolution{Problem: LauncherProblemNotFound}
		}
		explicit = expandStrictDesktopPathTilde(explicit)
		return ProfileLauncherResolution{Path: explicit, Explicit: true}
	}
	active := config.ActiveProfile()
	if explicit != "" {
		return CheckExplicitProfileLauncher(explicit, active)
	}
	return ResolveProfileLauncher(active)
}

// Capability checks (status responses, upstream-unavailable errors) can run on every phone poll while
// the desktop app is down, and a full /Applications scan costs ~10-15 ms. They use a short-lived cached
// answer; the launch itself always resolves fresh, so the bundle opened is the one just validated.
const strictLaunchTargetCacheTTL = 5 * time.Second

var strictLaunchTargetCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	key     string
	at      time.Time
	res     ProfileLauncherResolution
	now     func() time.Time
	enabled bool
}

func init() {
	strictLaunchTargetCache.ttl = strictLaunchTargetCacheTTL
	strictLaunchTargetCache.now = time.Now
	strictLaunchTargetCache.enabled = true
}

// CachedStrictDesktopLaunchTarget is ResolveStrictDesktopLaunchTarget behind a 5-second cache keyed by
// the configured path and active profile. Use it for capability reporting only, never to pick the
// bundle that is actually opened.
func CachedStrictDesktopLaunchTarget() ProfileLauncherResolution {
	key := profileLauncherGOOS + "\x00" + config.GetDesktopAppPath() + "\x00" + config.ActiveProfile()
	c := &strictLaunchTargetCache
	c.mu.Lock()
	if c.enabled && c.key == key && !c.at.IsZero() {
		if age := c.now().Sub(c.at); age >= 0 && age < c.ttl {
			res := c.res
			if len(res.Candidates) > 0 {
				res.Candidates = append([]string(nil), res.Candidates...)
			}
			c.mu.Unlock()
			return res
		}
	}
	c.mu.Unlock()

	res := ResolveStrictDesktopLaunchTarget()

	c.mu.Lock()
	if c.enabled {
		stored := res
		if len(stored.Candidates) > 0 {
			stored.Candidates = append([]string(nil), stored.Candidates...)
		}
		c.key, c.at, c.res = key, c.now(), stored
	}
	c.mu.Unlock()
	return res
}

func expandLauncherHomePrefix(raw string) string {
	if raw == "~" || strings.HasPrefix(raw, "~/") || strings.HasPrefix(raw, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			if raw == "~" {
				return home
			}
			return filepath.Join(home, raw[2:])
		}
	}
	return raw
}

// CheckExplicitProfileLauncher validates a host-configured launcher path for profile (which may be ""
// when strict mode was enabled with MGY_STRICT_DATA_DIR and no profile). macOS only.
func CheckExplicitProfileLauncher(rawPath, profile string) ProfileLauncherResolution {
	res := ProfileLauncherResolution{Explicit: true}
	if profileLauncherGOOS != "darwin" {
		res.Problem = LauncherProblemUnsupportedOnOS
		return res
	}
	rawPath = strings.Trim(strings.TrimSpace(rawPath), `"'`)
	if rawPath == "" || strings.ContainsAny(rawPath, "\r\n\x00") {
		res.Problem = launcherProblemExplicitNotFound
		return res
	}
	absPath, err := filepath.Abs(filepath.Clean(expandLauncherHomePrefix(rawPath)))
	if err != nil {
		res.Problem = launcherProblemExplicitNotFound
		return res
	}
	resolved, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		res.Problem = launcherProblemExplicitNotFound
		return res
	}
	if !filepath.IsAbs(resolved) {
		if absResolved, absErr := filepath.Abs(resolved); absErr == nil {
			resolved = absResolved
		}
	}
	if !strings.HasSuffix(strings.ToLower(resolved), ".app") {
		res.Problem = LauncherProblemNotAppBundle
		return res
	}
	info, err := readAppBundleInfo(resolved, false)
	if err != nil {
		res.Problem = LauncherProblemUnreadable
		return res
	}
	if problem := launcherBundleProblem(info, profile, false); problem != "" {
		res.Problem = problem
		return res
	}
	res.Path = resolved
	return res
}

// launcherBundleProblem applies the bundle rules shared by explicit paths and discovery.
// requireProfile is true for discovery, where MGYProfile is mandatory; an explicit path may omit it,
// but a bundle that declares a different profile is never accepted.
func launcherBundleProblem(info appBundleInfo, profile string, requireProfile bool) string {
	id := strings.TrimSpace(info.BundleID)
	if id == "" {
		return LauncherProblemUnreadable
	}
	if strings.EqualFold(id, GoogleAntigravityBundleID) {
		return LauncherProblemPrimaryBundle
	}
	if info.HasProfile {
		if !info.ProfileIsString || (profile != "" && info.Profile != profile) {
			return LauncherProblemProfileMismatch
		}
	} else if requireProfile {
		return LauncherProblemProfileMismatch
	}
	return ""
}

// ResolveProfileLauncher finds the single launcher that declares MGYProfile == profile among the
// top-level .app bundles of ~/Applications and /Applications. Two or more matches fail closed
// (LauncherProblemAmbiguous): the gateway cannot tell a stale copy from the current launcher, so the
// user has to pick one with MGY_DESKTOP_APP_PATH. macOS only.
func ResolveProfileLauncher(profile string) ProfileLauncherResolution {
	if profileLauncherGOOS != "darwin" {
		return ProfileLauncherResolution{Problem: LauncherProblemUnsupportedOnOS}
	}
	valid, err := config.ValidateProfileName(profile)
	if err != nil {
		return ProfileLauncherResolution{Problem: LauncherProblemNoProfile}
	}
	return PickProfileLauncher(DiscoverProfileLaunchers()[valid])
}

// PickProfileLauncher turns the discovered launchers of one profile into a resolution: exactly one
// match is used, none is LauncherProblemNotFound, several are LauncherProblemAmbiguous.
func PickProfileLauncher(matches []string) ProfileLauncherResolution {
	switch len(matches) {
	case 0:
		return ProfileLauncherResolution{Problem: LauncherProblemNotFound}
	case 1:
		return ProfileLauncherResolution{Path: matches[0]}
	default:
		return ProfileLauncherResolution{
			Problem:    LauncherProblemAmbiguous,
			Candidates: append([]string(nil), matches...),
		}
	}
}

// ProfileLauncherDiscoverySupported reports whether this build resolves MGYProfile launchers.
func ProfileLauncherDiscoverySupported() bool { return profileLauncherGOOS == "darwin" }

// DiscoverProfileLaunchers scans the launcher directories once and groups valid launchers by the
// profile they declare. Paths are fully resolved and listed in scan order (~/Applications first,
// then by name). Bundles with Google's identifier, without a string MGYProfile, with an invalid
// profile name, or whose Info.plist cannot be read safely are ignored. macOS only.
func DiscoverProfileLaunchers() map[string][]string {
	out := make(map[string][]string)
	if profileLauncherGOOS != "darwin" {
		return out
	}
	seen := make(map[string]bool)
	for _, dir := range profileLauncherSearchDirs() {
		for _, app := range listTopLevelAppBundles(dir) {
			if seen[app] {
				continue
			}
			seen[app] = true
			info, err := readAppBundleInfo(app, true)
			if err != nil || !info.HasProfile || !info.ProfileIsString {
				continue
			}
			profile, err := config.ValidateProfileName(info.Profile)
			if err != nil || profile != info.Profile {
				continue
			}
			if launcherBundleProblem(info, profile, true) != "" {
				continue
			}
			out[profile] = append(out[profile], app)
		}
	}
	return out
}

// listTopLevelAppBundles lists the resolved paths of top-level *.app directories in dir. A symlinked
// entry is followed only when its target stays inside dir; anything else is skipped.
func listTopLevelAppBundles(dir string) []string {
	root, err := filepath.EvalSymlinks(filepath.Clean(dir))
	if err != nil {
		return nil
	}
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		return nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	apps := make([]string, 0, 8)
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || !strings.HasSuffix(strings.ToLower(name), ".app") {
			continue
		}
		p := filepath.Join(root, name)
		if e.Type()&os.ModeSymlink != 0 {
			target, err := filepath.EvalSymlinks(p)
			if err != nil || !pathWithin(root, target) || !strings.HasSuffix(strings.ToLower(target), ".app") {
				continue
			}
			p = target
		}
		if fi, err := os.Stat(p); err != nil || !fi.IsDir() {
			continue
		}
		apps = append(apps, p)
	}
	return apps
}

// pathWithin reports whether target is strictly below root.
func pathWithin(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == "." {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// readAppBundleInfo reads <app>/Contents/Info.plist. The bundle, Contents and Info.plist must be a real
// directory, directory and regular file (no symlinks), and the plist must parse unambiguously.
// When requireProfileKey is true (auto-discovery), binary plists lacking the literal MGYProfile key
// are skipped without spawning plutil.
func readAppBundleInfo(app string, requireProfileKey bool) (appBundleInfo, error) {
	var info appBundleInfo
	for _, dir := range []string{app, filepath.Join(app, "Contents")} {
		fi, err := os.Lstat(dir)
		if err != nil {
			return info, err
		}
		if !fi.IsDir() {
			return info, fmt.Errorf("%s is not a directory", dir)
		}
	}
	plistPath := filepath.Join(app, "Contents", "Info.plist")
	fi, err := os.Lstat(plistPath)
	if err != nil {
		return info, err
	}
	if !fi.Mode().IsRegular() {
		return info, fmt.Errorf("%s is not a regular file", plistPath)
	}
	if fi.Size() > maxInfoPlistBytes {
		return info, fmt.Errorf("%s is too large", plistPath)
	}
	f, err := os.Open(plistPath)
	if err != nil {
		return info, err
	}
	data, err := io.ReadAll(io.LimitReader(f, maxInfoPlistBytes+1))
	_ = f.Close()
	if err != nil {
		return info, err
	}
	if len(data) > maxInfoPlistBytes {
		return info, fmt.Errorf("%s is too large", plistPath)
	}
	return parseInfoPlist(data, requireProfileKey)
}

// parseInfoPlist parses an XML or binary Info.plist. When requireProfileKey is true, binary plists
// that do not contain the literal MGYProfile key are skipped without spawning plutil, keeping full
// /Applications scans cheap; explicit MGY_DESKTOP_APP_PATH passes requireProfileKey=false because
// MGYProfile is optional there.
func parseInfoPlist(data []byte, requireProfileKey bool) (appBundleInfo, error) {
	if bytes.HasPrefix(data, []byte("bplist")) {
		if requireProfileKey && !bytes.Contains(data, []byte(ProfileLauncherPlistKey)) {
			return appBundleInfo{}, errors.New("binary plist without launcher key")
		}
		if profileLauncherGOOS != "darwin" {
			return appBundleInfo{}, errors.New("binary plist requires plutil")
		}
		converted, err := plistBinaryToXML(data)
		if err != nil {
			return appBundleInfo{}, fmt.Errorf("convert binary plist: %w", err)
		}
		data = converted
	}
	return parseInfoPlistXML(data)
}

// parseInfoPlistXML reads the top-level <dict> of an XML property list. Duplicate keys are rejected so
// a bundle cannot show one identifier to us and another to LaunchServices.
func parseInfoPlistXML(data []byte) (appBundleInfo, error) {
	var info appBundleInfo
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true

	// Find <plist><dict>.
	depth := 0
	for {
		tok, err := dec.Token()
		if err != nil {
			return info, fmt.Errorf("plist: %w", err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if depth == 0 && se.Name.Local == "plist" {
			depth = 1
			continue
		}
		if depth == 1 && se.Name.Local == "dict" {
			break
		}
		return info, fmt.Errorf("plist: unexpected <%s>", se.Name.Local)
	}

	seen := make(map[string]bool)
	pendingKey, haveKey := "", false
	for {
		tok, err := dec.Token()
		if err != nil {
			return info, fmt.Errorf("plist: %w", err)
		}
		switch t := tok.(type) {
		case xml.EndElement:
			if t.Name.Local != "dict" || haveKey {
				return info, errors.New("plist: malformed top-level dict")
			}
			return info, nil
		case xml.StartElement:
			if !haveKey {
				if t.Name.Local != "key" {
					return info, fmt.Errorf("plist: expected <key>, got <%s>", t.Name.Local)
				}
				var k string
				if err := dec.DecodeElement(&k, &t); err != nil {
					return info, fmt.Errorf("plist key: %w", err)
				}
				if seen[k] {
					return info, fmt.Errorf("plist: duplicate key %q", k)
				}
				seen[k] = true
				pendingKey, haveKey = k, true
				continue
			}
			haveKey = false
			switch pendingKey {
			case "CFBundleIdentifier", ProfileLauncherPlistKey:
				isString := t.Name.Local == "string"
				var v string
				if isString {
					if err := dec.DecodeElement(&v, &t); err != nil {
						return info, fmt.Errorf("plist value: %w", err)
					}
				} else if err := dec.Skip(); err != nil {
					return info, fmt.Errorf("plist value: %w", err)
				}
				if pendingKey == "CFBundleIdentifier" {
					if !isString {
						return info, errors.New("plist: CFBundleIdentifier is not a string")
					}
					info.BundleID = v
				} else {
					info.HasProfile = true
					info.ProfileIsString = isString
					info.Profile = v
				}
			default:
				if err := dec.Skip(); err != nil {
					return info, fmt.Errorf("plist value: %w", err)
				}
			}
		}
	}
}
