package otel

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"google.golang.org/protobuf/proto"

	collogspb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	logspb "go.opentelemetry.io/proto/otlp/logs/v1"
)

// exportRequest is one OTLP/HTTP request received by collector.
type exportRequest struct {
	path    string
	headers http.Header
	body    *collogspb.ExportLogsServiceRequest
}

// collector is an OTLP/HTTP logs receiver backed by httptest.Server.
type collector struct {
	*httptest.Server

	mu       sync.Mutex
	requests []exportRequest
}

func newCollector(t *testing.T) *collector {
	t.Helper()
	return startCollector(t, false)
}

// newTLSCollector is newCollector served over HTTPS with a self-signed cert.
func newTLSCollector(t *testing.T) *collector {
	t.Helper()
	return startCollector(t, true)
}

func startCollector(t *testing.T, useTLS bool) *collector {
	t.Helper()

	c := &collector{}
	c.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		req := &collogspb.ExportLogsServiceRequest{}
		if err := proto.Unmarshal(raw, req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		c.mu.Lock()
		c.requests = append(c.requests, exportRequest{path: r.URL.Path, headers: r.Header.Clone(), body: req})
		c.mu.Unlock()

		w.Header().Set("Content-Type", "application/x-protobuf")
		out, _ := proto.Marshal(&collogspb.ExportLogsServiceResponse{})
		_, _ = w.Write(out)
	}))
	if useTLS {
		c.StartTLS()
	} else {
		c.Start()
	}
	t.Cleanup(c.Close)

	return c
}

func (c *collector) Requests() []exportRequest {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]exportRequest(nil), c.requests...)
}

// records returns every log record received, with its resource attributes.
func (c *collector) records() ([]*logspb.LogRecord, []map[string]*commonpb.AnyValue) {
	var recs []*logspb.LogRecord
	var resources []map[string]*commonpb.AnyValue
	for _, req := range c.Requests() {
		for _, rl := range req.body.ResourceLogs {
			res := attrMap(rl.GetResource().GetAttributes())
			for _, sl := range rl.ScopeLogs {
				for _, lr := range sl.LogRecords {
					recs = append(recs, lr)
					resources = append(resources, res)
				}
			}
		}
	}
	return recs, resources
}

func attrMap(kvs []*commonpb.KeyValue) map[string]*commonpb.AnyValue {
	m := make(map[string]*commonpb.AnyValue, len(kvs))
	for _, kv := range kvs {
		m[kv.Key] = kv.Value
	}
	return m
}

func baseConfig(endpointURL string) *Config {
	return &Config{
		EndpointURL: endpointURL,
		ServiceName: "my-service",
		// Long enough that nothing is exported until a flush.
		ExportInterval: time.Hour,
	}
}

func TestNewCorePostHogShapedExport(t *testing.T) {
	c := newCollector(t)

	conf := baseConfig(c.URL + "/i/v1/logs")
	conf.Headers = map[string]string{"Authorization": "Bearer phc_test"}
	conf.ServiceVersion = "1.2.3"
	conf.Environment = "production"
	conf.Attributes = map[string]string{"team": "core", "service.name": "overridden"}

	core, shutdown, err := NewCore(context.Background(), conf)
	require.NoError(t, err)

	logger := zap.New(core).Named("my-service").With(zap.String("service", "my-service"))
	logger.Debug("dropped by threshold")
	logger.Info("hello",
		zap.String("s", "v"),
		zap.Int("n", 42),
		zap.Bool("b", true),
		zap.Float64("f", 1.5),
		zap.Error(errors.New("boom")),
	)
	logger.Warn("careful")

	assert.Empty(t, c.Requests(), "nothing should be exported before a flush")
	require.NoError(t, shutdown(context.Background()))

	reqs := c.Requests()
	require.NotEmpty(t, reqs)
	for _, r := range reqs {
		assert.Equal(t, "/i/v1/logs", r.path)
		assert.Equal(t, "Bearer phc_test", r.headers.Get("Authorization"))
		assert.Equal(t, "application/x-protobuf", r.headers.Get("Content-Type"))
	}

	recs, resources := c.records()
	require.Len(t, recs, 2)

	info := recs[0]
	assert.Equal(t, "hello", info.GetBody().GetStringValue())
	assert.Equal(t, logspb.SeverityNumber_SEVERITY_NUMBER_INFO, info.SeverityNumber)
	assert.Equal(t, "info", info.SeverityText)

	attrs := attrMap(info.Attributes)
	assert.Equal(t, "v", attrs["s"].GetStringValue())
	assert.Equal(t, int64(42), attrs["n"].GetIntValue())
	assert.True(t, attrs["b"].GetBoolValue())
	assert.Equal(t, 1.5, attrs["f"].GetDoubleValue())
	assert.Equal(t, "boom", attrs["exception.message"].GetStringValue())
	assert.Equal(t, "my-service", attrs["service"].GetStringValue(), "fields added with With are exported")

	assert.Equal(t, logspb.SeverityNumber_SEVERITY_NUMBER_WARN, recs[1].SeverityNumber)

	res := resources[0]
	assert.Equal(t, "my-service", res["service.name"].GetStringValue(), "ServiceName wins over Attributes")
	assert.Equal(t, "1.2.3", res["service.version"].GetStringValue())
	assert.Equal(t, "production", res["deployment.environment.name"].GetStringValue())
	assert.Equal(t, "core", res["team"].GetStringValue())
	assert.Contains(t, res, "telemetry.sdk.language", "SDK default resource is merged in")
}

