package cockpit

import (
	"fmt"
	"net"
	"time"
)

// IsProxyPortListening checks if the specified local port is actively accepting TCP connections.
func IsProxyPortListening(port int, timeout time.Duration) bool {
	if port <= 0 {
		return false
	}
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), timeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
