# Instrumenting

Contains common interfaces for instrumentation, e.g. APM and logging, for the Go programming language.

## Example Usage

The following is some example usage. This code should be runnable copy/paste standalone Go application:

```go
package main

import (
	"github.com/michaeldelorenzo/x/pkg/instrumenting/xapm"
	"github.com/michaeldelorenzo/x/pkg/instrumenting/xlog"
	"github.com/labstack/echo/v4"

	"context"
	"math/rand"
	"net/http"
	"time"
)

func init() {
	rand.Seed(time.Now().UnixNano())
}

func main() {
	// Init Logging
	xlog.Init(&xlog.Config{
		AppName: "GolangTest",
		Level:   "info",
		GitHash: "GIT_HASH",
		Version: "2.1",
		// We will push our logs to New Relic as well
		LogUpstream: true,
		// We can also set IsAsync to true to make our NR
		// calls in the background. This is false by default.
		// IsAsync: true,
		NRClient: &xlog.NewRelicClient{
			LicenseKey: "<REDACTED>",
		},
	}).Sync()

	// Init APM
	defer xapm.Init(&xapm.Config{
		ApplicationName: "GolangTest",
		LicenseKey:      "<REDACTED>",
	},
		xlog.L().Desugar(),
	).Shutdown(5 * time.Second)

	// Calling L() returns our global logger.
	// Most With() calls will start from xlog.L().With()
	xlog.L().Info("Starting our Server...")

	//: Start routing
	e := echo.New()
	e.GET("/", func(c echo.Context) error {
		txn := xapm.StartTransaction("HandlingNewRequest")
		defer txn.End()

		makeStandardSegment(xapm.CtxFromTx(c.Request().Context(), txn))

		time.Sleep(3 * time.Second)
		return c.String(http.StatusOK, "Hello, World!")
	})

	e.GET("/err", func(c echo.Context) error {
		txn := xapm.StartTransaction("HandlingNewErrorRequest")
		defer txn.End()

		xlog.EE("error", "uh-oh....another error came through :(", txn)

		time.Sleep(3 * time.Second)
		return c.String(http.StatusOK, "Uh Oh")
	})

	e.GET("/ext", func(c echo.Context) error {
		txn := xapm.StartTransaction("MakingExternalCall")
		defer txn.End()

		makeExternalSegment(xapm.CtxFromTx(c.Request().Context(), txn))

		time.Sleep(3 * time.Second)
		return c.String(http.StatusOK, "Made external call!")
	})

	e.GET("/db", func(c echo.Context) error {
		txn := xapm.StartTransaction("MakingDBCall")
		defer txn.End()

		makeDBSegment(xapm.CtxFromTx(c.Request().Context(), txn))

		time.Sleep(3 * time.Second)
		return c.String(http.StatusOK, "Making request to the DB!")
	})

	e.GET("/kafka", func(c echo.Context) error {
		txn := xapm.StartTransaction("ProducingKafkaMessage")
		defer txn.End()

		makeKafkaSegment(xapm.CtxFromTx(c.Request().Context(), txn))

		time.Sleep(3 * time.Second)
		return c.String(http.StatusOK, "Producing Message To Kafka!")
	})

	e.GET("/logging", func(c echo.Context) error {
		txn := xapm.StartTransaction("NestedContextualLogging")
		defer txn.End()

		complexFn(xapm.CtxFromTx(c.Request().Context(), txn))

		time.Sleep(3 * time.Second)
		return c.String(http.StatusOK, "Running some complex, multi-call function!")
	})

	//: End Routing

	e.Logger.Fatal(e.Start(":1323"))

	return

}

func makeStandardSegment(ctx context.Context) {
	// Fetch our transaction from context
	txn := xapm.TxFromCtx(ctx)
	defer txn.StartSegment("makeStandardSegment/segment").End()

	time.Sleep(2 * time.Second)
}

func makeExternalSegment(ctx context.Context) {
	// Fetch our transaction from context
	txn := xapm.TxFromCtx(ctx)
	defer xapm.StartExternalSegment(txn, "Measurements Service").End()

	time.Sleep(2 * time.Second)
}

func complexFn(ctx context.Context) {
	// Call convenience method LL() to embed and return both our
	// context (with embedded logger) and the logger itself, ready for use.
	newCtx, logger := xlog.LL(ctx, xlog.Fields{
		"someComplexValue": "Hello",
		"someMoreContext":  "World!",
	})

	// We can call zap's native functionality and if our core is
	//configured for upstream, it will still perform that upstream push.
	logger.Info("Performing some additional complex task")

	time.Sleep(3 * time.Second)

	complexFn2(newCtx)
}

func complexFn2(ctx context.Context) {
	logger := xlog.LoggerFromCtx(ctx)

	// We can call zap's native functionality and if our core is
	//configured for upstream, it will still perform that upstream push.
	logger.Info("More Complex Work...Lets Add More Context To Logger..")
	logger = logger.With(xlog.Fields{
		"Even More Context": "Foo",
		"More Data":         "Bar",
	})

	time.Sleep(3 * time.Second)
}

func makeKafkaSegment(ctx context.Context) {
	// Fetch our transaction from context
	txn := xapm.TxFromCtx(ctx)
	defer xapm.StartKafkaSegment(txn, "measurements_topic").End()

	// Simulate a random error producing to kafka
	if (rand.Intn(10-1)+1)%2 == 0 {
		// EEWith logs and reports the error data to
		//newrelic, if a valid transaction is provided.
		xlog.EEWith(
			"unable to produce to topic",
			xlog.Fields{
				"topic": "measurements_topic",
				"event": "TEST_EVENT",
			},
			txn,
		)
	}

	time.Sleep(3 * time.Second)
}

func makeDBSegment(ctx context.Context) {
	// Fetch our transaction from context
	txn := xapm.TxFromCtx(ctx)
	defer xapm.StartDBSegment(txn, &xapm.DBSegParams{
		Host:         "http://rds.aws.com/accountname",
		DatabaseName: "data_db",
		DatabaseType: xapm.DBPostgres,
		Collection:   "measurements",
		QueryString:  "SELECT * FROM measurements WHERE 1=1;",
	}).End()

	time.Sleep(2 * time.Second)
}
```

