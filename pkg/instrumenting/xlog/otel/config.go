package otel

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net/url"
	"time"

	"go.uber.org/zap/zapcore"
)

// DefaultURLPath is the OTLP/HTTP logs path used when EndpointURL has no path.
const DefaultURLPath = "/v1/logs"

// Config configures the OTLP/HTTP logs core returned by NewCore.
type Config struct {
	// EndpointURL is the full URL of the OTLP/HTTP logs endpoint, including
	// scheme and path, e.g. "https://us.i.posthog.com/i/v1/logs" or
	// "http://localhost:4318/v1/logs". Required. An "http://" scheme
	// disables TLS for any host, which suits a local or in-cluster collector.
	// Headers (including any Authorization token) are then sent in
	// plaintext, so use "https://" for anything that crosses an untrusted
	// network. If the URL has no path, DefaultURLPath is used.
	EndpointURL string

	// Headers are sent with every export, e.g.
	// {"Authorization": "Bearer <token>"}. Put credentials here, never in
	// the URL: query strings and userinfo are rejected because they end up
	// in proxy and CDN access logs.
	Headers map[string]string

	// TLSConfig, if set, is used for https endpoints, e.g. to trust a
	// private CA through RootCAs or to present a client certificate. The
	// OTEL_EXPORTER_OTLP_CERTIFICATE env vars are not read; set this
	// instead. It must be nil for an http:// EndpointURL. The zero value
	// uses the system's trusted roots.
	TLSConfig *tls.Config

	// ServiceName is set as the service.name resource attribute. Required.
	ServiceName string
	// ServiceVersion is set as the service.version resource attribute.
	ServiceVersion string
	// Environment is set as the deployment.environment.name resource
	// attribute.
	Environment string
	// Attributes are extra resource attributes. ServiceName, ServiceVersion
	// and Environment take precedence over the same keys set here.
	Attributes map[string]string

	// Level is the minimum zap level forwarded. The zero value is
	// zapcore.InfoLevel. When the core is used in xlog.Config.ExtraCores,
	// xlog's global Level still applies as a floor.
	Level zapcore.Level

	// Batching. Zero values use the OTel SDK defaults.
	ExportInterval time.Duration
	ExportTimeout  time.Duration
	MaxQueueSize   int
	MaxBatchSize   int
}

// validate checks conf and returns the normalized endpoint URL: the
// configured URL with DefaultURLPath filled in when it has no path.
//
// The result is passed to otlploghttp.WithEndpointURL, which derives TLS from
// the scheme. That matters: with WithEndpoint, an https URL could still be
// downgraded to plaintext by OTEL_EXPORTER_OTLP_INSECURE or an http://
// OTEL_EXPORTER_OTLP_ENDPOINT, sending the Authorization header in clear.
func (conf *Config) validate() (*url.URL, error) {
	if conf == nil {
		return nil, errors.New("xlog/otel: config is nil")
	}
	if conf.ServiceName == "" {
		return nil, errors.New("xlog/otel: ServiceName is required")
	}
	if conf.EndpointURL == "" {
		return nil, errors.New("xlog/otel: EndpointURL is required")
	}

	u, err := url.Parse(conf.EndpointURL)
	if err != nil {
		return nil, fmt.Errorf("xlog/otel: invalid EndpointURL: %w", err)
	}

	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, fmt.Errorf("xlog/otel: EndpointURL scheme must be http or https, got %q", u.Scheme)
	}
	if u.Host == "" {
		return nil, errors.New("xlog/otel: EndpointURL must include a host")
	}
	if u.User != nil {
		return nil, errors.New("xlog/otel: EndpointURL must not contain credentials; use Headers instead")
	}
	if u.RawQuery != "" || u.ForceQuery {
		return nil, errors.New("xlog/otel: EndpointURL must not contain a query string; pass tokens in Headers instead")
	}
	if u.Fragment != "" {
		return nil, errors.New("xlog/otel: EndpointURL must not contain a fragment")
	}
	if conf.TLSConfig != nil && u.Scheme == "http" {
		return nil, errors.New("xlog/otel: TLSConfig is set but EndpointURL uses http; use https")
	}

	if u.Path == "" || u.Path == "/" {
		u.Path = DefaultURLPath
		u.RawPath = ""
	}

	return u, nil
}
