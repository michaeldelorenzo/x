package xlog

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func resetShutdown(t *testing.T) {
	t.Helper()

	reset := func() {
		shutdownMu.Lock()
		shutdownFuncs = nil
		shutdownMu.Unlock()
	}
	reset()
	t.Cleanup(reset)
}

func TestShutdownRunsInReverseOrderAndJoinsErrors(t *testing.T) {
	resetShutdown(t)

	type ctxKey struct{}
	ctx := context.WithValue(context.Background(), ctxKey{}, "v")

	var order []int
	errA := errors.New("a failed")
	errC := errors.New("c failed")

	RegisterShutdown(func(c context.Context) error {
		assert.Equal(t, "v", c.Value(ctxKey{}))
		order = append(order, 1)
		return errA
	})
	RegisterShutdown(nil) // ignored
	RegisterShutdown(func(context.Context) error {
		order = append(order, 2)
		return nil
	})
	RegisterShutdown(func(context.Context) error {
		order = append(order, 3)
		return errC
	})

	err := Shutdown(ctx)
	assert.Equal(t, []int{3, 2, 1}, order)
	assert.ErrorIs(t, err, errA)
	assert.ErrorIs(t, err, errC)
}

func TestShutdownRunsEachFuncOnce(t *testing.T) {
	resetShutdown(t)

	calls := 0
	RegisterShutdown(func(context.Context) error {
		calls++
		return nil
	})

	assert.NoError(t, Shutdown(context.Background()))
	assert.NoError(t, Shutdown(context.Background()))
	assert.Equal(t, 1, calls)
}

func TestShutdownWithNothingRegistered(t *testing.T) {
	resetShutdown(t)
	assert.NoError(t, Shutdown(context.Background()))
}

func TestRegisterShutdownConcurrent(t *testing.T) {
	resetShutdown(t)

	done := make(chan struct{})
	for i := 0; i < 50; i++ {
		go func() {
			RegisterShutdown(func(context.Context) error { return nil })
			done <- struct{}{}
		}()
	}
	for i := 0; i < 50; i++ {
		<-done
	}

	shutdownMu.Lock()
	n := len(shutdownFuncs)
	shutdownMu.Unlock()
	assert.Equal(t, 50, n)
	assert.NoError(t, Shutdown(context.Background()))
}

func TestShutdownContinuesAfterPanic(t *testing.T) {
	resetShutdown(t)

	var ran []int
	RegisterShutdown(func(context.Context) error {
		ran = append(ran, 1)
		return nil
	})
	RegisterShutdown(func(context.Context) error {
		panic("boom")
	})
	RegisterShutdown(func(context.Context) error {
		ran = append(ran, 3)
		return nil
	})

	var err error
	assert.NotPanics(t, func() { err = Shutdown(context.Background()) })
	assert.Equal(t, []int{3, 1}, ran)
	assert.ErrorContains(t, err, "shutdown func panicked: boom")
}

func TestConcurrentShutdownWaitsForInFlightFlush(t *testing.T) {
	resetShutdown(t)

	started := make(chan struct{})
	release := make(chan struct{})
	RegisterShutdown(func(context.Context) error {
		close(started)
		<-release
		return nil
	})

	first := make(chan error, 1)
	go func() { first <- Shutdown(context.Background()) }()
	<-started

	second := make(chan error, 1)
	go func() { second <- Shutdown(context.Background()) }()

	select {
	case <-second:
		t.Fatal("second Shutdown returned while the first was still flushing")
	case <-time.After(50 * time.Millisecond):
	}

	close(release)
	assert.NoError(t, <-first)
	assert.NoError(t, <-second)
}
