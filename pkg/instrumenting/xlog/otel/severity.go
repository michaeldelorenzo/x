package otel

import (
	"context"

	"go.opentelemetry.io/otel/log"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.uber.org/zap/zapcore"
)

// dpanicSeverityProcessor exports zap DPanic entries with ERROR4 severity
// instead of the FATAL1 the otelzap bridge assigns.
//
// In OpenTelemetry, FATAL means the application or system crashed. A
// production DPanic logs and carries on (it only panics in development), so
// FATAL would make a recoverable error look like a crash and could trip crash
// alerts in the backend. ERROR4 is the highest ERROR severity, so DPanic still
// ranks above ordinary errors. The severity text stays "dpanic".
//
// It must be registered before the batch processor: modifications made in
// OnEmit are visible to the processors registered after it.
type dpanicSeverityProcessor struct{}

var dpanicSeverityText = zapcore.DPanicLevel.String()

func (dpanicSeverityProcessor) OnEmit(_ context.Context, r *sdklog.Record) error {
	if r.SeverityText() == dpanicSeverityText {
		r.SetSeverity(log.SeverityError4)
	}
	return nil
}

func (dpanicSeverityProcessor) Enabled(context.Context, sdklog.EnabledParameters) bool {
	return true
}

func (dpanicSeverityProcessor) Shutdown(context.Context) error   { return nil }
func (dpanicSeverityProcessor) ForceFlush(context.Context) error { return nil }
