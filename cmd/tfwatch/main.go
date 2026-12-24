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
	"runtime/debug"
	"strings"

	"github.com/yashn3yx/tfwatch/internal/tfwatch"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.21.0"
)

// version is set at build time (-ldflags "-X main.version=...") by GoReleaser and
// the Makefile. A binary built with `go install ...@vX.Y.Z` has no ldflags, so
// buildVersion falls back to the module version Go embeds in the binary.
var version = "dev"

// buildVersion returns the version to report: the ldflags value when set,
// otherwise the embedded module version, otherwise "dev".
func buildVersion() string {
	bi, ok := debug.ReadBuildInfo()
	return resolveVersion(version, bi, ok)
}

func resolveVersion(ldflagsVersion string, bi *debug.BuildInfo, ok bool) string {
	if ldflagsVersion != "" && ldflagsVersion != "dev" {
		return ldflagsVersion
	}
	if ok && bi != nil {
		if v := bi.Main.Version; v != "" && v != "(devel)" {
			return strings.TrimPrefix(v, "v")
		}
	}
	return "dev"
}

// Config holds CLI flag values for a tfwatch run.
type Config struct {
	Directory    string
	Phase        string // "plan" or "apply"
	OTELEndpoint string
	OTELInsecure bool
	OTELProtocol string // "grpc" or "http" (OTLP/HTTP protobuf)
	ListOnly     bool
	Repo         string // repo/application identifier label

	// UseEnvEndpoint is true when the endpoint comes from the standard
	// OTEL_EXPORTER_OTLP_* environment variables rather than --otel-endpoint.
	// The exporter then reads the environment itself, which is what makes
	// headers (auth), custom CA certificates, timeouts and compression work.
	UseEnvEndpoint bool
	// InsecureSet is true when --otel-insecure was given explicitly.
	InsecureSet bool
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

	if plaintext(cfg) && !isLocalEndpoint(cfg.OTELEndpoint) {
		log.Printf("Warning: sending metrics to %s without TLS; pass --otel-insecure=false (or use an https:// endpoint) to enable TLS", cfg.OTELEndpoint)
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
	fs.StringVar(&cfg.OTELEndpoint, "otel-endpoint", "localhost:4317", "OTLP endpoint. If unset, OTEL_EXPORTER_OTLP_[METRICS_]ENDPOINT is used when present")
	fs.BoolVar(&cfg.OTELInsecure, "otel-insecure", true, "Use a plaintext connection (disable TLS)")
	fs.StringVar(&cfg.OTELProtocol, "otel-protocol", "", "OTLP protocol: grpc or http (http/protobuf). Default grpc, or OTEL_EXPORTER_OTLP_[METRICS_]PROTOCOL")
	fs.StringVar(&cfg.Repo, "repo", os.Getenv("TFWATCH_REPO"), "Repo/application identifier for the repo label (or $TFWATCH_REPO). Optional when the backend identifies the workspace; use it when there is no cloud/s3 backend")
	fs.BoolVar(&cfg.ListOnly, "list", false, "List modules and providers without publishing metrics")
	showVersion := fs.Bool("version", false, "Show version")

	if err := fs.Parse(args); err != nil {
		return cfg, 1
	}

	if *showVersion {
		fmt.Printf("tfwatch %s\n", buildVersion())
		return cfg, 0
	}

	if cfg.Phase != "plan" && cfg.Phase != "apply" {
		fmt.Fprintln(os.Stderr, "Error: --phase must be 'plan' or 'apply'")
		fs.Usage()
		return cfg, 1
	}

	if err := resolveOTLPSettings(fs, &cfg); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		return cfg, 1
	}

	return cfg, -1
}

// resolveOTLPSettings applies the standard OTEL_EXPORTER_OTLP_* environment
// variables for anything not given as a flag, so tfwatch can ship to any
// OTLP-capable backend (collector, Grafana Cloud, Datadog, Honeycomb, ...).
func resolveOTLPSettings(fs *flag.FlagSet, cfg *Config) error {
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	cfg.InsecureSet = set["otel-insecure"]

	if !set["otel-endpoint"] {
		if env := firstEnv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", "OTEL_EXPORTER_OTLP_ENDPOINT"); env != "" {
			cfg.OTELEndpoint = env
			cfg.UseEnvEndpoint = true
		}
	}

	proto := cfg.OTELProtocol
	if proto == "" {
		proto = firstEnv("OTEL_EXPORTER_OTLP_METRICS_PROTOCOL", "OTEL_EXPORTER_OTLP_PROTOCOL")
	}
	switch proto {
	case "", "grpc":
		cfg.OTELProtocol = "grpc"
	case "http", "http/protobuf":
		cfg.OTELProtocol = "http"
	default:
		return fmt.Errorf("unsupported OTLP protocol %q (use grpc or http/protobuf)", proto)
	}
	return nil
}

func firstEnv(names ...string) string {
	for _, n := range names {
		if v := os.Getenv(n); v != "" {
			return v
		}
	}
	return ""
}

func initOTEL(ctx context.Context, cfg Config) (func(context.Context) error, error) {
	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName("tfwatch"),
			semconv.ServiceVersion(buildVersion()),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	exporter, err := newExporter(ctx, cfg)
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
	fmt.Printf("tfwatch %s — Terraform Dependency Tracker\n", buildVersion())
}

// isLocalEndpoint reports whether a host:port endpoint points at the local machine.
func isLocalEndpoint(endpoint string) bool {
	if i := strings.Index(endpoint, "://"); i >= 0 {
		endpoint = endpoint[i+3:]
		if j := strings.IndexAny(endpoint, "/?"); j >= 0 {
			endpoint = endpoint[:j]
		}
	}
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

// plaintext reports whether the connection will be unencrypted.
func plaintext(cfg Config) bool {
	if cfg.UseEnvEndpoint {
		if cfg.InsecureSet {
			return cfg.OTELInsecure
		}
		return strings.HasPrefix(cfg.OTELEndpoint, "http://")
	}
	return cfg.OTELInsecure
}

// newExporter builds an OTLP metric exporter. When the endpoint comes from the
// environment, no endpoint or credential options are passed so the exporter
// honors OTEL_EXPORTER_OTLP_* itself (headers, certificates, timeout, compression).
func newExporter(ctx context.Context, cfg Config) (sdkmetric.Exporter, error) {
	insecure := !cfg.UseEnvEndpoint && cfg.OTELInsecure || cfg.UseEnvEndpoint && cfg.InsecureSet && cfg.OTELInsecure

	if cfg.OTELProtocol == "http" {
		var opts []otlpmetrichttp.Option
		if !cfg.UseEnvEndpoint {
			opts = append(opts, otlpmetrichttp.WithEndpoint(cfg.OTELEndpoint))
		}
		if insecure {
			opts = append(opts, otlpmetrichttp.WithInsecure())
		}
		return otlpmetrichttp.New(ctx, opts...)
	}

	var opts []otlpmetricgrpc.Option
	if !cfg.UseEnvEndpoint {
		opts = append(opts, otlpmetricgrpc.WithEndpoint(cfg.OTELEndpoint))
	}
	if insecure {
		opts = append(opts, otlpmetricgrpc.WithInsecure())
	}
	return otlpmetricgrpc.New(ctx, opts...)
}