func TestNewCoreDefaultPath(t *testing.T) {
	for _, suffix := range []string{"", "/"} {
		t.Run("suffix="+suffix, func(t *testing.T) {
			c := newCollector(t)

			core, shutdown, err := NewCore(context.Background(), baseConfig(c.URL+suffix))
			require.NoError(t, err)

			zap.New(core).Info("hello")
			require.NoError(t, shutdown(context.Background()))

			reqs := c.Requests()
			require.Len(t, reqs, 1)
			assert.Equal(t, DefaultURLPath, reqs[0].path)
		})
	}
}

func TestNewCoreLevelThreshold(t *testing.T) {
	c := newCollector(t)

	conf := baseConfig(c.URL)
	conf.Level = zapcore.ErrorLevel
	core, shutdown, err := NewCore(context.Background(), conf)
	require.NoError(t, err)

	assert.False(t, core.Enabled(zapcore.WarnLevel))
	assert.True(t, core.Enabled(zapcore.ErrorLevel))

	logger := zap.New(core)
	logger.Info("info")
	logger.Warn("warn")
	logger.Error("error")
	require.NoError(t, shutdown(context.Background()))

	recs, _ := c.records()
	require.Len(t, recs, 1)
	assert.Equal(t, "error", recs[0].GetBody().GetStringValue())
}

func TestNewCoreFlushesFatalWithoutShutdown(t *testing.T) {
	c := newCollector(t)

	core, shutdown, err := NewCore(context.Background(), baseConfig(c.URL))
	require.NoError(t, err)
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	// Replace os.Exit with a panic so the test survives the Fatal call.
	logger := zap.New(core, zap.WithFatalHook(zapcore.WriteThenPanic))
	assert.Panics(t, func() { logger.Fatal("going down") })

	// No Shutdown or Sync call: the core must have flushed inside Write.
	recs, _ := c.records()
	require.Len(t, recs, 1)
	assert.Equal(t, "going down", recs[0].GetBody().GetStringValue())
	assert.Equal(t, logspb.SeverityNumber_SEVERITY_NUMBER_FATAL3, recs[0].SeverityNumber)
}

func TestCoreSyncFlushes(t *testing.T) {
	c := newCollector(t)

	core, shutdown, err := NewCore(context.Background(), baseConfig(c.URL))
	require.NoError(t, err)
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	logger := zap.New(core)
	logger.Info("hello")
	assert.Empty(t, c.Requests())

	require.NoError(t, logger.Sync())
	recs, _ := c.records()
	assert.Len(t, recs, 1)
}

func TestCoreWithKeepsThresholdAndFields(t *testing.T) {
	c := newCollector(t)

	conf := baseConfig(c.URL)
	conf.Level = zapcore.WarnLevel
	core, shutdown, err := NewCore(context.Background(), conf)
	require.NoError(t, err)

	withCore := core.With([]zapcore.Field{zap.String("k", "v")})
	assert.False(t, withCore.Enabled(zapcore.InfoLevel))

	logger := zap.New(withCore)
	logger.Info("dropped")
	logger.Warn("kept")
	require.NoError(t, shutdown(context.Background()))

	recs, _ := c.records()
	require.Len(t, recs, 1)
	assert.Equal(t, "v", attrMap(recs[0].Attributes)["k"].GetStringValue())
}

func TestNewCoreBatchOptions(t *testing.T) {
	c := newCollector(t)

	conf := baseConfig(c.URL)
	conf.ExportInterval = 10 * time.Millisecond
	conf.ExportTimeout = time.Second
	conf.MaxQueueSize = 100
	conf.MaxBatchSize = 10
	core, shutdown, err := NewCore(context.Background(), conf)
	require.NoError(t, err)
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	zap.New(core).Info("hello")

	// With a short interval the batch processor exports without a flush.
	assert.Eventually(t, func() bool {
		recs, _ := c.records()
		return len(recs) == 1
	}, 5*time.Second, 10*time.Millisecond)
}

