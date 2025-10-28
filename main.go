package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.4.0"
	"go.opentelemetry.io/otel/trace"
)

var globalLogger *slog.Logger

// createResource creates a shared resource for all telemetry signals
func createResource(ctx context.Context) (*resource.Resource, error) {
	return resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceNameKey.String("otel-logging-poc"),
			semconv.ServiceVersionKey.String("v1.0.0"),
			attribute.String("environment", "development"),
		),
	)
}

// initTracerProvider initializes the OpenTelemetry tracer provider with OTLP gRPC exporter
func initTracerProvider(ctx context.Context, res *resource.Resource) (*sdktrace.TracerProvider, error) {
	// Create OTLP gRPC exporter to localhost:4317
	exporter, err := otlptracegrpc.New(ctx,
		otlptracegrpc.WithEndpoint("localhost:4317"),
		otlptracegrpc.WithInsecure(), // For local testing
	)
	if err != nil {
		return nil, err
	}

	// Create tracer provider with batch span processor
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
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

	return tp, nil
}

// initLoggerProvider initializes the OpenTelemetry logger provider with OTLP gRPC exporter
func initLoggerProvider(ctx context.Context, res *resource.Resource) (*sdklog.LoggerProvider, error) {
	// Create OTLP gRPC log exporter to localhost:4317
	exporter, err := otlploggrpc.New(ctx,
		otlploggrpc.WithEndpoint("localhost:4317"),
		otlploggrpc.WithInsecure(), // For local testing
	)
	if err != nil {
		return nil, err
	}

	// Create logger provider with batch processor
	lp := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(exporter)),
		sdklog.WithResource(res),
	)

	return lp, nil
}

// multiHandler implements slog.Handler to send logs to multiple handlers
type multiHandler struct {
	handlers []slog.Handler
}

