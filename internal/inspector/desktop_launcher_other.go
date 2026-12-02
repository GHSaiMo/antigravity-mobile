//go:build !darwin && !windows && !linux

package inspector

func probeDesktopLaunchCapabilityOS() DesktopLaunchCapability {
	return DesktopLaunchCapability{
		CanLaunch: false,
		Reason:    LaunchReasonUnsupportedOS,
	}
}

func launchDesktopAppOS(_ DesktopLaunchOptions) error {
	return ErrDesktopUnsupportedOS
}
