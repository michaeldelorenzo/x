package xlog

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

var (
	// shutdownMu guards shutdownFuncs and shutdownDone.
	shutdownMu    sync.Mutex
	shutdownFuncs []func(context.Context) error

	// shutdownDone is non-nil while a Shutdown call is running its funcs,
	// and is closed when it finishes. Overlapping calls wait on it.
	shutdownDone chan struct{}
)

// inShutdownKey marks the context passed to shutdown funcs, so a func that
// calls Shutdown with that context returns at once instead of waiting on the
// Shutdown call that is running it.
type inShutdownKey struct{}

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
// registered since. A call that overlaps an in-flight Shutdown waits for it
// to finish (or for its own ctx to be done, returning ctx.Err()) before
// returning. A func that panics does not stop the others; its panic is
// returned as an error. A registered func may itself call Shutdown with the
// ctx it was given: that call returns nil at once rather than deadlocking.
//
// Call it once at the end of main, typically with defer xlog.Shutdown(ctx),
// so buffered logs are flushed before exit.
func Shutdown(ctx context.Context) error {
	if ctx.Value(inShutdownKey{}) != nil {
		// Called from a shutdown func: the outer call is already running.
		return nil
	}

	for {
		shutdownMu.Lock()
		if done := shutdownDone; done != nil {
			shutdownMu.Unlock()
			select {
			case <-done:
				// Run anything registered since, then return.
				continue
			case <-ctx.Done():
				return ctx.Err()
			}
		}

		funcs := shutdownFuncs
		shutdownFuncs = nil
		done := make(chan struct{})
		shutdownDone = done
		shutdownMu.Unlock()

		// Deferred so waiters are released even if a func exits the
		// goroutine via runtime.Goexit (e.g. t.FailNow), which skips
		// the panic recovery in runShutdownFunc.
		defer func() {
			shutdownMu.Lock()
			shutdownDone = nil
			close(done)
			shutdownMu.Unlock()
		}()

		return runShutdownFuncs(context.WithValue(ctx, inShutdownKey{}, true), funcs)
	}
}

// runShutdownFuncs runs funcs in reverse order and joins their errors.
func runShutdownFuncs(ctx context.Context, funcs []func(context.Context) error) error {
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
