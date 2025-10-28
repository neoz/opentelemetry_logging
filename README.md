# OpenTelemetry Logging POC with Uber FX

A proof-of-concept demonstrating OpenTelemetry logging and tracing integration in Go using Uber FX for dependency injection.

## Features

- **OpenTelemetry Tracing**: Distributed tracing with spans, events, and attributes
- **OpenTelemetry Logging**: Structured logging with automatic trace context correlation
- **Uber FX Modules**: Modular, reusable OpenTelemetry components
- **Dual Output**: Logs sent to both OpenTelemetry Collector (OTLP gRPC) and stdout (logfmt)
- **Graceful Shutdown**: Proper lifecycle management with FX hooks

## Architecture

### Modular Structure

```
pkg/otelfx/
├── module.go      # Combined OpenTelemetry FX module
├── resource.go    # Resource provider module
├── tracer.go      # Tracer provider module
└── logger.go      # Logger provider module
```

### FX Modules

The application is organized into reusable FX modules:

1. **Resource Module** (`otel.resource`):
   - Creates shared OpenTelemetry resource with service metadata
   - Configurable service name, version, environment, and custom attributes

2. **Tracer Module** (`otel.tracer`):
   - Initializes OpenTelemetry tracer provider
   - Configures OTLP gRPC exporter for traces
   - Sets up global propagators for distributed tracing
   - Automatic graceful shutdown via FX lifecycle hooks

3. **Logger Module** (`otel.logger`):
   - Initializes OpenTelemetry logger provider
   - Configures OTLP gRPC exporter for logs
   - Creates slog logger with OpenTelemetry bridge
   - Supports dual output (OTel Collector + stdout)
   - Automatic graceful shutdown via FX lifecycle hooks

## Usage

### As a Standalone Application

```bash
# Run the application (requires OpenTelemetry Collector on localhost:4317)
go run main.go
```

### Reusing the Modules in Your Application

```go
package main

import (
	"otel-logging-poc/pkg/otelfx"
	"go.uber.org/fx"
)

func main() {
	fx.New(
		// Supply OpenTelemetry configuration
		fx.Supply(otelfx.NewConfig(
			"my-service",      // Service name
			"v1.0.0",          // Service version
			"localhost:4317",  // OTLP endpoint
		)),

		// Include OpenTelemetry module
		otelfx.Module,

		// Your application code here
		fx.Provide(NewYourApp),
		fx.Invoke((*YourApp).Run),
	).Run()
}
```

### Custom Configuration

You can customize the OpenTelemetry configuration:

```go
import (
	"otel-logging-poc/pkg/otelfx"
	"go.uber.org/fx"
	"log/slog"
)

func main() {
	config := otelfx.Config{
		ResourceConfig: otelfx.ResourceConfig{
			ServiceName:    "my-service",
			ServiceVersion: "v2.0.0",
			Environment:    "production",
			Attributes: []attribute.KeyValue{
				attribute.String("team", "backend"),
			},
		},
		TracerConfig: otelfx.TracerConfig{
			Endpoint: "otel-collector:4317",
			Insecure: false, // Use TLS in production
		},
		LoggerConfig: otelfx.LoggerConfig{
			Endpoint:       "otel-collector:4317",
			Insecure:       false,
			EnableStdout:   true,
			StdoutLogLevel: slog.LevelInfo,
		},
	}

	fx.New(
		fx.Supply(config),
		otelfx.Module,
		// Your app modules...
	).Run()
}
```

### Using Individual Modules

You can also use modules independently:

```go
fx.New(
	// Use only resource and tracer modules
	fx.Supply(resourceConfig),
	fx.Supply(tracerConfig),
	otelfx.ResourceModule,
	otelfx.TracerModule,

	// Your app...
).Run()
```

## Logging with Trace Correlation

The slog logger automatically includes trace context:

```go
import (
	"context"
	"log/slog"
	"go.opentelemetry.io/otel"
)

func processRequest(ctx context.Context) {
	tracer := otel.Tracer("my-service")
	ctx, span := tracer.Start(ctx, "processRequest")
	defer span.End()

	// Logs automatically include trace_id and span_id
	slog.InfoContext(ctx, "Processing request",
		slog.String("user_id", "123"),
	)
}
```

## Output Formats

### Stdout (Logfmt)
```
time=2025-10-28T12:00:00.000Z level=INFO msg="Starting order processing" order_id=order-001 items=5
```

### OpenTelemetry Collector (OTLP)
Logs include:
- Trace ID
- Span ID
- Timestamp
- Severity level
- Message
- Attributes
- Resource attributes (service name, version, etc.)

## Requirements

- Go 1.21+
- OpenTelemetry Collector listening on `localhost:4317` (gRPC)

## Dependencies

- `go.uber.org/fx` - Dependency injection framework
- `go.opentelemetry.io/otel` - OpenTelemetry API
- `go.opentelemetry.io/otel/sdk` - OpenTelemetry SDK
- `go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc` - OTLP trace exporter
- `go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc` - OTLP log exporter
- `go.opentelemetry.io/contrib/bridges/otelslog` - Slog to OpenTelemetry bridge

## Benefits of FX Module Approach

1. **Reusability**: Import and use the modules in any FX-based application
2. **Testability**: Easy to test components in isolation
3. **Maintainability**: Clear separation of concerns
4. **Lifecycle Management**: Automatic resource cleanup via FX hooks
5. **Configuration**: Flexible configuration with parameter objects
6. **Extensibility**: Easy to add new telemetry signals (metrics, profiling)

## License

MIT
