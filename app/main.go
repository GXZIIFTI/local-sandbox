package main

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"net/http"
	"os"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	"go.opentelemetry.io/otel/trace"
)

// logger tagt outputs JSON logs to be collected by Fluent Bit
var logger *slog.Logger

// initProvider sets up OpenTelemetry tracing and metrics with OTLP exporters
func initProvider() (func(context.Context) error, error) {
	ctx := context.Background()
	res, _ := resource.New(ctx, resource.WithAttributes(semconv.ServiceName("go-service")))

	// Trace Exporter, which sends traces to the OTEL Collector
	traceExporter, err := otlptracegrpc.New(ctx, otlptracegrpc.WithInsecure(), otlptracegrpc.WithEndpoint("otel-collector:4317"))
	if err != nil {
		return nil, err
	}
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(traceExporter), sdktrace.WithResource(res))
	otel.SetTracerProvider(tp) //Batches and sends traces

	// Metric Exporter, which sends metrics to the OTEL Collector
	metricExporter, err := otlpmetricgrpc.New(ctx, otlpmetricgrpc.WithInsecure(), otlpmetricgrpc.WithEndpoint("otel-collector:4317"))
	if err != nil {
		return nil, err
	}
	mp := metric.NewMeterProvider(metric.WithReader(metric.NewPeriodicReader(metricExporter)), metric.WithResource(res))
	otel.SetMeterProvider(mp)  // Periodically sends metrics
	
	//Rturn shutdown function to gracefully stop providers
	return func(ctx context.Context) error {
		_ = tp.Shutdown(ctx)
		return mp.Shutdown(ctx)
	}, nil
}

//Processes HTTP requests with tracing and logging to the /work endpoint
func workHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	span := trace.SpanFromContext(ctx)
	
	// Correlate Log with Trace, adding trace_id and span_id to log entries
	traceID := span.SpanContext().TraceID().String()
	log := logger.With("trace_id", traceID, "span_id", span.SpanContext().SpanID().String())
	
	log.Info("Starting work")

	// Nested Span, simulating a database query that adds variable latency (0-200ms)
	//Helps the dashboard to show a timeline of what's happening during the request
	_, childSpan := otel.Tracer("app").Start(ctx, "db_query_simulation")
	time.Sleep(time.Duration(rand.Intn(200)) * time.Millisecond) // Random latency
	childSpan.End()

	// Random Error Injection
	//Internationally failing 20% of requests to demonstrate error tracking in traces and logs
	//and also alerting based on error rates in metrics
	if rand.Float32() < 0.2 { // 20% error rate
		log.Error("Processing failed")
		span.SetAttributes(attribute.Bool("error", true))
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("error"))
		return
	}

	w.Write([]byte("ok"))
	log.Info("Work complete")
}

func main() {
	// Setup structured logging to a file that Fluent Bit will tail
	f, err := os.OpenFile("/var/log/app/app.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		panic(err)
	}
	logger = slog.New(slog.NewJSONHandler(f, nil))

	shutdown, err := initProvider()
	if err != nil {
		panic(err)
	}
	defer shutdown(context.Background())

	//HTTP handlers 
	
	http.Handle("/work", otelhttp.NewHandler(http.HandlerFunc(workHandler), "work"))
	// Healt check which returns 200 OK (useful for load balancing to ensure service is up)
	http.Handle("/healthz", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))

	fmt.Println("Server running on :8080")
	http.ListenAndServe(":8080", nil) 
}