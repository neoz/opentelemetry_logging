package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"otel-logging-poc/pkg/otelfx"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
)

// App holds the application dependencies
type App struct {
	logger *slog.Logger
}

// NewApp creates a new application instance
func NewApp(logger *slog.Logger) *App {
	return &App{logger: logger}
}

// processOrder simulates order processing with tracing and logging
func (app *App) processOrder(ctx context.Context, orderID string, items int) error {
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

	// Log with context - automatically includes trace_id and span_id
	slog.InfoContext(ctx, "Starting order processing",
		slog.String("order_id", orderID),
		slog.Int("items", items),
	)

	// Add event to span
	span.AddEvent("validation.started",
		trace.WithAttributes(attribute.String("order.id", orderID)),
	)

	// Simulate validation
	if err := app.validateOrder(ctx, orderID, items); err != nil {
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
	if err := app.checkInventory(ctx, orderID, items); err != nil {
		slog.WarnContext(ctx, "Inventory check failed",
			slog.String("order_id", orderID),
			slog.String("error", err.Error()),
		)
		span.RecordError(err)
		span.SetStatus(codes.Error, "inventory check failed")
		return err
	}

	// Simulate payment processing
	if err := app.processPayment(ctx, orderID); err != nil {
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
func (app *App) validateOrder(ctx context.Context, orderID string, items int) error {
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
func (app *App) checkInventory(ctx context.Context, orderID string, items int) error {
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
func (app *App) processPayment(ctx context.Context, orderID string) error {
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

// Run starts the application and processes orders
func (app *App) Run(lc fx.Lifecycle) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			slog.Info("OpenTelemetry initialized",
				slog.String("trace_exporter", "otlp-grpc"),
				slog.String("log_exporter", "otlp-grpc"),
				slog.String("endpoint", "localhost:4317"),
			)

			// Start order processing in background
			go func() {
				ctx := context.Background()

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
					if err := app.processOrder(ctx, order.id, order.items); err != nil {
						slog.ErrorContext(ctx, "Failed to process order",
							slog.String("order_id", order.id),
							slog.String("error", err.Error()),
						)
					}
					// Small delay between orders
					time.Sleep(500 * time.Millisecond)
				}

				slog.Info("All orders processed")
			}()

			return nil
		},
		OnStop: func(ctx context.Context) error {
			slog.Info("Application shutting down")
			// Give time for final spans and logs to be exported
			time.Sleep(2 * time.Second)
			return nil
		},
	})
}

func main() {
	app := fx.New(
		// Provide OpenTelemetry configuration
		fx.Supply(otelfx.NewConfig(
			"otel-logging-poc",
			"v1.0.0",
			"localhost:4317",
		)),

		// Include OpenTelemetry module
		otelfx.Module,

		// Provide application
		fx.Provide(NewApp),

		// Register application lifecycle
		fx.Invoke((*App).Run),
	)

	app.Run()
}
