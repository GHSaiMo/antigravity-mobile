package relay

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"
)

const defaultStreamEnqueueTimeout = 2 * time.Second

type relayAddr string

func (a relayAddr) Network() string { return "mgy-relay" }
func (a relayAddr) String() string  { return string(a) }

// StreamListener implements net.Listener fed directly by multiplexed yamux streams from mgy-relay.
// Serving an http.Server on StreamListener provides an unspoofable boundary: every connection
// accepted here is guaranteed to have originated from the untrusted relay transport.
type StreamListener struct {
	mu             sync.RWMutex
	isClosed       bool
	ch             chan net.Conn
	closeOnce      sync.Once
	closed         chan struct{}
	enqueueTimeout time.Duration // optional override for bounded enqueue wait (0 = defaultStreamEnqueueTimeout)
}

// NewStreamListener creates a ready-to-serve in-process listener for relay streams.
func NewStreamListener() *StreamListener {
	return &StreamListener{
		ch:     make(chan net.Conn, 128),
		closed: make(chan struct{}),
	}
}

// Enqueue hands an incoming yamux.Stream to the listening http.Server without ever wedging
// the caller indefinitely if Accept() stalls. Excess streams are closed cleanly after a bounded wait.
func (l *StreamListener) Enqueue(conn net.Conn) bool {
	return l.EnqueueContext(context.Background(), conn)
}

// EnqueueContext hands an incoming yamux.Stream to the listening http.Server with a fast
// non-blocking path and a bounded fallback wait that also honors ctx cancellation.
func (l *StreamListener) EnqueueContext(ctx context.Context, conn net.Conn) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	l.mu.RLock()
	if l.isClosed {
		l.mu.RUnlock()
		_ = conn.Close()
		return false
	}
	// Fast path: non-blocking check avoids timer allocation whenever buffer has room.
	select {
	case <-l.closed:
		l.mu.RUnlock()
		_ = conn.Close()
		return false
	case l.ch <- conn:
		l.mu.RUnlock()
		return true
	default:
	}

	timeout := l.enqueueTimeout
	if timeout <= 0 {
		timeout = defaultStreamEnqueueTimeout
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-l.closed:
		l.mu.RUnlock()
		_ = conn.Close()
		return false
	case <-ctx.Done():
		l.mu.RUnlock()
		_ = conn.Close()
		return false
	case l.ch <- conn:
		l.mu.RUnlock()
		return true
	case <-timer.C:
		l.mu.RUnlock()
		_ = conn.Close()
		return false
	}
}

func (l *StreamListener) Accept() (net.Conn, error) {
	select {
	case <-l.closed:
		return nil, net.ErrClosed
	case c := <-l.ch:
		return c, nil
	}
}

func (l *StreamListener) Close() error {
	l.closeOnce.Do(func() {
		// Close l.closed first to unblock any EnqueueContext waiting under RLock,
		// then take write Lock to guarantee no concurrent EnqueueContext can still enqueue
		// before draining l.ch.
		close(l.closed)
		l.mu.Lock()
		l.isClosed = true
		l.mu.Unlock()
		for {
			select {
			case c := <-l.ch:
				_ = c.Close()
			default:
				return
			}
		}
	})
	return nil
}

func (l *StreamListener) Addr() net.Addr {
	return relayAddr("mgy-relay://in-process")
}

// ErrPoolExhausted indicates all configured relay pool nodes failed consecutively.
var ErrPoolExhausted = errors.New("all relay pool nodes unreachable")