func TestNewCoreValidation(t *testing.T) {
	tests := []struct {
		name    string
		conf    *Config
		wantErr string
	}{
		{name: "nil config", conf: nil, wantErr: "config is nil"},
		{name: "missing service name", conf: &Config{EndpointURL: "https://otlp.example.com"}, wantErr: "ServiceName is required"},
		{name: "missing endpoint", conf: &Config{ServiceName: "svc"}, wantErr: "EndpointURL is required"},
		{name: "unparseable", conf: &Config{ServiceName: "svc", EndpointURL: "https://bad host\x7f"}, wantErr: "invalid EndpointURL"},
		{name: "missing scheme", conf: &Config{ServiceName: "svc", EndpointURL: "us.i.posthog.com/i/v1/logs"}, wantErr: "scheme must be http or https"},
		{name: "unsupported scheme", conf: &Config{ServiceName: "svc", EndpointURL: "grpc://otlp.example.com"}, wantErr: "scheme must be http or https"},
		{name: "empty host", conf: &Config{ServiceName: "svc", EndpointURL: "https:///v1/logs"}, wantErr: "must include a host"},
		{name: "query token", conf: &Config{ServiceName: "svc", EndpointURL: "https://us.i.posthog.com/i/v1/logs?token=phc_x"}, wantErr: "must not contain a query string"},
		{name: "empty query", conf: &Config{ServiceName: "svc", EndpointURL: "https://us.i.posthog.com/i/v1/logs?"}, wantErr: "must not contain a query string"},
		{name: "userinfo", conf: &Config{ServiceName: "svc", EndpointURL: "https://user:pass@otlp.example.com"}, wantErr: "must not contain credentials"},
		{name: "fragment", conf: &Config{ServiceName: "svc", EndpointURL: "https://otlp.example.com/v1/logs#x"}, wantErr: "must not contain a fragment"},
		{name: "TLSConfig with http", conf: &Config{ServiceName: "svc", EndpointURL: "http://localhost:4318", TLSConfig: &tls.Config{}}, wantErr: "TLSConfig is set but EndpointURL uses http"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core, shutdown, err := NewCore(context.Background(), tt.conf)
			require.Error(t, err)
			assert.True(t, strings.Contains(err.Error(), tt.wantErr), "error %q should contain %q", err, tt.wantErr)
			assert.Nil(t, core)
			assert.Nil(t, shutdown)
		})
	}
}

func TestValidateEndpoint(t *testing.T) {
	tests := []struct {
		url  string
		want string
	}{
		{url: "https://us.i.posthog.com/i/v1/logs", want: "https://us.i.posthog.com/i/v1/logs"},
		{url: "https://eu.i.posthog.com/i/v1/logs", want: "https://eu.i.posthog.com/i/v1/logs"},
		{url: "http://localhost:4318", want: "http://localhost:4318/v1/logs"},
		{url: "https://otlp.example.com/", want: "https://otlp.example.com/v1/logs"},
	}

	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			got, err := (&Config{ServiceName: "svc", EndpointURL: tt.url}).validate()
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.String())
		})
	}
}

func TestNewCoreEscapedPathIsNotDoubleEscaped(t *testing.T) {
	c := newCollector(t)

	core, shutdown, err := NewCore(context.Background(), baseConfig(c.URL+"/tenant%20a/v1/logs"))
	require.NoError(t, err)

	zap.New(core).Info("hello")
	require.NoError(t, shutdown(context.Background()))

	reqs := c.Requests()
	require.Len(t, reqs, 1)
	assert.Equal(t, "/tenant a/v1/logs", reqs[0].path)
}

func TestNewCoreHTTPSIsNotDowngradedByEnv(t *testing.T) {
	// A plaintext server: if the exporter is (wrongly) downgraded to HTTP it
	// will receive the export, Authorization header included.
	c := newCollector(t)
	httpsURL := "https://" + strings.TrimPrefix(c.URL, "http://") + "/v1/logs"

	t.Setenv("OTEL_EXPORTER_OTLP_INSECURE", "true")
	t.Setenv("OTEL_EXPORTER_OTLP_LOGS_INSECURE", "true")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", c.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", c.URL+"/v1/logs")

	conf := baseConfig(httpsURL)
	conf.Headers = map[string]string{"Authorization": "Bearer phc_secret"}
	conf.ExportTimeout = time.Second
	core, shutdown, err := NewCore(context.Background(), conf)
	require.NoError(t, err)

	zap.New(core).Info("hello")

	// The export is attempted over TLS, and the handshake against a plaintext
	// server fails. The error proves an attempt happened; the empty request
	// list proves nothing was sent in plaintext.
	err = shutdown(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "HTTP response to HTTPS client")
	assert.Empty(t, c.Requests(), "export must not be sent over plaintext HTTP")
}

