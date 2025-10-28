package otelfx

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.4.0"
	"go.uber.org/fx"
)

// ResourceConfig holds configuration for creating an OpenTelemetry resource
type ResourceConfig struct {
	ServiceName    string
	ServiceVersion string
	Environment    string
	Attributes     []attribute.KeyValue
}

// NewResourceParams defines the parameters for NewResource constructor
type NewResourceParams struct {
	fx.In
	Config ResourceConfig
}

// NewResource creates a shared OpenTelemetry resource
func NewResource(p NewResourceParams) (*resource.Resource, error) {
	attrs := []attribute.KeyValue{
		semconv.ServiceNameKey.String(p.Config.ServiceName),
		semconv.ServiceVersionKey.String(p.Config.ServiceVersion),
		attribute.String("environment", p.Config.Environment),
	}

	// Add any additional custom attributes
	attrs = append(attrs, p.Config.Attributes...)

	return resource.New(context.Background(),
		resource.WithAttributes(attrs...),
	)
}

// ResourceModule provides the OpenTelemetry resource module
var ResourceModule = fx.Module("otel.resource",
	fx.Provide(NewResource),
)
