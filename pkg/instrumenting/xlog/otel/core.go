// Package otel provides a zapcore.Core that exports xlog log entries to any
// OpenTelemetry (OTLP/HTTP) logs backend, such as PostHog Logs, Grafana
// Cloud, Honeycomb, Datadog or an OpenTelemetry Collector.
//
// Plug the core into xlog.Config.ExtraCores and register the returned
// shutdown func with xlog.RegisterShutdown so buffered records are flushed
// before the process exits.
//
// The package keeps its LoggerProvider local: it never sets the OTel global
// LoggerProvider, so importing it has no side effects. Export errors are
// reported through the OTel global error handler (otel.Handle), which writes
// to stderr by default; they are deliberately not routed back into xlog,
// where a failing exporter could end up logging about itself in a loop.
package otel

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelzap"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/log"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.uber.org/zap/zapcore"
)

// ScopeName is the instrumentation scope name used for records emitted by a
// logger that has no name. Records from a named zap logger (xlog names its
// logger after Config.AppName) use the logger name as their scope instead.
const ScopeName = "github.com/michaeldelorenzo/x/pkg/instrumenting/xlog/otel"

// fatalFlushTimeout bounds the flush performed for Panic/Fatal entries and
// on Sync, so a slow or unreachable backend cannot hang a crashing process.
const fatalFlushTimeout = 2 * time.Second

// NewCore returns a zapcore.Core that exports log records over OTLP/HTTP,
// and a shutdown func that flushes pending records and stops the exporter.
// Call the shutdown func (or register it with xlog.RegisterShutdown) before
// the process exits.
func NewCore(ctx context.Context, conf *Config) (zapcore.Core, func(context.Context) error, error) {
	endpointURL, err := conf.validate()
	if err != nil {
		return nil, nil, err
	}

	// Build the resource first so an error here doesn't leak an exporter.
	res, err := newResource(conf)
	if err != nil {
		return nil, nil, err
	}

	// WithEndpointURL sets host, path and TLS from the URL, overriding the
	// OTEL_EXPORTER_OTLP_* endpoint and insecure environment variables.
	exporterOpts := []otlploghttp.Option{
		otlploghttp.WithEndpointURL(endpointURL.String()),
		otlploghttp.WithHTTPClient(newHTTPClient(conf.ExportTimeout, conf.TLSConfig)),
	}
	if len(conf.Headers) > 0 {
		exporterOpts = append(exporterOpts, otlploghttp.WithHeaders(conf.Headers))
	}

	exporter, err := otlploghttp.New(ctx, exporterOpts...)
	if err != nil {
		return nil, nil, err
	}

	provider := sdklog.NewLoggerProvider(
		sdklog.WithResource(res),
		// Must come before the batch processor so the export sees the
		// adjusted severity.
		sdklog.WithProcessor(dpanicSeverityProcessor{}),
		sdklog.WithProcessor(sdklog.NewBatchProcessor(exporter, batchOptions(conf)...)),
	)

	return newCore(provider, conf.Level), provider.Shutdown, nil
}

// defaultHTTPTimeout matches the otlploghttp exporter's default timeout.
const defaultHTTPTimeout = 10 * time.Second

// newHTTPClient returns the HTTP client used for exports. It refuses to follow
// redirects: Go forwards the Authorization header on a same-host redirect even
// from https to http, so following one could send credentials in plaintext. An
// OTLP endpoint has no reason to redirect, so a 3xx is reported as a failed
// export instead.
//
// Passing a client to the exporter means the OTEL_EXPORTER_OTLP_TIMEOUT and
// OTEL_EXPORTER_OTLP_CERTIFICATE environment variables are not used; timeout
// and tlsConfig (Config.ExportTimeout and Config.TLSConfig) replace them.
func newHTTPClient(timeout time.Duration, tlsConfig *tls.Config) *http.Client {
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}

	// Built explicitly, mirroring net/http's DefaultTransport, rather than
	// cloned from http.DefaultTransport, which another package may replace.
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	if tlsConfig != nil {
		transport.TLSClientConfig = tlsConfig.Clone()
	}

	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// newResource builds the resource describing the service. The SDK defaults
