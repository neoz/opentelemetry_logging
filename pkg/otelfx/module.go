package otelfx

import (
	"log/slog"

	"go.uber.org/fx"
)

// Config aggregates all OpenTelemetry configuration
type Config struct {
	fx.Out

	ResourceConfig ResourceConfig
	TracerConfig   TracerConfig
	LoggerConfig   LoggerConfig
}

// NewConfig creates a default configuration for OpenTelemetry
func NewConfig(serviceName, serviceVersion, endpoint string) Config {
	return Config{
		ResourceConfig: ResourceConfig{
			ServiceName:    serviceName,
			ServiceVersion: serviceVersion,
			Environment:    "development",
			Attributes:     nil,
		},
		TracerConfig: TracerConfig{
			Endpoint: endpoint,
			Insecure: true, // For local testing
		},
		LoggerConfig: LoggerConfig{
			Endpoint:       endpoint,
			Insecure:       true, // For local testing
			EnableStdout:   true,
			StdoutLogLevel: slog.LevelDebug,
		},
	}
}

// Module is the complete OpenTelemetry FX module that combines all sub-modules
var Module = fx.Module("otel",
	ResourceModule,
	TracerModule,
	LoggerModule,
)
