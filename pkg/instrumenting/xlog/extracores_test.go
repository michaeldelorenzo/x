package xlog

import (
	"bytes"
	"context"
	"log"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// resetGlobalLogger clears xlog's init-once global state so each test can call
// Init with its own Config, and restores it when the test ends.
func resetGlobalLogger(t *testing.T) {
	t.Helper()

	reset := func() {
		initOnce = sync.Once{}
		isInit.Store(false)
		config = nil
		logger = nil
	}
	reset()
	t.Cleanup(reset)
}

func TestExtraCoresReceiveBaseAndContextFields(t *testing.T) {
	resetGlobalLogger(t)
	core, logs := observer.New(zapcore.DebugLevel)

	Init(&Config{
		AppName:    "svc",
		Level:      "debug",
		GitHash:    "abc123",
		Version:    "1.2.3",
		ExtraCores: []zapcore.Core{core},
	})

	_, l := LL(context.Background(), Fields{"request_id": "r-1"})
	l.With("user_id", 42).Infow("hello", "ok", true)

	entries := logs.All()
	require.Len(t, entries, 1)
	e := entries[0]
	assert.Equal(t, "hello", e.Message)
	assert.Equal(t, "svc", e.LoggerName)

	fields := e.ContextMap()
	assert.Equal(t, "svc", fields["service"])
	assert.Equal(t, hostname, fields["hostname"])
	assert.Equal(t, "1.2.3", fields["version"])
	assert.Equal(t, "abc123", fields["commit_sha"])
	assert.Equal(t, "r-1", fields["request_id"])
	assert.EqualValues(t, 42, fields["user_id"])
	assert.Equal(t, true, fields["ok"])
}

func TestExtraCoresWithNoopProvider(t *testing.T) {
	resetGlobalLogger(t)
	core, logs := observer.New(zapcore.DebugLevel)

	Init(&Config{
		AppName:     "svc",
		Level:       "info",
		Provider:    ProviderNoop,
		LogUpstream: true,
		ExtraCores:  []zapcore.Core{nil, core, nil},
	})

	L().Info("one")
	L().Error("two")

	assert.Equal(t, 2, logs.Len())
}

func TestExtraCoresLevelFloor(t *testing.T) {
	tests := []struct {
		name      string
		level     string
		coreLevel zapcore.Level
		want      []string
	}{
		{
			name:      "global level is a floor for a more verbose extra core",
			level:     "error",
			coreLevel: zapcore.DebugLevel,
			want:      []string{"error"},
		},
		{
			name:      "extra core may be stricter than the global level",
			level:     "debug",
			coreLevel: zapcore.WarnLevel,
			want:      []string{"warn", "error"},
		},
		{
			name:      "silent silences extra cores",
			level:     "silent",
			coreLevel: zapcore.DebugLevel,
			want:      nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetGlobalLogger(t)
			core, logs := observer.New(tt.coreLevel)

			Init(&Config{
				AppName:    "svc",
				Level:      tt.level,
				ExtraCores: []zapcore.Core{core},
			})

			l := L()
			l.Debug("debug")
			l.Info("info")
			l.Warn("warn")
			l.Error("error")

			var got []string
			for _, e := range logs.All() {
				got = append(got, e.Message)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestLevelGateCore(t *testing.T) {
	inner, logs := observer.New(zapcore.DebugLevel)
	gated := newLevelGateCore(inner, zapcore.WarnLevel)

	assert.False(t, gated.Enabled(zapcore.InfoLevel))
	assert.True(t, gated.Enabled(zapcore.WarnLevel))

	// With must keep the gate in place.
	withFields := gated.With([]zapcore.Field{{Key: "k", Type: zapcore.StringType, String: "v"}})
	assert.False(t, withFields.Enabled(zapcore.InfoLevel))

	for _, lvl := range []zapcore.Level{zapcore.InfoLevel, zapcore.ErrorLevel} {
		ent := zapcore.Entry{Level: lvl, Message: lvl.String()}
		if ce := withFields.Check(ent, nil); ce != nil {
			ce.Write()
		}
	}

	entries := logs.All()
	require.Len(t, entries, 1)
	assert.Equal(t, "error", entries[0].Message)
	assert.Equal(t, "v", entries[0].ContextMap()["k"])
}

func TestInitAgainWithExtraCoresWarns(t *testing.T) {
	resetGlobalLogger(t)

	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	Init(&Config{AppName: "svc"})
	assert.Empty(t, buf.String())

	core, logs := observer.New(zapcore.DebugLevel)
	Init(&Config{AppName: "svc", ExtraCores: []zapcore.Core{core}})
	assert.Contains(t, buf.String(), "ignoring ExtraCores")

	L().Info("hello")
	assert.Zero(t, logs.Len(), "cores passed to a later Init are not used")
}

func TestConcurrentInit(t *testing.T) {
	resetGlobalLogger(t)

	// Run with -race: concurrent Init calls read the init state (to warn
	// about ignored ExtraCores) while the winning call writes it.
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			Init(&Config{AppName: "svc", Level: "info", ExtraCores: []zapcore.Core{zapcore.NewNopCore()}})
		}()
	}
	wg.Wait()
	assert.True(t, isInit.Load())
}

func TestConcurrentInitLosersWarn(t *testing.T) {
	resetGlobalLogger(t)

	var buf syncBuffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	const n = 8
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			Init(&Config{AppName: "svc", ExtraCores: []zapcore.Core{zapcore.NewNopCore()}})
		}()
	}
	close(start)
	wg.Wait()

	// Exactly one call builds the logger; every other call drops its cores
	// and must say so, whether it ran before or after the winner finished.
	assert.Equal(t, n-1, strings.Count(buf.String(), "ignoring ExtraCores"))
}

// syncBuffer is a bytes.Buffer safe for concurrent writes.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
