package proxy

import (
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"sync/atomic"
)

var (
	safeGoPanicCount  atomic.Uint64
	errFlightPanicked = errors.New("singleflight worker panicked")
)

// safeGo spawns fn in a goroutine protected by panic recovery so an unexpected
// nil-deref or malformed upstream frame in a hijacked WebSocket pump or background
// worker never crashes the entire gateway process.
// Any defers registered inside fn (such as closing channels, releasing semaphores/slots,
// or calling wg.Done) execute before safeGo's outer recover catches the panic.
func safeGo(tag string, fn func()) {
	go func() {
		defer func() {
			if rec := recover(); rec != nil && rec != http.ErrAbortHandler {
				safeGoPanicCount.Add(1)
				slog.Error("[Proxy] recovered panic in goroutine",
					"tag", tag,
					"panic", rec,
					"stack", string(debug.Stack()),
				)
			}
		}()
		fn()
	}()
}
