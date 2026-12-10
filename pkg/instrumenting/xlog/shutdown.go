package xlog

import (
	"context"
	"errors"
	"sync"
)

var (
	shutdownMu    sync.Mutex
	shutdownFuncs []func(context.Context) error
)

// RegisterShutdown registers fn to be run by Shutdown, e.g. the shutdown func
// returned by xlog/otel.NewCore. It is safe for concurrent use. Nil funcs are
// ignored.
func RegisterShutdown(fn func(context.Context) error) {
	if fn == nil {
		return
	}

	shutdownMu.Lock()
	defer shutdownMu.Unlock()
	shutdownFuncs = append(shutdownFuncs, fn)
}

// Shutdown runs every func registered with RegisterShutdown in reverse
// registration order (like defer), passing each the same ctx so the caller
// controls the overall deadline. Errors are joined with errors.Join.
//
// Each registered func runs at most once: Shutdown removes the funcs it runs,
// so a second call is a no-op that returns nil unless new funcs have been
// registered since. Call it once at the end of main, typically with
// defer xlog.Shutdown(ctx), so buffered logs are flushed before exit.
func Shutdown(ctx context.Context) error {
	shutdownMu.Lock()
	funcs := shutdownFuncs
	shutdownFuncs = nil
	shutdownMu.Unlock()

	var errs []error
	for i := len(funcs) - 1; i >= 0; i-- {
		if err := funcs[i](ctx); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}