## Additional log sinks (`ExtraCores`)

`xlog` sends logs to stdout and, when `LogUpstream` is set, to a single upstream `Provider` (New Relic, Sentry or noop). To send logs to more places, pass any number of `zapcore.Core`s in `xlog.Config.ExtraCores`. They are teed into the global logger alongside the built-in cores and work whether or not `LogUpstream` is set.

- Every extra core receives the base fields (`service`, `hostname`, `version`, `commit_sha`) and any fields added with `.With(...)` or `xlog.LL`.
- `Config.Level` is a floor for every extra core. An extra core never receives entries below it, so `Level: "silent"` silences extra cores too. An extra core can still apply a stricter threshold of its own.
- `nil` entries are ignored, so cores can be appended conditionally.
- The logger is built by the first `xlog.Init` call only. Pass `ExtraCores` to that call: cores passed to a later `Init` are ignored, with a warning on stderr.

Some sinks buffer records and need to be shut down before the process exits. `zap.Logger.Sync()` calls each core's `Sync`, which flushes buffered records for the OTLP core, but nothing shuts the exporter down. Register each sink's shutdown func with `xlog.RegisterShutdown` and call `xlog.Shutdown` before exit: it flushes what is left and stops the exporter. `Shutdown` runs the registered funcs in reverse registration order, runs each one at most once, and returns their errors joined.

## OpenTelemetry (OTLP) logs

The `xlog/otel` subpackage builds an extra core that exports logs over OTLP/HTTP to any OpenTelemetry logs backend, such as PostHog, Grafana Cloud, Honeycomb, Datadog or an OpenTelemetry Collector. Log fields are exported as typed attributes (string, int, bool, float, and `zap.Error` as `exception.*`). The OTel SDK is compiled only into programs that import `xlog/otel`.

