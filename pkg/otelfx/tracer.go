package otelfx

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.uber.org/fx"
)

// TracerConfig holds configuration for the tracer provider
type TracerConfig struct {
	Endpoint string
	Insecure bool
}

// NewTracerProviderParams defines parameters for NewTracerProvider
type NewTracerProviderParams struct {
	fx.In
	Lifecycle fx.Lifecycle
	Config    TracerConfig
	Resource  *resource.Resource
}

// NewTracerProvider creates and configures an OpenTelemetry tracer provider
func NewTracerProvider(p NewTracerProviderParams) (*sdktrace.TracerProvider, error) {
	ctx := context.Background()

	// Create OTLP gRPC exporter
	exporterOpts := []otlptracegrpc.Option{
		otlptracegrpc.WithEndpoint(p.Config.Endpoint),
	}
	if p.Config.Insecure {
		exporterOpts = append(exporterOpts, otlptracegrpc.WithInsecure())
	}

	exporter, err := otlptracegrpc.New(ctx, exporterOpts...)
	if err != nil {
		return nil, err
	}

	// Create tracer provider with batch span processor
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(p.Resource),
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
	)

	// Set global tracer provider
	otel.SetTracerProvider(tp)

	// Set global text map propagator for distributed tracing
	otel.SetTextMapPropagator(
		propagation.NewCompositeTextMapPropagator(
			propagation.TraceContext{},
			propagation.Baggage{},
		),
	)

	// Register lifecycle hooks for graceful shutdown
	p.Lifecycle.Append(fx.Hook{
		OnStop: func(ctx context.Context) error {
			return tp.Shutdown(ctx)
		},
	})

	return tp, nil
}

// TracerModule provides the OpenTelemetry tracer provider module
var TracerModule = fx.Module("otel.tracer",
	fx.Provide(NewTracerProvider),
	// Invoke to ensure tracer provider is initialized even if not explicitly consumed
	fx.Invoke(func(*sdktrace.TracerProvider) {}),
)
