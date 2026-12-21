//go:build !darwin && !linux && !windows

package inspector

import (
	"context"
	"time"
)

func probeDesktopStopCapabilityOS() DesktopStopCapability {
	return DesktopStopCapability{
		CanStop: false,
		Reason:  StopReasonUnsupportedOS,
	}
}

func stopDesktopAppOS(_ context.Context, _ DesktopStopOptions, _ string) error {
	return ErrDesktopStopUnsupportedOS
}

func stopExternalCLIOS(_ context.Context, _ int, _ time.Duration) error {
	return ErrDesktopStopUnsupportedOS
}
