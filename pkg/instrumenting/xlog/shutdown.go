package xlog

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

var (
	// shutdownMu guards shutdownFuncs.
	shutdownMu    sync.Mutex
	shutdownFuncs []func(context.Context) error

	// shutdownRunMu is held for the whole of Shutdown, so a concurrent call
	// waits for an in-flight flush instead of returning early.
	shutdownRunMu sync.Mutex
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
// registered since. Concurrent calls are serialized: a call that overlaps an
// in-flight Shutdown waits for it to finish before returning. A func that
// panics does not stop the others; its panic is returned as an error.
//
// Call it once at the end of main, typically with defer xlog.Shutdown(ctx),
// so buffered logs are flushed before exit.
func Shutdown(ctx context.Context) error {
	shutdownRunMu.Lock()
	defer shutdownRunMu.Unlock()

	shutdownMu.Lock()
	funcs := shutdownFuncs
	shutdownFuncs = nil
	shutdownMu.Unlock()

	var errs []error
	for i := len(funcs) - 1; i >= 0; i-- {
		if err := runShutdownFunc(ctx, funcs[i]); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// runShutdownFunc calls fn, converting a panic into an error.
func runShutdownFunc(ctx context.Context, fn func(context.Context) error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("xlog: shutdown func panicked: %v", r)
		}
	}()

	return fn(ctx)
}
