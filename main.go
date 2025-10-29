package main

import (
	"context"
	"otel-logging-poc/pkg/otelfx"

	"go.uber.org/fx"
)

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

	_ = app.Start(context.Background())
	app.Wait()
	_ = app.Stop(context.Background())
}
