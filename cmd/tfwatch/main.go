// Package main implements the tfwatch CLI, a tool that extracts Terraform
// dependency metadata (modules, providers, and backend configuration) and
// publishes it as OpenTelemetry metrics.
//
// Usage:
//
//	# List detected dependencies
//	tfwatch --list --dir ./infra
//
//	# Publish metrics to an OTEL collector
//	tfwatch --dir ./infra --otel-endpoint otel.example.com:4317
//
//	# Show version
//	tfwatch --version
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os"

	"github.com/CloudPulse-HQ/tfwatch/internal/tfwatch"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.21.0"
	"google.golang.org/grpc/credentials"
)

var version = "dev"

// Config holds CLI flag values for a tfwatch run.
type Config struct {
	Directory    string
	Phase        string // "plan" or "apply"
	OTELEndpoint string
	OTELInsecure bool
	ListOnly     bool
	Repo         string // repo/application identifier label
}

func main() {
	cfg := parseFlags()
	printBanner()

	if err := run(cfg); err != nil {
		log.Fatal(err)
	}
}

// run executes a tfwatch invocation. It returns an error instead of exiting so
// that deferred OTEL shutdown (which flushes metrics) always runs.
func run(cfg Config) error {
	if cfg.ListOnly {
		return listDependencies(cfg)
	}

	if cfg.OTELInsecure && !isLocalEndpoint(cfg.OTELEndpoint) {
		log.Printf("Warning: sending metrics to %s without TLS; pass --otel-insecure=false to enable TLS", cfg.OTELEndpoint)
	}

	ctx := context.Background()
	shutdown, err := initOTEL(ctx, cfg)
	if err != nil {
		return fmt.Errorf("failed to initialize OTEL: %w", err)
	}

	collector := tfwatch.NewCollector(tfwatch.CollectorConfig{
		Directory:    cfg.Directory,
		Phase:        cfg.Phase,
		OTELEndpoint: cfg.OTELEndpoint,
		Repo:         cfg.Repo,
	})
	collectErr := collector.Collect(ctx)

	// Always flush, and surface export failures: a silent drop defeats the tool.
	if err := shutdown(ctx); err != nil {
		if collectErr != nil {
			return fmt.Errorf("%w (also failed to flush metrics: %w)", collectErr, err)
		}
		return fmt.Errorf("failed to flush metrics to %s: %w", cfg.OTELEndpoint, err)
	}
	if collectErr != nil {
		return fmt.Errorf("failed to collect dependencies: %w", collectErr)
	}

	fmt.Println("\nDone. Metrics published to", cfg.OTELEndpoint)
	return nil
}

func listDependencies(cfg Config) error {
	return tfwatch.ListDependencies(cfg.Directory)
}

func parseFlags() Config {
	cfg, exit := parseFlagsFrom(os.Args[1:])
	if exit >= 0 {
		os.Exit(exit)
	}
	return cfg
}

// parseFlagsFrom parses flags from the given args. Returns (config, exitCode).
// exitCode < 0 means continue; >= 0 means the caller should exit with that code.
func parseFlagsFrom(args []string) (Config, int) {
	var cfg Config
	fs := flag.NewFlagSet("tfwatch", flag.ContinueOnError)

	fs.StringVar(&cfg.Directory, "dir", ".", "Terraform configuration directory (default: current directory)")
	fs.StringVar(&cfg.Phase, "phase", "plan", "Terraform phase: plan or apply")
	fs.StringVar(&cfg.OTELEndpoint, "otel-endpoint", "localhost:4317", "OTEL collector endpoint")
	fs.BoolVar(&cfg.OTELInsecure, "otel-insecure", true, "Use insecure gRPC connection")
	fs.StringVar(&cfg.Repo, "repo", os.Getenv("TFWATCH_REPO"), "Repo/application identifier for the repo label (or $TFWATCH_REPO). Optional when the backend identifies the workspace; use it when there is no cloud/s3 backend")
	fs.BoolVar(&cfg.ListOnly, "list", false, "List modules and providers without publishing metrics")
	showVersion := fs.Bool("version", false, "Show version")

	if err := fs.Parse(args); err != nil {
		return cfg, 1
	}

	if *showVersion {
		fmt.Printf("tfwatch %s\n", version)
		return cfg, 0
	}

	if cfg.Phase != "plan" && cfg.Phase != "apply" {
		fmt.Fprintln(os.Stderr, "Error: --phase must be 'plan' or 'apply'")
		fs.Usage()
		return cfg, 1
	}

	return cfg, -1
}

func initOTEL(ctx context.Context, cfg Config) (func(context.Context) error, error) {
	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName("tfwatch"),
			semconv.ServiceVersion(version),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	opts := []otlpmetricgrpc.Option{
		otlpmetricgrpc.WithEndpoint(cfg.OTELEndpoint),
	}

	if cfg.OTELInsecure {
		opts = append(opts, otlpmetricgrpc.WithInsecure())
	} else {
		opts = append(opts, otlpmetricgrpc.WithTLSCredentials(credentials.NewClientTLSFromCert(nil, "")))
	}

	exporter, err := otlpmetricgrpc.New(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create exporter: %w", err)
	}

	meterProvider := sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(res),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exporter)),
	)
	otel.SetMeterProvider(meterProvider)

	return meterProvider.Shutdown, nil
}

func printBanner() {
	fmt.Printf("tfwatch %s — Terraform Dependency Tracker\n", version)
}

// isLocalEndpoint reports whether a host:port endpoint points at the local machine.
func isLocalEndpoint(endpoint string) bool {
	host := endpoint
	if h, _, err := net.SplitHostPort(endpoint); err == nil {
		host = h
	}
	switch host {
	case "localhost", "127.0.0.1", "::1", "[::1]":
		return true
	}
	return false
}