func (m *multiHandler) Enabled(ctx context.Context, level slog.Level) bool {
	// Enable if any handler is enabled
	for _, h := range m.handlers {
		if h.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (m *multiHandler) Handle(ctx context.Context, record slog.Record) error {
	// Send to all handlers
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

// initSlogWithOtel initializes slog with OpenTelemetry bridge and stdout
func initSlogWithOtel(lp *sdklog.LoggerProvider) *slog.Logger {
	// Create OpenTelemetry slog handler for sending to collector
	otelHandler := otelslog.NewHandler("otel-logging-poc", otelslog.WithLoggerProvider(lp))

	// Create stdout handler with logfmt style (text format)
	stdoutHandler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	})

	// Combine both handlers
	multiH := &multiHandler{
		handlers: []slog.Handler{otelHandler, stdoutHandler},
	}

	// Create slog logger with multi handler
	logger := slog.New(multiH)

	// Set as default logger
	slog.SetDefault(logger)

	return logger
}

// processOrder simulates order processing with tracing and logging
func processOrder(ctx context.Context, orderID string, items int) error {
	tracer := otel.Tracer("otel-logging-poc")

	// Start parent span
	ctx, span := tracer.Start(ctx, "processOrder",
		trace.WithAttributes(
			attribute.String("order.id", orderID),
			attribute.Int("order.items", items),
		),
		trace.WithSpanKind(trace.SpanKindServer),
	)
	defer span.End()

	// Log with context - the otelslog bridge automatically adds trace_id and span_id
	slog.InfoContext(ctx, "Starting order processing",
		slog.String("order_id", orderID),
		slog.Int("items", items),
	)

	// Add event to span
	span.AddEvent("validation.started",
		trace.WithAttributes(attribute.String("order.id", orderID)),
	)

	// Simulate validation
	if err := validateOrder(ctx, orderID, items); err != nil {
		slog.ErrorContext(ctx, "Order validation failed",
			slog.String("order_id", orderID),
			slog.String("error", err.Error()),
		)
		span.RecordError(err)
		span.SetStatus(codes.Error, "validation failed")
		return err
	}

	slog.DebugContext(ctx, "Order validated successfully", slog.String("order_id", orderID))

	// Simulate inventory check
	if err := checkInventory(ctx, orderID, items); err != nil {
		slog.WarnContext(ctx, "Inventory check failed",
			slog.String("order_id", orderID),
			slog.String("error", err.Error()),
		)
		span.RecordError(err)
		span.SetStatus(codes.Error, "inventory check failed")
		return err
	}

	// Simulate payment processing
	if err := processPayment(ctx, orderID); err != nil {
		slog.ErrorContext(ctx, "Payment processing failed",
			slog.String("order_id", orderID),
			slog.String("error", err.Error()),
		)
		span.RecordError(err)
		span.SetStatus(codes.Error, "payment failed")
		return err
	}

	// Success
	span.SetAttributes(attribute.String("result", "success"))
	span.SetStatus(codes.Ok, "order processed successfully")

	slog.InfoContext(ctx, "Order processed successfully",
		slog.String("order_id", orderID),
		slog.String("status", "completed"),
	)

	return nil
}

// validateOrder validates the order (child span)
func validateOrder(ctx context.Context, orderID string, items int) error {
	tracer := otel.Tracer("otel-logging-poc")
	ctx, span := tracer.Start(ctx, "validateOrder")
	defer span.End()

	slog.DebugContext(ctx, "Validating order", slog.String("order_id", orderID))

	// Simulate processing time
	time.Sleep(100 * time.Millisecond)

	if items <= 0 {
		err := errors.New("invalid item count")
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}

	span.SetAttributes(attribute.Bool("validation.passed", true))
	span.SetStatus(codes.Ok, "")
	return nil
}

// checkInventory checks inventory availability (child span)
func checkInventory(ctx context.Context, orderID string, items int) error {
	tracer := otel.Tracer("otel-logging-poc")
	ctx, span := tracer.Start(ctx, "checkInventory",
		trace.WithAttributes(
			attribute.String("order.id", orderID),
			attribute.Int("requested.items", items),
		),
	)
	defer span.End()

	slog.DebugContext(ctx, "Checking inventory", slog.String("order_id", orderID))

	// Simulate processing time
	time.Sleep(150 * time.Millisecond)

	// Simulate available inventory
	availableItems := 100
	span.SetAttributes(attribute.Int("available.items", availableItems))

	if items > availableItems {
		err := errors.New("insufficient inventory")
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}

	span.AddEvent("inventory.reserved",
		trace.WithAttributes(attribute.Int("reserved.items", items)),
	)
	span.SetStatus(codes.Ok, "")
	return nil
}

// processPayment processes payment (child span)
func processPayment(ctx context.Context, orderID string) error {
	tracer := otel.Tracer("otel-logging-poc")
	ctx, span := tracer.Start(ctx, "processPayment",
		trace.WithAttributes(
			attribute.String("order.id", orderID),
			attribute.String("payment.method", "credit_card"),
		),
	)
	defer span.End()

	slog.DebugContext(ctx, "Processing payment", slog.String("order_id", orderID))

	// Simulate processing time
	time.Sleep(200 * time.Millisecond)

	span.AddEvent("payment.authorized",
		trace.WithAttributes(
			attribute.String("transaction.id", "txn-12345"),
			attribute.Float64("amount", 99.99),
		),
	)

	span.SetStatus(codes.Ok, "")
	return nil
}

func main() {
	ctx := context.Background()

	// Create shared resource
	res, err := createResource(ctx)
	if err != nil {
		slog.Error("Failed to create resource", slog.String("error", err.Error()))
		os.Exit(1)
	}

	// Initialize tracer provider
	tp, err := initTracerProvider(ctx, res)
	if err != nil {
		slog.Error("Failed to initialize tracer provider", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer func() {
		if err := tp.Shutdown(ctx); err != nil {
			slog.Error("Error shutting down tracer provider", slog.String("error", err.Error()))
		}
	}()

	// Initialize logger provider
	lp, err := initLoggerProvider(ctx, res)
	if err != nil {
		slog.Error("Failed to initialize logger provider", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer func() {
		if err := lp.Shutdown(ctx); err != nil {
			slog.Error("Error shutting down logger provider", slog.String("error", err.Error()))
		}
	}()

	// Initialize slog with OpenTelemetry bridge
	globalLogger = initSlogWithOtel(lp)

	slog.Info("OpenTelemetry initialized",
		slog.String("trace_exporter", "otlp-grpc"),
		slog.String("log_exporter", "otlp-grpc"),
		slog.String("endpoint", "localhost:4317"),
	)

	// Process multiple orders to demonstrate tracing and logging
	orders := []struct {
		id    string
		items int
	}{
		{"order-001", 5},
		{"order-002", 10},
		{"order-003", 2},
	}

	for _, order := range orders {
		if err := processOrder(ctx, order.id, order.items); err != nil {
			slog.ErrorContext(ctx, "Failed to process order",
				slog.String("order_id", order.id),
				slog.String("error", err.Error()),
			)
		}
		// Small delay between orders
		time.Sleep(500 * time.Millisecond)
	}

	slog.Info("All orders processed. Shutting down...")

	// Give time for final spans and logs to be exported
	time.Sleep(2 * time.Second)
}
