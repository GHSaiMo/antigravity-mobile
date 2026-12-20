package proxy

import (
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
)

func isRemoteURI(uri string) bool {
	lower := strings.ToLower(strings.TrimSpace(uri))
	return strings.HasPrefix(lower, "vscode-remote://") || strings.HasPrefix(lower, "ssh://")
}

func normalizeURI(uri string) string {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return ""
	}

	if isRemoteURI(uri) {
		return strings.TrimSuffix(uri, "/")
	}

	// Fix 2-slash file://d:/... -> file:///d:/...
	if strings.HasPrefix(uri, "file://") && !strings.HasPrefix(uri, "file:///") {
		rest := strings.TrimPrefix(uri, "file://")
		if len(rest) >= 2 && isWindowsDriveLetter(rest[0]) && rest[1] == ':' {
			uri = "file:///" + rest
		}
	}

	// Unescape %3A or any percent-encoded characters (like %20 or %E9...)
	if strings.Contains(uri, "%") {
		if unescaped, err := url.PathUnescape(uri); err == nil {
			uri = unescaped
		}
	}

	if len(uri) >= len("file://") && strings.EqualFold(uri[:len("file://")], "file://") {
		clean := stripFileSchemePrefix(uri)
		clean = filepath.ToSlash(clean)
		if runtime.GOOS == "windows" {
			if len(clean) > 2 && clean[0] == '/' && isWindowsDriveLetter(clean[1]) && clean[2] == ':' {
				clean = clean[1:]
			}
			if len(clean) >= 2 && isWindowsDriveLetter(clean[0]) && clean[1] == ':' {
				clean = strings.ToLower(string(clean[0])) + clean[1:]
				return "file:///" + strings.TrimSuffix(clean, "/")
			}
		}
		return strings.TrimSuffix("file://"+clean, "/")
	}

	// Direct Windows drive path like D:\Projects... or /D:/Projects... (when file:// was stripped)
	uri = stripWindowsLeadingSlashForOS(runtime.GOOS, uri)
	if runtime.GOOS == "windows" && len(uri) >= 2 && isWindowsDriveLetter(uri[0]) && uri[1] == ':' {
		uri = strings.ToLower(string(uri[0])) + uri[1:]
		return "file:///" + filepath.ToSlash(strings.TrimSuffix(uri, "\\/"))
	}

	if strings.HasPrefix(uri, "/") {
		uri = "file://" + uri
	}
	return strings.TrimSuffix(uri, "/")
}

func uriToPath(rawURI string) string {
	rawURI = strings.TrimSpace(rawURI)
	if rawURI == "" {
		return ""
	}

	if isRemoteURI(rawURI) {
		u, err := url.Parse(rawURI)
		if err == nil && u.Path != "" {
			if unescaped, uErr := url.PathUnescape(u.Path); uErr == nil {
				return unescaped
			}
			return u.Path
		}
		lowerRaw := strings.ToLower(rawURI)
		for _, prefix := range []string{"vscode-remote://", "ssh://"} {
			if strings.HasPrefix(lowerRaw, prefix) {
				rest := rawURI[len(prefix):]
				if idx := strings.Index(rest, "/"); idx != -1 {
					pathPart := rest[idx:]
					if unescaped, uErr := url.PathUnescape(pathPart); uErr == nil {
						return unescaped
					}
					return pathPart
				}
			}
		}
		return rawURI
	}

	// Fix 2-slash file://d:/... or file://d%3A/... -> file:///d:/...
	if strings.HasPrefix(rawURI, "file://") && !strings.HasPrefix(rawURI, "file:///") {
		rest := strings.TrimPrefix(rawURI, "file://")
		if len(rest) >= 2 && isWindowsDriveLetter(rest[0]) && (rest[1] == ':' || (len(rest) >= 4 && strings.EqualFold(rest[1:4], "%3a"))) {
			rawURI = "file:///" + rest
		}
	}

	if !strings.HasPrefix(rawURI, "file://") {
		if strings.Contains(rawURI, "%") {
			if unescaped, err := url.PathUnescape(rawURI); err == nil {
				rawURI = unescaped
			}
		}
		rawURI = stripWindowsLeadingSlashForOS(runtime.GOOS, rawURI)
		return filepath.Clean(rawURI)
	}

	u, err := url.Parse(rawURI)
	var path string
	var host string
	if err != nil {
		path = strings.TrimPrefix(rawURI, "file://")
	} else {
		host = u.Host
		p, uErr := url.PathUnescape(u.Path)
		if uErr == nil {
			path = p
		} else {
			path = u.Path
		}
	}

	if strings.Contains(path, "%") {
		if unescaped, err := url.PathUnescape(path); err == nil {
			path = unescaped
		}
	}

	if runtime.GOOS == "windows" {
		if host != "" && !strings.EqualFold(host, "localhost") {
			return filepath.Clean(`\\` + host + filepath.FromSlash(path))
		}
		if len(path) > 2 && (path[0] == '/' || path[0] == '\\') && isWindowsDriveLetter(path[1]) && path[2] == ':' {
			path = path[1:]
		}
		if len(path) >= 2 && isWindowsDriveLetter(path[0]) && path[1] == ':' {
			path = strings.ToLower(string(path[0])) + path[1:]
		}
		return filepath.FromSlash(path)
	}
	return filepath.Clean(path)
}

// isDriveRoot checks whether a path represents a filesystem drive root or empty root
// such as "C:\", "D:", "/", "\", etc., which should never be considered a workspace project.
func isDriveRoot(p string) bool {
	p = strings.TrimSpace(p)
	if p == "" || p == "/" || p == "\\" || p == "." {
		return true
	}
	stripped := strings.TrimRight(p, "/\\")
	if stripped == "" || stripped == "." {
		return true
	}
	if len(stripped) == 2 && isWindowsDriveLetter(stripped[0]) && stripped[1] == ':' {
		return true
	}
	clean := filepath.Clean(p)
	if clean == "/" || clean == "\\" || clean == "." || (len(clean) == 3 && isWindowsDriveLetter(clean[0]) && clean[1] == ':' && clean[2] == '.') {
		return true
	}
	if len(clean) == 2 && isWindowsDriveLetter(clean[0]) && clean[1] == ':' {
		return true
	}
	if len(clean) == 3 && isWindowsDriveLetter(clean[0]) && clean[1] == ':' && (clean[2] == '\\' || clean[2] == '/') {
		return true
	}
	return false
}

// canonicalLocalPathKey returns a normalized comparison key for local filesystem paths
// (case-insensitive on Windows so "C:\..." and "c:\..." match consistently).
func canonicalLocalPathKey(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	clean := filepath.Clean(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(clean)
	}
	return clean
}

// sameLocalPath reports whether two local filesystem paths refer to the same location.
func sameLocalPath(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	return canonicalLocalPathKey(a) == canonicalLocalPathKey(b)
}