```go
import (
	"context"
	"fmt"
	"os"

	"go.uber.org/zap/zapcore"

	"github.com/michaeldelorenzo/x/pkg/instrumenting/xlog"
	xlogotel "github.com/michaeldelorenzo/x/pkg/instrumenting/xlog/otel"
)

func main() {
	ctx := context.Background()

	var extraCores []zapcore.Core
	otelCore, shutdown, err := xlogotel.NewCore(ctx, &xlogotel.Config{
		EndpointURL:    "https://otlp.example.com/v1/logs",
		Headers:        map[string]string{"Authorization": "Bearer " + os.Getenv("OTLP_TOKEN")},
		ServiceName:    "my-service",
		ServiceVersion: "1.4.2",
		Environment:    "production",
		Level:          zapcore.InfoLevel,
	})
	if err != nil {
		// Logging still works without the OTLP sink.
		fmt.Fprintln(os.Stderr, "otel logs disabled:", err)
	} else {
		extraCores = append(extraCores, otelCore)
		xlog.RegisterShutdown(shutdown)
	}
	// Flushes buffered records before exit. Deferred calls do not run on
	// os.Exit, but Fatal entries are flushed by the core itself.
	defer xlog.Shutdown(ctx)

	xlog.Init(&xlog.Config{
		AppName: "my-service",
		Level:   "info",
		// Provider and LogUpstream (New Relic, Sentry) still work as before
		// and can be set alongside ExtraCores.
		ExtraCores: extraCores,
	})

	xlog.L().Infow("started", "port", 8080)
}
```

Configuration notes:

- `EndpointURL` is the full URL of the logs endpoint, including the path. If it has no path, `/v1/logs` is used. An `http://` URL disables TLS for any host, which suits a local or in-cluster collector. `Headers`, including any token, are then sent in plaintext, so use `https://` for anything that crosses an untrusted network.
- Put credentials in `Headers`. `NewCore` rejects URLs that contain a query string or `user:password@`, because those end up in proxy and CDN access logs.
- `ServiceName`, `ServiceVersion` and `Environment` become the `service.name`, `service.version` and `deployment.environment.name` resource attributes. `Attributes` adds more resource attributes. The SDK defaults, including `OTEL_RESOURCE_ATTRIBUTES`, are merged in underneath.
- `EndpointURL` and `Headers` override the `OTEL_EXPORTER_OTLP_*` environment variables. TLS always follows the `EndpointURL` scheme, so `OTEL_EXPORTER_OTLP_INSECURE` cannot downgrade an `https://` endpoint to plaintext.
- The exporter does not follow HTTP redirects, because Go would forward the `Authorization` header on a same-host redirect even from `https` to `http`. A redirect is reported as a failed export. The exporter's HTTP client is built by `xlog/otel`, so `OTEL_EXPORTER_OTLP_TIMEOUT` and `OTEL_EXPORTER_OTLP_CERTIFICATE` are not used. Set `ExportTimeout` instead (default 10 seconds), and use `TLSConfig` to trust a private CA (`RootCAs`) or present a client certificate.
- `ExportInterval`, `ExportTimeout`, `MaxQueueSize` and `MaxBatchSize` tune batching. Zero values use the SDK defaults.
- `Panic` and `Fatal` entries are flushed immediately (with a 2 second timeout), so they are exported even though the process is about to exit. Other entries, `DPanic` included, are exported in batches.
- The OTel `LoggerProvider` is kept private to the core. The package never sets global OTel state. Export errors go to the OTel error handler, which writes to stderr by default.
- Severity follows the official zap bridge (Debug, Info, Warn and Error map to the matching OTel severities; Panic and Fatal map to `FATAL2` and `FATAL3`), except `DPanic`. In production `DPanic` doesn't crash, so it is exported as `ERROR4`, the highest error severity, instead of `FATAL`, which OTel reserves for crashes. Its severity text stays `dpanic`.
- Each record's instrumentation scope is the zap logger name, which `xlog` sets to `AppName`.

### Sending logs to PostHog

[PostHog Logs](https://posthog.com/docs/logs/installation/go) accepts OTLP/HTTP. Use the endpoint for your project's region and your project token (the same token used for events):

| Region | `EndpointURL` |
|--------|---------------|
| US | `https://us.i.posthog.com/i/v1/logs` |
| EU | `https://eu.i.posthog.com/i/v1/logs` |

```go
otelCore, shutdown, err := xlogotel.NewCore(ctx, &xlogotel.Config{
	EndpointURL: "https://us.i.posthog.com/i/v1/logs",
	Headers:     map[string]string{"Authorization": "Bearer " + posthogProjectToken},
	ServiceName: "my-service",
	Environment: "production",
})
```

PostHog also accepts the token as a `?token=` query parameter. Don't use it: the token would show up in proxy and CDN access logs, and `NewCore` rejects such URLs.
