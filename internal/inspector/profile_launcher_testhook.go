package inspector

import "time"

// SetProfileLauncherSearchDirsForTest points launcher discovery at dirs (instead of ~/Applications
// and /Applications) and disables the capability cache, returning a function that restores both.
// Tests only.
func SetProfileLauncherSearchDirsForTest(dirs []string) (restore func()) {
	prev := profileLauncherSearchDirs
	cp := append([]string(nil), dirs...)
	profileLauncherSearchDirs = func() []string { return cp }

	c := &strictLaunchTargetCache
	c.mu.Lock()
	prevEnabled := c.enabled
	c.enabled = false
	c.at = time.Time{}
	c.mu.Unlock()

	return func() {
		profileLauncherSearchDirs = prev
		c.mu.Lock()
		c.enabled = prevEnabled
		c.at = time.Time{}
		c.mu.Unlock()
	}
}
