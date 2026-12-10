package xlog

import (
	"io/ioutil"
	"log"
	"os"
	"strings"
	"sync/atomic"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/michaeldelorenzo/x/pkg/instrumenting/xlog/newrelic"
	"github.com/michaeldelorenzo/x/pkg/instrumenting/xlog/noop"
	"github.com/michaeldelorenzo/x/pkg/instrumenting/xlog/sentry"
	"github.com/michaeldelorenzo/x/pkg/instrumenting/xlog/types"
)

// isInit maintains logger init state. It is atomic because Init and L may be
// called concurrently.
var isInit atomic.Bool

// config maintains a valid configuration state
var config *Config

// NewRelicClient maintains the authorization token for NR
// Deprecated: Use newrelic.Config instead
type NewRelicClient struct {
	LicenseKey string
}

// isValid ensures the new relic client is not nil or empty
func (c *NewRelicClient) isValid() bool {
	if c != nil {
		return c.LicenseKey != ""
	}

	return false
}

// Config provides shared configuration options for our logger
// and our internal zapcore.Core implementation. IsAsync is only
// evaluated if LogUpstream is set to true.
type Config struct {
	// AppName will be used as both the service and logger name
	AppName string
	Level   string
	GitHash string
	Version string

	// Provider specifies which log provider to use (if any)
	Provider types.ProviderType

	// IsAsync determines whether upstream log entries should be processed
	// in an asynchronous manner. Only evaluated if LogUpstream is true.
	IsAsync bool

	// LogUpstream determines whether log entries should be sent upstream
	LogUpstream bool

	// ReportableLevels specifies which log levels should be forwarded
	// If nil, all levels are forwarded (filtered by provider)
	ReportableLevels []zapcore.Level

	// NewRelic specific configuration
	NewRelic *newrelic.Config

	// Sentry specific configuration
	Sentry *sentry.Config

	// Deprecated: NRClient is deprecated. Use NewRelic field instead.
	NRClient *NewRelicClient

	// ExtraCores are teed into the logger alongside the stdout core and the
	// optional upstream provider core, e.g. the core returned by
	// xlog/otel.NewCore. They are independent of LogUpstream and Provider.
	//
	// Level acts as a floor for every extra core: an extra core never
	// receives entries below Level (so "silent" silences them too), but it
	// may apply a stricter threshold of its own. Nil entries are ignored.
	ExtraCores []zapcore.Core
}

// setLogger sets our global logger based on the provided configuration
func setLogger(conf *Config) *zap.SugaredLogger {
	ranInit := false
	initOnce.Do(func() {
		ranInit = true

		// Set our global config state
		config = conf

		// Initialize the log provider if LogUpstream is enabled
		var provider types.LogProvider
		if conf.LogUpstream {
			provider = initProvider(conf)
		}

		// Our default core for stdout writes
		cores := []zapcore.Core{getStdOutCore(conf)}

		// If LogUpstream is true and we have a valid provider, add our
		// custom upstream core
		if provider != nil && provider.IsValid() {
			cores = append(cores, getUpstreamCore(conf, provider))
		}

		// Additional sinks, each gated by our configured level
		level := logLevelFromConfig(conf)
		for _, c := range conf.ExtraCores {
			if c != nil {
				cores = append(cores, newLevelGateCore(c, level))
			}
		}

		logger = zap.New(zapcore.NewTee(cores...)).Named(conf.AppName).Sugar()

		// Set our base fields
		logger = logger.With(
			"service",
			conf.AppName,
			"hostname",
			hostname,
			"version",
			conf.Version,
			"commit_sha",
			conf.GitHash,
		)

		isInit.Store(true)
	})

	// The logger is built only once, so cores passed to any Init call that
	// didn't build it (a later call, or one that lost a concurrent race) are
	// never used. Say so rather than silently dropping a log sink.
	if !ranInit && len(conf.ExtraCores) > 0 {
		log.Println("WARN: xlog is already initialized; ignoring ExtraCores passed to this Init call")
	}

	//: If our log level is SilentLevel, we will append a custom hook to our logger.
	if logLevelFromConfig(conf).String() == CustomLevelString(SilentLevel) {
		logger = logger.Desugar().WithOptions(getSilentHook()).Sugar()
	}

	// Returns a copy of our global logger
	return logger.With()
}

// initProvider initializes the log provider based on the configuration
func initProvider(conf *Config) types.LogProvider {
	// Handle deprecated NRClient field for backward compatibility
	if conf.NRClient != nil && conf.NRClient.isValid() {
		log.Println("WARN: NRClient is deprecated. Please use NewRelic config field instead.")
		if conf.NewRelic == nil {
			conf.NewRelic = &newrelic.Config{
				LicenseKey:       conf.NRClient.LicenseKey,
				ReportableLevels: conf.ReportableLevels,
			}
			conf.Provider = types.ProviderNewRelic
		}
	}

	switch conf.Provider {
	case types.ProviderNewRelic:
		if conf.NewRelic == nil {
			log.Println("WARN: NewRelic provider selected but config is nil")
			return nil
		}
		// Override ReportableLevels if specified at top level
		if conf.ReportableLevels != nil {
			conf.NewRelic.ReportableLevels = conf.ReportableLevels
		}
		return newrelic.NewProvider(conf.NewRelic)

	case types.ProviderSentry:
		if conf.Sentry == nil {
			log.Println("WARN: Sentry provider selected but config is nil")
			return nil
		}
		return sentry.NewProvider(conf.Sentry)

	case types.ProviderNoop:
		return noop.NewProvider()

	default:
		log.Printf("WARN: unsupported log provider: %s", conf.Provider)
		return nil
	}
}

// getUpstreamCore returns an initialized instance of our
// custom zapcore.Core
func getUpstreamCore(conf *Config, provider types.LogProvider) zapcore.Core {
	level := logLevelFromConfig(conf)

	// Since our upstream core is complimented by a console core
	// in setLogger, we set Out to a no-op sync.
	return &xlogCore{
		Async:        conf.IsAsync,
		Provider:     provider,
		LevelEnabler: zap.NewAtomicLevelAt(level),
		enc:          zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()),
		out:          zapcore.AddSync(ioutil.Discard),
	}
}

// getStdOutCore returns an initialized Core with a console encoder
func getStdOutCore(conf *Config) zapcore.Core {
	level := zap.NewAtomicLevelAt(logLevelFromConfig(conf))
	encoder := zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig())
	consoleDebugging := zapcore.Lock(os.Stdout)
	return zapcore.NewCore(encoder, consoleDebugging, level)
}

// logLevelFromConfig fetches the log level from the provided logger Config
func logLevelFromConfig(conf *Config) zapcore.Level {
	switch strings.ToLower(conf.Level) {
	case "debug":
		return zapcore.DebugLevel
	case "warn", "warning":
		return zapcore.WarnLevel
	case "error":
		return zapcore.ErrorLevel
	case "fatal":
		return zapcore.FatalLevel
	case "silent":
		return SilentLevel
	default:
		return zapcore.InfoLevel
	}
}

func getSilentHook() zap.Option {
	return zap.Hooks(func(entry zapcore.Entry) error {
		return silentErr{}
	})
}