// (including OTEL_RESOURCE_ATTRIBUTES) come first, so explicit config wins.
func newResource(conf *Config) (*resource.Resource, error) {
	attrs := make([]attribute.KeyValue, 0, len(conf.Attributes)+3)
	for k, v := range conf.Attributes {
		attrs = append(attrs, attribute.String(k, v))
	}
	attrs = append(attrs, semconv.ServiceName(conf.ServiceName))
	if conf.ServiceVersion != "" {
		attrs = append(attrs, semconv.ServiceVersion(conf.ServiceVersion))
	}
	if conf.Environment != "" {
		attrs = append(attrs, semconv.DeploymentEnvironmentNameKey.String(conf.Environment))
	}

	// Schemaless, so the result takes the SDK's schema URL. Merge fails when
	// two schema URLs differ, and the SDK's changes between releases, so
	// setting one here would break NewCore whenever the SDK is upgraded.
	return resource.Merge(
		resource.Default(),
		resource.NewSchemaless(attrs...),
	)
}

// batchOptions converts the batching config, leaving zero values to the SDK.
func batchOptions(conf *Config) []sdklog.BatchProcessorOption {
	var opts []sdklog.BatchProcessorOption
	if conf.ExportInterval > 0 {
		opts = append(opts, sdklog.WithExportInterval(conf.ExportInterval))
	}
	if conf.ExportTimeout > 0 {
		opts = append(opts, sdklog.WithExportTimeout(conf.ExportTimeout))
	}
	if conf.MaxQueueSize > 0 {
		opts = append(opts, sdklog.WithMaxQueueSize(conf.MaxQueueSize))
	}
	if conf.MaxBatchSize > 0 {
		opts = append(opts, sdklog.WithExportMaxBatchSize(conf.MaxBatchSize))
	}
	return opts
}

// flusher is the subset of *sdklog.LoggerProvider the core needs.
type flusher interface {
	ForceFlush(ctx context.Context) error
}

// provider is what newCore needs from a LoggerProvider.
type provider interface {
	flusher
	log.LoggerProvider
}

// core wraps the otelzap bridge core to apply a level threshold and to flush
// pending records when the process may be about to crash.
type core struct {
	inner   zapcore.Core
	level   zapcore.Level
	flusher flusher
}

func newCore(p provider, level zapcore.Level) *core {
	return &core{
		inner:   otelzap.NewCore(ScopeName, otelzap.WithLoggerProvider(p)),
		level:   level,
		flusher: p,
	}
}

// Enabled reports whether level is at or above the configured threshold.
func (c *core) Enabled(level zapcore.Level) bool {
	return c.level.Enabled(level)
}

// With returns a copy of the core with fields added as record attributes.
func (c *core) With(fields []zapcore.Field) zapcore.Core {
	return &core{
		inner:   c.inner.With(fields),
		level:   c.level,
		flusher: c.flusher,
	}
}

// Check adds the core to ce when the entry's level is enabled.
func (c *core) Check(ent zapcore.Entry, ce *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if c.Enabled(ent.Level) {
		return ce.AddCore(ent, c)
	}
	return ce
}

// Write emits the entry, and flushes immediately for Panic and Fatal entries.
// zap does not call Sync on cores before os.Exit, so a core has to flush
// itself here or the entry is lost. DPanic is not flushed: in production it
// does not crash, and a synchronous flush would stall the caller whenever the
// backend is slow.
func (c *core) Write(ent zapcore.Entry, fields []zapcore.Field) error {
	if err := c.inner.Write(ent, fields); err != nil {
		return err
	}

	if ent.Level >= zapcore.PanicLevel {
		// Since the program may be crashing, flush. Errors are reported
		// through the OTel error handler and are not worth failing on.
		_ = c.Sync()
	}

	return nil
}

// Sync flushes pending records, waiting at most a short timeout.
func (c *core) Sync() error {
	ctx, cancel := context.WithTimeout(context.Background(), fatalFlushTimeout)
	defer cancel()

	return c.flusher.ForceFlush(ctx)
}
