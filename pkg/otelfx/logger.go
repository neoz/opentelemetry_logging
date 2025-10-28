package otelfx

import (
	"context"
	"log/slog"
	"os"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.uber.org/fx"
)

// LoggerConfig holds configuration for the logger provider
type LoggerConfig struct {
	Endpoint       string
	Insecure       bool
	EnableStdout   bool
	StdoutLogLevel slog.Level
}

// NewLoggerProviderParams defines parameters for NewLoggerProvider
type NewLoggerProviderParams struct {
	fx.In
	Lifecycle fx.Lifecycle
	Config    LoggerConfig
	Resource  *resource.Resource
}

// NewLoggerProvider creates and configures an OpenTelemetry logger provider
func NewLoggerProvider(p NewLoggerProviderParams) (*sdklog.LoggerProvider, error) {
	ctx := context.Background()

	// Create OTLP gRPC log exporter
	exporterOpts := []otlploggrpc.Option{
		otlploggrpc.WithEndpoint(p.Config.Endpoint),
	}
	if p.Config.Insecure {
		exporterOpts = append(exporterOpts, otlploggrpc.WithInsecure())
	}

	exporter, err := otlploggrpc.New(ctx, exporterOpts...)
	if err != nil {
		return nil, err
	}

	// Create logger provider with batch processor
	lp := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(exporter)),
		sdklog.WithResource(p.Resource),
	)

	// Register lifecycle hooks for graceful shutdown
	p.Lifecycle.Append(fx.Hook{
		OnStop: func(ctx context.Context) error {
			return lp.Shutdown(ctx)
		},
	})

	return lp, nil
}

// multiHandler implements slog.Handler to send logs to multiple handlers
type multiHandler struct {
	handlers []slog.Handler
}

func (m *multiHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, h := range m.handlers {
		if h.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (m *multiHandler) Handle(ctx context.Context, record slog.Record) error {
	for _, h := range m.handlers {
		if err := h.Handle(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

func (m *multiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	newHandlers := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		newHandlers[i] = h.WithAttrs(attrs)
	}
	return &multiHandler{handlers: newHandlers}
}

func (m *multiHandler) WithGroup(name string) slog.Handler {
	newHandlers := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		newHandlers[i] = h.WithGroup(name)
	}
	return &multiHandler{handlers: newHandlers}
}

// NewSlogLoggerParams defines parameters for NewSlogLogger
type NewSlogLoggerParams struct {
	fx.In
	Config         LoggerConfig
	LoggerProvider *sdklog.LoggerProvider
}

// NewSlogLogger creates a configured slog logger with OpenTelemetry bridge
func NewSlogLogger(p NewSlogLoggerParams) *slog.Logger {
	// Create OpenTelemetry slog handler for sending to collector
	otelHandler := otelslog.NewHandler(
		"otel-logging-poc",
		otelslog.WithLoggerProvider(p.LoggerProvider),
	)

	handlers := []slog.Handler{otelHandler}

	// Optionally add stdout handler with logfmt style
	if p.Config.EnableStdout {
		stdoutHandler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			Level: p.Config.StdoutLogLevel,
		})
		handlers = append(handlers, stdoutHandler)
	}

	// Create multi-handler
	multiH := &multiHandler{handlers: handlers}

	// Create slog logger
	logger := slog.New(multiH)

	// Set as default logger
	slog.SetDefault(logger)

	return logger
}

// LoggerModule provides the OpenTelemetry logger module
var LoggerModule = fx.Module("otel.logger",
	fx.Provide(NewLoggerProvider),
	fx.Provide(NewSlogLogger),
)