func TestNewCoreDoesNotFollowRedirects(t *testing.T) {
	var mu sync.Mutex
	var followed []http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/logs" {
			// 307 keeps the method and body; Go would also forward the
			// Authorization header because the host is unchanged.
			http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
			return
		}
		mu.Lock()
		followed = append(followed, r.Header.Clone())
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	conf := baseConfig(srv.URL + "/v1/logs")
	conf.Headers = map[string]string{"Authorization": "Bearer phc_secret"}
	core, shutdown, err := NewCore(context.Background(), conf)
	require.NoError(t, err)

	zap.New(core).Info("hello")
	err = shutdown(context.Background())
	require.Error(t, err, "a redirect is reported as a failed export")

	mu.Lock()
	defer mu.Unlock()
	assert.Empty(t, followed, "the exporter must not follow redirects")
}

func TestNewHTTPClient(t *testing.T) {
	assert.Equal(t, defaultHTTPTimeout, newHTTPClient(0, nil).Timeout)
	assert.Equal(t, 3*time.Second, newHTTPClient(3*time.Second, nil).Timeout)
	assert.ErrorIs(t, newHTTPClient(0, nil).CheckRedirect(nil, nil), http.ErrUseLastResponse)
}

func TestNewCoreTLSConfigTrustsPrivateCA(t *testing.T) {
	c := newTLSCollector(t)

	// Without TLSConfig the self-signed (private CA) cert is not trusted.
	core, shutdown, err := NewCore(context.Background(), baseConfig(c.URL+"/v1/logs"))
	require.NoError(t, err)
	zap.New(core).Info("untrusted")
	err = shutdown(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "certificate")
	assert.Empty(t, c.Requests())

	// With TLSConfig.RootCAs set to the private CA, the export succeeds.
	roots := x509.NewCertPool()
	roots.AddCert(c.Certificate())
	conf := baseConfig(c.URL + "/v1/logs")
	conf.TLSConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	core, shutdown, err = NewCore(context.Background(), conf)
	require.NoError(t, err)
	zap.New(core).Info("trusted")
	require.NoError(t, shutdown(context.Background()))

	recs, _ := c.records()
	require.Len(t, recs, 1)
	assert.Equal(t, "trusted", recs[0].GetBody().GetStringValue())
}

func TestNewCoreDoesNotFlushDPanic(t *testing.T) {
	c := newCollector(t)

	core, shutdown, err := NewCore(context.Background(), baseConfig(c.URL))
	require.NoError(t, err)

	// Production loggers do not panic on DPanic.
	zap.New(core).DPanic("odd but recoverable")
	assert.Empty(t, c.Requests(), "DPanic must not trigger a synchronous flush")

	require.NoError(t, shutdown(context.Background()))
	recs, _ := c.records()
	require.Len(t, recs, 1)
	// DPanic doesn't crash in production, so it is exported as the highest
	// ERROR severity rather than FATAL, keeping its "dpanic" text.
	assert.Equal(t, logspb.SeverityNumber_SEVERITY_NUMBER_ERROR4, recs[0].SeverityNumber)
	assert.Equal(t, "dpanic", recs[0].SeverityText)
}

func TestSeverityMapping(t *testing.T) {
	c := newCollector(t)

	conf := baseConfig(c.URL)
	conf.Level = zapcore.DebugLevel
	core, shutdown, err := NewCore(context.Background(), conf)
	require.NoError(t, err)

	// Panic and Fatal would end the test; a recover-based hook lets their
	// entries be written without exiting.
	logger := zap.New(core, zap.WithFatalHook(zapcore.WriteThenPanic))
	logger.Debug("debug")
	logger.Info("info")
	logger.Warn("warn")
	logger.Error("error")
	logger.DPanic("dpanic")
	assert.Panics(t, func() { logger.Panic("panic") })
	assert.Panics(t, func() { logger.Fatal("fatal") })
	require.NoError(t, shutdown(context.Background()))

	recs, _ := c.records()
	got := map[string]logspb.SeverityNumber{}
	for _, r := range recs {
		got[r.SeverityText] = r.SeverityNumber
	}
	assert.Equal(t, map[string]logspb.SeverityNumber{
		"debug":  logspb.SeverityNumber_SEVERITY_NUMBER_DEBUG,
		"info":   logspb.SeverityNumber_SEVERITY_NUMBER_INFO,
		"warn":   logspb.SeverityNumber_SEVERITY_NUMBER_WARN,
		"error":  logspb.SeverityNumber_SEVERITY_NUMBER_ERROR,
		"dpanic": logspb.SeverityNumber_SEVERITY_NUMBER_ERROR4,
		"panic":  logspb.SeverityNumber_SEVERITY_NUMBER_FATAL2,
		"fatal":  logspb.SeverityNumber_SEVERITY_NUMBER_FATAL3,
	}, got)
}
