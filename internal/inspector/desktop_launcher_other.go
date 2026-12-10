//go:build !darwin && !windows && !linux

package inspector

func probeDesktopLaunchCapabilityOS(_ string) DesktopLaunchCapability {
	return DesktopLaunchCapability{
		CanLaunch: false,
		Reason:    LaunchReasonUnsupportedOS,
	}
}

func launchDesktopAppOS(_ DesktopLaunchOptions, _ string) error {
	return ErrDesktopUnsupportedOS
}
