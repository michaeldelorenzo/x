package xlog

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zapcore"
	"google.golang.org/protobuf/proto"

	collogspb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	logspb "go.opentelemetry.io/proto/otlp/logs/v1"

	xlogotel "github.com/michaeldelorenzo/x/pkg/instrumenting/xlog/otel"
)

// newOTLPServer returns an OTLP/HTTP logs receiver and a func listing the
// records it has received.
func newOTLPServer(t *testing.T) (*httptest.Server, func() []*logspb.LogRecord) {
	t.Helper()

	var mu sync.Mutex
	var recs []*logspb.LogRecord
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		req := &collogspb.ExportLogsServiceRequest{}
		if err := proto.Unmarshal(raw, req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		for _, rl := range req.ResourceLogs {
			for _, sl := range rl.ScopeLogs {
				recs = append(recs, sl.LogRecords...)
			}
		}
		mu.Unlock()
		out, _ := proto.Marshal(&collogspb.ExportLogsServiceResponse{})
		w.Header().Set("Content-Type", "application/x-protobuf")
		_, _ = w.Write(out)
	}))
	t.Cleanup(srv.Close)

	return srv, func() []*logspb.LogRecord {
		mu.Lock()
		defer mu.Unlock()
		return append([]*logspb.LogRecord(nil), recs...)
	}
}

func initWithOTel(t *testing.T, level string) func() []*logspb.LogRecord {
	t.Helper()
	resetGlobalLogger(t)
	resetShutdown(t)

	srv, records := newOTLPServer(t)
	core, shutdown, err := xlogotel.NewCore(context.Background(), &xlogotel.Config{
		EndpointURL:    srv.URL + "/i/v1/logs",
		Headers:        map[string]string{"Authorization": "Bearer phc_test"},
		ServiceName:    "svc",
		Level:          zapcore.DebugLevel,
		ExportInterval: time.Hour,
	})
	require.NoError(t, err)
	RegisterShutdown(shutdown)

	Init(&Config{
		AppName:    "svc",
		Level:      level,
		Version:    "1.2.3",
		GitHash:    "abc123",
		ExtraCores: []zapcore.Core{core},
	})

	return records
}

func TestOTelCoreViaExtraCores(t *testing.T) {
	records := initWithOTel(t, "info")

	_, l := LL(context.Background(), Fields{"request_id": "r-1"})
	l.Debug("dropped by global level")
	l.Infow("hello", "n", 7)
	require.NoError(t, Shutdown(context.Background()))

	recs := records()
	require.Len(t, recs, 1)
	assert.Equal(t, "hello", recs[0].GetBody().GetStringValue())

	attrs := map[string]string{}
	for _, kv := range recs[0].Attributes {
		attrs[kv.Key] = kv.Value.GetStringValue()
	}
	assert.Equal(t, "svc", attrs["service"])
	assert.Equal(t, "1.2.3", attrs["version"])
	assert.Equal(t, "abc123", attrs["commit_sha"])
	assert.Equal(t, hostname, attrs["hostname"])
	assert.Equal(t, "r-1", attrs["request_id"])
}

func TestOTelCoreSilentLevelExportsNothing(t *testing.T) {
	records := initWithOTel(t, "silent")

	l := L()
	l.Info("info")
	l.Error("error")
	require.NoError(t, Shutdown(context.Background()))

	assert.Empty(t, records())
}
